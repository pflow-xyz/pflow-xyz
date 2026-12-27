package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Plain answers in the hosted tools (docs/roadmap-rubric.md item 3.2). The
// sentences themselves are held to the site's by testdata/plain-cases.json
// (internal/plain, public/petri-plain_test.ts).

func modelTermsOf(t *testing.T) func(string) []string {
	t.Helper()
	terms := map[string]bool{}
	for _, list := range regexp.MustCompile(`(?s)(?:MODEL|VERDICT)_TERMS = Object\.freeze\(\[(.*?)\]`).FindAllStringSubmatch(readPublicPage(t, "petri-place.js"), -1) {
		for _, q := range regexp.MustCompile(`'([a-z]+)'`).FindAllStringSubmatch(list[1], -1) {
			terms[q[1]] = true
		}
	}
	if !terms["deadlock"] || !terms["marking"] || !terms["refuted"] {
		t.Fatalf("read %d model terms", len(terms))
	}
	word := regexp.MustCompile(`[a-z]+`)
	return func(text string) (found []string) {
		for _, w := range word.FindAllString(strings.ToLower(text), -1) {
			if terms[w] {
				found = append(found, w)
			}
		}
		return found
	}
}

func plainOf(t *testing.T, tool string, args map[string]any) (answer map[string]any, sentences []string) {
	t.Helper()
	var run mcpRun
	for _, tl := range allMCPTools() {
		if tl.Name == tool {
			run = tl.run
		}
	}
	if run == nil {
		t.Fatalf("no tool %s", tool)
	}
	out, err := run(&Server{}, anyone(), args)
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	raw, err := json.Marshal(withPlainWords(tool, args, out))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		t.Fatal(err)
	}
	said, _ := answer[plainField].(map[string]any)
	if said == nil {
		return answer, nil
	}
	if about, _ := said["about"].(string); !strings.Contains(about, "model as drawn") {
		t.Errorf("%s: about = %q", tool, about)
	}
	for _, s := range said["answers"].([]any) {
		sentences = append(sentences, s.(string))
	}
	return answer, sentences
}

func TestPlainWordsEveryKindOverTheCatalog(t *testing.T) {
	leaks := modelTermsOf(t)
	catalog, _ := filepath.Glob("../../public/catalog/nets/*.jsonld")
	landing, _ := filepath.Glob("../../examples/landing/*.jsonld")
	files := append(catalog, landing...)
	if len(files) < 10 {
		t.Fatalf("found %d nets", len(files))
	}
	statuses := map[string]bool{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var net map[string]any
		if err := json.Unmarshal(raw, &net); err != nil {
			t.Fatal(err)
		}
		ids := sortedKeys(net["places"].(map[string]any))
		if len(ids) < 2 {
			continue
		}
		a, b := ids[0], ids[1]
		var props []any
		for _, kind := range verifyKinds {
			p := map[string]any{"kind": string(kind)}
			switch kind {
			case "reachable", "unreachable":
				p["target"] = map[string]any{a: 1.0}
			case "invariant":
				p["expr"] = `"` + a + `" >= 0`
			case "mutual-exclusion":
				p["places"] = []any{a, b}
			}
			props = append(props, p)
		}
		slices.SortFunc(props, func(x, y any) int {
			return strings.Compare(x.(map[string]any)["kind"].(string), y.(map[string]any)["kind"].(string))
		})
		props = append(props, map[string]any{"kind": "bounded", "bound": 1.0}, map[string]any{"kind": "reachable", "target": map[string]any{b: 98765.0}},
			map[string]any{"kind": "invariant", "expr": `"` + a + `" + "` + b + `" <= 0`})

		// The net's own names may be anything: they are taken out before the words are looked at.
		table, words, err := plainWords(map[string]any{"net": net})
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		places, steps := words.Names()
		var names []string
		for _, m := range []map[string]string{places, steps} {
			for _, n := range m {
				names = append(names, n)
			}
		}
		slices.SortFunc(names, func(x, y string) int { return len(y) - len(x) })
		check := func(where, s string) {
			t.Helper()
			for _, n := range names {
				s = strings.ReplaceAll(s, n, "…")
			}
			if s == "" || strings.ContainsAny(s, "{}") {
				t.Errorf("%s: %q", where, s)
			}
			if found := leaks(s); found != nil {
				t.Errorf("%s says %q: %s", where, found, s)
			}
		}
		check("about", table.ModelNote)
		for _, max := range []float64{300, 2} {
			args := map[string]any{"net": net, "properties": props, "max_states": max}
			answer, said := plainOf(t, "pflow_verify", args)
			verdicts := answer["verdicts"].([]any)
			if len(said) != len(verdicts) {
				t.Fatalf("%s: %d sentences for %d verdicts", f, len(said), len(verdicts))
			}
			for i, s := range said {
				v := verdicts[i].(map[string]any)
				kind, status := v["property"].(map[string]any)["kind"].(string), v["status"].(string)
				statuses[kind+" "+status] = true
				check(f+" "+kind+" "+status, s)
				if open := strings.Contains(s, "neither a yes nor a no"); open != (status == "unknown") {
					t.Errorf("%s %s is %s and says %q", f, kind, status, s)
				}
			}
			_, said = plainOf(t, "pflow_reachability", map[string]any{"net": net, "max_states": max})
			if len(said) != 1 {
				t.Fatalf("%s: reachability says %q", f, said)
			}
			check(f+" pflow_reachability", said[0])
		}
		if _, said := plainOf(t, "pflow_invariants", map[string]any{"net": net}); len(said) != 1 {
			t.Errorf("%s: invariants say %q", f, said)
		} else {
			check(f+" pflow_invariants", said[0])
		}
	}
	for _, kind := range verifyKinds {
		found := 0
		for _, s := range []string{"proved", "refuted", "unknown"} {
			if statuses[string(kind)+" "+s] {
				found++
			}
		}
		if found < 2 {
			t.Errorf("%s was answered in %d ways: the sweep does not exercise it", kind, found)
		}
	}
}

