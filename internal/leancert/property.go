package leancert

import (
	"fmt"
	"sort"
	"strings"

	"github.com/pflow-xyz/go-pflow/verify"
)

// linear is c·m REL K over the net's places, REL one of <=, ==, !=.
type linear struct {
	c   []int
	rel string
	k   int
	src string // the property as the caller wrote it
}

func (l linear) holds(m []int) bool {
	v := dot(l.c, m)
	switch l.rel {
	case "<=":
		return v <= l.k
	case "==":
		return v == l.k
	default:
		return v != l.k
	}
}

// linearOf reads the linear kinds (invariant, mutual-exclusion, conserves),
// normalised: < and > become <= with an adjusted constant, >= negates.
func (g *gen) linearOf(p verify.Property) (linear, string) {
	idx := index(g.n.Places)
	c := make([]int, len(g.n.Places))
	switch p.Kind {
	case verify.KindConserves:
		for i := range c {
			c[i] = 1
		}
		return linear{c: c, rel: "==", k: sum(g.n.M0), src: "the total token count is constant"}, ""
	case verify.KindMutualExclusion:
		if len(p.Places) == 0 {
			return linear{}, "mutual-exclusion needs places"
		}
		bound := p.Bound
		if bound == 0 {
			bound = 1
		}
		for _, pl := range p.Places {
			i, ok := idx[pl]
			if !ok {
				return linear{}, fmt.Sprintf("place %q is not in the net", pl)
			}
			c[i]++
		}
		return linear{c: c, rel: "<=", k: bound,
			src: fmt.Sprintf("at most %d of %s hold a token", bound, strings.Join(p.Places, ", "))}, ""
	}
	e, err := verify.ParseExpr(p.Expr)
	if err != nil {
		return linear{}, fmt.Sprintf("expr: %v", err)
	}
	for _, pl := range e.Places() {
		i, ok := idx[pl]
		if !ok {
			return linear{}, fmt.Sprintf("place %q is not in the net", pl)
		}
		c[i] = e.Coeffs[pl]
	}
	l := linear{c: c, rel: string(e.Rel), k: e.Constant, src: p.Expr}
	switch e.Rel {
	case verify.RelLt:
		l.rel, l.k = "<=", e.Constant-1
	case verify.RelGt:
		l.rel, l.k = ">=", e.Constant+1
	}
	if l.rel == ">=" {
		neg := make([]int, len(c))
		for i := range c {
			neg[i] = -c[i]
		}
		l.c, l.rel, l.k = neg, "<=", -l.k
	}
	return l, ""
}

func sum(m []int) int {
	s := 0
	for _, v := range m {
		s += v
	}
	return s
}

