package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/pflow-xyz/go-pflow/composite"
	"github.com/pflow-xyz/pflow-xyz/internal/ontology"
	"github.com/pflow-xyz/pflow-xyz/internal/seal"
)

// One catalog behind pflow_bundle_parts (docs/roadmap-rubric.md, item 1.3):
// go-pflow builds each part, the ontology names it, and these tests refuse any
// difference between the two.

func texts(v any) []string {
	out := []string{}
	list, _ := v.([]any)
	for _, x := range list {
		s, _ := x.(string)
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func TestEveryPartHasItsTerm(t *testing.T) {
	cat, err := ontology.Load()
	if err != nil {
		t.Fatal(err)
	}
	terms := map[string]bool{}
	for _, p := range cat.Parts {
		terms[p.ID] = true
	}
	s := &Server{}
	raw, _ := composite.PartsCatalog()["parts"].([]any)
	for _, r := range raw {
		entry := asJSON(t, r).(map[string]any)
		id := entry["part"].(string)
		p, ok := cat.Part(id)
		if !ok {
			t.Errorf("part %s has no term in the ontology: add it there, release, and run scripts/ontology-sync.py sync", id)
			continue
		}
		delete(terms, id)
		if p.Title != entry["title"] {
			t.Errorf("%s: go-pflow calls it %q, the ontology %q", id, entry["title"], p.Title)
		}
		if got := texts(entry["laws"]); !reflect.DeepEqual(got, p.Laws) {
			t.Errorf("%s: go-pflow's laws are %q, the ontology's %q", id, got, p.Laws)
		}
		// the net go-pflow builds today, sealed by the server's own pflow_cid
		net, err := partNet(id, p.Title)
		if err != nil {
			t.Fatal(err)
		}
		_, out := mcpCall(t, s, toolCall("pflow_cid", mustArgs(t, map[string]any{"net": net})))
		if got := structured(t, out)["cid"]; got != p.CID {
			t.Errorf("%s: the part at its defaults seals to %v, its term says %s", id, got, p.CID)
		}
		if !strings.HasSuffix(p.Seal, fmt.Sprintf("#sealingContractV%d", seal.SealVersion)) {
			t.Errorf("%s: sealed under %s, this build seals under %d", id, p.Seal, seal.SealVersion)
		}
	}
	for id := range terms {
		t.Errorf("the ontology has a term for %s, which is not a part of pflow_bundle_parts", id)
	}
}

func TestPartsCatalogCarriesTheTerms(t *testing.T) {
	got := call(t, "pflow_bundle_parts", `{}`)
	parts := got["parts"].([]any)
	if len(parts) != 13 {
		t.Fatalf("%d parts", len(parts))
	}
	chapters := 0
	for _, raw := range parts {
		p := raw.(map[string]any)
		// a term's IRI spells the id with hyphens: token_bucket is part/token-bucket
		if term, _ := p["term"].(string); term != "https://ontology.pflow.xyz/part/"+strings.ReplaceAll(p["part"].(string), "_", "-") {
			t.Errorf("%v: term %q", p["part"], term)
		}
		if len(texts(p["names"])) == 0 || p["net_cid"] == "" || p["laws"] == nil || p["ports"] == nil || p["joins"] == nil {
			t.Errorf("%v: %v", p["part"], p)
		}
		if ch, ok := p["chapters"].([]any); ok {
			chapters++
			if len(ch) == 0 {
				t.Errorf("%v: an empty chapter list should be left out", p["part"])
			}
		}
	}
	if chapters == 0 || chapters == 13 {
		t.Errorf("%d parts name a chapter; some do and some do not", chapters)
	}
}

// findPart is the golden call of the listing's library gate: a concept query
// that returns a model with a CID. Every claim in the answer is asked of the
// tools again: the net seals to the CID, the CID reads back, and the law holds
// for every firing.
func findPart(t *testing.T, find, want string) map[string]any {
	t.Helper()
	got := call(t, "pflow_bundle_parts", mustArgs(t, map[string]any{"find": find}))
	parts, _ := got["parts"].([]any)
	if len(parts) == 0 || parts[0].(map[string]any)["part"] != want {
		t.Fatalf("%q finds %v, want %s first", find, got["parts"], want)
	}
	p := parts[0].(map[string]any)
	if cid := call(t, "pflow_cid", mustArgs(t, map[string]any{"net": p["net"]}))["cid"]; cid != p["net_cid"] {
		t.Errorf("%s: the net seals to %v, the answer says %v", want, cid, p["net_cid"])
	}
	s := &Server{storage: NewFSStorage(filepath.Join(t.TempDir(), "store"))}
	_, out := mcpCall(t, s, toolCall("pflow_get", mustArgs(t, map[string]any{"cid": p["net_cid"]})))
	if net, _ := structured(t, out)["net"].(map[string]any); net == nil || net["name"] != p["title"] {
		t.Errorf("%s: pflow_get %v does not read the part back", want, p["net_cid"])
	}
	return p
}

func TestFindReturnsAModelWithACID(t *testing.T) {
	p := findPart(t, "approval desk", "approval")
	for find, want := range map[string]string{"retry with backoff": "circuit_breaker", "waiting line": "queue", "epidemic": "sir"} {
		findPart(t, find, want)
	}
	// what it conserves is the engine's word, not only the catalog's
	laws := texts(p["laws"])
	if len(laws) == 0 {
		t.Fatal("the approval desk states no law")
	}
	inv := call(t, "pflow_invariants", mustArgs(t, map[string]any{"net": p["net"], "kind": "p"}))
	if list, _ := inv["p_invariants"].([]any); len(list) == 0 {
		t.Errorf("the engine finds no conservation law in a part that states %q", laws)
	}
	v := call(t, "pflow_verify", mustArgs(t, map[string]any{"net": p["net"], "properties": []any{map[string]any{"kind": "conserves"}}}))
	if verdicts, _ := v["verdicts"].([]any); len(verdicts) != 1 || verdicts[0].(map[string]any)["status"] != "proved" {
		t.Errorf("the approval desk's conservation is not proved: %v", v["verdicts"])
	}
	// and it goes straight into a composition
	built := call(t, "pflow_bundle_parts", mustArgs(t, map[string]any{"instances": []any{map[string]any{"part": p["part"]}}}))
	if call(t, "pflow_bundle_validate", mustArgs(t, map[string]any{"bundle": built["bundle"]}))["ok"] == false {
		t.Errorf("a found part does not validate as a composition")
	}
}

func TestFindSaysWhatItMatched(t *testing.T) {
	p := findPart(t, "retry with backoff", "circuit_breaker")
	m := p["matched"].(map[string]any)
	if m["exact"] != false || m["label"] == "" || !reflect.DeepEqual(texts(m["words"]), []string{"backoff", "retry"}) {
		t.Errorf("matched: %v", m)
	}
	none := call(t, "pflow_bundle_parts", `{"find":"zebra crossing"}`)
	if parts, _ := none["parts"].([]any); len(parts) != 0 || !strings.Contains(none["note"].(string), "circuit_breaker") {
		t.Errorf("a phrase that matches nothing should say so and list the parts: %v", none)
	}
	// every tie together still fits an answer
	for _, words := range []string{"queue lock approval inventory token traffic epidemic", "server machine service work"} {
		got := call(t, "pflow_bundle_parts", mustArgs(t, map[string]any{"find": words}))
		if text, _ := json.Marshal(got); len(text) > mcpMaxResultBytes || got["truncated"] != nil {
			t.Errorf("%q answers in %d bytes", words, len(text))
		}
	}
}

// An instance with its own sizes is not the net its term names.
func TestInstancesNameTheirTerm(t *testing.T) {
	got := call(t, "pflow_bundle_parts", `{"instances":[{"id":"desk","part":"approval"},{"part":"queue","params":{"capacity":7}}]}`)
	terms, _ := got["terms"].([]any)
	if len(terms) != 2 || got["bundle"] == nil {
		t.Fatalf("%v", got)
	}
	desk, queue := terms[0].(map[string]any), terms[1].(map[string]any)
	if desk["id"] != "desk" || desk["net_cid"] == nil || desk["laws"] == nil {
		t.Errorf("a part at its defaults carries its CID and laws: %v", desk)
	}
	if queue["id"] != "queue" || queue["term"] == nil || queue["net_cid"] != nil || queue["laws"] != nil {
		t.Errorf("a part with its own sizes has a term and neither the default's CID nor its laws: %v", queue)
	}
}
