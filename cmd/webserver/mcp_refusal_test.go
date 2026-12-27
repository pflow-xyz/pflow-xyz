package main

import (
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// Every refusal names the next step (docs/roadmap-rubric.md item 1.7; rubric
// checks A3 and C3). A tool's refusal is what an agent reads when it has got
// something wrong, so a refusal that only says no is a dead end: the agent
// guesses, or tells the person the tool is broken.
//
// The rule is mechanical. A refusal names a next step when it does one of:
//
//	argument  names the argument at fault and what it takes ("cid: a stored net's CID")
//	choices   lists what would be accepted ("the kinds are …", "takes [...]", "one of …")
//	tool      names another tool to call
//	sign-in   says to sign in
//	elsewhere names where it is handled outside this server (pflow-rs, go-pflow, tools/list)
//
// TestMCPEveryRefusalNamesTheNextStep drives every listed tool into at least
// one refusal and fails on an answer with none of the five; the named cases
// below hold the refusals that have left an agent stuck to the words that
// unstick it.

var (
	refusalArgRe       = regexp.MustCompile(`^[a-z_]+(\[\d+\])?(\.[a-z_]+)*: \S`)
	refusalPrefixRe    = regexp.MustCompile(`^(pflow_[a-z_]+|game\.[a-z]+): `)
	refusalToolRe      = regexp.MustCompile(`pflow_[a-z_]+`)
	refusalChoiceRe    = regexp.MustCompile(`(?i)\btakes\b|\bone of\b|the kinds are|the net has|not both|missing argument|^give `)
	refusalElsewhereRe = regexp.MustCompile(`pflow-rs|go-pflow|tools/list`)
	refusalSignInRe    = regexp.MustCompile(`(?i)sign(ing)? in`)
	refusalTestNet     = `{"@context":"https://pflow.xyz/schema","@type":"PetriNet","places":{"p":{"initial":[1]},"q":{"initial":[0]}},"transitions":{"go":{}},"arcs":[{"source":"p","target":"go"},{"source":"go","target":"q"}]}`
	refusalGuardNet    = `{"@context":"https://pflow.xyz/schema","@type":"PetriNet","places":{"p":{"initial":[1]},"q":{"initial":[0]}},"transitions":{"go":{"guard":"amount <= balance"}},"arcs":[{"source":"p","target":"go"},{"source":"go","target":"q"}]}`
	refusalConserves   = `[{"kind":"conserves","places":["p","q"]}]`
)

// nextStep says which form of next step a refusal carries, or "".
func nextStep(tool, text string) string {
	body := refusalPrefixRe.ReplaceAllString(text, "")
	switch {
	case refusalArgRe.MatchString(body):
		return "argument"
	case refusalChoiceRe.MatchString(body):
		return "choices"
	case refusalSignInRe.MatchString(body):
		return "sign-in"
	case refusalElsewhereRe.MatchString(body):
		return "elsewhere"
	}
	for _, name := range refusalToolRe.FindAllString(body, -1) {
		if name != tool {
			return "tool"
		}
	}
	return ""
}

// refusalOf reads the refusal out of an answer, however it arrives: an HTTP
// 401 or 403 (error_description), a JSON-RPC error, a tool error (isError),
// or a result that says ok: false (its error and next). "" when the call was
// not refused.
func refusalOf(rec *httptest.ResponseRecorder) string {
	var out map[string]any
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code == 401 || rec.Code == 403 {
		d, _ := out["error_description"].(string)
		return d
	}
	if e, ok := out["error"].(map[string]any); ok {
		m, _ := e["message"].(string)
		return m
	}
	res, _ := out["result"].(map[string]any)
	if res == nil {
		return ""
	}
	if res["isError"] == true {
		if c, ok := res["content"].([]any); ok && len(c) > 0 {
			m, _ := c[0].(map[string]any)["text"].(string)
			return m
		}
	}
	if sc, ok := res["structuredContent"].(map[string]any); ok && sc["ok"] == false {
		e, _ := sc["error"].(string)
		n, _ := sc["next"].(string)
		return strings.TrimSpace(e + " " + n)
	}
	return ""
}

type refusalCase struct {
	tool, why string
	args      string
	token     string   // "" anonymous, "save" or "tabs": the scope signed in with
	want      []string // words the refusal must carry
}

// refusalCases are the refusals held to particular words. The first three are
// the ones a cold agent hit on 2026-12-14 (docs/personas.md, check A3).
var refusalCases = []refusalCase{
	{tool: "pflow_tour", why: "anonymous", args: `{}`, want: []string{"Signing in", "pflow_artifact"}},
	{tool: "pflow_tour", why: "signed in without pflow:tabs", args: `{}`, token: "save", want: []string{"pflow:tabs", "sign in again", "pflow_artifact"}},
	{tool: "pflow_tour", why: "an op the tutorial does not have", args: `{"tutorial":{"op":"quiz"}}`, want: []string{"one of place, menu, lesson, predict"}},
	{tool: "pflow_tour", why: "a lesson it does not have", args: `{"tutorial":{"op":"lesson","lesson":"zebra"}}`, want: []string{`"zebra"`, "tokens", "yours"}},
	{tool: "pflow_tour", why: "a lesson that is not open yet", args: `{"tutorial":{"op":"lesson","lesson":"stuck"}}`, want: []string{"builds on enabled", "challenge"}},
	{tool: "pflow_tour", why: "a lesson that is done", args: `{"tutorial":{"op":"lesson","lesson":"tokens","progress":{"learned":["tokens"]}}}`, want: []string{"is done", "enabled"}},
	{tool: "pflow_tour", why: "a guess that is not a choice", args: `{"tutorial":{"op":"predict","lesson":"tokens","prediction":"seven"}}`, want: []string{"one of a, b, c"}},
	{tool: "pflow_tour", why: "progress on another syllabus", args: `{"tutorial":{"progress":{"syllabus":"zOld","learned":["tokens"]}}}`, want: []string{"zOld", "the current one is z", "Lesson ids carry over"}},
	{tool: "pflow_tour", why: "a path with no lessons", args: `{"tutorial":{"path":"F"}}`, want: []string{"Your track, taken apart", "A (First verdict), B (Contracts)"}},
	{tool: "pflow_tour", why: "a path there is not", args: `{"tutorial":{"path":"Z"}}`, want: []string{`"Z"`, "A (First verdict), B (Contracts)"}},
	{tool: "pflow_tour", why: "a lesson of another path", args: `{"tutorial":{"op":"lesson","lesson":"guard"}}`, want: []string{"not on path A", "on path B (Contracts)", `give path "B"`}},
	{tool: "pflow_tour", why: "an answer placement does not have", args: `{"tutorial":{"op":"place","answers":{"goal":"fly"}}}`, want: []string{"the answers are understand"}},
	{tool: "pflow_tour", why: "tutorial and steps together", args: `{"tutorial":{"op":"menu"},"steps":[]}`, want: []string{"tutorial goes alone"}},
	{tool: "pflow_verify", why: "unknown property kind", args: `{"net":` + refusalTestNet + `,"properties":[{"kind":"never-stuck"}]}`,
		want: []string{`"never-stuck"`, "deadlock-free", "mutual-exclusion", "conserves"}},
	{tool: "pflow_lean", why: "unknown property kind", args: `{"net":` + refusalTestNet + `,"properties":[{"kind":"safe"}],"check":false}`,
		want: []string{`"safe"`, "deadlock-free", "invariant"}},
	{tool: "pflow_lean", why: "a guard", args: `{"net":` + refusalGuardNet + `,"properties":` + refusalConserves + `,"check":false}`,
		want: []string{"guard", "arc weight", "pflow-rs"}},
	{tool: "pflow_save", why: "anonymous", args: `{"net":` + refusalTestNet + `}`, want: []string{"Signing in", "pflow_links", "pflow_cid"}},
	{tool: "pflow_get", why: "nothing stored under the CID", args: `{"cid":"zNothingHere"}`, want: []string{"zNothingHere", "pflow_save", "pflow_cid"}},
	{tool: "pflow_lineage", why: "nothing stored under the CID", args: `{"cid":"z4EBG9jDW9ike1HD1r1Ghp4YbKm5ZRbxj3V5k4w6r2eYqVQ6XoS"}`, want: []string{"pflow_save"}},
	{tool: "pflow_fire", why: "a transition the net does not have", args: `{"net":` + refusalTestNet + `,"sequence":["stop"]}`, want: []string{`"stop"`, "the net has go"}},
	{tool: "pflow_info", why: "a scenario with a transition the net does not have", args: `{"net":` + refusalTestNet + `,"scenario":["stop"]}`, want: []string{`"stop"`, "the net has go"}},
	{tool: "pflow_info", why: "read_back is not a boolean", args: `{"net":` + refusalTestNet + `,"read_back":"yes"}`, want: []string{"read_back", "true or false"}},
	{tool: "pflow_rate_scan", why: "a transition the net does not have", args: `{"net":` + refusalTestNet + `,"transition":"stop","from":1,"to":2}`, want: []string{`"stop"`, "the net has go"}},
	{tool: "pflow_show", why: "a CID with nothing stored", args: `{"view":"canvas","cid":"z4EBG9jDW9ike1HD1r1Ghp4YbKm5ZRbxj3V5k4w6r2eYqVQ6XoS"}`, token: "tabs", want: []string{"pflow_save"}},
	{tool: "pflow_skill", why: "a client it does not know", args: `{"client":"emacs"}`, want: []string{"one of", "generic"}},
	{tool: "pflow_bundle_example", why: "an argument it does not take", args: `{"bundle":{}}`, want: []string{"takes"}},
	{tool: "pflow_bundle_parts", why: "a part that is not in the catalog", args: `{"instances":[{"id":"a","part":"blender"}]}`, want: []string{"blender"}},
	{tool: "pflow_bundle_parts", why: "a lookup and a build in one call", args: `{"find":"queue","instances":[{"part":"queue"}]}`, want: []string{"two calls", "instances"}},
	{tool: "pflow_bundle_parts", why: "nothing to look for", args: `{"find":" "}`, want: []string{"approval desk", "whole catalog"}},
	{tool: "pflow_canvas", why: "an argument it does not take", args: `{"cid":"z"}`, want: []string{"takes"}},
	{tool: "pflow_links", why: "neither a net nor a CID", args: `{}`, want: []string{"cid", "net"}},
	{tool: "pflow_artifact", why: "neither a net nor a CID", args: `{}`, want: []string{"cid", "net"}},
	{tool: "pflow_rewrite", why: "an inhibitor on an unbounded place", args: `{"net":{"@context":"https://pflow.xyz/schema","@type":"PetriNet","places":{"q":{"initial":[0]}},"transitions":{"arrive":{},"idle":{}},"arcs":[{"source":"arrive","target":"q"},{"source":"q","target":"idle","inhibitTransition":true}]}}`,
		want: []string{`"q"`, "capacity", "pflow_invariants"}},
	{tool: "pflow_nope", why: "a tool this server does not have", args: `{}`, want: []string{"tools/list"}},
}

func TestMCPEveryRefusalNamesTheNextStep(t *testing.T) {
	s := scopeServer(t)
	tokens := map[string]string{
		"save": signInScope(t, s, "github", "gh-code", mcpScopeSave)["access_token"].(string),
		"tabs": signInScope(t, s, "github", "gh-code", mcpScopeSave+" "+mcpScopeTabs)["access_token"].(string),
	}
	rec := mcpPost(t, s, tokens["tabs"], `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	var listed struct {
		Result struct {
			Tools []struct {
				Name        string `json:"name"`
				InputSchema struct {
					Required []string `json:"required"`
				} `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil || len(listed.Result.Tools) < 40 {
		t.Fatalf("tools/list: %v, %d tools", err, len(listed.Result.Tools))
	}

	cases := append([]refusalCase(nil), refusalCases...)
	// Every tool with a required argument is also called with none, signed in,
	// so the answer is the tool's own and not the sign-in gate's.
	for _, tool := range listed.Result.Tools {
		if len(tool.InputSchema.Required) > 0 {
			cases = append(cases, refusalCase{tool: tool.Name, why: "no arguments", args: `{}`, token: "tabs"})
		}
	}
	// Every tool behind a sign-in is called without one, and every tab tool
	// with a sign-in that lacks its scope.
	for name := range mcpProtectedTools {
		cases = append(cases, refusalCase{tool: name, why: "anonymous", args: `{}`, want: []string{"Signing in"}})
	}
	for name := range tabToolNames {
		cases = append(cases, refusalCase{tool: name, why: "anonymous", args: `{}`, want: []string{"Signing in", "pflow_artifact"}},
			refusalCase{tool: name, why: "signed in without pflow:tabs", args: `{}`, token: "save", want: []string{"sign in again", "pflow_artifact"}})
	}

	driven := map[string]bool{}
	for _, c := range cases {
		rec := mcpPost(t, s, tokens[c.token], toolCall(c.tool, c.args))
		text := refusalOf(rec)
		if text == "" {
			t.Errorf("%s (%s): not refused: %d %.300s", c.tool, c.why, rec.Code, rec.Body)
			continue
		}
		driven[c.tool] = true
		if nextStep(c.tool, text) == "" {
			t.Errorf("%s (%s): the refusal names no next step: %q", c.tool, c.why, text)
		}
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s (%s): the refusal should say %q: %q", c.tool, c.why, w, text)
			}
		}
		if h := rec.Header().Get("WWW-Authenticate"); strings.Count(h, `"`)%2 != 0 {
			t.Errorf("%s (%s): the challenge header has an unbalanced quote: %s", c.tool, c.why, h)
		}
	}
	for _, tool := range listed.Result.Tools {
		if !driven[tool.Name] {
			t.Errorf("%s: no refusal case; add one to refusalCases", tool.Name)
		}
	}
}