// property certifies one property, appending its Lean to the body.
func (g *gen) property(i int, p verify.Property, engine string) PropResult {
	r := PropResult{Index: i, Property: p, Engine: engine, Status: Unknown}
	name := fmt.Sprintf("prop%d", i)
	unknown := func(note string) PropResult { r.Note = note; return r }

	switch p.Kind {
	case verify.KindInvariant, verify.KindMutualExclusion, verify.KindConserves:
		l, bad := g.linearOf(p)
		if bad != "" {
			return unknown(bad)
		}
		switch engine {
		case string(verify.Proved):
			if g.linearByInvariant(&r, name, l) || g.exhaustive(&r, name, l.src, g.linearTest(l), func(m []int) bool { return l.holds(m) }) {
				return r
			}
			return unknown(g.whyNoEnumeration("no P-invariant certifies it"))
		case string(verify.Refuted):
			if g.witness(&r, name, "violates "+l.src, "!"+g.linearTest(l), func(m []int) bool { return !l.holds(m) }) {
				return r
			}
			return unknown("no violating marking within the search bound")
		}
	case verify.KindBounded:
		switch engine {
		case string(verify.Proved):
			if g.boundedByInvariants(&r, name) {
				return r
			}
			if g.space.finite {
				k := 0
				for _, m := range g.space.states {
					for _, v := range m {
						if v > k {
							k = v
						}
					}
				}
				test := fmt.Sprintf("Ps.all fun p => decide (m p ≤ %d)", k)
				if g.exhaustive(&r, name, fmt.Sprintf("every place holds at most %d tokens", k), test, func([]int) bool { return true }) {
					return r
				}
			}
			return unknown(g.whyNoEnumeration("not every place is covered by a P-invariant"))
		case string(verify.Refuted):
			return unknown("unboundedness has no finite firing-sequence witness; no Lean")
		}
	case verify.KindDeadlockFree:
		switch engine {
		case string(verify.Proved):
			if !g.enumerated {
				return unknown(g.whyNoEnumeration(""))
			}
			if g.space.find(g.n.dead) >= 0 {
				return unknown("a reachable marking enables nothing (pflow counts an empty one as finished; the Lean statement does not)")
			}
			g.needClosed = true
			g.emit(fmt.Sprintf(`/-- %s: no reachable marking is a deadlock (exhaustive). -/
theorem %s : ∀ m, RReach X.N.MStep X.m0 m → ∃ t, X.N.Enabled t m :=
  X.deadlock_free closed (by decide +kernel)
`, name, name))
			r.Status, r.Certificate, r.Theorem = Proved, CertExhaustive, name
			r.Statement = "every reachable marking enables some transition"
			g.record(name, "∃ t, X.N.Enabled t m", false)
			return r
		case string(verify.Refuted):
			i := g.space.find(func(m []int) bool { return g.n.dead(m) && sum(m) > 0 })
			if i < 0 {
				return unknown("no deadlock within the search bound")
			}
			tr := g.space.trace(i)
			g.emit(fmt.Sprintf(`/-- %s: a reachable deadlock, as data (trace and marking). -/
def %s_witness : X.Witness X.deadlockedB := .ofCheck %s (by decide +kernel)

theorem %s : ∃ m, RReach X.N.MStep X.m0 m ∧ ∀ t, ¬ X.N.Enabled t m :=
  let w := %s_witness.deadlock
  ⟨w.1, w.2⟩
`, name, name, g.traceLean(tr), name, name))
			g.witnessResult(&r, name, i, "a reachable marking enables no transition")
			g.record(name, "∀ t, ¬ X.N.Enabled t m", true)
			return r
		}
	case verify.KindReachable, verify.KindUnreachable:
		test, match, bad := g.target(p.Target)
		if bad != "" {
			return unknown(bad)
		}
		holds := (p.Kind == verify.KindReachable) == (engine == string(verify.Proved))
		if engine != string(verify.Proved) && engine != string(verify.Refuted) {
			break
		}
		if holds { // a matching marking is reachable: a witness
			if g.witness(&r, name, "reaches the target", test, match) {
				if p.Kind == verify.KindUnreachable {
					r.Status = Refuted
				} else {
					r.Status = Proved
				}
				return r
			}
			return unknown("no matching marking within the search bound")
		}
		if g.exhaustive(&r, name, "no reachable marking matches the target", "!"+test, func(m []int) bool { return !match(m) }) {
			if p.Kind == verify.KindReachable {
				r.Status = Refuted
			}
			return r
		}
		return unknown(g.whyNoEnumeration(""))
	case verify.KindLive, verify.KindL4Live, verify.KindTerminating:
		return unknown("no Lean certificate for " + string(p.Kind) + " yet")
	}
	return unknown("the engine did not decide it")
}

