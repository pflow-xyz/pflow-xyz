package main

import (
	"testing"
)

func TestMCPHideListsLessAndStillCalls(t *testing.T) {
	withTabTools(t)
	was := mcpHidden
	t.Cleanup(func() { mcpHidden = was })

	var unknown []string
	mcpHidden = parseMCPHide("directory, pflow_lineage, pflow_nope,", func(n string) { unknown = append(unknown, n) })
	if len(unknown) != 1 || unknown[0] != "pflow_nope" {
		t.Errorf("unknown names %v", unknown)
	}
	for n := range mcpDirectoryHidden {
		if !mcpHidden[n] {
			t.Errorf("the directory preset does not hide %s", n)
		}
	}
	_, out := mcpCall(t, &Server{}, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, "Authorization", "Bearer x")
	listed := map[string]bool{}
	for _, raw := range out["result"].(map[string]any)["tools"].([]any) {
		listed[raw.(map[string]any)["name"].(string)] = true
	}
	if listed["pflow_skill"] || listed["pflow_lineage"] || listed["pflow_focus"] {
		t.Errorf("hidden tools listed: %v", listed)
	}
	// The canvas calls these back through the host, so the preset keeps them.
	for _, n := range []string{"pflow_canvas", "pflow_bundle_example", "pflow_bundle_validate", "pflow_bundle_add_link", "pflow_bundle_candidates", "pflow_bundle_run", "pflow_save", "pflow_edit", "pflow_verify", "pflow_lean", "pflow_artifact", "pflow_tour"} {
		if !listed[n] {
			t.Errorf("%s is not listed", n)
		}
	}
	if got := call(t, "pflow_skill", `{}`); got["skill_md"] == nil {
		t.Errorf("a hidden tool no longer answers tools/call: %v", got)
	}
	for n := range mcpDirectoryHidden {
		if _, ok := mcpAnnotations[n]; !ok {
			t.Errorf("the preset names %s, which is not a tool", n)
		}
	}
}
