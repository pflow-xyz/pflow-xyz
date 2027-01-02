package shape

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// design_cid: an identity for a net as its author named it, between the
// document cid and shape_cid. It keeps ids, labels, roles, rates and colour
// names and drops the layout and every listing order, so it says whether a
// rebuilt net is the same design. A port of pflow-rs crates/pflow-canon
// src/design.rs, whose docs/design-cid.md is the specification, held to
// testdata/design-goldens.json.

// DesignVersion is the design definition's version, written into the
// canonical form as "v".
const DesignVersion = 1

// defaultToken is the one colour of a net that lists none.
const defaultToken = "https://pflow.xyz/tokens/black"

// Design is a net's canonical design text and its CID.
type Design struct {
	Design    string `json:"design"`
	DesignCID string `json:"design_cid"`
}

// DesignCID is the design_cid of a Shape A document given as JSON text.
func DesignCID(raw []byte) (string, error) {
	d, err := DesignOf(raw)
	return d.DesignCID, err
}

// DesignOf is the canonical design and design_cid of a Shape A document
// given as JSON text, or why it has none:
//
//	{"arcs":[[source,target,inhibit,[w…]],…],
//	 "places":{id:{"capacity":[…],"initial":[…],"label":text|null},…},
//	 "token":[colour,…],
//	 "transitions":{id:{"guard":text|null,"label":text|null,"rate":n,"role":name},…},
//	 "v":1}
func DesignOf(raw []byte) (Design, error) {
	doc, err := decode(raw)
	if err != nil {
		return Design{}, err
	}
	return DesignOfDoc(doc)
}

// DesignOfDoc is DesignOf for a parsed document (see FromDoc).
func DesignOfDoc(doc any) (Design, error) {
	net, err := FromDoc(doc)
	if err != nil {
		// FromDoc's refusals of a composition or plan name shape_cid.
		return Design{}, fmt.Errorf("%s", strings.ReplaceAll(err.Error(),
			"has no shape: shape_cid", "has no design: design_cid"))
	}
	// FromDoc read an object whose sections are objects of objects, and
	// numbered the nodes in sortedKeys order, which is code point order.
	obj := doc.(map[string]any)
	places, _ := section(obj, "places")
	transitions, _ := section(obj, "transitions")
	pid, tid := sortedKeys(places), sortedKeys(transitions)

	listed, err := tokens(obj["token"])
	if err != nil {
		return Design{}, err
	}
	// byName[i] is where the i-th colour by name was listed. Every vector's
	// entries move with their colour; entries past the named colours, and
	// colours that share a name, keep their order.
	byName := make([]int, len(listed))
	for i := range byName {
		byName[i] = i
	}
	sort.SliceStable(byName, func(i, j int) bool { return listed[byName[i]] < listed[byName[j]] })
	recolour := func(v []float64) []float64 {
		out := make([]float64, max(len(v), len(byName)))
		for i := range out {
			from := i
			if i < len(byName) {
				from = byName[i]
			}
			if from < len(v) {
				out[i] = v[from]
			}
		}
		return normalize(out)
	}
	token := make([]string, len(listed))
	for i, from := range byName {
		token[i] = jsonString(listed[from])
	}

	ps := make([]string, len(pid))
	for i, id := range pid {
		label, err := designLabel("place", id, places[id].(map[string]any))
		if err != nil {
			return Design{}, err
		}
		ps[i] = fmt.Sprintf(`%s:{"capacity":%s,"initial":%s,"label":%s}`, jsonString(id),
			numVec(recolour(net.Places[i].Capacity)), numVec(recolour(net.Places[i].Initial)), label)
	}
	ts := make([]string, len(tid))
	for i, id := range tid {
		t := transitions[id].(map[string]any)
		label, err := designLabel("transition", id, t)
		if err != nil {
			return Design{}, err
		}
		rate := 1.0 // a missing rate
		if v := t["rate"]; v != nil {
			var ok bool
			if rate, ok = number(v); !ok {
				return Design{}, fmt.Errorf("transition %s: rate is not a number", strconv.Quote(id))
			}
		}
		guard := "null"
		if g, _ := t["guard"].(string); strings.TrimSpace(g) != "" {
			guard = jsonString(strings.TrimSpace(g))
		}
		role, ok := t["role"].(string)
		if !ok {
			role = "default"
		}
		ts[i] = fmt.Sprintf(`%s:{"guard":%s,"label":%s,"rate":%s,"role":%s}`,
			jsonString(id), guard, label, num(rate), jsonString(role))
	}

	type arc struct {
		s, t string
		inh  int
		w    []float64
	}
	name := func(n Node) string {
		if n.Transition {
			return tid[n.Index]
		}
		return pid[n.Index]
	}
	arcs := make([]arc, len(net.Arcs))
	for i, a := range net.Arcs {
		arcs[i] = arc{s: name(a.Source), t: name(a.Target), w: recolour(a.Weight)}
		if a.Inhibit {
			arcs[i].inh = 1
		}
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
	as := make([]string, len(arcs))
	for i, a := range arcs {
		as[i] = fmt.Sprintf("[%s,%s,%d,%s]", jsonString(a.s), jsonString(a.t), a.inh, numVec(a.w))
	}

	s := fmt.Sprintf(`{"arcs":[%s],"places":{%s},"token":[%s],"transitions":{%s},"v":%d}`,
		strings.Join(as, ","), strings.Join(ps, ","), strings.Join(token, ","), strings.Join(ts, ","), DesignVersion)
	return Design{Design: s, DesignCID: CIDOf([]byte(s))}, nil
}

// designLabel is a node's label as JSON, or null when it has none or it only
// repeats the id.
func designLabel(kind, id string, node map[string]any) (string, error) {
	switch l := node["label"].(type) {
	case nil:
		return "null", nil
	case string:
		if l = strings.TrimSpace(l); l == "" || l == id {
			return "null", nil
		}
		return jsonString(l), nil
	default:
		return "", fmt.Errorf("%s %s: label is not a string", kind, strconv.Quote(id))
	}
}

// tokens is the colours as listed. Missing means one black token; an empty
// list stays empty.
func tokens(v any) ([]string, error) {
	switch a := v.(type) {
	case nil:
		return []string{defaultToken}, nil
	case []any:
		out := make([]string, len(a))
		for i, x := range a {
			s, ok := x.(string)
			if !ok {
				return nil, fmt.Errorf("token holds a non-string")
			}
			out[i] = s
		}
		return out, nil
	default:
		return nil, fmt.Errorf("token is not an array")
	}
}
