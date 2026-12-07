// Package leancert writes a Lean 4 certificate file for a pflow.xyz net and a
// list of pflow_verify properties, against the pflow-lean library's Core
// (https://github.com/pflow-xyz/pflow-lean). The net is the specification:
// the file defines it, and each property it can certify becomes a theorem the
// Lean kernel checks.
//
// Codegen is deterministic (same net, same properties, same bytes) and makes
// no model calls. Three certificate kinds:
//
//   - p-invariant: a linear property follows from a P-invariant y with
//     y·C = 0, checked by decide, and Core's LNet.wsum_reach /
//     reach_wsum_le / reach_le_of_invariant. Holds on every reachable marking
//     with no enumeration.
//   - exhaustive: the reachable state space is finite and small enough
//     (ExhaustiveMaxStates, ExhaustiveBudget) for the kernel to enumerate it;
//     FinNet.closed and FinNet.forall_reach turn a Bool over the list into a
//     theorem about every reachable marking.
//   - witness: a concrete firing sequence, replayed by the kernel
//     (FinNet.Witness.ofCheck), reaching a marking that refutes a safety
//     property, shows a target reachable, or is a deadlock.
//
// Anything else is reported unknown with no Lean.
package leancert

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
)

// Net is a pflow.xyz net read as a place/transition net with natural arc
// weights: the semantics of pflow-lean's LNet. Places and transitions are
// sorted by id.
type Net struct {
	Name   string
	ID     string // the document's @id, when it has one
	Places []string
	Trans  []string
	Pre    [][]int // Pre[t][p]
	Post   [][]int // Post[t][p]
	M0     []int
	Caps   []int // declared capacity per place, 0 for none; certified redundant or refused
}

// Refusal is a net the Lean model cannot state faithfully. Why lists each
// reason; no certificate is better than a certificate about another net.
type Refusal struct{ Why []string }

func (r *Refusal) Error() string {
	return "the Lean model has no " + strings.Join(r.Why, "; ")
}

// FromDoc reads the editor's JSON-LD. It refuses what LNet does not model:
// more than one colour, inhibitor or read arcs, finite capacities, guards and
// data places (the last two as pflow_bundle_prove refuses them).
func FromDoc(doc map[string]any) (*Net, error) {
	n := &Net{}
	if s, ok := doc["name"].(string); ok {
		n.Name = s
	}
	if s, ok := doc["@id"].(string); ok {
		n.ID = s
	}
	var why []string
	if tok, ok := doc["token"].([]any); ok && len(tok) > 1 {
		why = append(why, fmt.Sprintf("coloured tokens (the net has %d colours; LNet has one)", len(tok)))
	}
	pm, _ := doc["places"].(map[string]any)
	tm, _ := doc["transitions"].(map[string]any)
	if len(pm) == 0 {
		return nil, fmt.Errorf("net: no places")
	}
	n.Places = sortedKeys(pm)
	n.Trans = sortedKeys(tm)
	pIdx := index(n.Places)
	tIdx := index(n.Trans)
	for _, id := range n.Places {
		p, _ := pm[id].(map[string]any)
		init, err := scalar(p["initial"], 0)
		if err != nil {
			return nil, fmt.Errorf("place %s initial: %v", id, err)
		}
		n.M0 = append(n.M0, init)
		c, err := scalar(p["capacity"], 0)
		if err != nil {
			return nil, fmt.Errorf("place %s capacity: %v", id, err)
		}
		n.Caps = append(n.Caps, c)
		if k, ok := p["kind"].(string); ok && k != "" && k != "token" {
			why = append(why, fmt.Sprintf("data places (place %s is of kind %q)", id, k))
		}
		if _, ok := p["dataType"]; ok {
			why = append(why, fmt.Sprintf("data places (place %s declares a dataType)", id))
		}
	}
	for _, id := range n.Trans {
		t, _ := tm[id].(map[string]any)
		for _, k := range []string{"guard", "guards"} {
			if g, ok := t[k]; ok && !empty(g) {
				why = append(why, fmt.Sprintf("guards (transition %s has a %s)", id, k))
			}
		}
	}
	n.Pre = matrix(len(n.Trans), len(n.Places))
	n.Post = matrix(len(n.Trans), len(n.Places))
	arcs, _ := doc["arcs"].([]any)
	for i, a := range arcs {
		m, ok := a.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("arcs[%d]: not an object", i)
		}
		src, _ := m["source"].(string)
		tgt, _ := m["target"].(string)
		if inh, _ := m["inhibitTransition"].(bool); inh {
			why = append(why, fmt.Sprintf("inhibitor or read arcs (arc %s→%s)", src, tgt))
			continue
		}
		w, err := scalar(m["weight"], 1)
		if err != nil {
			return nil, fmt.Errorf("arcs[%d] weight: %v", i, err)
		}
		if w < 1 {
			w = 1
		}
		if p, ok := pIdx[src]; ok {
			t, ok := tIdx[tgt]
			if !ok {
				return nil, fmt.Errorf("arcs[%d]: %s→%s does not join a place and a transition", i, src, tgt)
			}
			n.Pre[t][p] += w
		} else if t, ok := tIdx[src]; ok {
			p, ok := pIdx[tgt]
			if !ok {
				return nil, fmt.Errorf("arcs[%d]: %s→%s does not join a transition and a place", i, src, tgt)
			}
			n.Post[t][p] += w
		} else {
			return nil, fmt.Errorf("arcs[%d]: %s→%s names no place or transition", i, src, tgt)
		}
	}
	if len(why) > 0 {
		sort.Strings(why)
		return nil, &Refusal{Why: dedupe(why)}
	}
	return n, nil
}

