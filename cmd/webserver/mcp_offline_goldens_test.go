package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/pflow-xyz/go-pflow/composite"
	"github.com/pflow-xyz/pflow-xyz/internal/ontology"
	"github.com/pflow-xyz/pflow-xyz/internal/seal"
	"github.com/pflow-xyz/pflow-xyz/internal/tutorial"
)

// What the offline mirror is held to (docs/roadmap-rubric.md item 3.4).
//
// pflow-rs's pflow-hosted crate answers the hosted tools with no network. For
// the tutorial, the joined parts catalog and the provenance record it needs two
// things from here, and both are written by this file and by nobody's hand:
//
//	tutorial_lessons.json  the words. Every line a lesson can say, its choices,
//	                       its engine call and what a review changes, out of
//	                       mcp_tutorial_lessons.go. The mirror embeds this file,
//	                       so the wording has one source: the Go tables.
//	tutorial_goldens.json  the answers. Calls to pflow_tour's tutorial and to
//	                       pflow_bundle_parts with what the handlers return, and
//	                       calls with the `call` half of their provenance.
//
//	go test ./cmd/webserver -run TestOfflineMirrorFiles
//	PFLOW_UPDATE_OFFLINE=1 go test ./cmd/webserver -run TestOfflineMirrorFiles
//
// The first fails when a file is stale, the second rewrites it. A lesson whose
// words change here is stale there until the mirror re-copies the file, and its
// lock says so.

const (
	offlineLessonsFile = "../../parity/native/tutorial_lessons.json"
	offlineGoldensFile = "../../parity/native/tutorial_goldens.json"
)

func sayJSON(s say) map[string]any {
	return map[string]any{"outcome": s.outcome, "model": s.model, "math": s.math}
}

// questionJSON is a question with everything the engine call and the reveal
// need. How the engine's result is read (`read`) is code and is not here; what
// it must read as (`expect`) is.
func questionJSON(l ontology.Lesson, run tutorialLesson, q tutorialQuestion) (map[string]any, error) {
	out := map[string]any{"text": q.text, "reveal": sayJSON(q.reveal)}
	if tutorial.Free(l) {
		return out, nil
	}
	choices := []any{}
	for _, c := range q.choices {
		choices = append(choices, map[string]any{"id": c.ID, "text": c.Text, "value": c.value})
	}
	out["choices"], out["args"], out["expect"], out["targets"] = choices, q.args, q.expect, q.targets
	if q.second != nil {
		// The second call may be made of the first one's answer, so it is
		// written as it was made.
		_, _, engine, err := tutorialAnswer(&Server{}, anyone(), l, run, q)
		if err != nil {
			return nil, err
		}
		result, _ := engine["result"].(map[string]any)
		args, err := q.second.args(result)
		if err != nil {
			return nil, err
		}
		if q.second.as == "compared_with" {
			out["base"] = args
		} else {
			out["second"] = map[string]any{"as": q.second.as, "tool": q.second.tool, "args": args}
		}
	}
	if q.change != nil || q.instances != nil {
		m, err := modelOf(l, run, q)
		if err != nil {
			return nil, err
		}
		out["changed_net"] = map[string]any{"cid": m.cid, "net": m.net}
		if m.bundle != nil {
			out["changed_bundle"] = m.bundle
		}
	}
	return out, nil
}

