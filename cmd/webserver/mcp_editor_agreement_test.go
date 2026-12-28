package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The hosted net tools and the editor read a net the same way
// (docs/net-schema.md, "Decided"). The shared firing vectors are the join:
// public/petri-validate_schema_test.ts replays them through the editor's
// token game, and these tests ask the tools the same questions.

type firingCase struct {
	Name  string `json:"name"`
	Fires []struct {
		Transition string           `json:"transition"`
		Marking    map[string][]int `json:"marking"` // null: not enabled
	} `json:"fires"`
	Doc map[string]any `json:"doc"`
}

func firingCases(t *testing.T) []firingCase {
	t.Helper()
	var f struct {
		Cases []firingCase `json:"cases"`
	}
	loadJSON(t, "../../internal/netschema/testdata/cases.json", &f)
	f.Cases = slices.DeleteFunc(f.Cases, func(c firingCase) bool { return c.Fires == nil })
	if len(f.Cases) == 0 {
		t.Fatal("no firing vectors")
	}
	return f.Cases
}

// weightZeroNet has a lone weight 0 on one arc of each kind: an input, an
// output, a read arc and an inhibitor. go fires while r holds a token and b
// holds none, moving one token from p to q, so with b at 0 it fires twice and
// with b at 1 it never does.
func weightZeroNet(blocked int) map[string]any {
	place := func(n int) map[string]any { return map[string]any{"initial": []any{float64(n)}} }
	arc := func(from, to string, inhibit bool) map[string]any {
		return map[string]any{"source": from, "target": to, "weight": []any{float64(0)}, "inhibitTransition": inhibit}
	}
	return map[string]any{
		"@context": "https://pflow.xyz/schema", "@type": "PetriNet", "name": "weight 0 on every kind of arc",
		"places":      map[string]any{"p": place(2), "q": place(0), "r": place(1), "b": place(blocked)},
		"transitions": map[string]any{"go": map[string]any{}},
		"arcs":        []any{arc("p", "go", false), arc("go", "q", false), arc("go", "r", true), arc("b", "go", true)},
	}
}

// pflow_fire gives the marking the vector gives, colour by colour, and stops
// where the vector does; pflow_reachability finds no more and no fewer steps.
func TestMCPFiresTheEditorsVectors(t *testing.T) {
	for _, c := range firingCases(t) {
		var seq []any
		for i, f := range c.Fires {
			got := call(t, "pflow_fire", mustArgs(t, map[string]any{"net": c.Doc, "sequence": append(slices.Clone(seq), f.Transition)}))
			if got["fired"] != (f.Marking != nil) {
				t.Errorf("%s: step %d: fired %v, the vector's marking is %v", c.Name, i, got["fired"], f.Marking)
				break
			}
			if f.Marking == nil {
				if slices.Contains(got["enabled"].([]any), any(f.Transition)) {
					t.Errorf("%s: step %d: %s is listed as enabled", c.Name, i, f.Transition)
				}
				continue
			}
			seq = append(seq, f.Transition)
			marking := got["marking"].(map[string]any)
			for place, want := range f.Marking {
				for colour, n := range want {
					key := place
					if len(want) > 1 {
						key = ""
						for k := range marking {
							// "p.red": the vectors' colours are red, then blue
							if strings.HasPrefix(k, place+".") && strings.HasSuffix(k, []string{"red", "blue"}[colour]) {
								key = k
							}
						}
					}
					if marking[key] != float64(n) {
						t.Errorf("%s: step %d: %s colour %d holds %v, the vector says %d (%v)", c.Name, i, place, colour, marking[key], n, marking)
					}
				}
			}
		}
	}
}

