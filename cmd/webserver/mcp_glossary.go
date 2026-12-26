package main

import (
	"github.com/pflow-xyz/pflow-xyz/internal/ontology"
)

// The terms an answer uses, with where each is explained
// (docs/roadmap-rubric.md item 2.2). A tool answer that states something in a
// modelling term (deadlock, P-invariant, marking) gains one `glossary` list,
// added here and nowhere else:
//
//	"glossary": [{"label": "Deadlock", "term": "https://ontology.pflow.xyz/term/deadlock"}]
//
// The page behind a term says what it means and offers a net that shows it, the
// lesson that teaches it and the chapter that works through it. The label and
// the IRI are the locked copy's (internal/ontology), so an answer cannot name a
// term the ontology does not have. The words of the outcome level (what a
// person's own model is called, "stuck", "always comes back") are not glossary
// concepts and get no entry.
//
// Which terms an answer uses is read from the answer: a field this server
// writes, at the top of the answer, or the kind of a property that was asked.
// Names a person gave (a place called "marking") are never looked at.

// glossaryMost bounds the list. An answer that uses more terms names the first
// ones, in the order below.
const glossaryMost = 6

// glossaryFields is the concept each top-level field of a tool's answer is
// about, in the order they are listed.
var glossaryFields = map[string][]fieldTerm{
	"pflow_reachability": {{"deadlocks", "deadlock"}, {"bounded", "bounded"}, {"live", "liveness"}, {"states", "reachability-graph"}},
	"pflow_invariants":   {{"p_invariants", "p-invariant"}, {"conservative", "conservation-law"}, {"structurally_bounded", "bounded"}},
	"pflow_incidence":    {{"matrix", "incidence-matrix"}},
	"pflow_fire":         {{"marking", "marking"}, {"enabled", "enabled"}, {"fired", "firing-rule"}},
	"pflow_info":         {{"marking", "marking"}, {"enabled", "enabled"}, {"places", "place"}, {"transitions", "transition"}, {"arcs", "arc"}},
	"pflow_simulate":     {{"rates", "mass-action-kinetics"}, {"engine", "ode"}},
	"pflow_ssa":          {{"times", "ssa"}},
	"pflow_sde":          {{"final_sd", "sde"}},
	"pflow_cid":          {{"cid", "cid"}},
	"pflow_artifact":     {{"verdicts", "deadlock"}, {"verdicts", "liveness"}, {"verdicts", "bounded"}, {"p_invariants", "p-invariant"}, {"cid", "cid"}},
}

type fieldTerm struct{ field, term string }

// glossaryKinds is the concept each property kind of pflow_verify and
// pflow_lean is about. A kind the glossary has no concept for is "".
var glossaryKinds = map[string]string{
	"deadlock-free":    "deadlock",
	"bounded":          "bounded",
	"live":             "liveness",
	"l4-live":          "liveness",
	"terminating":      "",
	"reachable":        "reachability-graph",
	"unreachable":      "reachability-graph",
	"invariant":        "",
	"mutual-exclusion": "",
	"conserves":        "conservation-law",
}

// glossaryOf is the terms an answer of a tool uses, or nil.
func glossaryOf(tool string, args, answer map[string]any) []any {
	var slugs []string
	switch tool {
	case "pflow_verify", "pflow_lean":
		props, _ := args["properties"].([]any)
		for _, p := range props {
			m, _ := p.(map[string]any)
			kind, _ := m["kind"].(string)
			slugs = append(slugs, glossaryKinds[kind])
		}
	default:
		for _, f := range glossaryFields[tool] {
			if v, ok := answer[f.field]; ok && v != nil {
				slugs = append(slugs, f.term)
			}
		}
	}
	c, err := ontology.Load()
	if err != nil {
		return nil // the ontology package's own test fails; an answer does not
	}
	var out []any
	seen := map[string]bool{"": true}
	for _, slug := range slugs {
		if seen[slug] || len(out) == glossaryMost {
			continue
		}
		seen[slug] = true
		if t, ok := c.Concept(slug); ok {
			out = append(out, map[string]any{"label": t.Label, "term": t.IRI})
		}
	}
	return out
}

// withGlossary adds the terms to an answer when they fit in what a tool's own
// answer may take (mcpAnswerBytes). They are never the reason an answer is cut:
// one with no room for them goes without.
func withGlossary(tool string, args map[string]any, out any) any {
	if page, ok := out.(artifactResult); ok {
		return page.withSummary(func(summary map[string]any) {
			if terms := glossaryOf(tool, args, summary); terms != nil {
				summary["glossary"] = terms
			}
		})
	}
	if tool != "pflow_verify" && tool != "pflow_lean" && glossaryFields[tool] == nil {
		return out
	}
	m, ok := answerObject(out)
	if !ok || m["glossary"] != nil {
		return out
	}
	terms := glossaryOf(tool, args, m)
	if terms == nil {
		return out
	}
	with := withField(m, "glossary", terms)
	if encodedLen(with) > mcpAnswerBytes {
		return out
	}
	return with
}
