package main

import (
	"strings"
	"testing"
)

// A producer with no consumer: the reachable set is infinite, so every search
// stops at its budget.
const growNet = `{"@context":"https://pflow.xyz/schema","@type":"PetriNet","token":["https://pflow.xyz/tokens/black"],
 "places":{"p":{"initial":[0],"capacity":[0],"x":0,"y":0}},
 "transitions":{"t":{"x":0,"y":100}},
 "arcs":[{"source":"t","target":"p","weight":[1]}]}`

// A two-place ring holding 80 tokens: 81 markings, finite, but over the
// 64 markings the Lean kernel is given to enumerate.
const bigRingNet = `{"@context":"https://pflow.xyz/schema","@type":"PetriNet","token":["https://pflow.xyz/tokens/black"],
 "places":{"a":{"initial":[80],"capacity":[0],"x":0,"y":0},"b":{"initial":[0],"capacity":[0],"x":100,"y":0}},
 "transitions":{"ab":{"x":0,"y":100},"ba":{"x":100,"y":100}},
 "arcs":[{"source":"a","target":"ab","weight":[1]},{"source":"ab","target":"b","weight":[1]},
         {"source":"b","target":"ba","weight":[1]},{"source":"ba","target":"a","weight":[1]}]}`

func TestStateBudgetNoteOnAStoppedSearch(t *testing.T) {
	for _, c := range []struct{ tool, args string }{
		{"pflow_reachability", `{"net":` + growNet + `,"max_states":50}`},
		{"pflow_verify", `{"net":` + growNet + `,"max_states":50,"properties":[{"kind":"deadlock-free"}]}`},
		{"pflow_lean", `{"net":` + growNet + `,"max_states":50,"check":false,"properties":[{"kind":"deadlock-free"}]}`},
	} {
		got := call(t, c.tool, c.args)
		note, _ := got["state_budget_note"].(string)
		for _, want := range []string{"state budget reached (max_states 50)", "up to 20000", "@pflow-xyz/engine", "pflow verify --max-states"} {
			if !strings.Contains(note, want) {
				t.Errorf("%s: state_budget_note %q lacks %q", c.tool, note, want)
			}
		}
	}
	// At the ceiling the note says so instead of offering a higher budget.
	got := call(t, "pflow_reachability", `{"net":`+growNet+`,"max_states":20000}`)
	if note, _ := got["state_budget_note"].(string); !strings.Contains(note, "this server's ceiling") || strings.Contains(note, "up to") {
		t.Errorf("at the ceiling: %q", note)
	}
}

func TestStateBudgetNoteOnlyWhenTheBudgetDecided(t *testing.T) {
	for _, c := range []struct{ tool, args string }{
		{"pflow_reachability", `{"net":` + ringNet + `}`},
		{"pflow_verify", `{"net":` + ringNet + `,"properties":[{"kind":"deadlock-free"}]}`},
		{"pflow_lean", `{"net":` + ringNet + `,"check":false,"properties":[{"kind":"deadlock-free"}]}`},
	} {
		if note, ok := call(t, c.tool, c.args)["state_budget_note"]; ok {
			t.Errorf("%s on a small ring carries a budget note: %v", c.tool, note)
		}
	}
}

func TestLeanSizeNoteOnAFiniteNetTooLargeToEnumerate(t *testing.T) {
	got := call(t, "pflow_lean", `{"net":`+bigRingNet+`,"check":false,"properties":[{"kind":"deadlock-free"}]}`)
	note, _ := got["state_budget_note"].(string)
	for _, want := range []string{"81 markings", "64 markings", "P-invariant certificates", "no released tool"} {
		if !strings.Contains(note, want) {
			t.Errorf("state_budget_note %q lacks %q", note, want)
		}
	}
}
