package leancert

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/pflow-xyz/go-pflow/parser"
	"github.com/pflow-xyz/go-pflow/reachability"
	"github.com/pflow-xyz/go-pflow/verify"
)

// Nets with read arcs, inhibitor arcs and binding capacities (pflow-lean's
// ANet, Core/Arcs.lean). They are built here, not typed into cases.json, and
// join the golden cases: TestGolden fixes their .lean and .json, and
// TestGoldenChecksInLean runs the kernel on them.

type arc struct {
	src, tgt string
	w        int
	inhibit  bool // place→transition: an inhibitor; transition→place: a read arc
}

// netDoc writes a net in the editor's JSON-LD and reads it back as the
// map[string]any FromDoc and go-pflow's parser take.
func netDoc(name string, places []string, initial, capacity map[string]int, trans []string, arcs []arc) map[string]any {
	ps := map[string]any{}
	for i, p := range places {
		pl := map[string]any{"@type": "Place", "initial": []int{initial[p]}, "x": 40 * i, "y": 0}
		if c := capacity[p]; c != 0 {
			pl["capacity"] = []int{c}
		}
		ps[p] = pl
	}
	ts := map[string]any{}
	for i, t := range trans {
		ts[t] = map[string]any{"@type": "Transition", "x": 40 * i, "y": 100}
	}
	as := []any{}
	for _, a := range arcs {
		as = append(as, map[string]any{"@type": "Arrow", "source": a.src, "target": a.tgt,
			"weight": []int{a.w}, "inhibitTransition": a.inhibit})
	}
	raw, _ := json.Marshal(map[string]any{
		"@context": "https://pflow.xyz/schema", "@type": "PetriNet", "@version": "1.1",
		"name": name, "token": []string{"https://pflow.xyz/tokens/black"},
		"places": ps, "transitions": ts, "arcs": as,
	})
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		panic(err)
	}
	return doc
}

// ticTacToe is the acceptance net: cells e_rc (empty), x_rc, o_rc; turns
// x_turn and o_turn; a move xm_rc / om_rc takes an empty cell and passes the
// turn. A win claim xwin_L reads the three x marks of line L (read arcs),
// takes o_turn (X has just moved) and marks win_x; owin_L likewise.
func ticTacToe() map[string]any {
	var places, trans []string
	init := map[string]int{"x_turn": 1}
	var arcs []arc
	cell := func(r, c int) string { return fmt.Sprintf("%d%d", r, c) }
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			rc := cell(r, c)
			places = append(places, "e"+rc, "x"+rc, "o"+rc)
			init["e"+rc] = 1
			trans = append(trans, "xm_"+rc, "om_"+rc)
			arcs = append(arcs,
				arc{"e" + rc, "xm_" + rc, 1, false}, arc{"x_turn", "xm_" + rc, 1, false},
				arc{"xm_" + rc, "x" + rc, 1, false}, arc{"xm_" + rc, "o_turn", 1, false},
				arc{"e" + rc, "om_" + rc, 1, false}, arc{"o_turn", "om_" + rc, 1, false},
				arc{"om_" + rc, "o" + rc, 1, false}, arc{"om_" + rc, "x_turn", 1, false})
		}
	}
	places = append(places, "x_turn", "o_turn", "win_x", "win_o")
	type line struct {
		name  string
		cells [3]string
	}
	var lines []line
	for i := 0; i < 3; i++ {
		lines = append(lines,
			line{fmt.Sprintf("row%d", i), [3]string{cell(i, 0), cell(i, 1), cell(i, 2)}},
			line{fmt.Sprintf("col%d", i), [3]string{cell(0, i), cell(1, i), cell(2, i)}})
	}
	lines = append(lines,
		line{"diag", [3]string{cell(0, 0), cell(1, 1), cell(2, 2)}},
		line{"anti", [3]string{cell(0, 2), cell(1, 1), cell(2, 0)}})
	for _, l := range lines {
		for _, side := range []struct{ who, takes, wins string }{{"x", "o_turn", "win_x"}, {"o", "x_turn", "win_o"}} {
			t := side.who + "win_" + l.name
			trans = append(trans, t)
			for _, rc := range l.cells {
				arcs = append(arcs, arc{t, side.who + rc, 1, true})
			}
			arcs = append(arcs, arc{side.takes, t, 1, false}, arc{t, side.wins, 1, false})
		}
	}
	return netDoc("tic-tac-toe (win claims by read arcs)", places, init, nil, trans, arcs)
}

