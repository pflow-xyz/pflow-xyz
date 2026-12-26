package main

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/pflow-xyz/pflow-xyz/internal/notation"
)

func approvalDesk(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../public/catalog/nets/part-approval.jsonld")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// One net, three ways in, the same read-back: pflow_info, pflow_edit and the
// page's endpoint.
func TestReadBackIsOneAnswerEverywhere(t *testing.T) {
	s, net := &Server{}, approvalDesk(t)
	_, out := mcpCall(t, s, toolCall("pflow_info", `{"net":`+net+`,"read_back":true}`))
	info := structured(t, out)
	checkProvenance(t, "pflow_info", info)
	want, _ := info["read_back"].(map[string]any)
	if want == nil || !strings.HasPrefix(want["text"].(string), `Here is what your model "Approval desk" says.`) || want["note"] != notation.ReadBackNote {
		t.Fatalf("pflow_info read_back: %v", want)
	}
	if info["places"] == nil || info["enabled"] == nil {
		t.Errorf("the summary is gone: %v", keysOf(info))
	}
	_, out = mcpCall(t, s, toolCall("pflow_edit", `{"net":`+net+`,"ops":[]}`))
	if got := structured(t, out)["read_back"]; !reflect.DeepEqual(got, any(want)) {
		t.Errorf("pflow_edit reads it back as\n%v\npflow_info as\n%v", got, want)
	}
	code, page := notationPost(t, s, `{"net":`+net+`,"read_back":true}`)
	if code != 200 || !reflect.DeepEqual(page["read_back"], any(want)) {
		t.Errorf("/api/notation (net): %d %v", code, page["read_back"])
	}
	code, page = notationPost(t, s, `{"text":`+jsonString(page["text"].(string))+`,"read_back":true}`)
	if code != 200 || !reflect.DeepEqual(page["read_back"], any(want)) {
		t.Errorf("/api/notation (text): %d %v", code, page["read_back"])
	}

	// Only when asked for, where it is an option.
	_, out = mcpCall(t, s, toolCall("pflow_info", `{"net":`+net+`}`))
	if structured(t, out)["read_back"] != nil {
		t.Error("pflow_info reads back unasked")
	}
	if _, page = notationPost(t, s, `{"net":`+net+`}`); page["read_back"] != nil {
		t.Error("/api/notation reads back unasked")
	}
	code, page = notationPost(t, s, `{"text":"#! pflow 1\nnet \"x\"\na -> b\n","read_back":true}`)
	if rb, there := page["read_back"]; code != 200 || !there || rb != nil {
		t.Errorf("a text with an error: %d %v", code, page)
	}
	if code, page = notationPost(t, s, `{"net":{"places":[]},"read_back":true}`); code != 400 {
		t.Errorf("a net in another shape: %d %v", code, page)
	}
}

// A run given to the read-back ends where pflow_fire says it does.
func TestReadBackReplaysWithPflowFire(t *testing.T) {
	s, net := &Server{}, approvalDesk(t)
	for _, seq := range []string{`["approve"]`, `["approve","reject","approve"]`} {
		_, out := mcpCall(t, s, toolCall("pflow_fire", `{"net":`+net+`,"sequence":`+seq+`}`))
		fired := structured(t, out)
		_, out = mcpCall(t, s, toolCall("pflow_info", `{"net":`+net+`,"scenario":`+seq+`}`))
		rb := structured(t, out)["read_back"].(map[string]any)
		run := rb["scenario"].(map[string]any)
		for _, k := range []string{"fired", "failed_at", "failed_transition", "marking"} {
			if !reflect.DeepEqual(run[k], fired[k]) {
				t.Errorf("%s: %s is %v, pflow_fire says %v", seq, k, run[k], fired[k])
			}
		}
		if run["chosen_by"] != "caller" || !strings.Contains(rb["text"].(string), "The run you gave") {
			t.Errorf("%s: %v", seq, rb)
		}
		code, page := notationPost(t, s, `{"net":`+net+`,"scenario":`+seq+`}`)
		if code != 200 || !reflect.DeepEqual(page["read_back"], any(rb)) {
			t.Errorf("/api/notation %s: %d %v", seq, code, page["read_back"])
		}
	}
	if code, page := notationPost(t, s, `{"net":`+net+`,"scenario":["nope"]}`); code != 400 || !strings.Contains(fmt.Sprint(page), "the net has approve, reject") {
		t.Errorf("an unknown step: %d %v", code, page)
	}
}

// The read-back never pushes an answer over its budget: pflow_edit's net comes
// back whole at every size it came back whole at before.
func TestReadBackKeepsToTheAnswerBudget(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, places := range []int{10, 270, 278, 284, 290, 300, 330} {
		var ops []string
		for i := 0; i < places; i++ {
			ops = append(ops, fmt.Sprintf(`{"op":"add_place","id":"p%d","initial":1,"label":"%s"}`, i, strings.Repeat("x", 90)))
		}
		_, out := mcpCall(t, &Server{}, toolCall("pflow_edit", `{"ops":[`+strings.Join(ops, ",")+`]}`))
		got := structured(t, out)
		delete(got, "provenance")
		rb, _ := got["read_back"].(map[string]any)
		switch {
		case got["truncated"] == true:
			seen["cut"] = true
			inner := got["result"].(map[string]any)
			if inner["read_back"] != nil || inner["read_back_omitted"] != nil {
				t.Errorf("%d places: a cut answer still spends room on the read-back", places)
			}
			continue
		case rb != nil && rb["can_happen"] != nil:
			seen["whole"] = true
		case rb != nil:
			seen["words"] = true
		case got["read_back_omitted"] != nil:
			seen["omitted"] = true
		}
		if n := encodedLen(got); n > mcpAnswerBytes {
			t.Errorf("%d places: %d bytes, over the %d an answer has", places, n, mcpAnswerBytes)
		}
	}
	t.Logf("%v", seen)
	if !seen["whole"] || !seen["cut"] || !seen["words"] && !seen["omitted"] {
		t.Errorf("the sizes do not reach every case: %v", seen)
	}

	// addReadBack alone, at every distance from the budget.
	rb, err := readBack(json.RawMessage(approvalDesk(t)), nil)
	if err != nil {
		t.Fatal(err)
	}
	for room := 0; room < 3000; room += 50 {
		out := map[string]any{"net": ""}
		out["net"] = strings.Repeat("x", mcpAnswerBytes-encodedLen(out)-room)
		addReadBack(out, rb)
		if n := encodedLen(out); n > mcpAnswerBytes {
			t.Errorf("with %d bytes of room the answer is %d, over %d", room, n, mcpAnswerBytes)
		}
	}
}

// A net whose listing fills pflow_info's answer still gets its words.
func TestReadBackOfALargeNetHasItsWords(t *testing.T) {
	t.Parallel()
	places := map[string]any{}
	for i := 0; i < 700; i++ {
		places[fmt.Sprintf("some_counted_thing_%d", i)] = map[string]any{"initial": []any{1}}
	}
	args, _ := json.Marshal(map[string]any{"net": map[string]any{"places": places, "transitions": map[string]any{}, "arcs": []any{}}, "read_back": true})
	_, out := mcpCall(t, &Server{}, toolCall("pflow_info", string(args)))
	got := structured(t, out)
	rb, _ := got["read_back"].(map[string]any)
	if got["truncated"] == true || rb == nil || !strings.Contains(rb["text"].(string), "It keeps count of 700 things") || got["listing_omitted"] == nil {
		t.Errorf("a large net: %v %.300v", keysOf(got), rb)
	}
}

// What the tools say about the read-back: whose words, whose judgment, and no
// verdict on the model.
func TestReadBackDescriptions(t *testing.T) {
	judging := regexp.MustCompile(`(?i)\bcorrect(ly|ness)?\b|\bmodel is (right|good|valid)\b|\bguarantee\w*`)
	found := 0
	for _, tool := range allMCPTools() {
		if tool.Name != "pflow_info" && tool.Name != "pflow_edit" {
			continue
		}
		found++
		for _, want := range []string{"read_back", "the engine's output", "the person's judgment, or their own AI's"} {
			if !strings.Contains(tool.Description, want) {
				t.Errorf("%s's description does not say %q", tool.Name, want)
			}
		}
		texts := schemaDescriptions(tool.InputSchema)
		texts["description"] = tool.Description
		for where, text := range texts {
			if m := judging.FindString(text); m != "" {
				t.Errorf("%s's %s says %q", tool.Name, where, m)
			}
		}
	}
	if found != 2 {
		t.Errorf("found %d of the 2 tools", found)
	}
}