func empty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

func dedupe(s []string) []string {
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}

// scalar reads pflow's one-entry-per-colour lists ([n]) or a bare number.
func scalar(v any, def int) (int, error) {
	switch x := v.(type) {
	case nil:
		return def, nil
	case float64:
		return toInt(x)
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return 0, err
		}
		return toInt(f)
	case []any:
		if len(x) == 0 {
			return def, nil
		}
		if len(x) > 1 {
			return 0, fmt.Errorf("one colour expected, got %d entries", len(x))
		}
		return scalar(x[0], def)
	}
	return 0, fmt.Errorf("a number or a one-entry list expected, got %T", v)
}

func toInt(f float64) (int, error) {
	if f < 0 || f != math.Trunc(f) || f > 1e9 {
		return 0, fmt.Errorf("%v is not a natural number", f)
	}
	return int(f), nil
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func index(ids []string) map[string]int {
	m := make(map[string]int, len(ids))
	for i, id := range ids {
		m[id] = i
	}
	return m
}

func matrix(r, c int) [][]int {
	out := make([][]int, r)
	for i := range out {
		out[i] = make([]int, c)
	}
	return out
}

// col is the incidence column of transition t: Post - Pre.
func (n *Net) col(t, p int) int { return n.Post[t][p] - n.Pre[t][p] }

// enabled reports whether t can fire at m (LNet.Enabled).
func (n *Net) enabled(t int, m []int) bool {
	for p := range n.Places {
		if n.Pre[t][p] > m[p] {
			return false
		}
	}
	return true
}

// fire is LNet.fire.
func (n *Net) fire(t int, m []int) []int {
	out := make([]int, len(m))
	for p := range m {
		out[p] = m[p] - n.Pre[t][p] + n.Post[t][p]
	}
	return out
}

// isInvariant reports y·C = 0.
func (n *Net) isInvariant(y []int) bool {
	for t := range n.Trans {
		s := 0
		for p := range n.Places {
			s += y[p] * n.col(t, p)
		}
		if s != 0 {
			return false
		}
	}
	return true
}

func dot(y, m []int) int {
	s := 0
	for i := range y {
		s += y[i] * m[i]
	}
	return s
}

// ---- Lean identifiers ----

var plainIdent = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// reserved are Lean keywords and the names Lean generates inside an
// inductive's namespace; a constructor with one of these names would clash.
var reserved = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`fun def theorem lemma let in if then else match with do by at from
		have show suffices end namespace open structure inductive where deriving instance class for return
		mut variable universe section example abbrev true false Type Prop Sort this import private protected
		noncomputable partial unsafe macro syntax calc fin forall exists
		rec recOn casesOn noConfusion noConfusionType below brecOn binductionOn ibelow ctorIdx toCtorIdx
		ofNat sizeOf mk elim inj injEq`) {
		reserved[w] = true
	}
}

// leanNames gives each id a Lean constructor name: the id itself when it is
// a plain identifier and not a word Lint refuses (a command such as
// initialize), «id» when quoting makes it one, else prefix<i>. The
// result is injective.
func leanNames(ids []string, prefix string) []string {
	out := make([]string, len(ids))
	used := map[string]bool{}
	// First the ids that are names already, so none loses its own name to a
	// fallback; then the fallbacks, around them.
	for i, id := range ids {
		var name string
		switch {
		case reserved[id]:
		case plainIdent.MatchString(id) && !forbidden.MatchString(id):
			name = id
		case quotable(id):
			name = "«" + id + "»"
		}
		if name != "" && !used[name] {
			used[name] = true
			out[i] = name
		}
	}
	for i := range ids {
		if out[i] != "" {
			continue
		}
		name := fmt.Sprintf("%s%d", prefix, i)
		for used[name] {
			name += "_"
		}
		used[name] = true
		out[i] = name
	}
	return out
}

func quotable(id string) bool {
	if id == "" || reserved[id] {
		return false
	}
	for _, r := range id {
		if r == '«' || r == '»' || r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}
