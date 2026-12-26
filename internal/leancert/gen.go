package leancert

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/pflow-xyz/go-pflow/parser"
	"github.com/pflow-xyz/go-pflow/petri"
	"github.com/pflow-xyz/go-pflow/reachability"
	"github.com/pflow-xyz/go-pflow/verify"
)

// LibraryVersion is the pflow-lean release the generated files are written
// against (`import PflowLean.Core`).
const LibraryVersion = "v0.2.0"

// Defaults. The exhaustive limits come from timing the kernel's `decide
// +kernel` on FinNet.closed: 36 states × 12 places 2.4s, 64 × 12 7.5s,
// 125 × 15 54s (2026-12-03, valoper). The cost grows as states² × places, so
// both a state cap and a states² × places budget apply.
const (
	DefaultMaxStates           = 2000
	DefaultExhaustiveMaxStates = 64
	DefaultExhaustiveBudget    = 50_000
)

// Options bounds the search and the enumeration the kernel is asked to do.
type Options struct {
	MaxStates           int // the explicit search for witnesses (and the engine's)
	ExhaustiveMaxStates int // largest reachable set the kernel enumerates
	ExhaustiveBudget    int // largest states² × places the kernel enumerates
	// Mathlib also restates each proved result over Mathlib's Set (and the
	// reachable set as Set.Finite), so the file needs the verification package.
	Mathlib bool
}

func (o Options) withDefaults() Options {
	if o.MaxStates <= 0 {
		o.MaxStates = DefaultMaxStates
	}
	if o.ExhaustiveMaxStates <= 0 {
		o.ExhaustiveMaxStates = DefaultExhaustiveMaxStates
	}
	if o.ExhaustiveBudget <= 0 {
		o.ExhaustiveBudget = DefaultExhaustiveBudget
	}
	return o
}

// Status values. Status is what the Lean file certifies; Engine is what
// pflow_verify (go-pflow verify) answered for the same property.
const (
	Proved  = "proved"
	Refuted = "refuted"
	Unknown = "unknown"
	// Unchecked is a certificate the kernel has not accepted (Settle): the
	// file states it, and nothing has been proved yet.
	Unchecked = "unchecked"
)

// Certificate kinds.
const (
	CertInvariant  = "p-invariant"
	CertExhaustive = "exhaustive"
	CertWitness    = "witness"
)

// PropResult is one property's outcome.
type PropResult struct {
	Index       int             `json:"index"`
	Property    verify.Property `json:"property"`
	Status      string          `json:"status"`
	Engine      string          `json:"engine"`
	IfPasses    string          `json:"if_lean_passes,omitempty"` // unchecked: what status becomes once the kernel accepts the file
	Certificate string          `json:"certificate,omitempty"`
	Theorem     string          `json:"theorem,omitempty"`
	Statement   string          `json:"statement,omitempty"`
	Trace       []string        `json:"trace,omitempty"`
	Marking     map[string]int  `json:"marking,omitempty"`
	Note        string          `json:"note,omitempty"`
}

// Result is the generated file and what it claims.
type Result struct {
	LeanSource string       `json:"lean_source"`
	Properties []PropResult `json:"properties"`
	States     int          `json:"state_count"`
	Finite     bool         `json:"finite"`     // the search saw every reachable marking
	Enumerated bool         `json:"enumerated"` // and it is small enough for the kernel
	Requires   string       `json:"requires"`   // core, or verify (the Mathlib package)
}

// Generate reads the net, asks go-pflow's verifier for its verdicts, and
// writes the certificate file. It is deterministic and calls no model.
func Generate(doc map[string]any, props []verify.Property, opt Options) (*Result, error) {
	opt = opt.withDefaults()
	n, err := FromDoc(doc)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	pn, err := parser.FromJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("go-pflow cannot read the net: %v", err)
	}
	report := verify.New(pn).WithMaxStates(opt.MaxStates).Check(props...)

	g := &gen{n: n, opt: opt, pNames: leanNames(n.Places, "p"), tNames: leanNames(n.Trans, "t")}
	g.explore()
	g.basis = g.pInvariants(pn)
	g.capacities()

	res := &Result{States: len(g.space.states), Finite: g.space.finite, Enumerated: g.enumerated}
	for i, p := range props {
		engine := Unknown
		if i < len(report.Verdicts) {
			engine = string(report.Verdicts[i].Status)
		}
		res.Properties = append(res.Properties, g.property(i, p, engine))
	}
	if g.body.Len() > 0 || g.caps.Len() > 0 {
		res.LeanSource = g.file()
	}
	res.Requires = g.requires()
	return res, nil
}

