package leancert

import "fmt"

// capacities keeps a net with declared capacities only when they never bind:
// LNet has no capacities, so the Lean net is the model's net exactly when no
// reachable marking of the uncapacitated net exceeds one (then no firing is
// ever blocked, and the two reachable sets coincide). Each such fact becomes
// a theorem in the file, from a P-invariant or by enumeration; a capacity
// neither can show is refused.
func (g *gen) capacities() error {
	var why []string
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
		why = append(why, fmt.Sprintf("binding capacities (place %s has capacity %d, which the Lean model cannot show is never reached)", g.n.Places[p], c))
	}
	if len(why) > 0 {
		return &Refusal{Why: why}
	}
	return nil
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
