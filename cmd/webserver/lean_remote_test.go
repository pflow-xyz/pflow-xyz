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

// leanReply is a pflow_lean or pflow_lean_status answer as a client reads it.
func leanReply(t *testing.T, out any, err error) (map[string]any, string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m, string(b)
}

// An answer says proved or refuted only when the kernel accepted the file:
// pending, skipped and failed checks through the tool, and the job's status.
func TestLeanAnswerFollowsTheCheck(t *testing.T) {
	old := leanQueue
	defer func() { leanQueue = old }()
	mutex, mutexProps := leanCase(t, "mutex")
	open, openProps := leanCase(t, "mutex-nolock")
	certified := func(m map[string]any) (out []map[string]any) {
		for _, p := range m["properties"].([]any) {
			if p := p.(map[string]any); p["certificate"] != nil {
				out = append(out, p)
			}
		}
		if len(out) == 0 {
			t.Fatal("no certificate to judge")
		}
		return out
	}
	for _, c := range []struct {
		name  string
		net   map[string]any
		props []any
		holds string // what the first property is once the kernel accepts the file
	}{{"proved", mutex, mutexProps, leancert.Proved}, {"refuted", open, openProps, leancert.Refuted}} {
		args := map[string]any{"net": c.net, "properties": c.props}
		for _, verdict := range []string{leancert.CheckPass, leancert.CheckFail, leancert.CheckSkipped} {
			t.Run(c.name+"/"+verdict, func(t *testing.T) {
				leanQueue = &leancert.Queue{}
				unchecked := func(m map[string]any, checked string) {
					t.Helper()
					if m["checked"] != checked {
						t.Fatalf("checked %v, want %s", m["checked"], checked)
					}
					for _, p := range certified(m) {
						if p["status"] != leancert.Unchecked || (p["if_lean_passes"] != leancert.Proved && p["if_lean_passes"] != leancert.Refuted) {
							t.Errorf("checked %s: status %v, if_lean_passes %v", checked, p["status"], p["if_lean_passes"])
						}
					}
					if note, _ := m["check_note"].(string); !strings.Contains(note, "nothing in it is proved") {
						t.Errorf("checked %s: check_note %q", checked, note)
					}
				}
				// No time left in the call, so it answers pending.
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				out, err := mcpLean(nil, httptest.NewRequest(http.MethodPost, "/mcp", nil).WithContext(ctx), args)
				m, _ := leanReply(t, out, err)
				unchecked(m, leancert.CheckPending)
				job := m["job"].(string)
				status := func() (map[string]any, string) {
					out, err := mcpLeanStatus(nil, nil, map[string]any{"job": job})
					m, _ := leanReply(t, out, err)
					note, _ := m["note"].(string)
					return m, note
				}
				if m, note := status(); m["checked"] != leancert.CheckPending || !strings.Contains(note, "nothing in it is proved") {
					t.Errorf("pending status: %v", m)
				}

				// A worker takes the job and answers.
				cl := leanQueue.Claim(context.Background(), "w", nil, nil)
				if err := leanQueue.Complete(cl.Key, cl.Lease, "w", leancert.Outcome{Checked: verdict}, time.Second); err != nil {
					t.Fatal(err)
				}
				want := map[string]string{leancert.CheckPass: "certificates hold", leancert.CheckFail: "none of its certificates hold",
					leancert.CheckSkipped: "nothing in it is proved"}[verdict]
				if m, note := status(); m["checked"] != verdict || !strings.Contains(note, want) {
					t.Errorf("%s status: %v", verdict, m)
				}
				if verdict == leancert.CheckSkipped {
					return // not an answer: the same call would queue it again
				}
				out, err = mcpLean(nil, httptest.NewRequest(http.MethodPost, "/mcp", nil), args)
				m, _ = leanReply(t, out, err)
				if m["checked"] != verdict || m["check_note"] != nil {
					t.Fatalf("after %s: checked %v, check_note %v", verdict, m["checked"], m["check_note"])
				}
				for i, p := range certified(m) {
					if p["if_lean_passes"] != nil {
						t.Errorf("after %s: if_lean_passes %v", verdict, p["if_lean_passes"])
					}
					switch {
					case verdict == leancert.CheckFail && p["status"] != leancert.Unknown:
						t.Errorf("a rejected file still says %v", p["status"])
					case verdict == leancert.CheckPass && i == 0 && p["status"] != c.holds:
						t.Errorf("an accepted file says %v, want %s", p["status"], c.holds)
					}
				}
			})
		}
		// Skipped in the call itself: check:false, and a full queue.
		for name, setup := range map[string]func(map[string]any){
			"check:false": func(a map[string]any) { leanQueue = nil; a["check"] = false },
			"full queue": func(map[string]any) {
				leanQueue = &leancert.Queue{MaxPending: 1}
				other, _ := leanCase(t, "mutex-nolock")
				if c.name == "refuted" {
					other, _ = leanCase(t, "mutex")
				}
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				if _, err := mcpLean(nil, httptest.NewRequest(http.MethodPost, "/mcp", nil).WithContext(ctx),
					map[string]any{"net": other, "properties": []any{map[string]any{"kind": "bounded"}}}); err != nil {
					t.Fatal(err)
				}
			},
		} {
			a := map[string]any{"net": c.net, "properties": c.props}
			setup(a)
			out, err := mcpLean(nil, httptest.NewRequest(http.MethodPost, "/mcp", nil), a)
			m, body := leanReply(t, out, err)
			if m["checked"] != leancert.CheckSkipped || !strings.Contains(body, `"status":"unchecked"`) ||
				strings.Contains(body, `"status":"proved"`) || strings.Contains(body, `"status":"refuted"`) {
				t.Errorf("%s, %s: %v", c.name, name, m["properties"])
			}
		}
	}
}
