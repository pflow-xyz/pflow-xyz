package leancert

import "fmt"

// capacities states the declared capacities. When none of them binds (no
// reachable marking of the uncapacitated net exceeds one, so no firing is
// ever blocked and the two reachable sets coincide), the Lean net leaves them
// out and each such fact becomes a cap_* theorem, from a P-invariant or by
// enumeration. When one binds, or neither can show it does not, the Lean net
// states them all (pflow-lean's ANet.cap, go-pflow's rule: a transition may
// not fill a place it produces into past its capacity) and the search is
// redone under that rule.
func (g *gen) capacities() {
	binds := false
	for p, c := range g.n.Caps {
		if c == 0 {
			continue
		}
		if y, k := g.placeBound(p); y != nil && k <= c {
			iv := g.useInvariant(y)
			fmt.Fprintf(&g.caps, `/-- Capacity %d of %s never binds: the P-invariant %s bounds it by %d. -/
theorem cap_%d : ∀ m, RReach net.MStep m0 m → m .%s ≤ %d := by
  intro m hm
  have h := net.reach_le_of_invariant (fun _ _ => true) Ps %s Ts hTs %s_invariant .%s
    (by decide +kernel) (by decide +kernel) (by decide +kernel) (K := %d) (by decide +kernel) hm
  omega

`, c, comment(g.n.Places[p]), iv.name, k, p, g.pNames[p], c, iv.name, iv.name, g.pNames[p], k)
			continue
		}
		if g.enumerated {
			max := 0
			for _, m := range g.space.states {
				if m[p] > max {
					max = m[p]
				}
			}
			if max <= c {
				g.needClosed = true
				fmt.Fprintf(&g.caps, `/-- Capacity %d of %s never binds (exhaustive). -/
theorem cap_%d : ∀ m, RReach X.N.MStep X.m0 m → decide (m .%s ≤ %d) = true :=
  X.forall_reach closed (by decide +kernel)

`, c, comment(g.n.Places[p]), p, g.pNames[p], c)
				continue
			}
		}
		binds = true
		break
	}
	if !binds {
		return
	}
	g.n.CapsInNet = true
	g.caps.Reset()
	g.invs = nil
	g.needClosed = false
	g.explore()
}

// placeBound is the tightest semi-positive invariant bound on place p.
func (g *gen) placeBound(p int) ([]int, int) {
	var best []int
	bestK := 0
	for _, y := range g.basis {
		if y[p] < 1 || !nonneg(y) {
			continue
		}
		k := dot(y, g.n.M0)
		if best == nil || k < bestK {
			best, bestK = y, k
		}
	}
	return best, bestK
}
