package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pflow-xyz/pflow-xyz/internal/record"
	"github.com/pflow-xyz/pflow-xyz/internal/seal"
)

func lineageNet(name string, initial int) map[string]any {
	return map[string]any{
		"@context": "https://pflow.xyz/schema",
		"@type":    "PetriNet",
		"name":     name,
		"token":    []any{"https://pflow.xyz/tokens/black"},
		"places": map[string]any{
			"p": map[string]any{"@type": "Place", "initial": []any{initial}, "capacity": []any{0}, "x": 10, "y": 10, "offset": 0},
		},
		"transitions": map[string]any{"t": map[string]any{"@type": "Transition", "x": 40, "y": 10}},
		"arcs":        []any{map[string]any{"@type": "Arrow", "source": "p", "target": "t", "weight": []any{1}}},
	}
}

func saveJSON(t *testing.T, s *Server, body any) (int, map[string]any, string) {
	t.Helper()
	raw, _ := json.Marshal(body)
	w := compGet(s, "POST", "/api/save", raw)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out, w.Body.String()
}

func getLineage(t *testing.T, s *Server, cid string) map[string]any {
	t.Helper()
	w := compGet(s, "GET", "/api/lineage/"+cid, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("lineage %s: %d %s", cid, w.Code, w.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// A save records lineage beside the net: the net's CID is the CID it seals
// to with or without the record, and the record carries licence and edges.
func TestSaveRecordsLineageBesideTheNet(t *testing.T) {
	s := compositionServer(t)

	parentNet := lineageNet("parent", 1)
	code, out, body := saveJSON(t, s, parentNet)
	if code != http.StatusOK {
		t.Fatalf("bare save: %d %s", code, body)
	}
	parent := out["cid"].(string)
	praw, _ := json.Marshal(parentNet)
	if want, _, _ := seal.SealJSONLD(praw); want != parent {
		t.Fatalf("bare save CID %s, net seals to %s", parent, want)
	}
	if out["license"] != record.CC0 {
		t.Fatalf("a new model defaults to CC0: %v", out)
	}

	childNet := lineageNet("child", 2)
	code, out, body = saveJSON(t, s, map[string]any{
		"@type": "ModelRecord", "model": childNet, "license": "CC-BY-4.0", "madeWith": "hand",
		"derivedFrom": []any{map[string]any{"cid": parent, "kind": "fork"}},
	})
	if code != http.StatusOK {
		t.Fatalf("record save: %d %s", code, body)
	}
	child := out["cid"].(string)
	craw, _ := json.Marshal(childNet)
	if want, _, _ := seal.SealJSONLD(craw); want != child {
		t.Fatalf("the record moved the CID: got %s, the net alone seals to %s", child, want)
	}
	// The stored object is the net, not the record.
	stored, _ := s.storage.GetObject(child)
	if strings.Contains(string(stored), "ModelRecord") || strings.Contains(string(stored), "derivedFrom") {
		t.Fatalf("the record went into the stored net: %s", stored)
	}

	cl := getLineage(t, s, child)
	ps := cl["parents"].([]any)
	if len(ps) != 1 || ps[0].(map[string]any)["cid"] != parent || ps[0].(map[string]any)["kind"] != "fork" {
		t.Fatalf("child's parents: %v", ps)
	}
	if cl["licenseId"] != "CC-BY-4.0" || cl["license"] != "https://creativecommons.org/licenses/by/4.0/" || cl["madeWith"] != "hand" {
		t.Fatalf("child's licence: %v", cl)
	}
	if d := cl["prov:wasDerivedFrom"].([]any); len(d) != 1 || !strings.HasSuffix(d[0].(string), "/o/"+parent) {
		t.Fatalf("prov:wasDerivedFrom %v", d)
	}
	if f := cl["ns:forkOf"].([]any); len(f) != 1 {
		t.Fatalf("ns:forkOf %v", cl["ns:forkOf"])
	}

	pl := getLineage(t, s, parent)
	if pl["forkCount"].(float64) != 1 || pl["descendantCount"].(float64) != 1 {
		t.Fatalf("parent's forks: %v", pl)
	}
	if ch := pl["children"].([]any); len(ch) != 1 || ch[0].(map[string]any)["cid"] != child {
		t.Fatalf("parent's children: %v", ch)
	}

	// A second fork of the same parent is the first one's sibling.
	code, out, _ = saveJSON(t, s, map[string]any{"@type": "ModelRecord", "model": lineageNet("sibling", 3),
		"derivedFrom": []any{map[string]any{"cid": parent, "kind": "fork"}}})
	if code != http.StatusOK {
		t.Fatal(out)
	}
	if sibs := getLineage(t, s, child)["siblings"].([]any); len(sibs) != 1 || sibs[0] != out["cid"] {
		t.Fatalf("siblings %v", sibs)
	}
}

// pflow.xyz stores only Creative Commons models, and never a private one.
func TestSaveRefusesPrivateAndAllRightsReserved(t *testing.T) {
	s := compositionServer(t)
	for _, rec := range []map[string]any{
		{"visibility": "private"},
		{"license": "all-rights-reserved"},
		{"license": "unlicensed"},
	} {
		rec["@type"] = "ModelRecord"
		rec["model"] = lineageNet("x", 1)
		code, _, body := saveJSON(t, s, rec)
		if code == http.StatusOK {
			t.Fatalf("%v was stored: %s", rec, body)
		}
	}
	if cids, _ := s.storage.ListCIDs(); len(cids) != 0 {
		t.Fatalf("a refused save stored %v", cids)
	}
}

// A net opened from a stored model and saved with no change has the same
// CID: the fork edge to itself is dropped, not refused.
func TestSaveUnchangedForkDropsTheSelfEdge(t *testing.T) {
	s := compositionServer(t)
	net := lineageNet("same", 1)
	_, out, _ := saveJSON(t, s, net)
	cid := out["cid"].(string)
	code, out, body := saveJSON(t, s, map[string]any{"@type": "ModelRecord", "model": net,
		"derivedFrom": []any{map[string]any{"cid": cid, "kind": "fork"}}})
	if code != http.StatusOK || out["cid"] != cid {
		t.Fatalf("%d %s", code, body)
	}
	if ps := getLineage(t, s, cid)["parents"].([]any); len(ps) != 0 {
		t.Fatalf("a model grew from itself: %v", ps)
	}
}

// The net's own sealed parents list shows in the tree too, with no kind.
func TestLineageReadsTheNetsParents(t *testing.T) {
	s := compositionServer(t)
	_, out, _ := saveJSON(t, s, lineageNet("root", 1))
	root := out["cid"].(string)
	n := lineageNet("with-parents", 4)
	n["parents"] = []any{root}
	_, out, _ = saveJSON(t, s, n)
	child := out["cid"].(string)
	ps := getLineage(t, s, child)["parents"].([]any)
	if len(ps) != 1 || ps[0].(map[string]any)["via"] != "parents" {
		t.Fatalf("parents %v", ps)
	}
	if ch := getLineage(t, s, root)["children"].([]any); len(ch) != 1 {
		t.Fatalf("children %v", ch)
	}
}

func TestLineagePageAndRecordRoutes(t *testing.T) {
	s := compositionServer(t)
	_, out, _ := saveJSON(t, s, lineageNet("<page>", 1))
	cid := out["cid"].(string)

	w := compGet(s, "GET", "/o/"+cid+"/lineage", nil)
	if ct := w.Header().Get("Content-Type"); ct != "application/ld+json" {
		t.Fatalf("no Accept: %s", ct)
	}
	r := compGetAccept(s, "/o/"+cid+"/lineage", "text/html")
	page := r.Body.String()
	for _, want := range []string{"&lt;page&gt;", "CC0 1.0", "Grew from", "no authorship guarantee", `href="/api/lineage/` + cid} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "<page>") {
		t.Error("the page does not escape the model's name")
	}

	w = compGet(s, "GET", "/o/"+cid+"/record", nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"license":"CC0-1.0"`) {
		t.Fatalf("record: %d %s", w.Code, w.Body.String())
	}
	if w := compGet(s, "POST", "/o/"+cid+"/record", []byte(`{"verdict":"star"}`)); w.Code != http.StatusUnauthorized {
		t.Fatalf("an unsigned change: %d", w.Code)
	}
	if w := compGet(s, "GET", "/o/"+cid+"/lineage/x", nil); w.Code == http.StatusOK && strings.Contains(w.Header().Get("Content-Type"), "ld+json") && strings.Contains(w.Body.String(), "ancestors") {
		t.Fatal("a sub-path answered as lineage")
	}
	// The plain object route is unchanged.
	w = compGet(s, "GET", "/o/"+cid, nil)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "ModelRecord") {
		t.Fatalf("object route: %d", w.Code)
	}
}

func compGetAccept(s *Server, target, accept string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", target, nil)
	r.Header.Set("Accept", accept)
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

// The share page's JSON-LD names the parents with prov:wasDerivedFrom and
// the licence by its URL.
func TestSharePageEmbedsLineage(t *testing.T) {
	s := compositionServer(t)
	_, out, _ := saveJSON(t, s, lineageNet("p", 1))
	parent := out["cid"].(string)
	_, out, _ = saveJSON(t, s, map[string]any{"@type": "ModelRecord", "model": lineageNet("c", 2),
		"derivedFrom": []any{map[string]any{"cid": parent, "kind": "refine"}}})
	child := out["cid"].(string)
	w := compGet(s, "GET", "/?cid="+child, nil)
	page := w.Body.String()
	for _, want := range []string{`"prov:wasDerivedFrom":[{"@id":"`, "/o/" + parent, `"license":"https://creativecommons.org/publicdomain/zero/1.0/"`} {
		if !strings.Contains(page, want) {
			t.Errorf("share page lacks %s", want)
		}
	}
}

func TestMCPLineageTool(t *testing.T) {
	s := compositionServer(t)
	_, out, _ := saveJSON(t, s, lineageNet("m", 1))
	cid := out["cid"].(string)
	_, resp := mcpCall(t, s, toolCall("pflow_lineage", `{"cid":"`+cid+`"}`))
	got := structured(t, resp)
	if got["identifier"] != cid || got["licenseId"] != "CC0-1.0" {
		t.Fatalf("pflow_lineage: %v", got)
	}
}

func TestVerifyRecordSignature(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(nil)
	m := "zb2rhkZx5wMs1MYjM4VfBLYW3JNtmrR8BqrAHcG9RxgPTyQSc"
	r, err := record.Parse([]byte(`{"modelCID":"` + m + `","madeWith":"hand","signature":{"sigType":"ed25519","publicKey":"` + hex.EncodeToString(pub) + `","sig":"00"}}`))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := record.SigningPayload(r)
	r.Signature["sig"] = hex.EncodeToString(ed25519.Sign(priv, payload))
	if err := verifyRecordSignature(r); err != nil {
		t.Fatalf("a good signature: %v", err)
	}
	r.MadeWith = "mcp"
	if err := verifyRecordSignature(r); err == nil {
		t.Fatal("a signature over other fields verified")
	}
	r.MadeWith = "hand"
	r.Signature["signedFields"] = []any{"license"}
	if err := verifyRecordSignature(r); err == nil {
		t.Fatal("a signature that does not cover the model's CID was accepted")
	}
}