// explore searches the reachable markings and decides whether the kernel may
// enumerate them.
func (g *gen) explore() {
	g.space = explore(g.n, g.opt.MaxStates)
	g.enumerated = g.space.finite && len(g.space.states) <= g.opt.ExhaustiveMaxStates &&
		len(g.space.states)*len(g.space.states)*len(g.n.Places) <= g.opt.ExhaustiveBudget
}

// ---- the explicit search (the Lean net's semantics: Net.enabled) ----

type space struct {
	states [][]int
	parent []int // index of the predecessor, -1 at the root
	via    []int // transition fired from the predecessor
	finite bool
}

func key(m []int) string {
	b, _ := json.Marshal(m)
	return string(b)
}

func explore(n *Net, max int) *space {
	s := &space{states: [][]int{n.M0}, parent: []int{-1}, via: []int{-1}, finite: true}
	seen := map[string]int{key(n.M0): 0}
	for i := 0; i < len(s.states); i++ {
		for t := range n.Trans {
			if !n.enabled(t, s.states[i]) {
				continue
			}
			m := n.fire(t, s.states[i])
			k := key(m)
			if _, ok := seen[k]; ok {
				continue
			}
			if len(s.states) >= max {
				s.finite = false
				return s
			}
			seen[k] = len(s.states)
			s.states = append(s.states, m)
			s.parent = append(s.parent, i)
			s.via = append(s.via, t)
		}
	}
	return s
}

// find is the first explored marking (breadth-first, so a shortest trace)
// that satisfies ok.
func (s *space) find(ok func([]int) bool) int {
	for i, m := range s.states {
		if ok(m) {
			return i
		}
	}
	return -1
}

func (s *space) trace(i int) []int {
	var out []int
	for ; s.parent[i] >= 0; i = s.parent[i] {
		out = append(out, s.via[i])
	}
	for a, b := 0, len(out)-1; a < b; a, b = a+1, b-1 {
		out[a], out[b] = out[b], out[a]
	}
	return out
}

func (n *Net) dead(m []int) bool {
	for t := range n.Trans {
		if n.enabled(t, m) {
			return false
		}
	}
	return true
}

// ---- generation ----

type invariant struct {
	y    []int
	name string // Lean def; its structural theorem is name + "_invariant"
}

type gen struct {
	n              *Net
	opt            Options
	pNames, tNames []string
	space          *space
	enumerated     bool
	basis          [][]int      // go-pflow's P-invariants, re-checked on this net
	invs           []*invariant // the ones the file uses, in order of first use
	needClosed     bool
	stmts          []stmt          // proved statements, for the Mathlib restatement
	caps           strings.Builder // theorems that the declared capacities never bind
	body           strings.Builder
}

// pInvariants is go-pflow's minimal semi-positive basis, each re-checked
// (y·C = 0 on this net) before it may be used.
func (g *gen) pInvariants(pn *petri.PetriNet) [][]int {
	exp, _ := pn.ExpandColors()
	m := reachability.Marking{}
	for name, p := range exp.Places {
		m[name] = int(p.GetTokenCount())
	}
	idx := index(g.n.Places)
	var out [][]int
	for _, inv := range reachability.NewInvariantAnalyzer(exp).FindPInvariants(m) {
		y := make([]int, len(g.n.Places))
		ok := true
		for p, c := range inv.Coefficients {
			i, found := idx[p]
			if !found {
				ok = false
				break
			}
			y[i] = c
		}
		if ok && g.n.isInvariant(y) {
			out = append(out, y)
		}
	}
	sort.Slice(out, func(i, j int) bool { return key(out[i]) < key(out[j]) })
	return out
}

// useInvariant names y in the file (once).
func (g *gen) useInvariant(y []int) *invariant {
	for _, iv := range g.invs {
		if equal(iv.y, y) {
			return iv
		}
	}
	iv := &invariant{y: y, name: fmt.Sprintf("y%d", len(g.invs))}
	g.invs = append(g.invs, iv)
	return iv
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