// Every tool that states a fact about the net states it about the net the
// editor plays: weight 0 is 1 on an input, an output, a read arc and an inhibitor.
func TestMCPToolsReadWeightZeroAsOne(t *testing.T) {
	open, shut := weightZeroNet(0), weightZeroNet(1)
	ask := func(tool string, net map[string]any, more map[string]any) map[string]any {
		args := map[string]any{"net": net}
		for k, v := range more {
			args[k] = v
		}
		return call(t, tool, mustArgs(t, args))
	}

	if r := ask("pflow_reachability", open, nil); r["states"] != float64(3) || r["complete"] != true {
		t.Errorf("reachability: %v states, complete %v; want p to move to q twice", r["states"], r["complete"])
	}
	if r := ask("pflow_reachability", shut, nil); r["states"] != float64(1) || len(r["dead_transitions"].([]any)) != 1 {
		t.Errorf("reachability, inhibited: %v states, dead %v", r["states"], r["dead_transitions"])
	}
	if r := ask("pflow_info", shut, nil); len(r["enabled"].([]any)) != 0 {
		t.Errorf("info: %v is enabled, and b inhibits it", r["enabled"])
	}
	if r := ask("pflow_incidence", open, nil); mustJSON(t, r["matrix"]) != "[[0],[-1],[1],[0]]" {
		t.Errorf("incidence: %v", mustJSON(t, r["matrix"]))
	}
	v := ask("pflow_verify", open, map[string]any{"properties": []any{map[string]any{"kind": "invariant", "expr": "p + q == 2"}}})
	if s := v["verdicts"].([]any)[0].(map[string]any)["status"]; s != "proved" {
		t.Errorf("verify: p + q == 2 is %v", s)
	}
	if r := ask("pflow_validate", open, nil); r["valid"] != true {
		t.Errorf("validate: %v", r["errors"])
	}
	if r := ask("pflow_ssa", open, map[string]any{"t_end": 1000, "points": 2}); r["final"].(map[string]any)["q"] != float64(2) {
		t.Errorf("ssa: %v", r["final"])
	}

	// The workbench and game tools answer as for the net with the 1s written out.
	ones := func(net map[string]any) map[string]any {
		var out map[string]any
		if err := json.Unmarshal([]byte(mustJSON(t, net)), &out); err != nil {
			t.Fatal(err)
		}
		for _, a := range out["arcs"].([]any) {
			a.(map[string]any)["weight"] = []any{1.0}
		}
		return out
	}
	flow := weightZeroNet(0)
	flow["arcs"] = flow["arcs"].([]any)[:2]
	same := func(tool string, net map[string]any, more map[string]any) {
		z, o := ask(tool, net, more), ask(tool, ones(net), more)
		delete(z, "provenance") // names the net asked about by its CID
		delete(o, "provenance")
		if mustJSON(t, z) != mustJSON(t, o) {
			t.Errorf("%s: %v\nwith the 1s written out: %v", tool, mustJSON(t, z), mustJSON(t, o))
		}
	}
	same("pflow_sde", flow, map[string]any{"t_end": 2, "runs": 2})
	for _, net := range []map[string]any{flow, open, shut} {
		same("pflow_what_if", net, map[string]any{"place": "p", "t_end": 2, "runs": 3})
	}
	search := map[string]any{"parameters": []any{map[string]any{"transition": "go", "min": 1, "max": 2}}, "objectives": []any{map[string]any{"place": "q"}}, "samples": 3}
	same("pflow_optimize", flow, search)
	if r := ask("pflow_what_if", flow, map[string]any{"place": "p", "t_end": 1000}); r["finals"].([]any)[0].(map[string]any)["rows"].([]any)[2].([]any)[1] != float64(2) {
		t.Errorf("what_if: %v", mustJSON(t, r["finals"]))
	}
	// ... and the optimizer names a gate it cannot test, whatever its weight.
	args := map[string]any{"net": open}
	for k, v := range search {
		args[k] = v
	}
	if text := refusalOf(mcpPost(t, &Server{}, "", toolCall("pflow_optimize", mustArgs(t, args)))); !strings.Contains(text, "(go -o r)") || !strings.Contains(text, "(b -o go)") || !strings.Contains(text, "pflow_ssa") {
		t.Errorf("optimize with gates: %s", text)
	}

	// The rewrite holds, and names the caller's net as the original.
	for _, net := range []map[string]any{open, shut} {
		r := ask("pflow_rewrite", net, nil)
		if verdict := r["check"].(map[string]any)["verdict"]; verdict != "bisimilar" {
			t.Errorf("rewrite: %v", r["check"])
		}
		if cid := ask("pflow_cid", net, nil)["cid"]; r["original_cid"] != cid {
			t.Errorf("rewrite: original_cid %v, the net is %v", r["original_cid"], cid)
		}
	}
	plain := map[string]any{"@context": "https://pflow.xyz/schema", "@type": "PetriNet",
		"places": map[string]any{"p": map[string]any{"initial": []any{1.0}}}, "transitions": map[string]any{"t": map[string]any{}},
		"arcs": []any{map[string]any{"source": "p", "target": "t", "weight": []any{0.0}}}}
	if r := ask("pflow_rewrite", plain, nil); r["cid"] != r["original_cid"] || mustJSON(t, r["net"]) != mustJSON(t, plain) {
		t.Errorf("rewrite: a net with nothing to rewrite came back changed: %v", mustJSON(t, r["net"]))
	}

	// The Lean net has the inhibitor: without it, q could reach 2 and the
	// certificate would be about another net.
	lean := ask("pflow_lean", shut, map[string]any{"check": false, "properties": []any{map[string]any{"kind": "unreachable", "target": map[string]any{"q": 1}}}})
	if src, _ := lean["lean_source"].(string); !strings.Contains(src, "inh") {
		t.Errorf("lean: no inhibitor in the file:\n%s", src)
	}
	if p := lean["properties"].([]any)[0].(map[string]any); p["if_lean_passes"] != "proved" {
		t.Errorf("lean: %v", p)
	}
}

