package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// rolesNet is pflow-rs crates/pflow-canon tests/fixtures/edge/roles.jsonld;
// rolesShape is its shape_cid in that crate's goldens.json (and
// internal/shape/testdata/goldens.json).
const rolesNet = `{"@context":"https://pflow.xyz/schema","@type":"PetriNet",
 "places":{"turn":{"initial":[1]},"x00":{},"o00":{},"free":{"initial":[1]}},
 "transitions":{"X":{"role":"x"},"O":{"role":"o"},"reset":{}},
 "arcs":[{"source":"turn","target":"X"},{"source":"free","target":"X"},{"source":"X","target":"x00"},{"source":"free","target":"O"},{"source":"O","target":"o00"},{"source":"O","target":"turn"},{"source":"x00","target":"reset"},{"source":"o00","target":"reset"},{"source":"reset","target":"free"}]}`

const rolesShape = "z4EBG9jF9P97vSrEetP2E7dG4XiTHmUmMNiEyUP3qv6cy287Xio"

// The same net with every id renamed, coordinates added and arcs reversed:
// another document cid, the same shape_cid.
const rolesRenamed = `{"@context":"https://pflow.xyz/schema","@type":"PetriNet",
 "places":{"a":{"initial":[1],"x":10,"y":20},"b":{},"c":{},"d":{"initial":[1,0]}},
 "transitions":{"t1":{"role":"cross"},"t2":{"role":"nought"},"t3":{"role":"default"}},
 "arcs":[{"source":"t3","target":"d"},{"source":"c","target":"t3"},{"source":"b","target":"t3"},{"source":"t2","target":"a"},{"source":"t2","target":"c"},{"source":"d","target":"t2"},{"source":"t1","target":"b"},{"source":"d","target":"t1"},{"source":"a","target":"t1"}]}`

func TestShapeCIDServedBesideCID(t *testing.T) {
	s := compositionServer(t)
	save := func(doc string) map[string]any {
		t.Helper()
		return compSaveResponse(t, compGet(s, "POST", "/api/save", []byte(doc)))
	}
	a, b := save(rolesNet), save(rolesRenamed)
	if a["shape_cid"] != rolesShape || b["shape_cid"] != rolesShape {
		t.Fatalf("save answers %v and %v, want shape_cid %s", a, b, rolesShape)
	}
	if a["cid"] == b["cid"] {
		t.Fatalf("renamed net has the same document cid %v", a["cid"])
	}
	cid := a["cid"].(string)

	// GET /o/<cid>: the stored bytes, unchanged, with X-Shape-CID.
	o := compGet(s, "GET", "/o/"+cid, nil)
	if o.Code != http.StatusOK || o.Header().Get("X-Shape-CID") != rolesShape {
		t.Fatalf("/o: %d X-Shape-CID %q", o.Code, o.Header().Get("X-Shape-CID"))
	}

	// GET and POST /api/shape.
	for _, w := range []struct {
		method, target, body string
	}{{"GET", "/api/shape?cid=" + cid, ""}, {"POST", "/api/shape", rolesRenamed}} {
		rec := compGet(s, w.method, w.target, []byte(w.body))
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", w.method, w.target, rec.Code, rec.Body.String())
		}
		if out["shape_cid"] != rolesShape || !strings.HasPrefix(out["shape"].(string), `{"arcs":`) {
			t.Errorf("%s %s: %v", w.method, w.target, out)
		}
	}
	bad := compGet(s, "POST", "/api/shape", []byte(`{"@type":"PetriNetBundle"}`))
	if bad.Code != http.StatusUnprocessableEntity || !strings.Contains(bad.Body.String(), "no shape") {
		t.Errorf("a composition: %d %s", bad.Code, bad.Body.String())
	}

	// The share page's JSON-LD projection carries it, mapped to the ontology term.
	page := servePage(s, "GET", "/?cid="+cid, nil).Body.String()
	if !strings.Contains(page, `"shape_cid":"`+rolesShape+`"`) || !strings.Contains(page, shapeTerm) {
		t.Errorf("share page has no shape_cid projection")
	}
}

// rolesDesign is rolesNet's design_cid in pflow-rs's design-goldens.json.
const rolesDesign = "z4EBG9j5FkgeUEGgaeBofzS2UWYceroQPfuXodMhEDxqiS6MEsY"

func TestDesignCIDInAPIShape(t *testing.T) {
	s := compositionServer(t)
	ask := func(method, target, body string) map[string]any {
		t.Helper()
		rec := compGet(s, method, target, []byte(body))
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, target, rec.Code, rec.Body.String())
		}
		return out
	}
	cid := compSaveResponse(t, compGet(s, "POST", "/api/save", []byte(rolesNet)))["cid"].(string)
	stored, posted := ask("GET", "/api/shape?cid="+cid, ""), ask("POST", "/api/shape", rolesNet)
	for _, out := range []map[string]any{stored, posted} {
		if out["design_cid"] != rolesDesign || out["design_version"] != 1.0 || !strings.HasPrefix(out["design"].(string), `{"arcs":`) {
			t.Errorf("want design_cid %s: %v", rolesDesign, out)
		}
	}
	// Renamed: the same shape, another design.
	renamed := ask("POST", "/api/shape", rolesRenamed)
	if renamed["shape_cid"] != rolesShape || renamed["design_cid"] == nil || renamed["design_cid"] == rolesDesign {
		t.Errorf("renamed: %v", renamed)
	}
	// A shape and no design: still 200, and it says why.
	odd := ask("POST", "/api/shape", `{"places":{"p":{"label":7}}}`)
	if _, has := odd["design_cid"]; has || odd["shape_cid"] == nil || !strings.Contains(odd["design_error"].(string), "label is not a string") {
		t.Errorf("label 7: %v", odd)
	}
}