func (g *gen) whyNoEnumeration(prefix string) string {
	var why string
	switch {
	case !g.space.finite:
		why = fmt.Sprintf("the reachable state space exceeds %d markings, so the kernel cannot enumerate it", g.opt.MaxStates)
	case !g.enumerated:
		why = fmt.Sprintf("the reachable state space (%d markings × %d places) is larger than the kernel enumerates (%d markings, states²×places ≤ %d)",
			len(g.space.states), len(g.n.Places), g.opt.ExhaustiveMaxStates, g.opt.ExhaustiveBudget)
	default:
		why = "the enumeration disagrees with the engine"
	}
	if prefix != "" {
		return prefix + "; " + why
	}
	return why
}

// linearByInvariant: == needs c itself to be an invariant; <= needs one
// that dominates c with y·m0 ≤ K (c itself first, then go-pflow's basis).
func (g *gen) linearByInvariant(r *PropResult, name string, l linear) bool {
	if l.rel == "!=" {
		return false
	}
	cands := [][]int{}
	if g.n.isInvariant(l.c) {
		cands = append(cands, l.c)
	}
	if l.rel == "<=" {
		cands = append(cands, g.basis...)
	}
	for _, y := range cands {
		v := dot(y, g.n.M0)
		if l.rel == "==" && v != l.k {
			continue
		}
		if l.rel == "<=" && (v > l.k || !dominates(y, l.c)) {
			continue
		}
		iv := g.useInvariant(y)
		if l.rel == "==" {
			g.emit(fmt.Sprintf(`/-- %s (%s): y·m = %d on every reachable marking, y the P-invariant %s. -/
theorem %s : ∀ m, RReach net.MStep m0 m → net.wsum Ps %s m = %d :=
  fun _ hm => (net.wsum_reach (fun _ _ => true) Ps %s Ts hTs %s_invariant hm).trans (by decide +kernel)
`, name, comment(l.src), l.k, iv.name, name, iv.name, l.k, iv.name, iv.name))
			g.record(name, fmt.Sprintf("net.wsum Ps %s m = %d", iv.name, l.k), false)
		} else {
			cname := name + "_c"
			g.emit(g.coeffDef(cname, l.c, "the property's coefficients"))
			g.emit(fmt.Sprintf(`/-- %s (%s): c·m ≤ %d on every reachable marking, from the P-invariant %s ≥ c. -/
theorem %s : ∀ m, RReach net.MStep m0 m → net.wsum Ps %s m ≤ %d :=
  fun _ hm => net.reach_wsum_le (fun _ _ => true) Ps %s %s Ts hTs %s_invariant
    (by decide +kernel) (by decide +kernel) hm
`, name, comment(l.src), l.k, iv.name, name, cname, l.k, iv.name, cname, iv.name))
			g.record(name, fmt.Sprintf("net.wsum Ps %s m ≤ %d", cname, l.k), false)
		}
		r.Status, r.Certificate, r.Theorem = Proved, CertInvariant, name
		r.Statement = fmt.Sprintf("on every reachable marking, %s %s %d (P-invariant %s)", g.linearText(l.c), l.rel, l.k, g.linearText(y))
		return true
	}
	return false
}

func dominates(y, c []int) bool {
	for i := range y {
		if c[i] > y[i] {
			return false
		}
	}
	return true
}