// priorityMutex: two processes and a lock; B has priority, so A may not
// enter while B waits (an inhibitor from wantB to enterA).
func priorityMutex() map[string]any {
	return netDoc("mutex, B has priority (inhibitor)",
		[]string{"idleA", "wantA", "critA", "idleB", "wantB", "critB", "lock"},
		map[string]int{"idleA": 1, "idleB": 1, "lock": 1}, nil,
		[]string{"reqA", "enterA", "exitA", "reqB", "enterB", "exitB"},
		[]arc{
			{"idleA", "reqA", 1, false}, {"reqA", "wantA", 1, false},
			{"wantA", "enterA", 1, false}, {"lock", "enterA", 1, false}, {"enterA", "critA", 1, false},
			{"wantB", "enterA", 1, true},
			{"critA", "exitA", 1, false}, {"exitA", "idleA", 1, false}, {"exitA", "lock", 1, false},
			{"idleB", "reqB", 1, false}, {"reqB", "wantB", 1, false},
			{"wantB", "enterB", 1, false}, {"lock", "enterB", 1, false}, {"enterB", "critB", 1, false},
			{"critB", "exitB", 1, false}, {"exitB", "idleB", 1, false}, {"exitB", "lock", 1, false},
		})
}

// inhibitorGuard: goBad would mark bad, but blocked inhibits it and nothing
// ever empties blocked. Ignoring the inhibitor, bad is reachable.
func inhibitorGuard(withInhibitor bool) map[string]any {
	arcs := []arc{
		{"armed", "goBad", 1, false}, {"goBad", "bad", 1, false},
		{"armed", "goOk", 1, false}, {"goOk", "ok", 1, false},
		{"blocked", "hold", 1, false}, {"hold", "blocked", 1, false},
	}
	if withInhibitor {
		arcs = append(arcs, arc{"blocked", "goBad", 1, true})
	}
	return netDoc("bad is unreachable only because of the inhibitor",
		[]string{"armed", "blocked", "bad", "ok"}, map[string]int{"armed": 1, "blocked": 1}, nil,
		[]string{"goBad", "goOk", "hold"}, arcs)
}

// bindingCapacity: move reads flag and fills dst, whose capacity 2 binds.
func bindingCapacity() map[string]any {
	return netDoc("a read arc and a capacity that binds",
		[]string{"flag", "src", "dst"}, map[string]int{"flag": 1, "src": 5}, map[string]int{"dst": 2},
		[]string{"move"},
		[]arc{{"src", "move", 1, false}, {"move", "dst", 1, false}, {"move", "flag", 1, true}})
}

var ticTacToeProps = []verify.Property{
	{Kind: verify.KindInvariant, Expr: "x_turn + o_turn + win_x + win_o == 1"},
	{Kind: verify.KindMutualExclusion, Places: []string{"win_x", "win_o"}, Bound: 1},
	{Kind: verify.KindBounded},
	{Kind: verify.KindDeadlockFree},
}

func generatedCases() []testCase {
	return []testCase{
		{Name: "tic-tac-toe-arcs", Net: ticTacToe(), Properties: ticTacToeProps, MaxStates: 20000},
		{Name: "mutex-priority", Net: priorityMutex(), Properties: []verify.Property{
			{Kind: verify.KindMutualExclusion, Places: []string{"critA", "critB"}},
			{Kind: verify.KindDeadlockFree},
			{Kind: verify.KindUnreachable, Target: map[string]int{"critA": 1, "wantB": 1}},
		}},
		{Name: "mutex-priority-mathlib", Net: priorityMutex(), Mathlib: true, Properties: []verify.Property{
			{Kind: verify.KindMutualExclusion, Places: []string{"critA", "critB"}},
			{Kind: verify.KindDeadlockFree},
			{Kind: verify.KindUnreachable, Target: map[string]int{"critA": 1, "wantB": 1}},
		}},
		{Name: "inhibitor-guard", Net: inhibitorGuard(true), Properties: []verify.Property{
			{Kind: verify.KindUnreachable, Target: map[string]int{"bad": 1}},
			{Kind: verify.KindBounded},
		}},
		{Name: "capacity-binds", Net: bindingCapacity(), Properties: []verify.Property{
			{Kind: verify.KindInvariant, Expr: "flag == 1"},
			{Kind: verify.KindBounded},
			{Kind: verify.KindDeadlockFree},
			{Kind: verify.KindInvariant, Expr: "dst <= 2"},
		}},
	}
}

func verdicts(res *Result) []string {
	var out []string
	for _, p := range res.Properties {
		out = append(out, fmt.Sprintf("%s:%s/%s/%s", p.Property.Kind, p.Status, p.Engine, p.Certificate))
	}
	return out
}

func expectVerdicts(t *testing.T, res *Result, want []string) {
	t.Helper()
	got := verdicts(res)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("verdicts:\n got %v\nwant %v", got, want)
	}
}