func offlineLessons() (map[string]any, error) {
	st, err := loadTutorial()
	if err != nil {
		return nil, err
	}
	lessons := []any{}
	for _, run := range tutorialLessons {
		var l ontology.Lesson
		on := []any{}
		for _, s := range st.paths {
			if found, ok := s.Lesson(run.id); ok {
				l, on = found, append(on, s.Path.ID)
			}
		}
		if len(on) == 0 {
			return nil, fmt.Errorf("lesson %s is on no path", run.id)
		}
		ask, err := questionJSON(l, run, run.ask)
		if err != nil {
			return nil, err
		}
		row := map[string]any{"id": run.id, "setup": sayJSON(run.setup), "simplify": run.simplify, "ask": ask, "paths": on}
		if run.instances != nil {
			m, err := modelOf(l, run, tutorialQuestion{})
			if err != nil {
				return nil, err
			}
			row["bundle"] = m.bundle
		}
		if !tutorial.Free(l) {
			row["tool"] = run.tool
			if row["review"], err = questionJSON(l, run, run.review); err != nil {
				return nil, err
			}
		}
		lessons = append(lessons, row)
	}
	rungs := []any{}
	for _, w := range wordRungs {
		rungs = append(rungs, map[string]any{"id": w.id, "use": w.use})
	}

	// Lines that stand inside the handlers are read off an answer, so they are
	// the ones a caller gets.
	answer := func(in map[string]any) (map[string]any, error) {
		out, err := mcpTour(&Server{}, anyone(), map[string]any{"tutorial": in})
		if err != nil {
			return nil, err
		}
		return clientView(out)
	}
	menu, err := answer(map[string]any{"op": "menu"})
	if err != nil {
		return nil, err
	}
	place, err := answer(map[string]any{"op": "place"})
	if err != nil {
		return nil, err
	}
	rates, err := answer(map[string]any{"op": "predict", "lesson": "rates", "prediction": "a", "progress": map[string]any{"learned": []any{"tokens", "enabled", "weights", "conserved", "stuck", "bounded"}}})
	if err != nil {
		return nil, err
	}
	yours, err := answer(map[string]any{"op": "predict", "lesson": "yours", "prediction": "a kitchen", "progress": map[string]any{"learned": []any{"tokens", "enabled", "weights", "conserved", "stuck", "bounded", "rates"}}})
	if err != nil {
		return nil, err
	}
	prompt, rerr := mcpPrompt("learn-pflow")
	if rerr != nil {
		return nil, errors.New(rerr.Message)
	}
	parts := map[string]any{}
	for _, tl := range compositeTools() {
		if tl.Name == "pflow_bundle_parts" {
			parts["description"], parts["inputSchema"] = tl.Description, tl.InputSchema
		}
	}
	return clientView(map[string]any{
		"_about":        "The pflow tutorial's words and engine calls, out of cmd/webserver/mcp_tutorial_lessons.go. Generated by `PFLOW_UPDATE_OFFLINE=1 go test ./cmd/webserver -run TestOfflineMirrorFiles`: do not edit by hand. The offline mirror (pflow-rs crates/pflow-hosted) embeds this file, so a lesson is worded in one place.",
		"lessons":       lessons,
		"word_rungs":    rungs,
		"teacher_rules": teacherRules,
		"voice":         menu["teacher"].(map[string]any)["voice"],
		"place_note":    place["note"],
		"engine_note":   rates["engine"].(map[string]any)["note"],
		"taught":        map[string]any{"note": yours["note"], "next_calls": yours["next_calls"]},
		"ops":           tutorialOps, "deliver": tutorialDeliver, "fields": tutorialFields, "depths": shellLevels,
		"tour_tool":   map[string]any{"description": strings.TrimSpace(tutorialAbout), "tutorial": tutorialArg()},
		"parts_tool":  parts,
		"parts_names": partsNames,
		"prompt":      map[string]any{"descriptor": learnPrompt, "messages": prompt["messages"]},
	})
}

type offlineCase struct {
	Name      string         `json:"name"`
	Tool      string         `json:"tool"`
	Arguments map[string]any `json:"arguments"`
	Answer    map[string]any `json:"answer,omitempty"`
	Error     string         `json:"error,omitempty"`
}

// run makes the call and records what the handler answers.
func (c *offlineCase) run() error {
	// A handler reads what a client could send.
	args, err := clientView(c.Arguments)
	if err != nil {
		return err
	}
	c.Arguments = args
	handler := mcpBundleParts
	if c.Tool == "pflow_tour" {
		handler = mcpTour
	}
	out, err := handler(&Server{}, anyone(), args)
	if err != nil {
		c.Error = err.Error()
		return nil
	}
	c.Answer, err = clientView(out)
	return err
}