// boundedByInvariants bounds every place by a semi-positive invariant, or,
// when the Lean net states capacities, by the place's capacity
// (ANet.reach_le_cap).
func (g *gen) boundedByInvariants(r *PropResult, name string) bool {
	type cover struct {
		y []int // nil: the capacity
		k int
	}
	covers := make([]cover, len(g.n.Places))
	for p := range g.n.Places {
		best := -1
		for _, y := range g.basis {
			if y[p] < 1 || !nonneg(y) {
				continue
			}
			k := dot(y, g.n.M0)
			if best < 0 || k < covers[p].k {
				covers[p], best = cover{y, k}, 0
			}
		}
		if c := g.n.Caps[p]; g.n.CapsInNet && c > 0 && g.n.M0[p] <= c && (best < 0 || c < covers[p].k) {
			covers[p], best = cover{nil, c}, 0
		}
		if best < 0 {
			return false
		}
	}
	var parts, conj []string
	for p := range g.n.Places {
		pn := fmt.Sprintf("%s_%d", name, p)
		conj = append(conj, fmt.Sprintf("m .%s ≤ %d", g.pNames[p], covers[p].k))
		if covers[p].y == nil {
			parts = append(parts, fmt.Sprintf(`theorem %s : ∀ m, RReach net.MStep m0 m → m .%s ≤ %d :=
  fun _ hm => net.reach_le_cap (fun _ _ => true) .%s (by decide +kernel) (by decide +kernel) hm
`, pn, g.pNames[p], covers[p].k, g.pNames[p]))
			continue
		}
		iv := g.useInvariant(covers[p].y)
		parts = append(parts, fmt.Sprintf(`theorem %s : ∀ m, RReach net.MStep m0 m → m .%s ≤ %d := by
  intro m hm
  have h := net.reach_le_of_invariant (fun _ _ => true) Ps %s Ts hTs %s_invariant .%s
    (by decide +kernel) (by decide +kernel) (by decide +kernel) (K := %d) (by decide +kernel) hm
  omega
`, pn, g.pNames[p], covers[p].k, iv.name, iv.name, g.pNames[p], covers[p].k))
	}
	args := make([]string, len(g.n.Places))
	for p := range args {
		args[p] = fmt.Sprintf("%s_%d m hm", name, p)
	}
	g.emit(fmt.Sprintf("/-- %s (bounded): each place is bounded by a semi-positive P-invariant%s. -/\n", name, map[bool]string{true: " or its capacity", false: ""}[g.n.CapsInNet]) +
		strings.Join(parts, "\n") + fmt.Sprintf("\ntheorem %s : ∀ m, RReach net.MStep m0 m →\n    %s :=\n  fun m hm => %s\n",
		name, strings.Join(conj, " ∧ "), anonCtor(args)))
	g.record(name, strings.Join(conj, " ∧ "), false)
	r.Status, r.Certificate, r.Theorem = Proved, CertInvariant, name
	r.Statement = "every place is bounded on every reachable marking (" + strings.Join(conj, ", ") + ")"
	r.Statement = strings.ReplaceAll(r.Statement, "m .", "")
	return true
}

func anonCtor(args []string) string {
	if len(args) == 1 {
		return args[0]
	}
	return "⟨" + strings.Join(args, ", ") + "⟩"
}

func nonneg(y []int) bool {
	for _, v := range y {
		if v < 0 {
			return false
		}
	}
	return true
}

// exhaustive emits ∀ reachable m, test m = true, when the kernel may
// enumerate and the Go search agrees the test holds everywhere.
func (g *gen) exhaustive(r *PropResult, name, what, test string, ok func([]int) bool) bool {
	if !g.enumerated {
		return false
	}
	for _, m := range g.space.states {
		if !ok(m) {
			return false
		}
	}
	g.needClosed = true
	g.emit(fmt.Sprintf(`/-- %s: %s (exhaustive over the %d reachable markings). -/
def %s_test (m : net.Marking) : Bool := %s

theorem %s : ∀ m, RReach X.N.MStep X.m0 m → %s_test m = true :=
  X.forall_reach closed (by decide +kernel)
`, name, comment(what), len(g.space.states), name, test, name, name))
	g.record(name, name+"_test m = true", false)
	r.Status, r.Certificate, r.Theorem = Proved, CertExhaustive, name
	r.Statement = "on every reachable marking: " + what
	return true
}

