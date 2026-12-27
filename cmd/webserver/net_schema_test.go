package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pflow-xyz/pflow-xyz/internal/netschema"
)

// The schema is served at its $id's path, through ServeHTTP (the route), with
// the schema media type, to any origin.
func TestNetSchemaIsServedAtItsID(t *testing.T) {
	s := newTestServer(t)
	req := httptest.NewRequest("GET", netSchemaPath, nil)
	req.Header.Set("Origin", "https://example.org")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/schema+json" {
		t.Errorf("Content-Type = %q, want application/schema+json", ct)
	}
	if !bytes.Equal(w.Body.Bytes(), netschema.Bytes()) {
		t.Error("body is not internal/netschema/net.schema.json")
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got == "" {
		t.Error("no Access-Control-Allow-Origin: a validator in a page on another origin cannot fetch it")
	}
	var doc map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if netschema.URL != "https://pflow.xyz"+netSchemaPath {
		t.Errorf("netschema.URL = %s is not where it is served (%s)", netschema.URL, netSchemaPath)
	}
	if doc["$id"] != netschema.URL {
		t.Errorf("$id = %v, want %s", doc["$id"], netschema.URL)
	}
	if doc["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
		t.Errorf("$schema = %v, want draft 2020-12", doc["$schema"])
	}
	if c, _ := doc["$comment"].(string); !strings.Contains(c, "CC0 1.0") {
		t.Error("the schema document does not say it is CC0")
	}

	post := httptest.NewRecorder()
	s.ServeHTTP(post, httptest.NewRequest("POST", netSchemaPath, nil))
	if post.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: status = %d, want 405", post.Code)
	}
}

// /schema, the JSON-LD context, is served byte for byte as before: clients
// vendor it by hash. It only gains a Link to the JSON Schema, in both forms.
func TestSchemaContextUnchangedAndLinksTheNetSchema(t *testing.T) {
	s := newTestServer(t)
	want, err := fs.ReadFile(s.publicFS, "schema")
	if err != nil {
		t.Fatal(err)
	}
	for _, accept := range []string{"application/ld+json", "text/html"} {
		req := httptest.NewRequest("GET", "/schema", nil)
		req.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status = %d", accept, w.Code)
		}
		links := strings.Join(w.Header().Values("Link"), ", ")
		if !strings.Contains(links, netSchemaLink) {
			t.Errorf("%s: Link = %q, want it to contain %q", accept, links, netSchemaLink)
		}
		if accept == "application/ld+json" && !bytes.Equal(w.Body.Bytes(), want) {
			t.Error("the JSON-LD context is no longer public/schema byte for byte")
		}
		if accept == "text/html" && !strings.Contains(w.Body.String(), `href="/schema/net.json"`) {
			t.Error("the reference page does not link the JSON Schema")
		}
	}
}

// A net's token list is ordered (component i of every vector counts colour i),
// so the served context declares it a list, as the sealing contexts do.
func TestSchemaContextTokenIsAnOrderedList(t *testing.T) {
	raw, err := fs.ReadFile(newTestServer(t).publicFS, "schema")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Context map[string]any `json:"@context"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	token, _ := doc.Context["token"].(map[string]any)
	if len(token) != 3 || token["@id"] != "https://pflow.xyz/schema#token" || token["@container"] != "@list" || token["@type"] != "@id" {
		t.Errorf("the token term is %v", token)
	}
}

// Every tool's `net` argument names the net JSON Schema and types the three
// keys the schema requires as it does, so a client can catch a net in the
// wrong shape before the call.
func TestMCPNetArgumentFollowsTheNetSchema(t *testing.T) {
	var schema struct {
		Properties struct {
			Places, Transitions, Arcs struct {
				Type string `json:"type"`
			}
		} `json:"properties"`
	}
	if err := json.Unmarshal(netschema.Bytes(), &schema); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, tool := range allMCPTools() {
		props, _ := tool.InputSchema["properties"].(map[string]any)
		net, ok := props["net"].(map[string]any)
		if !ok {
			continue
		}
		seen++
		if desc, _ := net["description"].(string); !strings.Contains(desc, netschema.URL) {
			t.Errorf("%s: the net argument's description does not name %s", tool.Name, netschema.URL)
		}
		np, _ := net["properties"].(map[string]any)
		for k, want := range map[string]string{
			"places":      schema.Properties.Places.Type,
			"transitions": schema.Properties.Transitions.Type,
			"arcs":        schema.Properties.Arcs.Type,
		} {
			p, _ := np[k].(map[string]any)
			if want == "" || p == nil || p["type"] != want {
				t.Errorf("%s: net.%s is %v; the schema says type %q", tool.Name, k, p, want)
			}
		}
		if _, req := net["required"]; req {
			t.Errorf("%s: the net argument requires keys; some tools take a composition or a cid there", tool.Name)
		}
	}
	if seen < 10 {
		t.Fatalf("only %d tools take a net; the scan is broken", seen)
	}
}
