package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pflow-xyz/pflow-xyz/internal/leancert"
)

func TestLeanRemoteFlow(t *testing.T) {
	var cases []struct {
		Net        map[string]any `json:"net"`
		Properties []any          `json:"properties"`
	}
	const producer = `[{"net": {"@context": "https://pflow.xyz/schema", "@type": "PetriNet", "name": "unbounded producer",
	  "places": {"ready": {"initial": [1], "x": 0, "y": 0}, "buffer": {"initial": [0], "x": 0, "y": 0}, "done": {"initial": [0], "x": 0, "y": 0}},
	  "transitions": {"produce": {"x": 0, "y": 0}, "consume": {"x": 0, "y": 0}},
	  "arcs": [{"@type": "Arrow", "source": "ready", "target": "produce", "weight": [1]}, {"@type": "Arrow", "source": "produce", "target": "ready", "weight": [1]},
	    {"@type": "Arrow", "source": "produce", "target": "buffer", "weight": [1]}, {"@type": "Arrow", "source": "buffer", "target": "consume", "weight": [1]},
	    {"@type": "Arrow", "source": "consume", "target": "done", "weight": [1]}]},
	  "properties": [{"kind": "invariant", "expr": "ready == 1"}]}]`
	if err := json.Unmarshal([]byte(producer), &cases); err != nil {
		t.Fatal(err)
	}
	old := leanQueue
	leanQueue = &leancert.Queue{Dir: t.TempDir()}
	defer func() { leanQueue = old }()
	token := strings.Repeat("t", 40)
	h := leanWorkerHandler(leanQueue, token)

	// The call answers pending when no worker comes in time.
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil).WithContext(ctx)
	out, err := mcpLean(nil, req, map[string]any{"net": cases[0].Net, "properties": cases[0].Properties})
	if err != nil {
		t.Fatal(err)
	}
	reply := out.(map[string]any)
	if reply["checked"] != leancert.CheckPending {
		t.Fatalf("checked %v", reply["checked"])
	}
	job, _ := reply["job"].(string)
	if !leancert.ValidKey(job) || job != leancert.SourceKey(reply["lean_source"].(string)) {
		t.Fatalf("job %q", job)
	}

	post := func(path, tok string, body any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+tok)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := post("/lean/v1/claim", "wrong", map[string]any{"worker": "w"}); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized claim: %d", w.Code)
	}
	w := post("/lean/v1/claim", token, map[string]any{"worker": "gir", "versions": []string{leancert.LibraryVersion}})
	if w.Code != http.StatusOK {
		t.Fatalf("claim: %d %s", w.Code, w.Body)
	}
	var c leancert.Claim
	if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil || c.Key != job {
		t.Fatalf("claim body: %v %+v", err, c)
	}
	// The worker side: regenerate from the net alone and match the key.
	if _, err := c.Spec.Regenerate(); err != nil {
		t.Fatal(err)
	}
	if w := post("/lean/v1/complete", token, map[string]any{"job": job, "lease": "nope", "worker": "gir", "checked": "pass"}); w.Code != http.StatusConflict {
		t.Fatalf("bad lease: %d", w.Code)
	}
	if w := post("/lean/v1/complete", token, map[string]any{"job": job, "lease": c.Lease, "worker": "gir", "checked": "pass", "wall_ms": 640}); w.Code != http.StatusNoContent {
		t.Fatalf("complete: %d %s", w.Code, w.Body)
	}
	st, err := mcpLeanStatus(nil, nil, map[string]any{"job": job})
	if err != nil {
		t.Fatal(err)
	}
	sm := st.(map[string]any)
	if sm["state"] != leancert.JobDone || sm["checked"] != leancert.CheckPass || sm["worker"] != "gir" {
		t.Fatalf("status %+v", sm)
	}
	// The same request is now answered from the cache, at once.
	out, err = mcpLean(nil, httptest.NewRequest(http.MethodPost, "/mcp", nil), map[string]any{"net": cases[0].Net, "properties": cases[0].Properties})
	if err != nil {
		t.Fatal(err)
	}
	if out.(map[string]any)["checked"] != leancert.CheckPass {
		t.Fatalf("cached: %v", out.(map[string]any)["checked"])
	}
}
