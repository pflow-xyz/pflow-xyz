package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/pflow-xyz/pflow-xyz/internal/rubric"
)

// The parts of the persona rubric (docs/personas.md section 2) that no other
// test here holds. internal/rubric/checks.json names every test behind the
// matrix, these included.

// anon is a caller with no sign-in, on a server where signing in is on.
func anon(t *testing.T, s *Server, tool string, args any) map[string]any {
	t.Helper()
	rec := mcpPost(t, s, "", toolCall(tool, mustArgs(t, args)))
	if rec.Code != 200 {
		t.Fatalf("%s: %d %.300s", tool, rec.Code, rec.Body)
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return structured(t, out)
}

// D2 and D5: a person's own system goes from edits to a verdict with its
// moves, a link that opens it and a CID, and nobody asks who they are.
func TestRubricOwnSystemNeedsNoSignIn(t *testing.T) {
	s := scopeServer(t)
	ops := []any{
		map[string]any{"op": "add_place", "id": "key_1", "initial": 1},
		map[string]any{"op": "add_place", "id": "key_2", "initial": 1},
	}
	arc := func(from, to string) {
		ops = append(ops, map[string]any{"op": "add_arc", "source": from, "target": to})
	}
	for who, keys := range map[string][2]string{"ann": {"key_1", "key_2"}, "bob": {"key_2", "key_1"}} {
		ops = append(ops,
			map[string]any{"op": "add_place", "id": who + "_waits", "initial": 1},
			map[string]any{"op": "add_place", "id": who + "_has_one"},
			map[string]any{"op": "add_transition", "id": who + "_takes_first"},
			map[string]any{"op": "add_transition", "id": who + "_opens"})
		arc(who+"_waits", who+"_takes_first")
		arc(keys[0], who+"_takes_first")
		arc(who+"_takes_first", who+"_has_one")
		arc(who+"_has_one", who+"_opens")
		arc(keys[1], who+"_opens")
		arc(who+"_opens", keys[0])
		arc(who+"_opens", keys[1])
		arc(who+"_opens", who+"_waits")
	}
	net := anon(t, s, "pflow_edit", map[string]any{"ops": ops})["net"].(map[string]any)

	verdicts, _ := anon(t, s, "pflow_verify", map[string]any{"net": net, "properties": []any{map[string]any{"kind": "deadlock-free"}}})["verdicts"].([]any)
	if len(verdicts) != 1 || verdicts[0].(map[string]any)["status"] != "refuted" {
		t.Fatalf("two people and two keys can get stuck: %v", verdicts)
	}
	counter, _ := verdicts[0].(map[string]any)["counterexample"].(map[string]any)
	moves, _ := counter["trace"].([]any)
	if len(moves) != 2 {
		t.Fatalf("each takes one key and they are stuck, in two moves: %v", verdicts[0])
	}
	end := anon(t, s, "pflow_fire", map[string]any{"net": net, "sequence": moves})
	if can, _ := json.Marshal(end["enabled"]); end["fired"] != true || (string(can) != "[]" && string(can) != "null") {
		t.Errorf("after %v something can still happen: %v", moves, end)
	}

	cid, _ := anon(t, s, "pflow_cid", map[string]any{"net": net})["cid"].(string)
	link, _ := anon(t, s, "pflow_links", map[string]any{"net": net})["editor"].(string)
	u, err := url.Parse(link)
	if cid == "" || err != nil || u.Query().Get("data") == "" {
		t.Fatalf("cid %q, link %.120q", cid, link)
	}
	carried, err := url.QueryUnescape(u.Query().Get("data"))
	if err != nil {
		t.Fatal(err)
	}
	var opened map[string]any
	if err := json.Unmarshal([]byte(carried), &opened); err != nil {
		t.Fatalf("the link does not carry the model: %v", err)
	}
	if again := anon(t, s, "pflow_cid", map[string]any{"net": opened})["cid"]; again != cid {
		t.Errorf("the link opens %v, the CID given was %s", again, cid)
	}
}

// rubricSupplyNet is the token net the landing's contract card opens: USDC moving
// between three chains.
func rubricSupplyNet(t *testing.T) (net map[string]any, law string) {
	t.Helper()
	if err := json.Unmarshal([]byte(readRepoFile(t, "examples/landing/usdc-bridge.jsonld")), &net); err != nil {
		t.Fatal(err)
	}
	inv, _ := call(t, "pflow_invariants", mustArgs(t, map[string]any{"net": net, "kind": "p"}))["p_invariants"].([]any)
	if len(inv) != 1 {
		t.Fatalf("the token net has %d conservation laws, not its supply alone", len(inv))
	}
	var terms []string
	for id := range net["places"].(map[string]any) {
		terms = append(terms, id)
	}
	return net, strings.Join(terms, " + ") + " == 4000000"
}

// C1: no sequence of calls changes a token net's supply, and the Lean file
// that says so comes from the hosted tools, with nothing installed. The kernel
// checks that file in internal/leancert's TestGoldenSupplyChecksInLean.
func TestRubricTokenNetConservesSupply(t *testing.T) {
	net, law := rubricSupplyNet(t)
	verdicts := call(t, "pflow_verify", mustArgs(t, map[string]any{"net": net, "properties": []any{map[string]any{"kind": "conserves"}, map[string]any{"kind": "invariant", "expr": law}}}))["verdicts"].([]any)
	for _, v := range verdicts {
		if v.(map[string]any)["status"] != "proved" {
			t.Errorf("%v", v)
		}
	}
	got := call(t, "pflow_lean", mustArgs(t, map[string]any{"net": net, "check": false,
		"properties": []any{map[string]any{"kind": "invariant", "expr": law}}}))
	p := got["properties"].([]any)[0].(map[string]any)
	if src, _ := got["lean_source"].(string); !strings.Contains(src, "theorem") || p["if_lean_passes"] != "proved" {
		t.Errorf("the Lean file does not state the supply law: %v", p)
	}
}

// C3: a data place is refused like a guard is, by name and with the path that
// reads it. (The guard is in refusalCases.)
func TestRubricDataPlaceRefusalNamesThePath(t *testing.T) {
	net := strings.Replace(refusalTestNet, `"p":{"initial":[1]}`, `"p":{"initial":[1],"kind":"data"}`, 1)
	rec := mcpPost(t, &Server{}, "", toolCall("pflow_lean", `{"net":`+net+`,"properties":`+refusalConserves+`,"check":false}`))
	text := refusalOf(rec)
	for _, w := range []string{"data place", "pflow-rs"} {
		if !strings.Contains(text, w) {
			t.Errorf("the refusal should say %q: %q", w, text)
		}
	}
	if !regexp.MustCompile(`\bp\b`).MatchString(rec.Body.String()) {
		t.Errorf("the refusal does not name the place: %.400s", rec.Body)
	}
}

// V1: what an answer's provenance says is enough to get the verdict again: the
// net by its CID, the rest of the call as it was sent.
func TestRubricVerdictReplaysFromItsProvenance(t *testing.T) {
	s := &Server{storage: NewFSStorage(t.TempDir())}
	ask := func(tool string, args any) map[string]any {
		_, out := mcpCall(t, s, toolCall(tool, mustArgs(t, args)))
		return structured(t, out)
	}
	found := ask("pflow_bundle_parts", map[string]any{"find": "approval desk"})["parts"].([]any)[0].(map[string]any)
	first := ask("pflow_verify", map[string]any{"net": found["net"], "properties": []any{
		map[string]any{"kind": "conserves"}, map[string]any{"kind": "bounded"}, map[string]any{"kind": "deadlock-free"}}})
	sent := first["provenance"].(map[string]any)["call"].(map[string]any)
	args := sent["arguments"].(map[string]any)
	cid, _ := args["net"].(map[string]any)["cid"].(string)
	if cid == "" {
		t.Fatalf("the provenance does not name the net: %v", args)
	}
	args["net"] = ask("pflow_get", map[string]any{"cid": cid})["net"]
	again := ask(sent["name"].(string), args)
	if !reflect.DeepEqual(first["verdicts"], again["verdicts"]) || len(again["verdicts"].([]any)) != 3 {
		t.Errorf("the same call answers\n%v\nand then\n%v", first["verdicts"], again["verdicts"])
	}
}

// V3: a search that stopped is not a yes, on the engine or in the Lean file.
// The bridge's four million tokens are past what either enumerates.
func TestRubricTooLargeANetIsUnknown(t *testing.T) {
	net, _ := rubricSupplyNet(t)
	// one token a hop instead of the whole supply: more markings than any search visits
	for _, a := range net["arcs"].([]any) {
		a.(map[string]any)["weight"] = []any{1}
	}
	args := map[string]any{"net": net, "properties": []any{map[string]any{"kind": "deadlock-free"}}}
	v := call(t, "pflow_verify", mustArgs(t, args))["verdicts"].([]any)[0].(map[string]any)
	if v["status"] != "unknown" {
		t.Errorf("pflow_verify: %v", v)
	}
	args["check"] = false
	got := call(t, "pflow_lean", mustArgs(t, args))
	if p := got["properties"].([]any)[0].(map[string]any); p["status"] != "unknown" || p["if_lean_passes"] != nil {
		t.Errorf("pflow_lean: %v", p)
	}
}

// A4: a tool's own description agrees with the sign-in sentence. One that
// needs an account says it stores a model or drives a linked page, the two
// exceptions the sentence makes; an open one asks for no sign-in.
func TestRubricToolDescriptionsAgreeOnSignIn(t *testing.T) {
	withTabPush(t)
	signIn := readStatus(t).SignIn
	if !strings.Contains(signIn.Text, "pflow_save") || !strings.Contains(signIn.Text, "linked") {
		t.Fatalf("the sign-in sentence changed; so must this test: %q", signIn.Text)
	}
	exception := regexp.MustCompile(`(?i)needs you signed in|\blinked\b`)
	asks := regexp.MustCompile(`(?i)needs (you signed in|a sign-in|an account)|sign in (first|to use)`)
	for _, tool := range allMCPTools() {
		if scope := mcpToolScope(tool.Name); scope != "" {
			if !exception.MatchString(tool.Description) {
				t.Errorf("%s needs %s and its description does not say so: %.200q", tool.Name, scope, tool.Description)
			}
		} else if asks.MatchString(tool.Description) {
			t.Errorf("%s is open and its description asks for a sign-in: %q", tool.Name, asks.FindString(tool.Description))
		}
	}
}

// A1: a recorded cold-agent run counts only for the text it read
// (internal/rubric/coldagent.go). There may be none yet.
func TestRubricColdAgentRunReadTheCurrentText(t *testing.T) {
	sum := sha256.Sum256([]byte(initializeText(t)))
	now := hex.EncodeToString(sum[:])
	raw, err := os.ReadFile("../../" + rubric.ColdAgentFile)
	if errors.Is(err, fs.ErrNotExist) {
		t.Logf("no run is recorded; the initialize text's sha256 is %s", now)
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	run, err := rubric.ParseColdAgent(raw)
	if err != nil {
		t.Fatal(err)
	}
	if run.InitializeSHA256 != now {
		t.Errorf("%s is a run on another initialize text (%s; it is %s now): record it again, or remove it, and run `make matrix-write`", rubric.ColdAgentFile, run.InitializeSHA256, now)
	}
}