// witness emits a firing sequence to a marking passing test, as data.
func (g *gen) witness(r *PropResult, name, what, test string, ok func([]int) bool) bool {
	i := g.space.find(ok)
	if i < 0 {
		return false
	}
	tr := g.space.trace(i)
	g.emit(fmt.Sprintf(`/-- %s: a firing sequence whose marking %s; the trace and marking are data. -/
def %s_test (m : net.Marking) : Bool := %s

def %s_witness : X.Witness %s_test := .ofCheck %s (by decide +kernel)

theorem %s : ∃ m, RReach X.N.MStep X.m0 m ∧ %s_test m = true := %s_witness.exists
`, name, comment(what), name, test, name, name, g.traceLean(tr), name, name, name))
	g.record(name, name+"_test m = true", true)
	g.witnessResult(r, name, i, "a reachable marking "+what)
	r.Status = Refuted
	return true
}

func (g *gen) witnessResult(r *PropResult, name string, i int, what string) {
	r.Status, r.Certificate, r.Theorem = Refuted, CertWitness, name
	r.Statement = what
	r.Trace = []string{}
	for _, t := range g.space.trace(i) {
		r.Trace = append(r.Trace, g.n.Trans[t])
	}
	r.Marking = map[string]int{}
	for p, v := range g.space.states[i] {
		if v != 0 {
			r.Marking[g.n.Places[p]] = v
		}
	}
}

func (g *gen) target(t map[string]int) (string, func([]int) bool, string) {
	if len(t) == 0 {
		return "", nil, "the property needs a target marking"
	}
	idx := index(g.n.Places)
	keys := make([]string, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	type want struct{ p, v int }
	var ws []want
	for _, k := range keys {
		p, ok := idx[k]
		if !ok {
			return "", nil, fmt.Sprintf("target place %q is not in the net", k)
		}
		if t[k] < 0 {
			return "", nil, fmt.Sprintf("target %s: a count ≥ 0", k)
		}
		parts = append(parts, fmt.Sprintf("decide (m .%s = %d)", g.pNames[p], t[k]))
		ws = append(ws, want{p, t[k]})
	}
	match := func(m []int) bool {
		for _, w := range ws {
			if m[w.p] != w.v {
				return false
			}
		}
		return true
	}
	return "(" + strings.Join(parts, " && ") + ")", match, ""
}

func (g *gen) linearTest(l linear) string {
	rel := map[string]string{"<=": "≤", "==": "=", "!=": "≠"}[l.rel]
	return fmt.Sprintf("decide (net.wsum Ps %s m %s %d)", g.inlineCoeff(l.c), rel, l.k)
}

// inlineCoeff writes c as a lambda over places, for a Bool test.
func (g *gen) inlineCoeff(c []int) string {
	var arms []string
	for p, v := range c {
		if v != 0 {
			arms = append(arms, fmt.Sprintf("| .%s => %d", g.pNames[p], v))
		}
	}
	if len(arms) < len(c) {
		arms = append(arms, "| _ => 0")
	}
	return "(fun p : P => match p with " + strings.Join(arms, " ") + ")"
}

func (g *gen) linearText(c []int) string {
	var b strings.Builder
	for p, v := range c {
		if v == 0 {
			continue
		}
		sign, abs := "+", v
		if v < 0 {
			sign, abs = "-", -v
		}
		switch {
		case b.Len() == 0 && sign == "-":
			b.WriteString("-")
		case b.Len() > 0:
			b.WriteString(" " + sign + " ")
		}
		if abs != 1 {
			fmt.Fprintf(&b, "%d·", abs)
		}
		b.WriteString(g.n.Places[p])
	}
	if b.Len() == 0 {
		return "0"
	}
	return b.String()
}

func (g *gen) traceLean(tr []int) string {
	parts := make([]string, len(tr))
	for i, t := range tr {
		parts[i] = "." + g.tNames[t]
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// comment keeps caller text from closing a Lean comment.
func comment(s string) string {
	s = strings.ReplaceAll(s, "-/", "- /")
	s = strings.ReplaceAll(s, "/-", "/ -")
	return strings.ReplaceAll(s, "\n", " ")
}

func (g *gen) emit(s string) {
	g.body.WriteString(s)
	g.body.WriteString("\n")
}
