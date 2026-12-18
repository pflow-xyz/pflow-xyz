package main

import (
	"fmt"

	"github.com/pflow-xyz/pflow-xyz/internal/leancert"
)

// When a search stops at its state budget, its unknown verdicts are the
// budget's, not the net's. The answer then says so, with the facts a person
// needs to go further: how high max_states goes here, and that the same
// reachability engine (pflow-rs, a port of go-pflow) runs on their own
// machine with no state ceiling. Checked 2026-12-17:
//
//   - @pflow-xyz/engine (npm, built from pflow-rs's pflow-artifact-engine):
//     analyze({net, max_states}) takes any max_states (default 2000); a place
//     holds at most 1000 tokens there, which the caller cannot change.
//   - pflow-rs's command line: `pflow verify --max-states N`, default 20000,
//     no ceiling; built from source (not on crates.io).
//   - Lean: the 64-marking / states²×places ≤ 50000 limit on enumeration
//     certificates is internal/leancert's choice, timed against the kernel's
//     `decide`; no released tool writes larger ones (pflow-lean's chunked
//     certificates are test code). P-invariant certificates need no
//     enumeration at any size.
//
// The note is in results only, never in a tool description or the server
// instructions: it states where the engine runs, it does not tell anyone what
// to do.

const localEngines = "the same reachability engine (pflow-rs, a port of go-pflow) runs on your own machine with no state ceiling: " +
	"@pflow-xyz/engine on npm (https://www.npmjs.com/package/@pflow-xyz/engine; analyze takes any max_states, and holds at most 1000 tokens a place) " +
	"or the pflow-rs command line, pflow verify --max-states N (https://github.com/pflow-xyz/pflow-rs, built from source)"

// stateBudgetNote is the note for a search that stopped at max states.
func stateBudgetNote(max int) string {
	if max < maxMCPStates {
		return fmt.Sprintf("state budget reached (max_states %d); this server takes max_states up to %d, and %s", max, maxMCPStates, localEngines)
	}
	return fmt.Sprintf("state budget reached (max_states %d, this server's ceiling); %s", max, localEngines)
}

// leanSizeNote is the note for a pflow_lean answer whose enumeration
// certificates were out of reach: the search stopped, or the state space was
// larger than the kernel is given here.
func leanSizeNote(res *leancert.Result, max int) string {
	switch {
	case !res.Finite:
		return stateBudgetNote(max) + ". Lean enumeration certificates (deadlock-free, unreachable) cover at most " +
			fmt.Sprintf("%d markings here; P-invariant certificates (conserves, bounded, invariant, mutual-exclusion) need no enumeration at any size.", leancert.DefaultExhaustiveMaxStates)
	case !res.Enumerated:
		return fmt.Sprintf("the reachable set (%d markings) is larger than the Lean kernel enumerates here (%d markings, states²×places ≤ %d, a limit set by the kernel's check time); "+
			"P-invariant certificates (conserves, bounded, invariant, mutual-exclusion) need no enumeration at any size, and no released tool writes enumeration certificates for larger state spaces yet",
			res.States, leancert.DefaultExhaustiveMaxStates, leancert.DefaultExhaustiveBudget)
	}
	return ""
}
