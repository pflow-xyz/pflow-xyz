package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/pflow-xyz/pflow-xyz/internal/ontology"
)

// The terms on an answer (docs/roadmap-rubric.md item 2.2), added in one place
// (mcp_glossary.go).

func glossarySlugs(t *testing.T, answer map[string]any) []string {
	t.Helper()
	rows, _ := answer["glossary"].([]any)
	var out []string
	for _, r := range rows {
		m := r.(map[string]any)
		iri, _ := m["term"].(string)
		slug, ok := strings.CutPrefix(iri, "https://ontology.pflow.xyz/term/")
		if label, _ := m["label"].(string); !ok || label == "" || len(m) != 2 {
			t.Errorf("a glossary entry is a label and a term's IRI: %v", m)
		}
		out = append(out, slug)
	}
	return out
}

func TestMCPAnswersNameTheirTerms(t *testing.T) {
	for tool, want := range map[string]string{
		"pflow_reachability":   "deadlock bounded liveness reachability-graph",
		"pflow_invariants":     "p-invariant conservation-law bounded",
		"pflow_incidence":      "incidence-matrix",
		"pflow_fire":           "marking enabled firing-rule",
		"pflow_info":           "marking enabled place transition arc",
		"pflow_simulate":       "mass-action-kinetics ode",
		"pflow_ssa":            "ssa",
		"pflow_cid":            "cid",
		"pflow_verify":         "conservation-law",
		"pflow_lean":           "conservation-law",
		"pflow_check":          "",
		"pflow_export":         "",
		"pflow_links":          "",
		"pflow_bundle_parts":   "",
		"pflow_bundle_example": "",
	} {
		_, out := mcpCall(t, &Server{}, toolCall(tool, provenanceCalls[tool]))
		answer := structured(t, out)
		if got := strings.Join(glossarySlugs(t, answer), " "); got != want {
			t.Errorf("%s names %q, want %q", tool, got, want)
		}
		if answer["provenance"] == nil {
			t.Errorf("%s lost its provenance", tool)
		}
	}
}

func TestMCPArtifactSummaryNamesItsTerms(t *testing.T) {
	_, out := mcpCall(t, &Server{}, toolCall("pflow_artifact", `{"net":`+refusalTestNet+`,"engine":"baked"}`))
	blocks := out["result"].(map[string]any)["content"].([]any)
	text := blocks[0].(map[string]any)["text"].(string)
	for _, s := range []string{`"glossary":[`, `https://ontology.pflow.xyz/term/deadlock`, `"provenance":{`} {
		if !strings.Contains(text, s) {
			t.Errorf("the summary lacks %s: %.300s", s, text)
		}
	}
	if len(blocks) != 2 || strings.Contains(blocks[1].(map[string]any)["text"].(string), `"glossary"`) {
		t.Error("the page is not touched")
	}
}

// Every term the tables name is in the locked copy, and every property kind the
// engine has is answered for, so neither can fall behind silently.
func TestGlossaryTablesAreWhole(t *testing.T) {
	c, err := ontology.Load()
	if err != nil {
		t.Fatal(err)
	}
	has := func(where, slug string) {
		if term, ok := c.Concept(slug); !ok || term.Label == "" {
			t.Errorf("%s: the ontology's copy has no concept %q", where, slug)
		}
	}
	tools := map[string]bool{}
	for _, tool := range allMCPTools() {
		tools[tool.Name] = true
	}
	for tool, fields := range glossaryFields {
		if !tools[tool] {
			t.Errorf("%s is no tool", tool)
		}
		for _, f := range fields {
			has(tool+"."+f.field, f.term)
		}
	}
	for _, kind := range verifyKinds {
		slug, ok := glossaryKinds[string(kind)]
		if !ok {
			t.Errorf("property kind %s has no row in glossaryKinds", kind)
		}
		if slug != "" {
			has(string(kind), slug)
		}
	}
}

// A person's own names are not terms, however they are spelled.
func TestGlossaryIgnoresAPersonsNames(t *testing.T) {
	args := map[string]any{"properties": []any{map[string]any{"kind": "invariant", "places": []any{"deadlock"}}}}
	if got := glossaryOf("pflow_verify", args, map[string]any{"bounded": 1}); got != nil {
		t.Errorf("%v", got)
	}
	if got := glossaryOf("pflow_simulate", nil, map[string]any{"final": map[string]any{"marking": 3, "rates": 1}}); got != nil {
		t.Errorf("a place called marking is read as the term: %v", got)
	}
}

// The terms never cut an answer: one that fills its budget goes without them,
// and whole.
func TestGlossaryNeverCutsAnAnswer(t *testing.T) {
	full := map[string]any{"matrix": ""}
	full["matrix"] = strings.Repeat("x", mcpAnswerBytes-encodedLen(full))
	if n := encodedLen(full); n != mcpAnswerBytes {
		t.Fatalf("the fixture is %d bytes", n)
	}
	out := withGlossary("pflow_incidence", nil, full).(map[string]any)
	if out["glossary"] != nil || encodedLen(out) != mcpAnswerBytes {
		t.Error("an answer with no room should go without its terms")
	}
	res := mcpResultWith(out, mcpProvenance("pflow_incidence", nil))["structuredContent"].(map[string]any)
	if res["truncated"] != nil {
		t.Error("the answer was cut")
	}
	full["matrix"] = "small"
	if withGlossary("pflow_incidence", nil, full).(map[string]any)["glossary"] == nil || full["glossary"] != nil {
		t.Error("an answer with room carries its terms, on a copy")
	}
	var props []any
	for kind := range glossaryKinds {
		props = append(props, map[string]any{"kind": kind}, map[string]any{"kind": kind})
	}
	if got := glossaryOf("pflow_verify", map[string]any{"properties": props}, nil); len(got) == 0 || len(got) > glossaryMost || len(fmt.Sprint(got)) > 1<<10 {
		t.Errorf("%d terms", len(got))
	}
}
