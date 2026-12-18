package main

import (
	"log"
	"sort"
	"strings"
)

// PFLOW_MCP_HIDE takes tools out of tools/list without removing them: a
// comma-separated list of tool names, or "directory" for the set
// docs/directory-submission.md recommends leaving out of a Connectors
// Directory listing (with names after it to hide more). Unset, the default,
// lists everything. A hidden tool still answers tools/call, the way pflow_save
// does for a connection that cannot list it, so an MCP App page or a client
// that already knows a name keeps working; the canvas's own tools
// (pflow_bundle_example, _validate, _add_link, _candidates, _run) are kept
// listed in the preset for that reason.

// mcpDirectoryHidden is the "directory" preset: tools that are niche,
// superseded by another tool, or behavioural (pflow_skill returns instructions
// for an assistant), each with its reason.
var mcpDirectoryHidden = map[string]string{
	"pflow_skill":              "returns a SKILL.md of instructions for an assistant; offered as a download on /mcp.html instead",
	"pflow_game_value":         "two-sided game search: niche",
	"pflow_game_move":          "two-sided game search: niche",
	"pflow_sde":                "a third simulator beside pflow_simulate and pflow_ssa",
	"pflow_optimize":           "Monte Carlo rate search: advanced",
	"pflow_rate_scan":          "one-rate sweep: advanced, pflow_simulate covers the common case",
	"pflow_rewrite":            "arc rewriting for backends that read only ordinary arcs: advanced",
	"pflow_incidence":          "the matrix behind pflow_invariants",
	"pflow_bundle_flatten":     "pflow_bundle_net gives the same flat net in the format the other tools read",
	"pflow_bundle_incidence":   "the matrix behind pflow_bundle_prove",
	"pflow_bundle_check_proof": "re-checks a pflow_bundle_prove record: for auditors",
	"pflow_level":              "teaching verb for a linked page; the tutorial gate is closed",
	"pflow_highlight":          "teaching verb for a linked page; the tutorial gate is closed",
	"pflow_annotate":           "teaching verb for a linked page; the tutorial gate is closed",
	"pflow_focus":              "teaching verb for a linked page; the tutorial gate is closed",
	"pflow_tour":               "teaching verb for a linked page; the tutorial gate is closed",
}

// mcpHidden is the tools PFLOW_MCP_HIDE takes out of tools/list.
var mcpHidden = map[string]bool{}

// configureMCPHide reads PFLOW_MCP_HIDE. An unknown name is logged and
// ignored, so a typo cannot hide nothing silently.
func configureMCPHide(getenv func(string) string) {
	mcpHidden = parseMCPHide(getenv("PFLOW_MCP_HIDE"), func(name string) {
		log.Printf("PFLOW_MCP_HIDE: %q is not a tool; ignored", name)
	})
	if len(mcpHidden) > 0 {
		names := make([]string, 0, len(mcpHidden))
		for n := range mcpHidden {
			names = append(names, n)
		}
		sort.Strings(names)
		log.Printf("MCP: %d tools left out of tools/list (still callable): %s", len(names), strings.Join(names, ", "))
	}
}

func parseMCPHide(v string, unknown func(string)) map[string]bool {
	known := map[string]bool{}
	for _, t := range baseMCPTools() {
		known[t.Name] = true
	}
	for _, t := range tabTools() {
		known[t.Name] = true
	}
	out := map[string]bool{}
	for _, f := range strings.Split(v, ",") {
		f = strings.TrimSpace(f)
		switch {
		case f == "":
		case f == "directory":
			for n := range mcpDirectoryHidden {
				out[n] = true
			}
		case known[f]:
			out[f] = true
		default:
			unknown(f)
		}
	}
	return out
}
