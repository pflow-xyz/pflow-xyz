package shape

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// jsonString is a JSON string literal escaped as canonical JSON text
// (docs/model-identity.md): only ", \ and controls below 0x20.
func jsonString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range s {
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 {
				fmt.Fprintf(&b, `\u%04x`, c)
			} else {
				b.WriteRune(c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// num is the shortest decimal that reads back as x, without an exponent.
func num(x float64) string {
	if x == 0 {
		x = 0
	}
	return strconv.FormatFloat(x, 'f', -1, 64)
}

func numVec(v []float64) string {
	parts := make([]string, len(v))
	for i, x := range v {
		parts[i] = num(x)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func itoa(i int) string { return strconv.Itoa(i) }

func cmpVec(a, b []float64) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return len(a) - len(b)
}

// CIDOf is the CIDv1 of b: dag-json codec, sha2-256 multihash, base58btc
// with the z prefix, the document cid's encoding.
func CIDOf(b []byte) string {
	h := sha256.Sum256(b)
	raw := append([]byte{0x01, 0xa9, 0x02, 0x12, 0x20}, h[:]...)
	return "z" + base58(raw)
}

func base58(b []byte) string {
	const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	var digits []byte // least significant first
	for _, x := range b {
		carry := uint32(x)
		for i := range digits {
			carry += uint32(digits[i]) << 8
			digits[i] = byte(carry % 58)
			carry /= 58
		}
		for carry > 0 {
			digits = append(digits, byte(carry%58))
			carry /= 58
		}
	}
	var s strings.Builder
	for _, x := range b {
		if x != 0 {
			break
		}
		s.WriteByte('1')
	}
	for i := len(digits) - 1; i >= 0; i-- {
		s.WriteByte(alphabet[digits[i]])
	}
	return s.String()
}

// CanonicalOrder is the canonical ordering of the shape graph's vertices
// (places 0..P, transitions P..P+T, then role vertices), with the search's
// statistics.
func (n *Net) CanonicalOrder() ([]uint32, Stats) { return canonicalOrder(graphOf(n)) }

// CanonicalJSON writes the shape under a canonical ordering:
//
//	{"arcs":[[s,t,inhibit,[w…]],…],"guardRefs":[[t,k,p],…],
//	 "places":[[[initial…],[capacity…]],…],"roles":[[t,…],…],
//	 "transitions":[guard|null,…],"v":1}
func (n *Net) CanonicalJSON(order []uint32) string {
	np, nt := len(n.Places), len(n.Transitions)
	pos := make([]int, np+nt)
	for i, v := range order {
		if int(v) < np+nt {
			pos[v] = i
		}
	}
	node := func(x Node) int {
		if x.Transition {
			return pos[np+x.Index]
		}
		return pos[x.Index]
	}
	places := make([]string, np)
	for p, pl := range n.Places {
		places[pos[p]] = "[" + numVec(pl.Initial) + "," + numVec(pl.Capacity) + "]"
	}
	transitions := make([]string, nt)
	for t, tr := range n.Transitions {
		s := "null"
		if tr.Guard != nil {
			s = jsonString(*tr.Guard)
		}
		transitions[pos[np+t]-np] = s
	}
	type arc struct {
		s, t, inh int
		w         []float64
	}
	arcs := make([]arc, len(n.Arcs))
	for i, a := range n.Arcs {
		inh := 0
		if a.Inhibit {
			inh = 1
		}
		arcs[i] = arc{node(a.Source), node(a.Target), inh, a.Weight}
	}
	sort.SliceStable(arcs, func(i, j int) bool {
		a, b := arcs[i], arcs[j]
		if a.s != b.s {
			return a.s < b.s
		}
		if a.t != b.t {
			return a.t < b.t
		}
		if a.inh != b.inh {
			return a.inh < b.inh
		}
		return cmpVec(a.w, b.w) < 0
	})
	arcStr := make([]string, len(arcs))
	for i, a := range arcs {
		arcStr[i] = fmt.Sprintf("[%d,%d,%d,%s]", a.s, a.t, a.inh, numVec(a.w))
	}
	refs := make([][3]int, len(n.GuardRefs))
	for i, r := range n.GuardRefs {
		refs[i] = [3]int{pos[np+r.T], r.K, pos[r.P]}
	}
	slices.SortFunc(refs, func(a, b [3]int) int { return slices.Compare(a[:], b[:]) })
	refStr := make([]string, len(refs))
	for i, r := range refs {
		refStr[i] = fmt.Sprintf("[%d,%d,%d]", r[0], r[1], r[2])
	}
	classes := map[int][]int{}
	for t, tr := range n.Transitions {
		classes[tr.Role] = append(classes[tr.Role], pos[np+t])
	}
	var roles [][]int
	for _, c := range classes {
		slices.Sort(c)
		roles = append(roles, c)
	}
	slices.SortFunc(roles, slices.Compare[[]int])
	roleStr := make([]string, len(roles))
	for i, c := range roles {
		parts := make([]string, len(c))
		for j, t := range c {
			parts[j] = itoa(t)
		}
		roleStr[i] = "[" + strings.Join(parts, ",") + "]"
	}
	return fmt.Sprintf(`{"arcs":[%s],"guardRefs":[%s],"places":[%s],"roles":[%s],"transitions":[%s],"v":%d}`,
		strings.Join(arcStr, ","), strings.Join(refStr, ","), strings.Join(places, ","),
		strings.Join(roleStr, ","), strings.Join(transitions, ","), Version)
}

// Canonical is this net's canonical shape text and shape_cid.
func (n *Net) Canonical() Canonical {
	order, _ := n.CanonicalOrder()
	s := n.CanonicalJSON(order)
	return Canonical{Shape: s, ShapeCID: CIDOf([]byte(s))}
}

// Of is the canonical shape and shape_cid of a Shape A document given as
// JSON text, or why it has none.
func Of(raw []byte) (Canonical, error) {
	n, err := FromJSON(raw)
	if err != nil {
		return Canonical{}, err
	}
	return n.Canonical(), nil
}

// CID is the shape_cid of a Shape A document given as JSON text.
func CID(raw []byte) (string, error) {
	c, err := Of(raw)
	return c.ShapeCID, err
}
