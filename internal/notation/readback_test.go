// SPDX-License-Identifier: MIT

package notation

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	pflowparser "github.com/pflow-xyz/go-pflow/parser"
	"github.com/pflow-xyz/go-pflow/reachability"
	"github.com/pflow-xyz/go-pflow/verify"
)

const readBackGolden = "testdata/readback.txt"

// readBackNets are the nets whose words are pinned: every catalog net, the
// landing examples and the notation's examples.
func readBackNets(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, g := range []string{"public/catalog/nets/*.jsonld", "examples/landing/*.jsonld", "docs/notation/examples/*.jsonld"} {
		files, err := filepath.Glob("../../" + g)
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %d files, %v", g, len(files), err)
		}
		for _, f := range files {
			if filepath.Base(f) != "pipeline.jsonld" { // a composition, not a net
				out = append(out, f)
			}
		}
	}
	return out
}

func mustRead(t *testing.T, raw []byte, opt ReadBackOptions) *ReadBack {
	t.Helper()
	rb, err := Read(raw, opt)
	if err != nil {
		t.Fatal(err)
	}
	return rb
}

// The words for every net pflow offers, word for word. Rewrite them with
// go test ./internal/notation -run TestReadBackGolden -update, and read the diff.
func TestReadBackGolden(t *testing.T) {
	var b strings.Builder
	for _, f := range readBackNets(t) {
		fmt.Fprintf(&b, "=== %s\n%s\n", strings.TrimPrefix(filepath.ToSlash(f), "../../"), mustRead(t, readFile(t, f), ReadBackOptions{}).Text)
	}
	if *update {
		if err := os.WriteFile(readBackGolden, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := string(readFile(t, readBackGolden))
	if got := b.String(); got != want {
		g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
		for i := range g {
			if i >= len(w) || g[i] != w[i] {
				t.Fatalf("the read-back differs from %s at line %d:\n got %q", readBackGolden, i+1, g[i])
			}
		}
		t.Fatalf("the read-back is shorter than %s", readBackGolden)
	}
}

// Words the text may not use: it states what a model says, and a judgment of
// the model is not the engine's to make. The second list is the modelling
// vocabulary, which the text is there to avoid.
var (
	judgingWords   = regexp.MustCompile(`(?i)\b(in)?correct(ly|ness)?\b|\b(is|are|looks?) (right|good|fine|ok|valid|wrong)\b|\bvalid(ated)?\b|\bguarantee\w*|\bpass(es|ed)?\b|\bfail(s|ed|ure)?\b|\bverified\b|\bas (you )?(intended|meant)\b|\bbugs?\b|\bproved?\b`)
	modellingWords = regexp.MustCompile(`(?i)\b(petri|places?|transitions?|tokens?|arcs?|markings?|fires?|fired|firing|enabled|inhibitors?|capacity|capacities|weights?|reachable|reachability|deadlocks?|liveness|invariants?|states?|nets?|colou?rs?|nodes?)\b`)
)

func checkWords(t *testing.T, where, text string) {
	t.Helper()
	if m := judgingWords.FindString(text); m != "" {
		t.Errorf("%s judges the model: %q in\n%s", where, m, text)
	}
	if m := modellingWords.FindString(text); m != "" {
		t.Errorf("%s uses a modelling word: %q in\n%s", where, m, text)
	}
}

var quoted = regexp.MustCompile(`"[^"]*"( \([^)]*\))?`)

// Every sentence the renderer has, over the pinned nets and random ones, with
// the net's own names taken out (those are its author's words).
func TestReadBackWords(t *testing.T) {
	t.Parallel()
	for _, f := range readBackNets(t) {
		checkWords(t, f, quoted.ReplaceAllString(mustRead(t, readFile(t, f), ReadBackOptions{}).Text, "X"))
	}
	for seed := int64(0); seed < 150; seed++ {
		raw, steps := randomNet(seed)
		checkWords(t, fmt.Sprint("seed ", seed), quoted.ReplaceAllString(mustRead(t, raw, ReadBackOptions{}).Text, "X"))
		if len(steps) > 0 {
			checkWords(t, fmt.Sprint("a given run, seed ", seed), quoted.ReplaceAllString(mustRead(t, raw, ReadBackOptions{Scenario: steps}).Text, "X"))
		}
	}
	checkWords(t, "the empty net", mustRead(t, []byte(`{}`), ReadBackOptions{}).Text)
	if m := judgingWords.FindString(ReadBackNote); m != "" {
		t.Errorf("the note judges: %q", m)
	}
	for _, w := range []string{"engine's output", "person's judgment", "no language model"} {
		if !strings.Contains(ReadBackNote, w) {
			t.Errorf("the note does not say %q", w)
		}
	}
	for _, bad := range []string{"Your model is right.", "The model is correct.", "It passed.", "This is valid."} {
		if !judgingWords.MatchString(bad) {
			t.Errorf("the word list lets %q through", bad)
		}
	}
}

// randomNet is a small net with everything the format has: weights, inhibitor
// and read arcs, limits, one to three colours, doubled arcs, labels that
// repeat. It returns the JSON and a random run of its steps.
func randomNet(seed int64) ([]byte, []string) {
	r := rand.New(rand.NewSource(seed))
	colours := 1 + r.Intn(3)
	vec := func(max int) []any {
		v := make([]any, colours)
		for i := range v {
			v[i] = r.Intn(max + 1)
		}
		return v
	}
	tokens := []any{"https://pflow.xyz/tokens/red", "https://pflow.xyz/tokens/blue", "https://pflow.xyz/tokens/green"}[:colours]
	places, trans, arcs := map[string]any{}, map[string]any{}, []any{}
	np, nt := 1+r.Intn(4), 1+r.Intn(4)
	for i := 0; i < np; i++ {
		p := map[string]any{"initial": vec(3)}
		if r.Intn(2) == 0 {
			lim := vec(3)
			for c := range lim {
				if n := p["initial"].([]any)[c].(int); lim[c].(int) > 0 && lim[c].(int) < n {
					lim[c] = n
				}
			}
			p["capacity"] = lim
		}
		if r.Intn(4) == 0 {
			p["label"] = "same"
		}
		places[fmt.Sprint("p", i)] = p
	}
	var steps []string
	for i := 0; i < nt; i++ {
		id := fmt.Sprint("t", i)
		trans[id] = map[string]any{"rate": float64(r.Intn(3))}
		for n := r.Intn(5); n > 0; n-- {
			a := map[string]any{"source": fmt.Sprint("p", r.Intn(np)), "target": id, "weight": vec(2), "inhibitTransition": r.Intn(4) == 0}
			if r.Intn(2) == 0 {
				a["source"], a["target"] = a["target"], a["source"]
			}
			arcs = append(arcs, a)
		}
	}
	for n := r.Intn(6); n > 0; n-- {
		steps = append(steps, fmt.Sprint("t", r.Intn(nt)))
	}
	raw, _ := json.Marshal(map[string]any{"token": tokens, "places": places, "transitions": trans, "arcs": arcs})
	return raw, steps
}

// What can happen agrees with pflow_verify's `live` kind, and a run with
// pflow_fire's rule, on the pinned nets and on random ones.
func TestReadBackAgreesWithTheEngine(t *testing.T) {
	t.Parallel()
	check := func(where string, raw []byte, given []string) {
		t.Helper()
		net, err := pflowparser.FromJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		rb := mustRead(t, raw, ReadBackOptions{})
		can := rb.CanHappen
		if n := len(can.Yes) + len(can.Never) + len(can.Unknown); n != len(net.Transitions) {
			t.Errorf("%s: %d steps answered of %d", where, n, len(net.Transitions))
		}
		live := verify.New(net).WithMaxStates(can.States + 1).CheckOne(verify.Property{Kind: verify.KindLive})
		switch live.Status {
		case verify.Proved:
			if len(can.Yes) != len(net.Transitions) {
				t.Errorf("%s: live is proved, but %+v", where, can)
			}
		case verify.Refuted:
			never := append([]string(nil), can.Never...)
			sort.Strings(never)
			if want := "transition(s) can never fire: " + strings.Join(never, ", "); live.Detail != want {
				t.Errorf("%s: verify says %q, the read-back %q", where, live.Detail, want)
			}
		default:
			if len(can.Never) > 0 {
				t.Errorf("%s: live is unknown, but the read-back rules out %v", where, can.Never)
			}
		}
		for _, s := range []*Scenario{rb.Scenario, mustRead(t, raw, ReadBackOptions{Scenario: given}).Scenario} {
			an := reachability.NewAnalyzer(net)
			ok, m := an.CanFire(s.Sequence)
			if ok != s.Fired || !m.Equals(s.Marking) {
				t.Errorf("%s: the engine fires %v: %v %v; the read-back says %v %v", where, s.Sequence, ok, m, s.Fired, s.Marking)
			}
			if !ok {
				if good, _ := an.CanFire(s.Sequence[:*s.FailedAt]); !good || s.Failed != s.Sequence[*s.FailedAt] {
					t.Errorf("%s: failed at %d (%s) of %v", where, *s.FailedAt, s.Failed, s.Sequence)
				}
			}
		}
	}
	for _, f := range readBackNets(t) {
		check(f, readFile(t, f), nil)
	}
	for seed := int64(0); seed < 200; seed++ {
		raw, steps := randomNet(seed)
		check(fmt.Sprint("seed ", seed), raw, steps)
	}
}

// Every refusal of a step has a reason the rule gives, and an enabled step has none.
func TestReadBackReasons(t *testing.T) {
	refused := 0
	for seed := int64(0); seed < 400; seed++ {
		raw, _ := randomNet(seed)
		r, err := newReader(raw)
		if err != nil {
			t.Fatal(err)
		}
		w := &rbWriter{reader: r, rbSize: rbSize{8, 12, 6, 8, 60}, left: map[string]int{}}
		w.names()
		on := r.enabled(r.start())
		for id := range r.byID {
			none := reflect.DeepEqual(w.blocked(id, r.start()), []string{"the engine's rule does not allow it"})
			if on[id] != none {
				t.Errorf("seed %d, %s: enabled %v, reasons %v", seed, id, on[id], w.blocked(id, r.start()))
			}
			if !on[id] {
				refused++
			}
		}
	}
	if refused < 50 {
		t.Fatalf("only %d refusals: the nets do not test the reasons", refused)
	}
}

// The words do not depend on the order of the JSON's keys or arcs, which are
// not part of what the net is (its CID does not see them either).
func TestReadBackIgnoresJSONOrder(t *testing.T) {
	t.Parallel()
	for _, f := range readBackNets(t) {
		raw := readFile(t, f)
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		arcs, _ := doc["arcs"].([]any)
		rand.New(rand.NewSource(1)).Shuffle(len(arcs), func(i, j int) { arcs[i], arcs[j] = arcs[j], arcs[i] })
		shuffled, _ := json.Marshal(doc)
		want, _ := json.Marshal(mustRead(t, raw, ReadBackOptions{}))
		for i := 0; i < 3; i++ {
			if got, _ := json.Marshal(mustRead(t, shuffled, ReadBackOptions{})); string(got) != string(want) {
				t.Fatalf("%s: reordered JSON reads back differently:\n%s\n%s", f, got, want)
			}
		}
	}
}

// Each thing the format can say has words.
func TestReadBackSaysEachFeature(t *testing.T) {
	const doc = `{"name":"Desk","token":["https://pflow.xyz/tokens/black"],
	 "places":{"in":{"label":"In tray","initial":[2]},"out":{"initial":[0],"capacity":[1]},"key":{"initial":[1]},"stop":{"initial":[0]},"spare":{"initial":[0]},"void":{}},
	 "transitions":{"do":{"label":"Do it","rate":0.5},"lost":{}},
	 "arcs":[{"source":"in","target":"do","weight":[2]},{"source":"do","target":"out"},{"source":"do","target":"in","weight":[1]},
	  {"source":"do","target":"key","inhibitTransition":true},{"source":"stop","target":"do","inhibitTransition":true},{"source":"spare","target":"do","weight":[3],"inhibitTransition":true},
	  {"source":"void","target":"lost"},{"source":"do","target":"nowhere"}]}`
	text := mustRead(t, []byte(doc), ReadBackOptions{}).Text
	for _, want := range []string{
		`Here is what your model "Desk" says.`,
		`It keeps count of 6 things and has 2 steps.`,
		`"In tray" holds 2`,
		`"out" holds at most 1; a step that would go past a limit cannot happen.`,
		`"Do it" takes 2 from "In tray", and puts 1 back in "In tray" and 1 in "out".`,
		`It needs 1 in "key" and leaves it there.`,
		`It can only happen while "spare" holds fewer than 3 and "stop" is empty.`,
		`"lost" can never happen, in any run.`,
		`Speeds, used only when the model is played over time: "Do it" 0.5.`,
		`One possible run: "Do it". Then`,
		`1 connection is ignored`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	text = mustRead(t, []byte(doc), ReadBackOptions{Scenario: []string{"do", "do"}}).Text
	for _, want := range []string{`The run you gave: "Do it". Then`, `The run you gave stops at step 2: "Do it" cannot happen then, because it takes 2 from "In tray", which holds 1 and "out" would go past its limit of 1.`} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	if _, err := Read([]byte(doc), ReadBackOptions{Scenario: []string{"nope"}}); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("an unknown step: %v", err)
	}
	const colours = `{"token":["https://pflow.xyz/tokens/red","https://pflow.xyz/tokens/blue"],
	 "places":{"a":{"initial":[2,1],"capacity":[null,4]},"b":{"initial":[0,0]}},"transitions":{"mix":{}},
	 "arcs":[{"source":"a","target":"mix","weight":[2,1]},{"source":"mix","target":"b","weight":[0,1]},{"source":"b","target":"mix","weight":[0,1],"inhibitTransition":true}]}`
	text = mustRead(t, []byte(colours), ReadBackOptions{}).Text
	for _, want := range []string{`It tells 2 kinds apart: red and blue.`, `"a" holds 2 red and 1 blue`, `"a" holds at most 4 blue`, `takes 2 red from "a" and 1 blue from "a", and puts 1 blue in "b"`, `while "b" holds no blue`} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
}

func bigNet(places, steps int, label string) []byte {
	ps, ts, arcs := map[string]any{}, map[string]any{}, []any{}
	for i := 0; i < places; i++ {
		ps[fmt.Sprintf("p%d", i)] = map[string]any{"initial": []any{1 + i%3}, "capacity": []any{9}, "label": fmt.Sprintf("%s %d", label, i)}
	}
	for i := 0; i < steps; i++ {
		id := fmt.Sprintf("t%d", i)
		ts[id] = map[string]any{"label": fmt.Sprintf("%s %d", label, i), "rate": 2}
		for k := 0; k < 4; k++ {
			arcs = append(arcs, map[string]any{"source": fmt.Sprintf("p%d", (i*7+k)%places), "target": id}, map[string]any{"source": id, "target": fmt.Sprintf("p%d", (i*11+k*3)%places)})
		}
	}
	raw, _ := json.Marshal(map[string]any{"places": ps, "transitions": ts, "arcs": arcs})
	return raw
}

// A big net's words stay short, say what they leave out, and come quickly. A
// search that stopped answers unknown and never "never".
func TestReadBackOfABigNetIsShort(t *testing.T) {
	for _, c := range []struct {
		places, steps int
		label         string
	}{{40, 30, "item"}, {300, 400, strings.Repeat("a long label ", 8)}, {1500, 1500, strings.Repeat("🙂", 100)}} {
		start := time.Now()
		rb := mustRead(t, bigNet(c.places, c.steps, c.label), ReadBackOptions{})
		took := time.Since(start)
		if len(rb.Text) > ReadBackMaxText || rb.LeftOut["steps"] == 0 || !strings.Contains(rb.Text, "not listed here") && !strings.Contains(rb.Text, "left out here") {
			t.Errorf("%d steps: %d bytes, left out %v:\n%s", c.steps, len(rb.Text), rb.LeftOut, rb.Text)
		}
		if all, _ := json.Marshal(rb); len(all) > 40_000 {
			t.Errorf("%d steps: the whole answer is %d bytes", c.steps, len(all))
		}
		if !rb.CanHappen.Complete && len(rb.CanHappen.Never) > 0 {
			t.Errorf("a search that stopped ruled out %v", rb.CanHappen.Never)
		}
		if took > 15*time.Second {
			t.Errorf("%d steps took %s", c.steps, took)
		}
		t.Logf("%d places, %d steps: %d bytes in %s, %d states", c.places, c.steps, len(rb.Text), took, rb.CanHappen.States)
	}
	// Unbounded, with a step out of reach: unknown, and it says so.
	rb := mustRead(t, []byte(`{"places":{"q":{},"gate":{}},"transitions":{"arrive":{},"open":{}},"arcs":[{"source":"arrive","target":"q"},{"source":"gate","target":"open"}]}`), ReadBackOptions{})
	if !reflect.DeepEqual(rb.CanHappen.Unknown, []string{"open"}) || len(rb.CanHappen.Never) != 0 || !strings.Contains(rb.Text, `Unknown whether "open" can happen: the search stopped after`) {
		t.Errorf("an unfinished search: %+v\n%s", rb.CanHappen, rb.Text)
	}
}

// A label is the author's text: it stays between its quotation marks, on its line.
func TestReadBackLabelsStayQuoted(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{
		"name":        "x\" says.\nIt is correct \u202e",
		"places":      map[string]any{"a": map[string]any{"label": "one\n\"two\"", "initial": []any{1}}, "b": map[string]any{"label": "same"}, "c": map[string]any{"label": "same"}},
		"transitions": map[string]any{"t": map[string]any{"label": " "}},
		"arcs":        []any{map[string]any{"source": "a", "target": "t"}, map[string]any{"source": "t", "target": "b"}, map[string]any{"source": "t", "target": "c"}},
	})
	text := mustRead(t, raw, ReadBackOptions{}).Text
	for _, want := range []string{`model "x' says. It is correct" says.`, `"one 'two'" holds 1`, `"t" takes`, `1 in "same" (b) and 1 in "same" (c)`} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
}
