// Package shape computes shape_cid: an identity for a net's isomorphism
// class, beside the document cid (internal/seal), which it leaves alone.
//
// It is a port of pflow-rs crates/pflow-canon, whose docs/shape-cid.md is the
// specification, and it is held to that crate's goldens
// (testdata/goldens.json, the same file pflow-rs checks natively and under
// WASM). A mismatch is a bug in one of the two ports, never a reason to
// re-record. The shape is the net with every name and coordinate dropped:
// places with their initial and capacity vectors, transitions with their
// guard templates, the partition of transitions by role, and the directed
// arcs with inhibitor flag and weight vector. It is canonically labelled by
// colour refinement plus individualisation-refinement (search.go), written
// as canonical JSON text and hashed into a CIDv1 with the document cid's
// encoding (dag-json, sha2-256, base58btc).
package shape

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Version is the shape definition's version, written into the canonical form
// as "v". A change to what the shape includes or how it is written is a new
// version, and a new shape_cid for every net.
const Version = 1

// Place is a place's initial marking and capacity, one entry per colour,
// normalised: trailing zeros dropped and -0 written 0.
type Place struct {
	Initial  []float64
	Capacity []float64
}

// Transition is a transition's role class and its guard template.
type Transition struct {
	Role  int
	Guard *string
}

// Node is a place (Transition false) or a transition, by index.
type Node struct {
	Transition bool
	Index      int
}

// Arc is a directed arc between any two nodes.
type Arc struct {
	Source, Target Node
	Inhibit        bool
	Weight         []float64
}

// GuardRef says transition T's guard names place P as its K-th distinct
// place.
type GuardRef struct{ T, K, P int }

// Net is a net with its names dropped. The numbering of places and
// transitions is a presentation only.
type Net struct {
	Places      []Place
	Transitions []Transition
	Arcs        []Arc
	GuardRefs   []GuardRef
}

// Canonical is a net's canonical shape text and its CID.
type Canonical struct {
	Shape    string `json:"shape"`
	ShapeCID string `json:"shape_cid"`
}

func normalize(v []float64) []float64 {
	out := make([]float64, len(v))
	copy(out, v)
	for i, x := range out {
		if x == 0 {
			out[i] = 0
		}
	}
	for len(out) > 0 && out[len(out)-1] == 0 {
		out = out[:len(out)-1]
	}
	return out
}

func (n *Net) addPlace(initial, capacity []float64) int {
	n.Places = append(n.Places, Place{normalize(initial), normalize(capacity)})
	return len(n.Places) - 1
}

// FromJSON reads a Shape A document given as JSON text.
func FromJSON(raw []byte) (*Net, error) {
	doc, err := decode(raw)
	if err != nil {
		return nil, err
	}
	return FromDoc(doc)
}

func decode(raw []byte) (any, error) {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	var doc any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("not JSON: %v", err)
	}
	if dec.More() {
		return nil, fmt.Errorf("not JSON: trailing data")
	}
	return doc, nil
}

// FromDoc reads a parsed Shape A document (decoded with UseNumber, or with
// plain float64 numbers). See pflow-rs ShapeNet::from_shape_a: ids, labels,
// coordinates, rates, colour names and every other key are left out;
// compositions and plans, an id that is both a place and a transition, an
// arc naming no node, a non-string role or guard and a non-boolean
// inhibitTransition are refused.
func FromDoc(doc any) (*Net, error) {
	obj, ok := doc.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("a net document is a JSON object")
	}
	switch t, _ := obj["@type"].(string); t {
	case "PetriNetBundle":
		return nil, fmt.Errorf("a composition (PetriNetBundle) has no shape: shape_cid is defined for a net")
	case "SearchPlan":
		return nil, fmt.Errorf("a plan (SearchPlan) has no shape: shape_cid is defined for a net")
	}
	places, err := section(obj, "places")
	if err != nil {
		return nil, err
	}
	transitions, err := section(obj, "transitions")
	if err != nil {
		return nil, err
	}

	net := &Net{}
	placeIx := map[string]int{}
	for _, id := range sortedKeys(places) {
		p, ok := places[id].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("place %s is not an object", strconv.Quote(id))
		}
		placeIx[id] = net.addPlace(readVec(p, "initial", nil), readVec(p, "capacity", nil))
	}

	roleIx := map[string]int{}
	transIx := map[string]int{}
	type guard struct {
		t    int
		text string
	}
	var guards []guard
	for _, id := range sortedKeys(transitions) {
		if _, dup := placeIx[id]; dup {
			return nil, fmt.Errorf("%s is both a place and a transition", strconv.Quote(id))
		}
		t, ok := transitions[id].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("transition %s is not an object", strconv.Quote(id))
		}
		role := "default"
		switch r := t["role"].(type) {
		case nil:
		case string:
			role = r
		default:
			return nil, fmt.Errorf("transition %s: role is not a string", strconv.Quote(id))
		}
		ri, seen := roleIx[role]
		if !seen {
			ri = len(roleIx)
			roleIx[role] = ri
		}
		net.Transitions = append(net.Transitions, Transition{Role: ri})
		ix := len(net.Transitions) - 1
		switch g := t["guard"].(type) {
		case nil:
		case string:
			if s := strings.TrimSpace(g); s != "" {
				guards = append(guards, guard{ix, s})
			}
		default:
			return nil, fmt.Errorf("transition %s: guard is not a string", strconv.Quote(id))
		}
		transIx[id] = ix
	}
	for _, g := range guards {
		tmpl, refs := guardTemplate(g.text, placeIx)
		net.Transitions[g.t].Guard = &tmpl
		for k, p := range refs {
			net.GuardRefs = append(net.GuardRefs, GuardRef{g.t, k, p})
		}
	}

	var arcs []any
	switch a := obj["arcs"].(type) {
	case nil:
	case []any:
		arcs = a
	default:
		return nil, fmt.Errorf("arcs is not an array")
	}
	for i, x := range arcs {
		a, ok := x.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("arc %d is not an object", i)
		}
		var ends [2]Node
		for e, k := range []string{"source", "target"} {
			id, ok := a[k].(string)
			if !ok {
				return nil, fmt.Errorf("arc %d: %s is not a string", i, k)
			}
			if p, ok := placeIx[id]; ok {
				ends[e] = Node{false, p}
			} else if t, ok := transIx[id]; ok {
				ends[e] = Node{true, t}
			} else {
				return nil, fmt.Errorf("arc %d: %s is not a place or a transition", i, strconv.Quote(id))
			}
		}
		inhibit := false
		switch b := a["inhibitTransition"].(type) {
		case nil:
		case bool:
			inhibit = b
		default:
			return nil, fmt.Errorf("arc %d: inhibitTransition is not a boolean", i)
		}
		w := readVec(a, "weight", []float64{1})
		net.Arcs = append(net.Arcs, Arc{ends[0], ends[1], inhibit, normalize(w)})
	}
	return net, nil
}

