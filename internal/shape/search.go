package shape

import (
	"slices"
	"sort"
)

// Canonical labelling by individualisation-refinement (McKay–Piperno 2014),
// a line-by-line port of pflow-canon search.rs: equitable refinement by
// sorted (neighbour's cell, edge label, direction) signatures, the first
// smallest non-singleton cell as target, the least leaf certificate as the
// canonical ordering, and pruning by automorphisms (jump back to the common
// prefix; orbits of generators fixing the path pointwise). Iterative.

type part struct {
	order  []uint32
	cell   []uint32
	ncells int
}

func initialPart(g *graph) *part {
	order := make([]uint32, g.n)
	for i := range order {
		order[i] = uint32(i)
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if g.vlabel[a] != g.vlabel[b] {
			return g.vlabel[a] < g.vlabel[b]
		}
		return a < b
	})
	cell := make([]uint32, g.n)
	ncells := 0
	start := uint32(0)
	for i := 0; i < g.n; i++ {
		v := order[i]
		if i == 0 || g.vlabel[order[i-1]] != g.vlabel[v] {
			start = uint32(i)
			ncells++
		}
		cell[v] = start
	}
	return &part{order, cell, ncells}
}

func (p *part) clone() *part {
	return &part{slices.Clone(p.order), slices.Clone(p.cell), p.ncells}
}

func (p *part) discrete() bool { return p.ncells == len(p.order) }

func (p *part) cellEnd(start int) int {
	c := p.cell[p.order[start]]
	e := start + 1
	for e < len(p.order) && p.cell[p.order[e]] == c {
		e++
	}
	return e
}

func cmpSig(a, b []adjEntry) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			if a[i].less(b[i]) {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	}
	return 0
}

func (p *part) refine(g *graph) {
	n := g.n
	sig := make([][]adjEntry, n)
	for {
		any := false
		for i := 0; i < n; {
			e := p.cellEnd(i)
			if e-i > 1 {
				any = true
				for _, v := range p.order[i:e] {
					s := sig[v][:0]
					for _, a := range g.adj[v] {
						s = append(s, adjEntry{p.cell[a.u], a.l, a.d})
					}
					sort.Slice(s, func(x, y int) bool { return s[x].less(s[y]) })
					sig[v] = s
				}
			}
			i = e
		}
		if !any {
			return
		}
		before := p.ncells
		for i := 0; i < n; {
			e := p.cellEnd(i)
			if e-i > 1 {
				sl := p.order[i:e]
				sort.Slice(sl, func(x, y int) bool {
					c := cmpSig(sig[sl[x]], sig[sl[y]])
					if c != 0 {
						return c < 0
					}
					return sl[x] < sl[y]
				})
				start := i
				for j := i; j < e; j++ {
					v := p.order[j]
					if j > i && cmpSig(sig[p.order[j-1]], sig[v]) != 0 {
						start = j
						p.ncells++
					}
					p.cell[v] = uint32(start)
				}
			}
			i = e
		}
		if p.ncells == before {
			return
		}
	}
}

func (p *part) individualize(v uint32) {
	s := int(p.cell[v])
	e := p.cellEnd(s)
	if e-s == 1 {
		return
	}
	at := s
	for p.order[at] != v {
		at++
	}
	p.order[s], p.order[at] = p.order[at], p.order[s]
	for i := s + 1; i < e; i++ {
		p.cell[p.order[i]] = uint32(s + 1)
	}
	p.cell[v] = uint32(s)
	p.ncells++
}

func (p *part) target() []uint32 {
	bs, bsize := -1, 0
	for i := 0; i < len(p.order); {
		e := p.cellEnd(i)
		size := e - i
		if size > 1 && (bs < 0 || size < bsize) {
			bs, bsize = i, size
		}
		i = e
	}
	c := slices.Clone(p.order[bs : bs+bsize])
	slices.Sort(c)
	return c
}

type triple struct{ i, j, l uint32 }

