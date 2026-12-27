package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Programs of another language whose nets are in the catalog
// (docs/roadmap-rubric.md item 3.3). A net here is what the language's own tool
// makes of the program, so it is held to its content ID and to the program
// beside it, and what a lesson says of it is asked of the engine.

const lostOutroCID = "z4EBG9j2BobWkUk5MAehMsYHeqj1cu6xNaie1jkMPFusw4HBWjT"

type catalogProgram struct {
	ID         string `json:"id"`
	Language   string `json:"language"`
	File       string `json:"file"`
	SHA256     string `json:"sha256"`
	Source     string `json:"source"`
	Commit     string `json:"commit"`
	MadeBy     string `json:"made_by"`
	ProgramCID string `json:"program_cid"`
	CID        string `json:"cid"`
	Net        string `json:"net"`
	LeftOut    []struct {
		What string `json:"what"`
		Why  string `json:"why"`
	} `json:"left_out"`
}

func catalogPrograms(t *testing.T) []catalogProgram {
	t.Helper()
	var index struct {
		Programs []catalogProgram `json:"programs"`
	}
	if err := json.Unmarshal([]byte(readRepoFile(t, "public/catalog/programs.json")), &index); err != nil {
		t.Fatal(err)
	}
	if len(index.Programs) == 0 {
		t.Fatal("public/catalog/programs.json lists no program")
	}
	return index.Programs
}

// The net of a program is the file its language's tool wrote: a hand edit makes
// another content ID, and the program beside it is the one that was lowered.
func TestProgramNetsAreHeldToTheirCID(t *testing.T) {
	s := &Server{}
	listed := readRepoFile(t, "public/files.bzl")
	want := map[string]string{"lost-outro": lostOutroCID}
	onDisk, _ := filepath.Glob(filepath.Join(catalogPublic, catalogDir, "programs", "*"))
	programs := catalogPrograms(t)
	if len(onDisk) != len(programs) || len(programs) != len(want) {
		t.Errorf("%d program files, %d in programs.json, %d held here", len(onDisk), len(programs), len(want))
	}
	inCatalog := map[string]string{}
	for _, n := range readCatalog(t).Teaching {
		inCatalog[n.ID] = n.Net.CID
	}
	for _, p := range programs {
		if p.CID != want[p.ID] || inCatalog[p.ID] != p.CID {
			t.Errorf("%s: programs.json says %s, the catalog %s, this test %s", p.ID, p.CID, inCatalog[p.ID], want[p.ID])
		}
		_, out := mcpCall(t, s, toolCall("pflow_cid", `{"net":`+readRepoFile(t, "public/"+p.Net)+`}`))
		if got := structured(t, out)["cid"]; got != p.CID {
			t.Errorf("%s seals to %v, not %s: lower the program again (scripts/lower-program.mjs), never edit the net", p.Net, got, p.CID)
		}
		source, err := os.ReadFile(filepath.Join(catalogPublic, p.File))
		if err != nil {
			t.Fatal(err)
		}
		if sum := sha256.Sum256(source); hex.EncodeToString(sum[:]) != p.SHA256 {
			t.Errorf("%s is not the program that was lowered", p.File)
		}
		if len(p.Commit) != 40 || !strings.HasPrefix(p.Source, "https://github.com/stackdump/beatscript/blob/"+p.Commit+"/") {
			t.Errorf("%s: its source %s is not pinned to the commit %q that made the net", p.ID, p.Source, p.Commit)
		}
		if len(p.LeftOut) == 0 {
			t.Errorf("%s does not say what its net leaves out", p.ID)
		}
		for _, f := range []string{"catalog/programs.json", p.File, p.Net} {
			if !strings.Contains(listed, `"`+f+`"`) {
				t.Errorf("public/files.bzl does not list %q", f)
			}
		}
	}
}

