package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/pflow-xyz/pflow-xyz/internal/seal"
)

// Answers that carry their own provenance (docs/roadmap-rubric.md item 1.6).
// The envelope is added in one place (mcp.go's tools/call, mcp_provenance.go),
// so these tests hold that place: a spread of tools answer with it, a cut
// answer keeps it whole, a refusal has none, and the engine it names is the
// one go.mod pins.

var provenanceCalls = map[string]string{
	"pflow_check":          `{"net":` + refusalTestNet + `}`,
	"pflow_cid":            `{"net":` + refusalTestNet + `}`,
	"pflow_info":           `{"net":` + refusalTestNet + `}`,
	"pflow_validate":       `{"net":` + refusalTestNet + `}`,
	"pflow_simulate":       `{"net":` + refusalTestNet + `}`,
	"pflow_ssa":            `{"net":` + refusalTestNet + `,"seed":7}`,
	"pflow_reachability":   `{"net":` + refusalTestNet + `}`,
	"pflow_invariants":     `{"net":` + refusalTestNet + `}`,
	"pflow_incidence":      `{"net":` + refusalTestNet + `}`,
	"pflow_export":         `{"net":` + refusalTestNet + `}`,
	"pflow_links":          `{"net":` + refusalTestNet + `}`,
	"pflow_fire":           `{"net":` + refusalTestNet + `,"sequence":["go"]}`,
	"pflow_verify":         `{"net":` + refusalTestNet + `,"properties":` + refusalConserves + `}`,
	"pflow_lean":           `{"net":` + refusalTestNet + `,"properties":` + refusalConserves + `,"check":false}`,
	"pflow_rewrite":        `{"net":` + refusalTestNet + `}`,
	"pflow_edit":           `{"ops":[{"op":"add_place","id":"p","initial":1}]}`,
	"pflow_bundle_example": `{}`,
	"pflow_bundle_parts":   `{}`,
	"pflow_skill":          `{}`,
}

var provenanceRegistryRe = regexp.MustCompile(`^go-pflow v\d+\.\d+\.\d+`)

func checkProvenance(t *testing.T, tool string, answer map[string]any) map[string]any {
	t.Helper()
	prov, _ := answer["provenance"].(map[string]any)
	if prov == nil {
		t.Errorf("%s: the answer has no provenance: %v", tool, keysOf(answer))
		return nil
	}
	c, _ := prov["call"].(map[string]any)
	if c == nil || c["name"] != tool {
		t.Errorf("%s: provenance.call names %v", tool, c["name"])
	}
	if _, ok := c["arguments"].(map[string]any); !ok {
		t.Errorf("%s: provenance.call has no arguments object", tool)
	}
	e, _ := prov["engine"].(map[string]any)
	registry, _ := e["registry"].(string)
	app, _ := e["app"].(string)
	if !provenanceRegistryRe.MatchString(registry) {
		t.Errorf("%s: provenance.engine.registry should be go-pflow and its version: %q", tool, registry)
	}
	if !strings.HasPrefix(app, "pflow.xyz ") || len(app) < len("pflow.xyz dev") {
		t.Errorf("%s: provenance.engine.app should be pflow.xyz and its build: %q", tool, app)
	}
	if v, _ := e["seal_version"].(float64); int(v) != seal.SealVersion {
		t.Errorf("%s: provenance.engine.seal_version = %v, the sealing contract is %d", tool, e["seal_version"], seal.SealVersion)
	}
	return prov
}

func keysOf(m map[string]any) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	return ks
}

func TestMCPAnswersCarryProvenance(t *testing.T) {
	s := &Server{}
	_, out := mcpCall(t, s, toolCall("pflow_cid", provenanceCalls["pflow_cid"]))
	cid, _ := structured(t, out)["cid"].(string)
	if cid == "" {
		t.Fatal("pflow_cid gave no cid")
	}
	for tool, args := range provenanceCalls {
		_, out := mcpCall(t, s, toolCall(tool, args))
		res, _ := out["result"].(map[string]any)
		if res == nil || res["isError"] == true {
			t.Errorf("%s: the call should answer: %.300v", tool, out)
			continue
		}
		answer := res["structuredContent"].(map[string]any)
		prov := checkProvenance(t, tool, answer)
		if prov == nil {
			continue
		}
		// What the model reads (the text) is what a program reads.
		var fromText map[string]any
		text := res["content"].([]any)[0].(map[string]any)["text"].(string)
		if err := json.Unmarshal([]byte(text), &fromText); err != nil || fromText["provenance"] == nil {
			t.Errorf("%s: the text content does not carry the provenance: %v", tool, err)
		}
		// A net is named by the CID pflow_cid gives it, not copied.
		sent := prov["call"].(map[string]any)["arguments"].(map[string]any)
		if strings.Contains(args, `"net"`) {
			if named, _ := sent["net"].(map[string]any); named == nil || named["cid"] != cid || len(named) != 1 {
				t.Errorf("%s: provenance should name the net by its CID %s: %v", tool, cid, sent["net"])
			}
		}
		for k, v := range sent {
			if raw, _ := json.Marshal(v); len(raw) > provenanceArgBytes {
				t.Errorf("%s: provenance copies argument %s whole (%d bytes)", tool, k, len(raw))
			}
		}
	}
	// The small arguments are the call's own, so the call can be read back.
	_, out = mcpCall(t, s, toolCall("pflow_ssa", provenanceCalls["pflow_ssa"]))
	sent := structured(t, out)["provenance"].(map[string]any)["call"].(map[string]any)["arguments"].(map[string]any)
	if sent["seed"] != float64(7) {
		t.Errorf("pflow_ssa: provenance should carry the seed as sent: %v", sent)
	}
}