// offlineCalls is every call the goldens record. The tutorial's are generated
// from the lessons, so a new lesson is recorded without an edit here.
func offlineCalls() ([]offlineCase, error) {
	st, err := loadTutorial()
	if err != nil {
		return nil, err
	}
	var cases []offlineCase
	tour := func(name string, in any) {
		cases = append(cases, offlineCase{Name: name, Tool: "pflow_tour", Arguments: map[string]any{"tutorial": in}})
	}
	parts := func(name string, args map[string]any) {
		cases = append(cases, offlineCase{Name: name, Tool: "pflow_bundle_parts", Arguments: args})
	}
	type m = map[string]any

	tour("menu", m{})
	tour("menu, words build, depth model", m{"op": "menu", "words": "build", "depth": "model", "path": "A"})
	tour("menu, words category", m{"op": "menu", "words": "category", "path": "First Verdict"})
	tour("place, the questions", m{"op": "place"})
	tour("place, no answers given", m{"op": "place", "answers": m{}})
	tour("place, the design's example", m{"op": "place", "answers": m{"goal": "understand", "depth": "answer", "ai": "claude"}})
	tour("place, a contract", m{"op": "place", "answers": m{"goal": "contract", "depth": "built", "code": "rust"}})
	tour("place, a class, with its own words", m{"op": "place", "answers": m{"goal": "teach"}, "words": "types", "depth": "math"})
	tour("place, music, from a link", m{"op": "place", "answers": "#place=goal:music,depth:math"})
	tour("place, an empty link", m{"op": "place", "answers": ""})

	// Every lesson, in path order, as a learner reaches it. One that is on two
	// paths is recorded on the first.
	depths := shellLevels
	recorded := map[string]bool{}
	first := []any{} // what the default path teaches
	for _, s := range st.paths {
		learned := []any{}
		tour := func(name string, in m) {
			if s.Path.ID != tutorialPath {
				in["path"] = s.Path.ID
			}
			tour(name, in)
		}
		if s.Path.ID != tutorialPath {
			tour("menu, path "+s.Path.ID, m{"op": "menu"})
		}
		for i, l := range s.Lessons {
			if recorded[l.ID] {
				learned = append(learned, l.ID)
				continue
			}
			recorded[l.ID] = true
			run, _ := tutorialLessonByID(l.ID)
			before := m{"syllabus": s.CID, "learned": slices.Clone(learned)}
			tour(l.ID+", asked", m{"op": "lesson", "lesson": l.ID, "progress": before, "depth": depths[i%3]})
			if tutorial.Free(l) {
				for _, depth := range depths {
					tour(l.ID+", told at "+depth, m{"op": "predict", "lesson": l.ID, "progress": before, "depth": depth, "prediction": "our kitchen; the pass backs up"})
				}
				tour(l.ID+", nothing said", m{"op": "predict", "lesson": l.ID, "progress": before, "prediction": "  "})
				learned = append(learned, l.ID)
				continue
			}
			right := func(q tutorialQuestion) (hit, miss string) {
				for _, c := range q.choices {
					if c.value == q.expect {
						hit = c.ID
					} else {
						miss = c.ID
					}
				}
				return
			}
			hit, miss := right(run.ask)
			for _, depth := range depths {
				tour(l.ID+", right at "+depth, m{"op": "predict", "lesson": l.ID, "progress": before, "depth": depth, "prediction": hit})
			}
			tour(l.ID+", wrong", m{"op": "predict", "lesson": l.ID, "progress": before, "depth": depths[(i+1)%3], "prediction": strings.ToUpper(miss)})
			learned = append(learned, l.ID)
			shaky := m{"learned": slices.Clone(learned), "shaky": []any{l.ID}}
			hit, miss = right(run.review)
			tour(l.ID+", review asked", m{"op": "lesson", "lesson": l.ID, "progress": shaky, "depth": depths[(i+2)%3]})
			tour(l.ID+", review right", m{"op": "predict", "lesson": l.ID, "progress": shaky, "depth": depths[i%3], "prediction": hit})
			tour(l.ID+", review wrong", m{"op": "predict", "lesson": l.ID, "progress": shaky, "depth": depths[(i+1)%3], "prediction": miss, "deliver": "inline"})
		}
		if s.Path.ID == tutorialPath {
			first = learned
		}
	}
	tour("menu, all learned", m{"op": "menu", "progress": m{"learned": first}})
	tour("menu, another path, on progress from the first", m{"op": "menu", "path": "C", "progress": m{"syllabus": st.path(tutorialPath).CID, "learned": first}})
	tour("a lesson of another path", m{"op": "lesson", "lesson": "compose"})

	// Refusals: each names the next step.
	tour("tutorial is not an object", "menu")
	tour("unknown field", m{"opp": "menu"})
	tour("unknown op", m{"op": "teach"})
	tour("op is a number", m{"op": 3})
	tour("unknown deliver", m{"deliver": "mail"})
	tour("unknown depth", m{"depth": "deep"})
	tour("unknown words", m{"words": "fancy"})
	tour("a path with no lessons", m{"path": "B"})
	tour("no such path", m{"path": "Z"})
	tour("page delivery of a menu", m{"op": "menu", "deliver": "page"})
	tour("progress is a list", m{"progress": []any{}})
	tour("progress with another field", m{"progress": m{"score": 3}})
	tour("another syllabus", m{"progress": m{"syllabus": "zOld", "learned": []any{}}})
	tour("learned is text", m{"progress": m{"learned": "tokens"}})
	tour("no such lesson learned", m{"progress": m{"learned": []any{"tockens"}}})
	tour("learned without what it needs", m{"progress": m{"learned": []any{"stuck"}}})
	tour("no such lesson shaky", m{"progress": m{"shaky": []any{"tockens"}}})
	tour("shaky but not learned", m{"progress": m{"shaky": []any{"tokens"}}})
	tour("no lesson named", m{"op": "lesson"})
	tour("no such lesson", m{"op": "lesson", "lesson": "liveness"})
	tour("a lesson that is blocked", m{"op": "lesson", "lesson": "stuck"})
	tour("a lesson that is done", m{"op": "predict", "lesson": "tokens", "prediction": "b", "progress": m{"learned": []any{"tokens"}}})
	tour("every lesson is done", m{"op": "lesson", "lesson": "tokens", "progress": m{"learned": first}})
	tour("no such choice", m{"op": "predict", "lesson": "tokens", "prediction": "one"})
	tour("answers is a list", m{"op": "place", "answers": []any{"goal"}})
	tour("an answer is a number", m{"op": "place", "answers": m{"goal": 1}})
	tour("no such question", m{"op": "place", "answers": m{"mood": "good"}})
	tour("no such answer", m{"op": "place", "answers": m{"goal": "rich"}})
	tour("a link that is not one", m{"op": "place", "answers": "workflow"})
	cases = append(cases, offlineCase{Name: "tutorial with steps", Tool: "pflow_tour", Arguments: m{"tutorial": m{}, "steps": []any{}}})

	parts("the catalog", m{})
	for _, find := range []string{"approval desk", "retry with backoff", "a waiting line", "stock", "lock", "Circuit Breaker", "traffic", "spaceship", "the"} {
		parts("find "+find, m{"find": find})
	}
	parts("find nothing", m{"find": "  "})
	parts("find with instances", m{"find": "queue", "instances": []any{m{"part": "queue"}}})
	parts("two parts and a link", m{
		"instances": []any{m{"id": "line", "part": "queue"}, m{"part": "kanban", "params": m{"wip": 3}}},
		"links":     []any{m{"kind": "token", "from": m{"subnet": "line", "port": "out"}, "to": m{"subnet": "kanban", "port": "ready"}}},
	})
	parts("a link to a part that is not there", m{
		"instances": []any{m{"part": "saga"}, m{"part": "batcher"}},
		"links":     []any{m{"kind": "token", "from": m{"subnet": "line", "port": "out"}, "to": m{"subnet": "batcher", "port": "in"}}},
	})
	parts("no such part", m{"instances": []any{m{"part": "teapot"}}})
	return cases, nil
}