func certificate(g *graph, order []uint32) []uint32 {
	pos := make([]uint32, g.n)
	for i, v := range order {
		pos[v] = uint32(i)
	}
	var edges []triple
	for i, v := range order {
		for _, a := range g.adj[v] {
			if a.d != dirIn {
				edges = append(edges, triple{uint32(i), pos[a.u], a.l})
			}
		}
	}
	sort.Slice(edges, func(x, y int) bool {
		a, b := edges[x], edges[y]
		if a.i != b.i {
			return a.i < b.i
		}
		if a.j != b.j {
			return a.j < b.j
		}
		return a.l < b.l
	})
	out := make([]uint32, 0, 3*len(edges))
	for _, e := range edges {
		out = append(out, e.i, e.j, e.l)
	}
	return out
}

type leaf struct {
	path, order, cert []uint32
}

type frame struct {
	part        *part
	cands       []uint32
	next        int
	explored    []uint32
	orbitsValid bool
	orbitsGens  int
	orbits      []uint32
}

func find(parent []uint32, x uint32) uint32 {
	for parent[x] != x {
		p := parent[x]
		parent[x] = parent[p]
		x = p
	}
	return x
}

func orbits(n int, gens [][]uint32, path []uint32) []uint32 {
	parent := make([]uint32, n)
	for i := range parent {
		parent[i] = uint32(i)
	}
	for _, g := range gens {
		fixes := true
		for _, v := range path {
			if g[v] != v {
				fixes = false
				break
			}
		}
		if !fixes {
			continue
		}
		for v := uint32(0); v < uint32(n); v++ {
			a, b := find(parent, v), find(parent, g[v])
			if a != b {
				parent[max(a, b)] = min(a, b)
			}
		}
	}
	for v := uint32(0); v < uint32(n); v++ {
		parent[v] = find(parent, v)
	}
	return parent
}

func commonPrefix(a, b []uint32) int {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return i
}

func perm(from, to []uint32) []uint32 {
	g := make([]uint32, len(from))
	for i, a := range from {
		g[a] = to[i]
	}
	return g
}

// Stats are a canonical labelling's search statistics.
type Stats struct {
	Vertices, Leaves, Nodes, Generators int
}

func canonicalOrder(g *graph) ([]uint32, Stats) {
	st := Stats{Vertices: g.n}
	root := initialPart(g)
	root.refine(g)
	st.Nodes = 1
	if root.discrete() {
		st.Leaves = 1
		return root.order, st
	}
	stack := []*frame{{part: root, cands: root.target()}}
	var path []uint32
	var first, best *leaf
	var gens [][]uint32

	for len(stack) > 0 {
		depth := len(stack) - 1
		f := stack[depth]
		chosen, ok := uint32(0), false
		for f.next < len(f.cands) {
			w := f.cands[f.next]
			f.next++
			if len(f.explored) > 0 && len(gens) > 0 {
				if !f.orbitsValid || f.orbitsGens != len(gens) {
					f.orbits = orbits(g.n, gens, path[:depth])
					f.orbitsValid, f.orbitsGens = true, len(gens)
				}
				skip := false
				for _, x := range f.explored {
					if f.orbits[x] == f.orbits[w] {
						skip = true
						break
					}
				}
				if skip {
					continue
				}
			}
			f.explored = append(f.explored, w)
			chosen, ok = w, true
			break
		}
		if !ok {
			stack = stack[:depth]
			if len(path) > 0 {
				path = path[:len(path)-1]
			}
			continue
		}

		child := f.part.clone()
		child.individualize(chosen)
		child.refine(g)
		st.Nodes++
		path = append(path, chosen)
		if !child.discrete() {
			stack = append(stack, &frame{part: child, cands: child.target()})
			continue
		}

		st.Leaves++
		lf := &leaf{path: slices.Clone(path), order: child.order, cert: certificate(g, child.order)}
		path = path[:len(path)-1]
		if first == nil {
			first, best = lf, lf
			continue
		}
		jump := -1
		if slices.Equal(lf.cert, first.cert) {
			gens = append(gens, perm(first.order, lf.order))
			jump = commonPrefix(lf.path, first.path)
		} else {
			switch c := slices.Compare(lf.cert, best.cert); {
			case c < 0:
				best = lf
			case c == 0:
				gens = append(gens, perm(best.order, lf.order))
				jump = commonPrefix(lf.path, best.path)
			}
		}
		if jump >= 0 {
			stack = stack[:jump+1]
			path = path[:jump]
		}
	}
	st.Generators = len(gens)
	return best.order, st
}
