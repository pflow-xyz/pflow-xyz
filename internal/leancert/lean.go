package leancert

import (
	"fmt"
	"strings"
)

// coeffDef writes a place-indexed integer vector as a Lean function.
func (g *gen) coeffDef(name string, c []int, doc string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "/-- %s -/\ndef %s : P → Int\n", comment(doc), name)
	nz := 0
	for p, v := range c {
		if v != 0 {
			fmt.Fprintf(&b, "  | .%s => %d\n", g.pNames[p], v)
			nz++
		}
	}
	if nz < len(c) {
		b.WriteString("  | _ => 0\n")
	}
	return b.String()
}

// file assembles the certificate: header, the net, the invariants it uses,
// the closure check when an exhaustive theorem needs it, then the properties.
func (g *gen) file() string {
	n := g.n
	var b strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&b, format, a...) }
	b.WriteString(g.header())
	title := n.Name
	if title == "" {
		title = "a pflow.xyz net"
	}
	w("/-!\n# Certificate for %s\n\n", comment(title))
	if n.ID != "" {
		w("Model `@id`: `%s`.\n", comment(n.ID))
	}
	w("The net below is the specification, defined from the model: places `P`,\n")
	w("transitions `T` (each its own label), arc weights `pre`/`post`, initial\n")
	w("marking `m0`. Each property is a theorem about every reachable marking\n")
	w("(`RReach net.MStep m0`), or a firing sequence kept as data (`X.Witness`).\n")
	for p, c := range n.Caps {
		if c != 0 {
			w("The model declares capacities; `LNet` has none, so the `cap_*` theorems\n")
			w("show no reachable marking reaches one (place %s: %d first).\n", comment(n.Places[p]), c)
			break
		}
	}
	w("-/\n\n")

	ctor := func(kind string, names, ids []string) {
		w("inductive %s where\n", kind)
		for i, nm := range names {
			if nm != ids[i] {
				w("  /-- `%s` -/\n", comment(ids[i]))
			}
			w("  | %s\n", nm)
		}
		w("  deriving DecidableEq, Repr\n\n")
	}
	ctor("P", g.pNames, n.Places)
	if len(n.Trans) == 0 {
		w("inductive T where\n  deriving DecidableEq, Repr\n\n")
	} else {
		ctor("T", g.tNames, n.Trans)
	}
	for _, side := range []struct {
		name string
		m    [][]int
		doc  string
	}{{"pre", n.Pre, "input arc weights"}, {"post", n.Post, "output arc weights"}} {
		w("/-- %s -/\ndef %s : T → P → Nat", side.doc, side.name)
		if len(n.Trans) == 0 {
			w(" := fun t => nomatch t\n\n")
			continue
		}
		w("\n")
		nz := 0
		for t := range n.Trans {
			for p := range n.Places {
				if v := side.m[t][p]; v != 0 {
					w("  | .%s, .%s => %d\n", g.tNames[t], g.pNames[p], v)
					nz++
				}
			}
		}
		if nz < len(n.Trans)*len(n.Places) {
			w("  | _, _ => 0\n")
		}
		w("\n")
	}
	w("abbrev net : LNet T := ⟨P, T, pre, post, id⟩\n\n")
	list := func(names []string) string {
		parts := make([]string, len(names))
		for i, nm := range names {
			parts[i] = "." + nm
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	w("def Ps : List P := %s\n", list(g.pNames))
	w("def Ts : List T := %s\n\n", list(g.tNames))
	w("theorem hPs : ∀ p, p ∈ Ps := by intro p; cases p <;> decide\n")
	if len(n.Trans) == 0 {
		w("theorem hTs : ∀ t, t ∈ Ts := by intro t; cases t\n\n")
	} else {
		w("theorem hTs : ∀ t, t ∈ Ts := by intro t; cases t <;> decide\n\n")
	}
	w("/-- The initial marking. -/\ndef m0 : P → Nat\n")
	nz := 0
	for p, v := range n.M0 {
		if v != 0 {
			w("  | .%s => %d\n", g.pNames[p], v)
			nz++
		}
	}
	if nz < len(n.M0) {
		w("  | _ => 0\n")
	}
	fuel := 1
	if g.space.finite {
		fuel = len(g.space.states) + 1
	}
	w("\n/-- The net as a finite presented net; fuel %d bounds the kernel's search. -/\n", fuel)
	w("abbrev X : FinNet T := ⟨net, Ps, Ts, hPs, hTs, m0, %d⟩\n\n", fuel)

	for _, iv := range g.invs {
		b.WriteString(g.coeffDef(iv.name, iv.y, fmt.Sprintf("P-invariant: %s = %d", g.linearText(iv.y), dot(iv.y, n.M0))))
		w("\n/-- `%s·C = 0`, checked by the kernel. -/\n", iv.name)
		w("theorem %s_invariant : IsInvariant Ps (net.toNet Ts) %s :=\n  isInvariant_of_invB (by decide +kernel)\n\n", iv.name, iv.name)
	}
	if g.needClosed {
		w("/-- The %d explored markings are closed under firing: they are the reachable set. -/\n", len(g.space.states))
		w("theorem closed : X.closed = true := by decide +kernel\n\n")
	}
	b.WriteString(g.caps.String())
	b.WriteString(g.body.String())
	b.WriteString(g.mathlibSection())
	w("end PflowCert\n")
	return b.String()
}