// offlineProvenance is calls whose arguments the record names in each way it
// can. Only `call` is compared: `engine` names who answered, which differs.
func offlineProvenance() []any {
	type m = map[string]any
	net := m{
		"@context": "https://pflow.xyz/schema", "@type": "PetriNet", "@version": "1.1", "token": []any{"https://pflow.xyz/tokens/black"},
		"places":      m{"p": m{"@type": "Place", "initial": []any{1.0}, "capacity": []any{nil, 3.0}, "x": 10.0, "y": 20.0}},
		"transitions": m{"t": m{"@type": "Transition", "x": 60.0, "y": 20.0}},
		"arcs":        []any{m{"@type": "Arrow", "source": "p", "target": "t", "weight": []any{1.0}, "inhibitTransition": false}},
	}
	many := m{}
	for i := range 40 {
		many[fmt.Sprintf("field_%02d", i)] = strings.Repeat("x", 60)
	}
	big := m{"places": m{"p": m{"label": strings.Repeat("a", provenanceSealBytes)}}}
	out := []any{}
	for _, c := range []struct {
		name string
		tool string
		args m
	}{
		{"small arguments are copied", "pflow_verify", m{"max_states": 500.0, "properties": []any{m{"kind": "bounded"}}}},
		{"no arguments", "pflow_bundle_parts", m{}},
		{"a net is named by its CID", "pflow_info", m{"net": net}},
		{"a net that does not seal is named by its size", "pflow_check", m{"net": m{"@context": "https://example.org/other", "name": "a & b"}}},
		{"a net too big to seal is named by its size", "pflow_check", m{"net": big}},
		{"net as text is an argument like any other", "pflow_check", m{"net": "not a net"}},
		{"a long argument is named by its size", "pflow_fire", m{"net": net, "sequence": []any{strings.Repeat("t", 600)}}},
		{"the size counts what JSON escapes", "pflow_bundle_parts", m{"find": strings.Repeat("a<b>&\u2028é\"\n", 60)}},
		{"512 bytes is still copied", "pflow_bundle_parts", m{"find": strings.Repeat("x", 510)}},
		{"513 bytes is not", "pflow_bundle_parts", m{"find": strings.Repeat("x", 511)}},
		{"too many to repeat", "pflow_check", many},
	} {
		prov := mcpProvenance(c.tool, c.args)
		out = append(out, m{"name": c.name, "tool": c.tool, "arguments": c.args, "call": prov["call"]})
	}
	return out
}