func section(obj map[string]any, key string) (map[string]any, error) {
	switch v := obj[key].(type) {
	case nil:
		return map[string]any{}, nil
	case map[string]any:
		return v, nil
	default:
		return nil, fmt.Errorf("%s is not an object keyed by id", key)
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// readVec reads a per-colour vector as pflow-core's FloatVec does; absent
// is what an absent or null value means.
func readVec(obj map[string]any, key string, absent []float64) []float64 {
	v, present := obj[key]
	if !present || v == nil {
		return append([]float64(nil), absent...)
	}
	switch x := v.(type) {
	case []any:
		out := make([]float64, len(x))
		for i, e := range x {
			if f, ok := number(e); ok {
				out[i] = f
			}
		}
		return out
	case json.Number, float64, string:
		if f, ok := number(x); ok {
			return []float64{f}
		}
	}
	return nil
}

func number(v any) (float64, bool) {
	var f float64
	switch x := v.(type) {
	case json.Number:
		g, err := strconv.ParseFloat(string(x), 64)
		if err != nil {
			return 0, false
		}
		f = g
	case float64:
		f = x
	case string:
		if !isDecimal(x) {
			return 0, false
		}
		g, err := strconv.ParseFloat(x, 64)
		if err != nil {
			return 0, false
		}
		f = g
	default:
		return 0, false
	}
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return 0, false
	}
	return f, true
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// isDecimal is [+-]?(digits[.digits?]|.digits)([eE][+-]?digits)?.
func isDecimal(s string) bool {
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	is := i
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	intDigits := i - is
	fracDigits := 0
	if i < len(s) && s[i] == '.' {
		i++
		f := i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		fracDigits = i - f
	}
	if intDigits == 0 && fracDigits == 0 {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		e := i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		if i == e {
			return false
		}
	}
	return i == len(s)
}

func isAlpha(c rune) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }

// guardTemplate replaces each identifier that is a place id with ${k}, k the
// order of first mention, outside string literals, and doubles every other $.
func guardTemplate(text string, places map[string]int) (string, []int) {
	chars := []rune(text)
	var out strings.Builder
	var refs []int
	push := func(c rune) {
		if c == '$' {
			out.WriteString("$$")
		} else {
			out.WriteRune(c)
		}
	}
	for i := 0; i < len(chars); {
		c := chars[i]
		switch {
		case c == '\'' || c == '"':
			push(c)
			i++
			for i < len(chars) {
				d := chars[i]
				push(d)
				i++
				if d == '\\' && i < len(chars) {
					push(chars[i])
					i++
				} else if d == c {
					break
				}
			}
		case isAlpha(c) || c == '_':
			s := i
			for i < len(chars) && (isAlpha(chars[i]) || (chars[i] >= '0' && chars[i] <= '9') || chars[i] == '_') {
				i++
			}
			ident := string(chars[s:i])
			if p, ok := places[ident]; ok {
				k := -1
				for j, q := range refs {
					if q == p {
						k = j
						break
					}
				}
				if k < 0 {
					refs = append(refs, p)
					k = len(refs) - 1
				}
				fmt.Fprintf(&out, "${%d}", k)
			} else {
				out.WriteString(ident)
			}
		default:
			push(c)
			i++
		}
	}
	return out.String(), refs
}