func outro(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile("../../public/catalog/nets/teach-lost-outro.jsonld")
	if err != nil {
		t.Fatal(err)
	}
	var net map[string]any
	if err := json.Unmarshal(raw, &net); err != nil {
		t.Fatal(err)
	}
	return net
}

func TestPlainWordsAddAFieldAndChangeNone(t *testing.T) {
	net := outro(t)
	for tool, args := range map[string]map[string]any{
		"pflow_verify":       {"net": net, "properties": []any{map[string]any{"kind": "unreachable", "target": map[string]any{"in_section_outro": 1.0}}}},
		"pflow_reachability": {"net": net},
		"pflow_invariants":   {"net": net},
	} {
		with, said := plainOf(t, tool, args)
		if len(said) != 1 {
			t.Fatalf("%s says %q", tool, said)
		}
		var run mcpRun
		for _, tl := range allMCPTools() {
			if tl.Name == tool {
				run = tl.run
				if !strings.Contains(tl.Description, plainField) {
					t.Errorf("%s does not say what %s is", tool, plainField)
				}
			}
		}
		out, err := run(&Server{}, anyone(), args)
		if err != nil {
			t.Fatal(err)
		}
		before, _ := answerObject(out)
		delete(with, plainField)
		b, _ := json.Marshal(before)
		w, _ := json.Marshal(with)
		var x, y any
		json.Unmarshal(b, &x)
		json.Unmarshal(w, &y)
		bx, _ := json.Marshal(x)
		wy, _ := json.Marshal(y)
		if string(bx) != string(wy) {
			t.Errorf("%s: another field changed\n%s\n%s", tool, bx, wy)
		}
	}
	if _, said := plainOf(t, "pflow_invariants", map[string]any{"net": net, "kind": "t"}); said != nil {
		t.Errorf("kind t has no sentence, and says %q", said)
	}
	if _, said := plainOf(t, "pflow_info", map[string]any{"net": net}); said != nil {
		t.Errorf("pflow_info says %q", said)
	}
}

func TestPlainWordsWithAVocabulary(t *testing.T) {
	args := map[string]any{"net": outro(t),
		"properties": []any{map[string]any{"kind": "unreachable", "target": map[string]any{"in_section_outro": 1.0}}},
		"vocabulary": map[string]any{"places": map[string]any{"in_section_outro": []any{"song/the big finish"}}, "constraints": []any{}}}
	_, said := plainOf(t, "pflow_verify", args)
	if want := "This never happens: the big finish. The engine checked all 7 situations the model can get into."; len(said) != 1 || said[0] != want {
		t.Errorf("says %q, want %q", said, want)
	}
	out, err := mcpInfo(&Server{}, anyone(), map[string]any{"net": args["net"], "read_back": true, "vocabulary": args["vocabulary"]})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	var info struct {
		ReadBack struct {
			Text string `json:"text"`
		} `json:"read_back"`
	}
	json.Unmarshal(raw, &info)
	if !strings.Contains(info.ReadBack.Text, "the big finish") {
		t.Errorf("the read-back does not use the vocabulary:\n%s", info.ReadBack.Text)
	}
	for _, tl := range allMCPTools() {
		if !slices.Contains([]string{"pflow_verify", "pflow_reachability", "pflow_invariants", "pflow_info"}, tl.Name) {
			continue
		}
		if _, err := tl.run(&Server{}, anyone(), map[string]any{"net": args["net"], "properties": args["properties"], "vocabulary": []any{"no"}}); err == nil || !strings.HasPrefix(err.Error(), "vocabulary: ") {
			t.Errorf("%s with a vocabulary that is a list: %v", tl.Name, err)
		}
	}
}

// An answer that fills its budget goes without the words: they never cause a cut.
func TestPlainWordsNeverCutAnAnswer(t *testing.T) {
	args := map[string]any{"net": outro(t)}
	big := map[string]any{"states": 7, "complete": true, "bounded": true, "deadlocks": 0, "padding": strings.Repeat("x", mcpAnswerBytes-100)}
	if out := withPlainWords("pflow_reachability", args, big); len(out.(map[string]any)) != len(big) {
		t.Error("the words were added to an answer with no room for them")
	}
}