var offlineGoldens = sync.OnceValues(func() (map[string]any, error) {
	st, err := loadTutorial()
	if err != nil {
		return nil, err
	}
	calls, err := offlineCalls()
	if err != nil {
		return nil, err
	}
	// Each answer seals the syllabus twice, so the calls run side by side.
	var wait sync.WaitGroup
	failed := make([]error, len(calls))
	slots := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i := range calls {
		wait.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			failed[i] = calls[i].run()
		})
	}
	wait.Wait()
	if err := errors.Join(failed...); err != nil {
		return nil, err
	}

	// Placement over every combination of answers, a question skipped among them.
	placements := []any{}
	table := st.table
	var walk func(i int, given map[string]string) error
	walk = func(i int, given map[string]string) error {
		if i == len(table.Questions) {
			p, err := table.Place(given)
			if err != nil {
				return err
			}
			copied := map[string]string{}
			for k, v := range given {
				copied[k] = v
			}
			placements = append(placements, map[string]any{"given": copied, "persona": p.Persona, "depth": p.Depth, "toolchain": p.Toolchain, "start": p.Start, "reasons": len(p.Reasons)})
			return nil
		}
		q := table.Questions[i]
		if err := walk(i+1, given); err != nil {
			return err
		}
		for _, a := range q.Answers {
			given[q.ID] = a.ID
			if err := walk(i+1, given); err != nil {
				return err
			}
		}
		delete(given, q.ID)
		return nil
	}
	if err := walk(0, map[string]string{}); err != nil {
		return nil, err
	}

	// Every label a part has, and a few phrases no label is, looked up.
	cat, err := ontology.Load()
	if err != nil {
		return nil, err
	}
	phrases := []string{"approving the approvals", "back off", "stopping batches", "ein Café für zwölf", "queue queue", "x", "model of a queue", "leaky buckets; rate limiting!", "seats at a table", "infection spread through a town"}
	for _, p := range cat.Parts {
		phrases = append(append(phrases, p.ID, p.Title), p.Names...)
	}
	sort.Strings(phrases)
	found := []any{}
	for _, phrase := range slices.Compact(phrases) {
		rows := []any{}
		for _, m := range cat.Find(phrase) {
			rows = append(rows, map[string]any{"part": m.Part.ID, "label": m.Label, "exact": m.Exact, "words": m.Words, "missing": m.Missing})
		}
		found = append(found, map[string]any{"find": phrase, "matches": rows})
	}
	syllabi := map[string]any{}
	for _, s := range st.paths {
		syllabi[s.Path.ID] = s.CID
	}
	return clientView(map[string]any{
		"_about":       "What pflow.xyz/mcp's handlers answer to the tutorial (pflow_tour) and the joined parts catalog (pflow_bundle_parts), where placement puts every combination of answers, which parts each phrase finds, and the `call` half of the provenance record. Generated by `PFLOW_UPDATE_OFFLINE=1 go test ./cmd/webserver -run TestOfflineMirrorFiles`: do not edit by hand. pflow-rs's offline mirror is held to it. The numbers of a continuous run (lesson rates) repeat to about 12 digits and are compared within 1e-9.",
		"go_pflow":     goPflowPinned,
		"seal_version": seal.SealVersion,
		"syllabus":     st.path(tutorialPath).CID,
		"syllabi":      syllabi,
		"part_ids":     composite.PartIDs(),
		"cases":        calls,
		"placements":   placements,
		"find":         found,
		"provenance":   offlineProvenance(),
	})
})

