package shape

import "sort"

const (
	kindPlace      = 0
	kindTransition = 1
	kindRole       = 2

	dirOut  = 0 // an edge from this vertex
	dirIn   = 1 // an edge into this vertex
	dirLoop = 2 // an edge from this vertex to itself
)

type adjEntry struct {
	u, l uint32
	d    uint8
}

func (a adjEntry) less(b adjEntry) bool {
	if a.u != b.u {
		return a.u < b.u
	}
	if a.l != b.l {
		return a.l < b.l
	}
	return a.d < b.d
}

// graph is the net as a vertex- and edge-labelled graph: places, then
// transitions, then one vertex per role class (pflow-canon graph.rs).
type graph struct {
	n      int
	vlabel []uint32
	adj    [][]adjEntry
}

type vkey struct {
	kind int
	text string
}

func graphOf(net *Net) *graph {
	np, nt := len(net.Places), len(net.Transitions)
	roleSet := map[int]bool{}
	for _, t := range net.Transitions {
		roleSet[t.Role] = true
	}
	roles := make([]int, 0, len(roleSet))
	for r := range roleSet {
		roles = append(roles, r)
	}
	sort.Ints(roles)
	roleVertex := map[int]int{}
	for i, r := range roles {
		roleVertex[r] = np + nt + i
	}
	n := np + nt + len(roles)

	keys := make([]vkey, 0, n)
	for _, p := range net.Places {
		keys = append(keys, vkey{kindPlace, "[" + numVec(p.Initial) + "," + numVec(p.Capacity) + "]"})
	}
	for _, t := range net.Transitions {
		text := "null"
		if t.Guard != nil {
			text = jsonString(*t.Guard)
		}
		keys = append(keys, vkey{kindTransition, text})
	}
	for range roles {
		keys = append(keys, vkey{kindRole, ""})
	}
	vlabel := rankKeys(keys)

	vertex := func(x Node) int {
		if x.Transition {
			return np + x.Index
		}
		return x.Index
	}
	type pair struct{ u, v int }
	pairs := map[pair][]string{}
	for _, a := range net.Arcs {
		k := pair{vertex(a.Source), vertex(a.Target)}
		inh := "0"
		if a.Inhibit {
			inh = "1"
		}
		pairs[k] = append(pairs[k], "[0,"+inh+","+numVec(a.Weight)+"]")
	}
	for _, r := range net.GuardRefs {
		k := pair{r.P, np + r.T}
		pairs[k] = append(pairs[k], "[1,"+itoa(r.K)+"]")
	}
	pk := make([]pair, 0, len(pairs))
	for k := range pairs {
		pk = append(pk, k)
	}
	sort.Slice(pk, func(i, j int) bool {
		if pk[i].u != pk[j].u {
			return pk[i].u < pk[j].u
		}
		return pk[i].v < pk[j].v
	})
	type edge struct {
		u, v int
		l    string
	}
	var edges []edge
	for _, k := range pk {
		entries := pairs[k]
		sort.Strings(entries)
		l := ""
		for i, e := range entries {
			if i > 0 {
				l += ","
			}
			l += e
		}
		edges = append(edges, edge{k.u, k.v, l})
	}
	for t, tr := range net.Transitions {
		edges = append(edges, edge{roleVertex[tr.Role], np + t, "role"})
	}
	labels := make([]string, len(edges))
	for i, e := range edges {
		labels[i] = e.l
	}
	elabel := rankStrings(labels)

	adj := make([][]adjEntry, n)
	for i, e := range edges {
		l := elabel[i]
		if e.u == e.v {
			adj[e.u] = append(adj[e.u], adjEntry{uint32(e.u), l, dirLoop})
		} else {
			adj[e.u] = append(adj[e.u], adjEntry{uint32(e.v), l, dirOut})
			adj[e.v] = append(adj[e.v], adjEntry{uint32(e.u), l, dirIn})
		}
	}
	for _, a := range adj {
		sort.Slice(a, func(i, j int) bool { return a[i].less(a[j]) })
	}
	return &graph{n: n, vlabel: vlabel, adj: adj}
}

func rankKeys(keys []vkey) []uint32 {
	d := append([]vkey(nil), keys...)
	sort.Slice(d, func(i, j int) bool {
		if d[i].kind != d[j].kind {
			return d[i].kind < d[j].kind
		}
		return d[i].text < d[j].text
	})
	index := map[vkey]uint32{}
	for _, k := range d {
		if _, ok := index[k]; !ok {
			index[k] = uint32(len(index))
		}
	}
	out := make([]uint32, len(keys))
	for i, k := range keys {
		out[i] = index[k]
	}
	return out
}

func rankStrings(keys []string) []uint32 {
	d := append([]string(nil), keys...)
	sort.Strings(d)
	index := map[string]uint32{}
	for _, k := range d {
		if _, ok := index[k]; !ok {
			index[k] = uint32(len(index))
		}
	}
	out := make([]uint32, len(keys))
	for i, k := range keys {
		out[i] = index[k]
	}
	return out
}