func TestMCPArtifactSummaryCarriesProvenance(t *testing.T) {
	_, out := mcpCall(t, &Server{}, toolCall("pflow_artifact", `{"net":`+refusalTestNet+`,"engine":"baked"}`))
	res, _ := out["result"].(map[string]any)
	if res == nil || res["isError"] == true {
		t.Fatalf("pflow_artifact: %.300v", out)
	}
	blocks := res["content"].([]any)
	if len(blocks) != 2 {
		t.Fatalf("pflow_artifact answers a summary and a page, got %d blocks", len(blocks))
	}
	var summary map[string]any
	if err := json.Unmarshal([]byte(blocks[0].(map[string]any)["text"].(string)), &summary); err != nil {
		t.Fatal(err)
	}
	checkProvenance(t, "pflow_artifact", summary)
	if page := blocks[1].(map[string]any)["text"].(string); !strings.Contains(page, "<title>") {
		t.Errorf("the page block changed: %.80s", page)
	}
}

func TestMCPRefusalCarriesNoProvenance(t *testing.T) {
	_, out := mcpCall(t, &Server{}, toolCall("pflow_cid", `{}`))
	res := out["result"].(map[string]any)
	if res["isError"] != true || res["structuredContent"] != nil || strings.Contains(res["content"].([]any)[0].(map[string]any)["text"].(string), "provenance") {
		t.Errorf("a refusal is not an engine answer and carries no provenance: %v", res)
	}
}

func TestMCPCutAnswerKeepsItsProvenance(t *testing.T) {
	wide := map[string]any{"series": make([]int, 20000)}
	prov := mcpProvenance("pflow_simulate", map[string]any{"points": 20000})
	res := mcpResultLimit(wide, prov, 8<<10)
	env := res["structuredContent"].(map[string]any)
	if env["truncated"] != true {
		t.Fatalf("the answer should have been cut: %v", keysOf(env))
	}
	got, _ := json.Marshal(env["provenance"])
	want, _ := json.Marshal(prov)
	if string(got) != string(want) {
		t.Errorf("a cut answer's provenance should be whole and on the envelope:\n got %s\nwant %s", got, want)
	}
	if text := res["content"].([]map[string]any)[0]["text"].(string); len(text) > 8<<10 {
		t.Errorf("the cut answer is %d bytes, over the limit", len(text))
	}
	// An answer that is not a JSON object is passed through as it was.
	if res := mcpResultLimit([]int{1, 2}, prov, 8<<10); res["isError"] == true {
		t.Errorf("an array answer should pass through: %v", res)
	}
}

func TestProvenanceArgs(t *testing.T) {
	big := strings.Repeat("x", provenanceArgBytes+1)
	got := provenanceArgs(map[string]any{
		"seed":   float64(3),
		"note":   big,
		"net":    map[string]any{"places": "not a net"},
		"script": []any{"a", "b"},
	})
	if got["seed"] != float64(3) || len(got["script"].([]any)) != 2 {
		t.Errorf("small arguments are copied: %v", got)
	}
	if o, _ := got["note"].(map[string]any); o == nil || o["omitted"] != true || o["bytes"] != len(big)+2 {
		t.Errorf("a big argument is named by its size: %v", got["note"])
	}
	// The record never outgrows the room kept for it, however many arguments.
	many := map[string]any{}
	for i := 0; i < 40; i++ {
		many[strings.Repeat("k", 20)+string(rune('a'+i%26))+string(rune('a'+i/26))] = strings.Repeat("v", 400)
	}
	prov := mcpProvenance("pflow_optimize", many)
	if n := encodedLen(prov) + provenanceKeyBytes; n > mcpProvenanceReserve {
		t.Errorf("the provenance of a call with many arguments is %d bytes, over the %d kept for it", n, mcpProvenanceReserve)
	}
	if o, _ := prov["call"].(map[string]any)["arguments"].(map[string]any); o["omitted"] != true {
		t.Errorf("too many arguments to copy are named by their size: %v", o)
	}
	// A net that does not seal is still not copied.
	if o, _ := got["net"].(map[string]any); o == nil || (o["cid"] == nil && o["omitted"] != true) {
		t.Errorf("a net is named, never copied: %v", got["net"])
	}
}

// The engine provenance names is the one go.mod pins: the build's own module
// list where there is one, and goPflowPinned where there is not (Bazel).
func TestProvenanceEngineIsGoMods(t *testing.T) {
	gomod := readRepoFile(t, "go.mod")
	m := regexp.MustCompile(`(?m)^\s*github\.com/pflow-xyz/go-pflow (v\S+)`).FindStringSubmatch(gomod)
	if m == nil {
		t.Fatal("go.mod does not require go-pflow")
	}
	if goPflowPinned != m[1] {
		t.Errorf("goPflowPinned is %s, go.mod requires %s: update mcp_provenance.go", goPflowPinned, m[1])
	}
	if regexp.MustCompile(`(?m)^replace\s+github\.com/pflow-xyz/go-pflow\b`).MatchString(gomod) {
		return // a local replace: the build reports what it was built with
	}
	if got := goPflowVersion(); got != m[1] {
		t.Errorf("provenance names go-pflow %s, go.mod requires %s", got, m[1])
	}
}