// TestTicTacToe: the win claims read the board, so the net used to be
// refused. Its key property is a plain P-invariant.
func TestTicTacToe(t *testing.T) {
	doc := ticTacToe()
	res, err := Generate(doc, ticTacToeProps, Options{MaxStates: 20000})
	if err != nil {
		t.Fatal(err)
	}
	expectVerdicts(t, res, []string{
		"invariant:proved/proved/p-invariant",
		"mutual-exclusion:proved/proved/p-invariant",
		"bounded:proved/proved/p-invariant",
		"deadlock-free:refuted/refuted/witness",
	})
	if res.States != 7144 || !res.Finite || res.Enumerated {
		t.Errorf("state space: %d markings, finite %v, enumerated %v; want 7144, true, false", res.States, res.Finite, res.Enumerated)
	}
	if !strings.Contains(res.LeanSource, "abbrev net : ANet T") || !strings.Contains(res.LeanSource, "| .xwin_row0, .x00 => 1") {
		t.Error("the Lean net does not state the read arcs")
	}
	// pflow_verify on the same net sees the same 7144 markings.
	raw, _ := json.Marshal(doc)
	pn, err := parser.FromJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if n := reachability.NewAnalyzer(pn).WithMaxStates(20000).Analyze().StateCount; n != 7144 {
		t.Errorf("go-pflow's reachability (pflow_verify's engine) explored %d markings, want 7144", n)
	}
	// The refutation is a replayable trace: X wins on the top row.
	dl := res.Properties[3]
	if len(dl.Trace) == 0 || dl.Marking["win_x"]+dl.Marking["win_o"] != 1 {
		t.Errorf("deadlock witness: trace %v, marking %v", dl.Trace, dl.Marking)
	}
	n, _ := FromDoc(doc)
	m := append([]int(nil), n.M0...)
	idx := index(n.Trans)
	for _, tr := range dl.Trace {
		if !n.enabled(idx[tr], m) {
			t.Fatalf("trace %v: %s is not enabled", dl.Trace, tr)
		}
		m = n.fire(idx[tr], m)
	}
	if !n.dead(m) {
		t.Errorf("trace %v ends in a marking that enables something", dl.Trace)
	}
}

func TestPriorityMutex(t *testing.T) {
	res, err := Generate(priorityMutex(), generatedCases()[1].Properties, Options{})
	if err != nil {
		t.Fatal(err)
	}
	expectVerdicts(t, res, []string{
		"mutual-exclusion:proved/proved/p-invariant",
		"deadlock-free:proved/proved/exhaustive",
		"unreachable:refuted/refuted/witness",
	})
	if got := strings.Join(res.Properties[2].Trace, " "); got != "reqA enterA reqB" {
		t.Errorf("witness trace %q, want reqA enterA reqB", got)
	}
}

// TestInhibitorGuard: the certificate holds because the inhibitor is
// modelled. Drop it and the same property is refuted, by the engine and by a
// Lean witness: the Lean net is not the uninhibited one.
func TestInhibitorGuard(t *testing.T) {
	props := []verify.Property{{Kind: verify.KindUnreachable, Target: map[string]int{"bad": 1}}}
	res, err := Generate(inhibitorGuard(true), props, Options{})
	if err != nil {
		t.Fatal(err)
	}
	expectVerdicts(t, res, []string{"unreachable:proved/proved/exhaustive"})
	if !strings.Contains(res.LeanSource, "| .goBad, .blocked => 1") {
		t.Error("the inhibitor is not in the Lean net")
	}
	res, err = Generate(inhibitorGuard(false), props, Options{})
	if err != nil {
		t.Fatal(err)
	}
	expectVerdicts(t, res, []string{"unreachable:refuted/refuted/witness"})
	if got := strings.Join(res.Properties[0].Trace, " "); got != "goBad" {
		t.Errorf("uninhibited witness %q, want goBad", got)
	}
}

func TestBindingCapacity(t *testing.T) {
	res, err := Generate(bindingCapacity(), generatedCases()[4].Properties, Options{})
	if err != nil {
		t.Fatal(err)
	}
	expectVerdicts(t, res, []string{
		"invariant:proved/proved/p-invariant",
		"bounded:proved/proved/p-invariant",
		"deadlock-free:refuted/refuted/witness",
		"invariant:proved/proved/exhaustive",
	})
	if !strings.Contains(res.LeanSource, "| .dst => 2") || strings.Contains(res.LeanSource, "theorem cap_") {
		t.Error("a binding capacity belongs in the Lean net, with no cap_* theorem")
	}
}
