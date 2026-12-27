package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/pflow-xyz/go-pflow/verify"
)

// A refusal names the next step (docs/roadmap-rubric.md, item 1.7; rubric
// checks A3 and C3). The helpers here are the next steps more than one tool
// gives; mcp_refusal_test.go drives every tool into a refusal and fails when
// the answer leaves the caller with nothing to do.

// verifyKinds are the property kinds pflow_verify and pflow_lean read, in the
// order their descriptions list them.
var verifyKinds = []verify.Kind{
	verify.KindDeadlockFree, verify.KindBounded, verify.KindLive, verify.KindL4Live, verify.KindTerminating,
	verify.KindConserves, verify.KindReachable, verify.KindUnreachable, verify.KindInvariant, verify.KindMutualExclusion,
}

func verifyKindList() string {
	names := make([]string, len(verifyKinds))
	for i, k := range verifyKinds {
		names[i] = string(k)
	}
	return strings.Join(names, ", ")
}

// checkPropertyKinds refuses a property whose kind the engine does not know.
// go-pflow would answer such a property "unknown", which reads like a search
// that stopped; a misspelt kind is the caller's to fix, so it is said here,
// with the kinds there are.
func checkPropertyKinds(props []verify.Property) error {
	known := map[verify.Kind]bool{}
	for _, k := range verifyKinds {
		known[k] = true
	}
	for i, p := range props {
		if !known[p.Kind] {
			return fmt.Errorf("properties[%d].kind: %q is not a property kind; the kinds are %s", i, p.Kind, verifyKindList())
		}
	}
	return nil
}

// tokenModelNext is where a net with guards or data places goes: the hosted
// tools read plain nets, and the path that handles the rest is the one
// public/status.json states.
func tokenModelNext() string {
	next := "The hosted tools read plain nets (places, transitions, weighted arcs). A guard that only compares a count can be written as an arc weight; "
	if f, err := loadStatus(); err == nil {
		for _, p := range f.Paths {
			if p.ID == "contracts" {
				return next + "a model with guards or data is a token model. " + p.Text
			}
		}
	}
	return next + "a model with guards or data is a token model, which pflow-rs checks from a source checkout."
}

// guardNext is the next step after go-pflow's reader has refused a net for its
// guards, "" after any other error. The reader's own advice (remove the guard,
// or model it with places and arcs) loses what a guard over data says, so the
// path that evaluates one is named beside it.
func guardNext(err error) string {
	if !strings.Contains(err.Error(), "guards are not evaluated") {
		return ""
	}
	return ". " + tokenModelNext()
}

// cannotRead is every net tool's answer to a net go-pflow's reader refuses.
func cannotRead(err error) error {
	return fmt.Errorf("go-pflow cannot read the net: %v%s", err, guardNext(err))
}

// leanRefusalNext says what to do about a net pflow_lean cannot state.
func leanRefusalNext(why []string) string {
	text := strings.Join(why, " ")
	if strings.Contains(text, "guard") || strings.Contains(text, "data place") {
		return tokenModelNext()
	}
	return "pflow_verify checks this net on the engine and answers proved, refuted or unknown; no Lean file is written for a net the Lean model cannot state."
}

// transitionList names a net's transitions for a refusal about one that is
// not among them: all of a small net's, the first twenty of a large one's.
func transitionList[T any](ts map[string]T) string {
	ids := make([]string, 0, len(ts))
	for id := range ts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return "the net has no transitions"
	}
	const most = 20
	if len(ids) > most {
		return fmt.Sprintf("the net has %d, the first %d are %s", len(ids), most, strings.Join(ids[:most], ", "))
	}
	return "the net has " + strings.Join(ids, ", ")
}