// The track's names in the net are the program's own: sections, decks, parts
// and the text of its lines.
func TestLostOutroSpeaksTheProgramsWords(t *testing.T) {
	var net struct {
		Places, Transitions map[string]struct {
			Label string `json:"label"`
		}
	}
	if err := json.Unmarshal(teachingNets(t)["teach-lost-outro.jsonld"], &net); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{
		"bar0": "intro, from bar 0", "bar2": "call, from bar 2", "bar6": "reply, from bar 6", "in_section_outro": "section outro",
		"A_kick": "deck A kick plays", "A_bass": "deck A bass plays", "B_bass": "deck B bass plays",
		"line0": "master: filter lp 400 -> 8000 over 2 bars is running",
	} {
		if got := net.Places[id].Label; got != want {
			t.Errorf("%s is labelled %q, want %q", id, got, want)
		}
	}
	for id, s := range net.Places {
		if s.Label == "" {
			t.Errorf("%s has no label", id)
		}
	}
	for id, s := range net.Transitions {
		if s.Label == "" {
			t.Errorf("%s has no label", id)
		}
	}
	if got := net.Transitions["again"].Label; !strings.Contains(got, "back to bar 2") {
		t.Errorf("the loop is labelled %q", got)
	}
}

// The dead steps come out of a map in go-pflow; the answer lists them in one order, whoever asks and however often.
func TestReachabilityListsDeadStepsInOneOrder(t *testing.T) {
	raw, _ := catalogNetByCID(lostOutroCID)
	for range 40 {
		out := call(t, "pflow_reachability", `{"net":`+string(raw)+`}`)
		if got := strings.Join(names(out["dead_transitions"]), " "); got != "to_arrangement_close to_section_outro" {
			t.Fatalf("dead_transitions: %s", got)
		}
	}
}

// What the track teaches, by the engine: where it is, what comes in, that it
// loops for ever, that the outro is never heard, and that the basses take turns.
func TestLostOutroTeachesItsFacts(t *testing.T) {
	raw := teachingNets(t)["teach-lost-outro.jsonld"]
	marked := func(steps ...string) string {
		out := call(t, "pflow_fire", mustArgs(t, map[string]any{"net": json.RawMessage(raw), "sequence": steps}))
		if out["fired"] != true {
			t.Fatalf("%v does not fire: %v", steps, out)
		}
		on := []string{}
		for id, n := range markingOf(t, out) {
			if n != float64(0) {
				on = append(on, fmt.Sprintf("%s=%v", id, n))
			}
		}
		sort.Strings(on)
		return strings.Join(on, " ")
	}
	once := []string{"to_bar0", "to_bar2", "to_bar4", "to_bar6", "to_bar7", "to_bar9"}
	for steps, want := range map[int]string{
		1: "A_kick=1 bar0=1", 2: "A_bass=1 A_kick=1 bar2=1 line0=1", 3: "A_bass=1 A_kick=1 bar4=1", 4: "A_kick=1 B_bass=1 bar6=1",
	} {
		if got := marked(once[:steps]...); got != want {
			t.Errorf("after %v: %s, want %s", once[:steps], got, want)
		}
	}
	if got := marked(append(once, "again")...); got != marked(once[:2]...) {
		t.Errorf("the loop leads to %s, not back to the start of the call", got)
	}
	reach := call(t, "pflow_reachability", mustArgs(t, map[string]any{"net": json.RawMessage(raw)}))
	dead := names(reach["dead_transitions"])
	sort.Strings(dead)
	if reach["complete"] != true || reach["deadlock_free"] != true || fmt.Sprint(dead) != "[to_arrangement_close to_section_outro]" {
		t.Errorf("complete=%v deadlock_free=%v, never happens: %v", reach["complete"], reach["deadlock_free"], dead)
	}
	turns := func(a, b string) map[string]any {
		out := call(t, "pflow_verify", mustArgs(t, map[string]any{"net": json.RawMessage(raw), "properties": []any{
			map[string]any{"kind": "mutual-exclusion", "places": []any{a, b}, "bound": 1}}}))
		return out["verdicts"].([]any)[0].(map[string]any)
	}
	if v := turns("A_bass", "B_bass"); v["status"] != "proved" || v["method"] != "structural" {
		t.Errorf("the two basses: %v", v)
	}
	if v := turns("A_kick", "B_bass"); v["status"] != "refuted" {
		t.Errorf("the kick and deck B's bass play together, so this check should be refuted: %v", v)
	}
}