// A game whose weight-1 arcs are written as 0 has the same value and best move.
func TestMCPGameReadsWeightZeroAsOne(t *testing.T) {
	one := gameFixture(t, "game-tic-tac-toe.jsonld")
	var doc map[string]any
	if err := json.Unmarshal([]byte(one), &doc); err != nil {
		t.Fatal(err)
	}
	zeros := 0
	for _, a := range doc["arcs"].([]any) {
		if arc := a.(map[string]any); mustJSON(t, arc["weight"]) == "[1]" {
			arc["weight"] = []any{0.0}
			zeros++
		}
	}
	if zeros == 0 {
		t.Fatal("no weight-1 arc in the fixture")
	}
	ask := func(tool, net string) map[string]any {
		_, out := mcpCall(t, &Server{}, toolCall(tool, `{"net":`+net+`,`+gameRulesJSON+`}`))
		answer := structured(t, out)
		delete(answer, "provenance") // names the net asked about by its CID
		return answer
	}
	for _, tool := range []string{"pflow_game_value", "pflow_game_move"} {
		want, got := ask(tool, one), ask(tool, mustJSON(t, doc))
		if mustJSON(t, got) != mustJSON(t, want) {
			t.Errorf("%s: %v, with the 1s written out %v", tool, mustJSON(t, got), mustJSON(t, want))
		}
	}
}

