package main

// pflow_rewrite: a net's read and inhibitor arcs rewritten into ordinary
// place/transition arcs, for tools and backends that read nothing else, and
// the rewrite checked. go-pflow's rewrite package does the work (pflow-rs's
// pflow-rewrite is its port and writes the same net, by CID); this file only
// registers it, as thinly as the other net tools: the same net argument, the
// same state budget, the same result limit.

import (
	"errors"
	"fmt"
	"maps"
	"net/http"

	"github.com/pflow-xyz/go-pflow/composite"
	"github.com/pflow-xyz/go-pflow/rewrite"
)

func init() {
	mcpAnnotations["pflow_rewrite"] = mcpAnnotation{"Remove read and inhibitor arcs from a net", true, false, true}
}

func rewriteTools() []mcpTool {
	return []mcpTool{{
		Name: "pflow_rewrite",
		Description: "Rewrite a net's read and inhibitor arcs into ordinary place/transition arcs, for a tool or backend that reads nothing else, and check the rewrite (go-pflow rewrite; deterministic, no model calls). " +
			"A read arc (a transition-to-place arc with inhibitTransition: t needs m(p) ≥ w and moves nothing) becomes a loop: t takes max(pre, w) from p and gives back what it did not consume, so it fires in the same markings with the same effect. That holds under interleaving semantics (one transition at a time, as every pflow engine fires), not under step semantics: two readers of one place no longer fire in one step. " +
			"An inhibitor (a place-to-transition arc with inhibitTransition: t needs m(p) < w) on a place with a bound k becomes a read of a complement place <p>__bar, which starts at k − m0(p) and mirrors every transition's effect on p (p + p__bar = k is a P-invariant), with weight k − w + 1, and then a loop. The bound is the place's capacity, else the tightest semi-positive P-invariant covering it (pflow_invariants lists them). An inhibitor whose weight is above the bound can never block and is dropped. " +
			"An inhibitor on a place with neither is refused (ok: false, unbounded_place): a zero test on an unbounded place cannot be written with ordinary arcs. " +
			"Returns {net, cid, original_cid, mapping, report, check}: net is the rewritten net in pflow.xyz JSON-LD (ordinary arcs only; labels, rates and layout kept; the arcs rewritten in transition order), the one to pass to a tool that refuses read or inhibitor arcs, such as pflow_lean (its other limits still apply), or to pflow_export; mapping takes each place and transition back to the original (a complement to the place it complements, with its bound); report lists every read and inhibitor arc rewritten and every bound and where it came from. " +
			"check is go-pflow's CheckRewrite: both reachability graphs built and compared edge for edge under the projection onto the original places. Its verdict is bisimilar (the projection matches every state and every labelled edge: the rewrite holds), differ (with a counterexample whose path fires in both nets to where they part) or inconclusive (a search stopped at max_states, default 2000, at most 20000: raise it). Only bisimilar says the rewrite holds. " +
			"A net with neither kind of arc comes back unchanged. Single-colour nets with whole-number weights, markings and capacities only. pflow-rs's pflow-rewrite writes the same net, with the same cid.",
		InputSchema: obj(map[string]any{
			"net":        netArg,
			"max_states": maxStArg,
		}, "net"),
		run: mcpRewrite,
	}}
}

// rewriteUnboundedNext is what to do about an inhibitor on an unbounded place.
const rewriteUnboundedNext = "Give the place a capacity (pflow_edit set_place) if the system never holds more than that, or find what bounds it: pflow_invariants lists the net's conservation laws, and a place none covers can grow without limit (pflow_reachability says whether it does)."

// zeroWeightsAsOne is doc with every lone arc weight of 0 written as the 1 it
// means in a one-colour net (docs/net-schema.md), and whether there was one.
// go-pflow v0.37.0's rewrite package still takes the 0 as written, so an
// inhibitor of weight 0, which blocks at one token, came out dropped. A
// coloured net, where a 0 means something else, is refused by rewrite anyway.
func zeroWeightsAsOne(doc map[string]any) (map[string]any, bool) {
	zero := func(v any) bool {
		if l, ok := v.([]any); ok && len(l) == 1 {
			v = l[0]
		}
		f, ok := v.(float64)
		return ok && f == 0
	}
	arcs, _ := doc["arcs"].([]any)
	var out []any
	for i, a := range arcs {
		m, ok := a.(map[string]any)
		if !ok || !zero(m["weight"]) {
			continue
		}
		if out == nil {
			out = append([]any{}, arcs...)
		}
		arc := maps.Clone(m)
		arc["weight"] = []any{float64(1)}
		out[i] = arc
	}
	if out == nil {
		return doc, false
	}
	cp := maps.Clone(doc)
	cp["arcs"] = out
	return cp, true
}

func mcpRewrite(_ *Server, _ *http.Request, args map[string]any) (any, error) {
	const tool = "pflow_rewrite"
	_, doc, err := netBytes(args)
	if err != nil {
		return nil, err
	}
	max, err := numArg(args, "max_states", 2000, 1, maxMCPStates)
	if err != nil {
		return nil, err
	}
	src, wrote := zeroWeightsAsOne(doc)
	res, err := rewrite.RewriteDocument(src, int(max))
	if err != nil {
		var ub *rewrite.UnboundedError
		if errors.As(err, &ub) {
			return map[string]any{
				"ok":              false,
				"error":           fmt.Sprintf("%s: %v", tool, err),
				"unbounded_place": ub.Place,
				"inhibits":        ub.Transitions,
				"next":            rewriteUnboundedNext,
			}, nil
		}
		return nil, fmt.Errorf("%s: %v%s (pflow_check reads the net as the engines do)", tool, err, guardNext(err))
	}
	if wrote {
		// The caller's net, not the copy with its weights written out.
		if res.Original, err = composite.Sealer(doc); err != nil {
			return nil, fmt.Errorf("%s: the net does not seal: %v", tool, err)
		}
		if !res.Report.Changed {
			res.Net, res.CID = doc, res.Original
		}
	}
	out := map[string]any{
		"ok":           true,
		"net":          res.Net,
		"cid":          res.CID,
		"original_cid": res.Original,
		"mapping":      res.Mapping,
		"report":       res.Report,
		"check":        res.Check,
	}
	// a net cut to fit the result limit is not the rewritten net: refuse it
	if n := encodedLen(out); n > mcpAnswerBytes {
		return nil, fmt.Errorf("%s: the answer would be %d bytes; the result limit is %d KB, and a cut net is not the rewritten net. Rewrite a smaller net, or use go-pflow's rewrite package (or pflow-rs's pflow-rewrite) directly", tool, n, mcpAnswerBytes>>10)
	}
	return out, nil
}