// A composition whose flat net has a guard gets the same next step from the
// tool that writes the flat net.
func TestMCPBundleNetGuardRefusalNamesThePath(t *testing.T) {
	s := &Server{}
	_, out := mcpCall(t, s, toolCall("pflow_bundle_example", `{}`))
	bundle := structured(t, out)["bundle"].(map[string]any)
	guarded := 0
	for _, raw := range bundle["subnets"].([]any) {
		model, _ := raw.(map[string]any)["model"].(map[string]any)
		switch ts := model["transitions"].(type) {
		case []any:
			for _, tr := range ts {
				tr.(map[string]any)["guard"] = "amount <= balance"
				guarded++
				break
			}
		case map[string]any:
			for _, tr := range ts {
				tr.(map[string]any)["guard"] = "amount <= balance"
				guarded++
				break
			}
		}
		if guarded > 0 {
			break
		}
	}
	if guarded == 0 {
		t.Fatalf("no transition to put a guard on: %v", bundle["subnets"])
	}
	args, _ := json.Marshal(map[string]any{"bundle": bundle})
	for _, tool := range []string{"pflow_bundle_net", "pflow_bundle_prove"} {
		req := httptest.NewRequest("POST", "/mcp", strings.NewReader(toolCall(tool, string(args))))
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, req)
		text := refusalOf(rec)
		if text == "" {
			t.Errorf("%s: a guarded composition was not refused: %.400s", tool, rec.Body)
			continue
		}
		for _, w := range []string{"guard", "pflow-rs"} {
			if !strings.Contains(text, w) {
				t.Errorf("%s: the refusal should say %q: %q", tool, w, text)
			}
		}
	}
}

func TestNextStepRule(t *testing.T) {
	for text, want := range map[string]string{
		"no":                                    "",
		"Insufficient scope":                    "",
		"could not store it":                    "",
		"pflow_get: refused":                    "",
		"cid: a stored net's CID":               "argument",
		"pflow_sde: steps[2].kind: a string":    "argument",
		`unknown argument "x"; takes ["net"]`:   "choices",
		"call pflow_cid for the content ID":     "tool",
		"Signing in to pflow.xyz is required":   "sign-in",
		"that is refused; pflow_get would work": "",
		"a token model, which pflow-rs checks":  "elsewhere",
	} {
		if got := nextStep("pflow_get", text); got != want {
			t.Errorf("nextStep(%q) = %q, want %q", text, got, want)
		}
	}
}