// The page plays the net itself, by the weights it is given, and its engine
// reads the source net: both must be the net the verdicts are about.
func TestArtifactPlaysWeightZeroAsOne(t *testing.T) {
	node, nodeErr := exec.LookPath("node")
	for name, net := range map[string]map[string]any{"open": weightZeroNet(0), "shut": weightZeroNet(1)} {
		_, page := artifactCall(t, `{"net":`+mustJSON(t, net)+`,"engine":"wasm-inline"}`)
		d := pageData(t, page)
		for _, a := range d["net"].(map[string]any)["arcs"].([]any) {
			if w := a.(map[string]any)["weight"]; w != float64(1) {
				t.Errorf("%s: the page fires %v at weight %v", name, a, w)
			}
		}
		if nodeErr != nil {
			continue
		}
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "data.json"), []byte(mustJSON(t, d)), 0o644)
		os.WriteFile(filepath.Join(dir, "engine.wasm"), artifactEngine, 0o644)
		os.WriteFile(filepath.Join(dir, "h.mjs"), []byte(`import { readFileSync } from "node:fs";
const dir = process.argv[2], D = JSON.parse(readFileSync(dir + "/data.json", "utf8"));
const x = (await WebAssembly.instantiate(readFileSync(dir + "/engine.wasm"), {})).instance.exports;
const b = new TextEncoder().encode(JSON.stringify({ net: D.source, max_states: 100 })), p = x.alloc(b.length);
new Uint8Array(x.memory.buffer, p, b.length).set(b);
const r = x.analyze(p, b.length);
const a = JSON.parse(new TextDecoder().decode(new Uint8Array(x.memory.buffer, Number(r >> 32n), Number(r & 0xffffffffn))));
console.log(JSON.stringify([a.state_count, D.analysis.states]));
process.exit(a.state_count === D.analysis.states ? 0 : 1);
`), 0o644)
		if out, err := exec.Command(node, filepath.Join(dir, "h.mjs"), dir).CombinedOutput(); err != nil {
			t.Errorf("%s: the page's engine and go-pflow count different states: %v\n%s", name, err, out)
		}
	}
}

// A guard is refused by every tool that would have to fire past it, by name
// and with the path that evaluates one (rubric check C3). Tools that only
// name, keep, link or draw the net still take it, so a stored guarded net opens.
func TestMCPGuardedNetIsRefusedNotFiredUnguarded(t *testing.T) {
	one := `,"properties":[{"kind":"bounded"}]`
	refuse := map[string]string{
		"pflow_check": "", "pflow_simulate": "", "pflow_reachability": "", "pflow_fire": `,"sequence":["go"]`,
		"pflow_info": "", "pflow_validate": "", "pflow_verify": one, "pflow_invariants": "", "pflow_incidence": "",
		"pflow_ssa": "", "pflow_rate_scan": `,"transition":"go","from":1,"to":2`, "pflow_rewrite": "", "pflow_artifact": "",
		"pflow_lean": one + `,"check":false`, "pflow_sde": "", "pflow_what_if": `,"place":"p"`,
		"pflow_optimize": `,"parameters":[{"transition":"go","min":1,"max":2}],"objectives":[{"place":"q","sense":"max"}]`,
	}
	for tool, more := range refuse {
		body := mcpPost(t, &Server{}, "", toolCall(tool, `{"net":`+refusalGuardNet+more+`}`))
		text := refusalOf(body)
		if tool == "pflow_check" {
			var out map[string]any
			json.Unmarshal(body.Body.Bytes(), &out)
			text, _ = structured(t, out)["parse"].(string)
		}
		for _, w := range []string{"guard", "go", "pflow-rs"} {
			if !strings.Contains(text, w) {
				t.Errorf("%s: the refusal should say %q: %.300q", tool, w, body.Body.String())
			}
		}
	}
	for tool, more := range map[string]string{"pflow_cid": "", "pflow_export": "", "pflow_links": ""} {
		if text := refusalOf(mcpPost(t, &Server{}, "", toolCall(tool, `{"net":`+refusalGuardNet+more+`}`))); text != "" {
			t.Errorf("%s refuses a guarded net: %s", tool, text)
		}
	}
	// An empty guard is no guard.
	empty := strings.Replace(refusalGuardNet, "amount <= balance", "", 1)
	if r := call(t, "pflow_reachability", `{"net":`+empty+`}`); r["states"] != float64(2) {
		t.Errorf("an empty guard: %v", r)
	}
}