// offlineText is a generated file: sorted keys, and one line for each row of a
// long list, so a change shows as the rows it touches.
func offlineText(doc map[string]any) ([]byte, error) {
	line := func(v any) ([]byte, error) {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		err := enc.Encode(v)
		return bytes.TrimRight(buf.Bytes(), "\n"), err
	}
	var out bytes.Buffer
	out.WriteString("{")
	for i, k := range sortedKeys(doc) {
		if i > 0 {
			out.WriteString(",")
		}
		fmt.Fprintf(&out, "\n%q: ", k)
		rows, long := doc[k].([]any)
		if !long || len(rows) == 0 {
			text, err := line(doc[k])
			if err != nil {
				return nil, err
			}
			out.Write(text)
			continue
		}
		for j, row := range rows {
			text, err := line(row)
			if err != nil {
				return nil, err
			}
			out.WriteString(map[bool]string{true: "[\n", false: ",\n"}[j == 0])
			out.Write(text)
		}
		out.WriteString("\n]")
	}
	out.WriteString("\n}\n")
	return out.Bytes(), nil
}

func TestOfflineMirrorFiles(t *testing.T) {
	for file, build := range map[string]func() (map[string]any, error){
		offlineLessonsFile: offlineLessons,
		offlineGoldensFile: offlineGoldens,
	} {
		want, err := build()
		if err != nil {
			t.Fatal(err)
		}
		var have map[string]any
		raw, err := os.ReadFile(file)
		if err == nil {
			err = json.Unmarshal(raw, &have)
		}
		// The rates lesson's floats differ in the last bits from run to run, so a
		// file that only differs there is neither stale nor rewritten.
		if err == nil && sameAnswer(want, have, true) {
			continue
		}
		if os.Getenv("PFLOW_UPDATE_OFFLINE") == "" {
			t.Errorf("%s is stale (%v): PFLOW_UPDATE_OFFLINE=1 go test ./cmd/webserver -run TestOfflineMirrorFiles, then sync pflow-rs", file, err)
			continue
		}
		text, err := offlineText(want)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, text, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s, %d bytes", file, len(text))
	}
}

// Only predict gives an answer away, so nothing else recorded may carry one.
func TestOfflineGoldensOnlyPredictReveals(t *testing.T) {
	doc, err := offlineGoldens()
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range doc["cases"].([]any) {
		c := raw.(map[string]any)
		in, _ := c["arguments"].(map[string]any)["tutorial"].(map[string]any)
		answer, _ := c["answer"].(map[string]any)
		if c["tool"] != "pflow_tour" || answer == nil || in["op"] == "predict" {
			continue
		}
		for _, k := range []string{"answer", "engine", "tour", "outcome"} {
			if answer[k] != nil {
				t.Errorf("%v carries %s", c["name"], k)
			}
		}
	}
}
