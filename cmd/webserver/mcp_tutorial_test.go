package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pflow-xyz/pflow-xyz/internal/ontology"
	"github.com/pflow-xyz/pflow-xyz/internal/seal"
	"github.com/pflow-xyz/pflow-xyz/internal/tutorial"
)

// tutor makes one tutorial call with no sign-in and no page, as a stranger would.
func tutor(t *testing.T, args string) map[string]any {
	t.Helper()
	return call(t, "pflow_tour", `{"tutorial":`+args+`}`)
}

func tutorState(t *testing.T) *tutorialState {
	t.Helper()
	st, err := loadTutorial()
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// anyone is a call with no account behind it.
func anyone() *http.Request {
	r, _ := http.NewRequest("POST", "/mcp", nil)
	return r
}

// ontologyLessons is every lesson of every path, by position.
func ontologyLessons(t *testing.T) []ontology.Lesson {
	t.Helper()
	cat, err := ontology.Load()
	if err != nil {
		t.Fatal(err)
	}
	return cat.Lessons
}

func standing(t *testing.T, out map[string]any) (progress string, cid string, enabled []string) {
	t.Helper()
	tut, _ := out["tutorial"].(map[string]any)
	if tut == nil {
		t.Fatalf("no tutorial in the answer: %v", out)
	}
	raw, _ := json.Marshal(tut["progress"])
	for _, e := range tut["enabled"].([]any) {
		enabled = append(enabled, e.(map[string]any)["lesson"].(string))
	}
	return string(raw), tut["progress_cid"].(string), enabled
}

// The runnable half and the ontology's half are the same lessons, each run by
// the tool its term names, on a net the catalog has.
func TestTutorialLessonsMatchTheOntology(t *testing.T) {
	st := tutorState(t)
	var have, want []string
	for _, l := range tutorialLessons {
		have = append(have, l.id)
	}
	lessons := ontologyLessons(t)
	for _, l := range lessons {
		want = append(want, l.ID)
	}
	if got, want := strings.Join(have, " "), strings.Join(want, " "); got != want {
		t.Fatalf("lessons here: %s; in the ontology: %s", got, want)
	}
	if got := st.titles(); got != "A (First verdict), B (Contracts), C (Systems), D (Prove it), E (Teach it), F (Your track, taken apart)" {
		t.Errorf("the paths with lessons are %s", got)
	}
	// The placement table and the ontology name the same paths.
	for _, s := range st.paths {
		if st.table.Paths[s.Path.ID] != s.Path.Label {
			t.Errorf("path %s is %q in placement.json and %q in the ontology", s.Path.ID, st.table.Paths[s.Path.ID], s.Path.Label)
		}
	}
	for _, l := range lessons {
		run, _ := tutorialLessonByID(l.ID)
		if tutorial.Free(l) {
			if run.tool != "" || len(run.ask.choices) > 0 {
				t.Errorf("%s has no net, so nothing can check a choice", l.ID)
			}
			continue
		}
		if !slices.Contains(l.Tools, run.tool) {
			t.Errorf("%s runs %s; its term names %v", l.ID, run.tool, l.Tools)
		}
		if _, ok := catalogNetByCID(l.CID); !ok {
			t.Errorf("%s: the catalog has no net %s", l.ID, l.CID)
		}
	}
}

// Every question, and every review, has the answer its words were written for,
// by the engine; and the lines around it point at nodes the net has.
func TestTutorialEveryQuestionRunsOnTheEngine(t *testing.T) {
	for _, l := range ontologyLessons(t) {
		run, _ := tutorialLessonByID(l.ID)
		if tutorial.Free(l) {
			continue
		}
		answers := map[string]bool{}
		for name, q := range map[string]tutorialQuestion{"lesson": run.ask, "review": run.review} {
			right, facts, _, err := tutorialAnswer(&Server{}, anyone(), l, run, q)
			if err != nil {
				t.Errorf("%s %s: %v", l.ID, name, err)
				continue
			}
			answers[right.value] = true
			for _, depth := range shellLevels {
				if line := fillFacts(q.reveal.at(depth), facts); line == "" || strings.ContainsAny(line, "{}?") {
					t.Errorf("%s %s at %s: %q", l.ID, name, depth, line)
				}
			}
			m, err := modelOf(l, run, q)
			if err != nil {
				t.Fatal(err)
			}
			net := m.net
			for _, target := range q.targets {
				id := strings.TrimPrefix(target, "node:")
				if net["places"].(map[string]any)[id] == nil && net["transitions"].(map[string]any)[id] == nil {
					t.Errorf("%s %s points at %s, which is not in the net", l.ID, name, target)
				}
			}
		}
		// A review asks for the idea, not for the answer the person just heard.
		if len(answers) != 2 {
			t.Errorf("%s: the lesson and its review have the same answer", l.ID)
		}
	}
}

// What the 'How fast' lesson says about timing is in the engine's own numbers.
func TestTutorialFasterSpreadPeaksSooner(t *testing.T) {
	st := tutorState(t)
	l, _ := st.path("A").Lesson("rates")
	run, _ := tutorialLessonByID("rates")
	_, _, engine, err := tutorialAnswer(&Server{}, anyone(), l, run, run.ask)
	if err != nil {
		t.Fatal(err)
	}
	peakAt := func(result any) int {
		at, most := 0, -1.0
		for i, v := range result.(map[string]any)["series"].(map[string]any)["infected"].([]any) {
			if v.(float64) > most {
				at, most = i, v.(float64)
			}
		}
		return at
	}
	fast, slow := peakAt(engine["result"]), peakAt(engine["compared_with"].(map[string]any)["result"])
	if fast >= slow {
		t.Errorf("the reveal says the peak comes sooner: sample %d against %d", fast, slow)
	}
}

// The first thing a stranger meets has no modelling words in it: questions,
// choices, simplifications and every line at the outcome depth.
func TestTutorialPlainLinesArePlain(t *testing.T) {
	src := readPublicPage(t, "petri-place.js")
	m := regexp.MustCompile(`(?s)MODEL_TERMS = Object\.freeze\(\[(.*?)\]`).FindStringSubmatch(src)
	if m == nil {
		t.Fatal("public/petri-place.js no longer lists MODEL_TERMS")
	}
	terms := map[string]bool{}
	for _, q := range regexp.MustCompile(`'([a-z]+)'`).FindAllStringSubmatch(m[1], -1) {
		terms[q[1]] = true
	}
	if len(terms) < 20 {
		t.Fatalf("read %d model terms", len(terms))
	}
	plain := func(where, text string) {
		for _, w := range regexp.MustCompile(`[a-z]+`).FindAllString(strings.ToLower(text), -1) {
			if terms[w] {
				t.Errorf("%s says %q: %s", where, w, text)
			}
		}
	}
	for _, note := range tutorialPathNotes {
		plain("a path's note", note)
	}
	for _, s := range tutorState(t).paths {
		plain("path "+s.Path.ID, s.Path.Description)
	}
	for _, l := range ontologyLessons(t) {
		plain(l.ID+" title", l.Label)
		plain(l.ID+" payoff", l.Payoff)
	}
	for _, l := range tutorialLessons {
		// at no depth is a model or a contract called correct, and nobody passes, fails or scores
		all := []string{l.simplify}
		for _, q := range []say{l.setup, l.ask.reveal, l.review.reveal} {
			all = append(all, q.outcome, q.model, q.math)
		}
		for _, text := range append(all, l.ask.text, l.review.text) {
			if m := regexp.MustCompile(`(?i)\b(correct(ness|ly)?|score[ds]?|wrong answer|you failed)\b`).FindString(text); m != "" {
				t.Errorf("%s says %q: %s", l.id, m, text)
			}
		}
		plain(l.id+" setup", l.setup.outcome)
		for _, q := range []tutorialQuestion{l.ask, l.review} {
			plain(l.id, q.text)
			plain(l.id+" reveal", q.reveal.outcome)
			for _, c := range q.choices {
				plain(l.id+" choice", c.Text)
			}
		}
	}
}

// predict is the only call that returns a reveal. A lesson, a menu and a
// refused prediction carry no answer, no reveal line and no engine result.
func TestTutorialOnlyPredictReveals(t *testing.T) {
	leaks := func(where string, out map[string]any, run tutorialLesson) {
		delete(out, "provenance") // names the engine's version, not a result
		text, _ := json.Marshal(out)
		for _, key := range []string{"engine", "answer", "outcome", "tour", "expect", "value", "right", "fired"} {
			if strings.Contains(string(text), `"`+key+`":`) {
				t.Errorf("%s carries %s", where, key)
			}
		}
		for _, q := range []tutorialQuestion{run.ask, run.review} {
			for _, line := range []string{q.reveal.outcome, q.reveal.model, q.reveal.math} {
				quoted, _ := json.Marshal(strings.SplitN(line, "{", 2)[0])
				if s := strings.Trim(string(quoted), `"`); len(s) > 12 && strings.Contains(string(text), s) {
					t.Errorf("%s carries the reveal %q", where, s)
				}
			}
		}
	}
	for _, s := range tutorState(t).paths {
		onlyPredictReveals(t, s, leaks)
	}
}

func onlyPredictReveals(t *testing.T, s *tutorial.Syllabus, leaks func(string, map[string]any, tutorialLesson)) {
	learned := []string{}
	for _, l := range s.Lessons {
		run, _ := tutorialLessonByID(l.ID)
		p, _ := json.Marshal(map[string]any{"learned": learned})
		for _, depth := range shellLevels {
			leaks("lesson "+l.ID+" at "+depth, tutor(t, `{"path":"`+s.Path.ID+`","op":"lesson","lesson":"`+l.ID+`","depth":"`+depth+`","progress":`+string(p)+`}`), run)
		}
		if !tutorial.Free(l) {
			_, out := mcpCall(t, &Server{}, toolCall("pflow_tour", `{"tutorial":{"path":"`+s.Path.ID+`","op":"predict","lesson":"`+l.ID+`","prediction":"zz","progress":`+string(p)+`}}`))
			if out["result"].(map[string]any)["isError"] != true {
				t.Errorf("%s took a prediction that is not one of its choices", l.ID)
			}
			leaks("a refused prediction on "+l.ID, out, run)
			shaky, _ := json.Marshal(map[string]any{"learned": append(learned, l.ID), "shaky": []string{l.ID}})
			leaks("review of "+l.ID, tutor(t, `{"path":"`+s.Path.ID+`","op":"lesson","lesson":"`+l.ID+`","progress":`+string(shaky)+`}`), run)
		}
		learned = append(learned, l.ID)
	}
}

// A stranger with no account goes from nothing to the end of a path and to every
// level it has: guess, reveal, carry the progress. The path ends where the
// syllabus net says it does. Only the first call names the path: from then on
// the progress does.
func TestTutorialWalksEveryPathAnonymously(t *testing.T) {
	for _, s := range tutorState(t).paths {
		t.Run(s.Path.ID, func(t *testing.T) { walkPath(t, s) })
	}
	if _, cid, enabled := standing(t, tutor(t, `{}`)); strings.Join(enabled, " ") != "tokens" || cid != tutorState(t).path("A").CID {
		t.Errorf("a call with no path starts with %v at %s", enabled, cid)
	}
}

func walkPath(t *testing.T, s *tutorial.Syllabus) {
	menu := tutor(t, `{"path":"`+s.Path.ID+`"}`)
	progress, cid, enabled := standing(t, menu)
	if cid != s.CID {
		t.Fatalf("a start is at %s", cid)
	}
	for i := 0; len(enabled) > 0; i++ {
		if i > 20 {
			t.Fatal("the walk does not end")
		}
		id := enabled[0]
		l, _ := s.Lesson(id)
		lesson := tutor(t, `{"op":"lesson","lesson":"`+id+`","progress":`+progress+`}`)
		if q := lesson["lesson"].(map[string]any)["question"].(map[string]any); q["text"] == "" {
			t.Fatalf("%s asks nothing", id)
		}
		guess, want := `"a kitchen that runs out of plates"`, "taught"
		if !tutorial.Free(l) {
			run, _ := tutorialLessonByID(id)
			right, _, _, err := tutorialAnswer(&Server{}, anyone(), l, run, run.ask)
			if err != nil {
				t.Fatal(err)
			}
			guess, want = `"`+right.ID+`"`, "hit"
		}
		out := tutor(t, `{"op":"predict","lesson":"`+id+`","prediction":`+guess+`,"progress":`+progress+`}`)
		if out["outcome"] != want || out["fired"].([]any)[0] != "learn."+id+"."+want {
			t.Fatalf("%s: outcome %v, fired %v", id, out["outcome"], out["fired"])
		}
		tour := out["tour"].(map[string]any)
		if tour["delivered"] != "inline" || len(tour["steps"].([]any)) == 0 {
			t.Fatalf("%s: tour %v", id, tour)
		}
		if want == "taught" {
			if out["engine"] != nil || !strings.Contains(out["note"].(string), "the assistant's judgment") {
				t.Errorf("a free lesson claims an engine: %v", out["note"])
			}
		} else {
			// what the engine said re-runs: the same call as a client makes it gives the same answer
			engine := out["engine"].(map[string]any)
			args, _ := json.Marshal(engine["args"])
			again := call(t, engine["tool"].(string), string(args))
			delete(again, "provenance") // these are put around an answer by tools/call; the engine did not say them
			delete(again, "glossary")
			delete(again, plainField)
			if !sameAnswer(engine["result"], any(again), engine["tool"] == "pflow_simulate") {
				t.Errorf("%s: %s answers differently when the caller runs it", id, engine["tool"])
			}
			// and so does the second call, where the answer rests on two
			for _, as := range []string{"compared_with", "replayed_with"} {
				second, ok := engine[as].(map[string]any)
				if !ok {
					continue
				}
				args, _ := json.Marshal(second["args"])
				again := call(t, second["tool"].(string), string(args))
				delete(again, "provenance")
				delete(again, "glossary")
				delete(again, plainField)
				if !sameAnswer(second["result"], any(again), second["tool"] == "pflow_simulate") {
					t.Errorf("%s: %s of %s answers differently when the caller runs it", id, as, second["tool"])
				}
			}
		}
		progress, cid, enabled = standing(t, out)
	}
	tut := tutor(t, `{"op":"menu","progress":`+progress+`}`)["tutorial"].(map[string]any)
	if len(tut["blocked"].([]any)) != 0 || tut["progress_cid"] != cid {
		t.Errorf("the end: %v", tut)
	}
	for _, lv := range tut["levels"].([]any) {
		if lv.(map[string]any)["reached"] != true {
			t.Errorf("not reached at the end: %v", lv)
		}
	}
}

// A miss opens a review, the review asks something else, and getting it right
// leads to the state a hit would have.
func TestTutorialMissThenReview(t *testing.T) {
	miss := tutor(t, `{"op":"predict","lesson":"tokens","prediction":"a"}`)
	progress, missCID, enabled := standing(t, miss)
	if miss["outcome"] != "miss" || !strings.Contains(progress, `"shaky":["tokens"]`) || strings.Join(enabled, " ") != "enabled" {
		t.Fatalf("a miss: %v %s, next %v", miss["outcome"], progress, enabled)
	}
	lesson := tutor(t, `{"op":"lesson","lesson":"tokens","progress":`+progress+`}`)["lesson"].(map[string]any)
	if lesson["review"] != true || !strings.Contains(lesson["question"].(map[string]any)["text"].(string), "all three coins") {
		t.Fatalf("the review: %v", lesson["question"])
	}
	still := tutor(t, `{"op":"predict","lesson":"tokens","prediction":"a","progress":`+progress+`}`)
	if p, cid, _ := standing(t, still); still["outcome"] != "miss" || p != progress || cid != missCID || len(still["fired"].([]any)) != 0 {
		t.Errorf("a second miss moved something: %v %s", still["fired"], p)
	}
	right := tutor(t, `{"op":"predict","lesson":"tokens","prediction":"c","progress":`+progress+`}`)
	_, reviewed, _ := standing(t, right)
	_, hit, _ := standing(t, tutor(t, `{"op":"predict","lesson":"tokens","prediction":"b"}`))
	if right["outcome"] != "hit" || right["fired"].([]any)[0] != "review.tokens" || reviewed != hit {
		t.Errorf("after the review: %v %v, %s and %s", right["outcome"], right["fired"], reviewed, hit)
	}
}

func TestTutorialPlace(t *testing.T) {
	asked := tutor(t, `{"op":"place"}`)
	if qs := asked["questions"].([]any); len(qs) != 4 || asked["placement"] != nil {
		t.Fatalf("place without answers: %v", keysOf(asked))
	}
	byObject := tutor(t, `{"op":"place","answers":{"goal":"contract","depth":"math","ai":"claude"}}`)
	byLink := tutor(t, `{"op":"place","answers":"#place=goal:contract,depth:math,ai:claude"}`)
	for _, out := range []map[string]any{byObject, byLink} {
		p := out["placement"].(map[string]any)
		teacher := out["teacher"].(map[string]any)
		if p["persona"] != "P2" || p["depth"] != "math" || teacher["depth"] != "math" || teacher["words"] != p["words"] || len(p["reasons"].([]any)) != 3 {
			t.Errorf("placement %v, teacher %v", p, teacher)
		}
		if got := out["offered_challenges"].([]any); len(got) != 2 || got[0] != "tokens" {
			t.Errorf("challenges %v", got)
		}
		tut := out["tutorial"].(map[string]any)
		if tut["path"] != "B" || out["path_note"] != nil {
			t.Errorf("a contract's path: %v, %v", tut["path"], out["path_note"])
		}
		// what the path does not have yet is said where the path is offered and on the path
		if !strings.Contains(fmt.Sprint(tut["not_here_yet"]), "checking that the code conforms to it") {
			t.Errorf("path B does not say what is missing: %v", tut["not_here_yet"])
		}
	}
	musician := tutor(t, `{"op":"place","answers":{"goal":"music"}}`)
	if tut := musician["tutorial"].(map[string]any); tut["path"] != "F" || musician["path_note"] != nil || tut["not_here_yet"] != nil {
		t.Errorf("a musician's path: %v, %v", tut["path"], musician["path_note"])
	}
	if got := musician["paths"].([]any); len(got) != 6 {
		t.Errorf("%d paths offered", len(got))
	}
	prover := tutor(t, `{"op":"place","answers":{"goal":"prove"}}`)
	if tut := prover["tutorial"].(map[string]any); tut["path"] != "D" || prover["offered_challenges"] != nil || tut["not_here_yet"] != nil {
		t.Errorf("path D: %v, challenges %v", tut["path"], prover["offered_challenges"])
	}
	// a call that names a path keeps it
	if tut := tutor(t, `{"op":"place","path":"teach-it","answers":{"goal":"prove"}}`)["tutorial"].(map[string]any); tut["path"] != "E" {
		t.Errorf("path E was asked for, and the answer is on %v", tut["path"])
	}
	learner := tutor(t, `{"op":"place","answers":{"goal":"understand"}}`)
	if learner["path_note"] != nil || learner["offered_challenges"] != nil {
		t.Errorf("path A's own learner: %v", keysOf(learner))
	}
	if rules := learner["teacher"].(map[string]any)["rules"].([]any); len(rules) != 6 {
		t.Errorf("%d teacher rules", len(rules))
	}
}

// The scope split. Anonymous and pflow:save-only callers get the whole
// tutorial; asking for the page is what asks for pflow:tabs; and nothing an
// anonymous caller can send reaches a page, whoever has one linked.
func TestTutorialAnonymousNeverReachesAPage(t *testing.T) {
	s := scopeServer(t)
	saveOnly := signInScope(t, s, "github", "gh-code", mcpScopeSave)["access_token"].(string)
	// alice-like: the account of this token has a page with a live stream
	both := signInScope(t, s, "github", "gh-code", mcpScopeSave+" "+mcpScopeTabs)["access_token"].(string)
	owner := ownerOf(t, s, both)
	id, err := s.tabs.hub.Create(owner)
	if err != nil {
		t.Fatal(err)
	}
	sub, err := s.tabs.hub.Subscribe(id, owner, tabViews)
	if err != nil {
		t.Fatal(err)
	}
	defer sub.Close()
	drained := func() (n int) {
		for {
			select {
			case ev := <-sub.C:
				if ev.Type != "hello" {
					n++
				}
			default:
				return n
			}
		}
	}
	drained()

	guess := func(deliver string) string {
		return toolCall("pflow_tour", `{"tutorial":{"op":"predict","lesson":"tokens","prediction":"b"`+deliver+`}}`)
	}
	for name, token := range map[string]string{"anonymous": "", "pflow:save only": saveOnly} {
		for _, deliver := range []string{``, `,"deliver":"auto"`, `,"deliver":"inline"`, `,"deliver":"auto","tab":"` + id + `"`} {
			rec := mcpPost(t, s, token, guess(deliver))
			var out map[string]any
			json.Unmarshal(rec.Body.Bytes(), &out)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s %s: %d %s", name, deliver, rec.Code, rec.Body)
			}
			if got := structured(t, out); got["outcome"] != "hit" || got["tour"].(map[string]any)["delivered"] != "inline" {
				t.Errorf("%s %s: %v", name, deliver, got["tour"])
			}
		}
	}
	// every way of asking for the page is refused at the door
	page := []string{
		guess(`,"deliver":"page"`),
		toolCall("pflow_tour", `{"tutorial":{"op":"lesson","lesson":"tokens","deliver":"page"}}`),
		toolCall("pflow_tour", `{"steps":[{"say":"hi"}]}`),
		toolCall("pflow_tour", `{"tutorial":null,"steps":[{"say":"hi"}]}`),
		toolCall("pflow_tour", `{"tutorial":"x","steps":[{"say":"hi"}]}`),
		toolCall("pflow_tour", `{"action":"next"}`),
		`[` + guess(``) + `,` + guess(`,"deliver":"page"`) + `]`,
	}
	for _, body := range page {
		if rec := mcpPost(t, s, "", body); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("WWW-Authenticate"), `scope="pflow:tabs"`) {
			t.Errorf("anonymous %s: %d %s", body, rec.Code, rec.Body)
		}
		if rec := mcpPost(t, s, saveOnly, body); rec.Code != http.StatusForbidden {
			t.Errorf("pflow:save only %s: %d", body, rec.Code)
		}
	}
	// and what passes the gate as a tutorial cannot carry a page event with it
	for _, body := range []string{
		`{"tutorial":{"op":"menu"},"steps":[{"say":"hi"}]}`,
		`{"tutorial":{"op":"menu"},"action":"next"}`,
		`{"tutorial":{"op":"menu"},"tab":"` + id + `"}`,
		`{"tutorial":{"op":"menu","deliver":"PAGE"}}`,
		`{"tutorial":{"op":"menu","deliver":["page"]}}`,
		`{"tutorial":{"op":"menu","Deliver":"page"}}`,
	} {
		rec := mcpPost(t, s, "", toolCall("pflow_tour", body))
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		if res, _ := out["result"].(map[string]any); rec.Code != 200 || res["isError"] != true {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	if n := drained(); n != 0 {
		t.Fatalf("%d events reached the page", n)
	}
	// with the scope, auto plays the reveal there
	mcpPost(t, s, both, guess(``))
	if n := drained(); n != 1 {
		t.Error("a caller with pflow:tabs and a live page got nothing on it")
	}
	// but a lesson does not replace what is on the canvas unless page is asked for
	mcpPost(t, s, both, toolCall("pflow_tour", `{"tutorial":{"op":"lesson","lesson":"tokens"}}`))
	if n := drained(); n != 0 {
		t.Error("an auto lesson touched the canvas")
	}
	mcpPost(t, s, both, toolCall("pflow_tour", `{"tutorial":{"op":"lesson","lesson":"tokens","deliver":"page"}}`))
	if n := drained(); n != 1 {
		t.Errorf("a page lesson sent %d events", n)
	}
}

// The tutorial needs no page, so it stays when tab push is off.
func TestTutorialRunsWithTabPushOff(t *testing.T) {
	was := tabPushOn.Load()
	setTabPush(false)
	t.Cleanup(func() { setTabPush(was) })
	if got := tutor(t, `{"op":"menu"}`); got["tutorial"] == nil {
		t.Errorf("menu with tab push off: %v", got)
	}
	n := 0
	for _, tool := range allMCPTools() {
		if tool.Name == "pflow_tour" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("pflow_tour is listed %d times", n)
	}
}

func TestPromptLearnPflow(t *testing.T) {
	_, out := mcpCall(t, &Server{}, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	if caps := out["result"].(map[string]any)["capabilities"].(map[string]any); caps["prompts"] == nil {
		t.Error("prompts are not declared")
	}
	_, out = mcpCall(t, &Server{}, `{"jsonrpc":"2.0","id":1,"method":"prompts/list"}`)
	prompts := out["result"].(map[string]any)["prompts"].([]any)
	if len(prompts) != 1 || prompts[0].(map[string]any)["name"] != "learn-pflow" {
		t.Fatalf("prompts %v", prompts)
	}
	_, out = mcpCall(t, &Server{}, `{"jsonrpc":"2.0","id":1,"method":"prompts/get","params":{"name":"learn-pflow"}}`)
	text, _ := json.Marshal(out["result"])
	if !strings.Contains(string(text), "pflow_tour") || !strings.Contains(string(text), `"role":"user"`) {
		t.Errorf("prompts/get: %s", text)
	}
	_, out = mcpCall(t, &Server{}, `{"jsonrpc":"2.0","id":1,"method":"prompts/get","params":{"name":"nope"}}`)
	if e, _ := out["error"].(map[string]any); e == nil || !strings.Contains(e["message"].(string), "prompts/list") {
		t.Errorf("an unknown prompt: %v", out)
	}
}

// syllabusFile is where a path's syllabus is served: path A's under the name it
// has had since it was the only one.
func syllabusFile(path string) string {
	if path == tutorialPath {
		return catalogDir + "/syllabus.jsonld"
	}
	return catalogDir + "/syllabus-" + strings.ToLower(path) + ".jsonld"
}

// A syllabus is a net anyone can open: public/catalog/syllabus*.jsonld are the
// nets the tool runs, and their CIDs read like a stored net's. `make catalog`
// writes the files from the ontology's lessons.
func TestSyllabusFileIsCurrent(t *testing.T) {
	st := tutorState(t)
	listed := readRepoFile(t, "public/files.bzl")
	s := &Server{storage: NewFSStorage(filepath.Join(t.TempDir(), "store"))}
	for _, syl := range st.paths {
		file := syllabusFile(syl.Path.ID)
		want, err := netFileBytes(syl.Net(tutorial.Marking{}))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(catalogPublic, file)
		if os.Getenv("PFLOW_UPDATE_CATALOG") == "1" {
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != string(want) {
			t.Fatalf("public/%s is not the syllabus the tool runs (run `make catalog`): %v", file, err)
		}
		if !strings.Contains(listed, `"`+file+`"`) {
			t.Errorf("public/files.bzl does not list %q", file)
		}
		_, out := mcpCall(t, s, toolCall("pflow_get", `{"cid":"`+syl.CID+`"}`))
		net, _ := structured(t, out)["net"].(map[string]any)
		if net == nil || net["name"] != "Syllabus: "+syl.Path.Label {
			t.Errorf("pflow_get %s: %v", syl.CID, out["result"])
			continue
		}
		// and the tools a learner is taught read it: what can happen first is what needs nothing
		first := []string{}
		for _, l := range syl.Lessons {
			if len(l.Needs) == 0 {
				first = append(first, "learn."+l.ID+".hit", "learn."+l.ID+".miss")
			}
		}
		slices.Sort(first)
		args, _ := json.Marshal(map[string]any{"net": net})
		info := call(t, "pflow_info", string(args))
		if got := strings.Join(names(info["enabled"]), " "); got != strings.Join(first, " ") {
			t.Errorf("path %s: pflow_info says %s can happen first, want %v", syl.Path.ID, got, first)
		}
	}
}

// A lesson learned on one path counts on every path it is on, and a string from
// a path this server does not have is refused with the one it does.
func TestTutorialProgressCarriesAcrossPaths(t *testing.T) {
	out := tutor(t, `{"op":"predict","lesson":"tokens","prediction":"b"}`)
	out = tutor(t, `{"op":"predict","lesson":"enabled","prediction":"c","progress":`+progressOf(t, out)+`}`)
	out = tutor(t, `{"op":"predict","lesson":"stuck","prediction":"a","progress":`+progressOf(t, out)+`}`)
	onA := progressOf(t, out)
	for path, want := range map[string]string{
		"B": `"learned":["tokens","enabled"],"shaky":["enabled"]`,
		"C": `"learned":["tokens","enabled"],"shaky":["enabled"]`,
		"D": `"learned":[],"shaky":[]`,
		"E": `"learned":["tokens","enabled","stuck"],"shaky":["enabled"]`,
		"F": `"learned":[],"shaky":[]`,
	} {
		moved := tutor(t, `{"path":"`+path+`","progress":`+onA+`}`)
		if got := progressOf(t, moved); !strings.Contains(got, want) {
			t.Errorf("from A to %s: %s, want %s", path, got, want)
		}
		// and from there the progress alone says which path it is
		if again := tutor(t, `{"progress":`+progressOf(t, moved)+`}`); again["tutorial"].(map[string]any)["path"] != path {
			t.Errorf("path %s's progress came back on %v", path, again["tutorial"].(map[string]any)["path"])
		}
	}
	_, out = mcpCall(t, &Server{}, toolCall("pflow_tour", `{"tutorial":{"op":"lesson","lesson":"lean"}}`))
	if text, _ := json.Marshal(out["result"]); !strings.Contains(string(text), "it is on path D (Prove it)") {
		t.Errorf("a lesson of another path: %s", text)
	}
}

func progressOf(t *testing.T, out map[string]any) string {
	t.Helper()
	p, _, _ := standing(t, out)
	return p
}

// A lesson about a composition describes the net its parts flatten to, which is
// the catalog net the lesson names: same places, steps, arcs and first marking.
func TestTutorialCompositionIsTheCatalogNet(t *testing.T) {
	n := 0
	for _, l := range ontologyLessons(t) {
		run, _ := tutorialLessonByID(l.ID)
		if run.instances == nil {
			continue
		}
		n++
		m, err := modelOf(l, run, run.ask)
		if err != nil {
			t.Fatal(err)
		}
		flat, err := flatNetOf(m.bundle)
		if err != nil {
			t.Fatal(err)
		}
		flat["name"] = m.net["name"]
		text, _ := json.Marshal(flat)
		if cid, _, err := seal.SealJSONLD(text); err != nil || cid != l.CID {
			t.Errorf("%s: the parts flatten to %s, and the lesson names %s (%v)", l.ID, cid, l.CID, err)
		}
	}
	if n != 3 {
		t.Errorf("%d lessons about a composition", n)
	}
}

// Numbers and claims a line states in its own words, held to the engine.
func TestTutorialWordsThatStateANumber(t *testing.T) {
	answer := func(id string, review bool) (map[string]string, map[string]any) {
		t.Helper()
		i := slices.IndexFunc(ontologyLessons(t), func(l ontology.Lesson) bool { return l.ID == id })
		l := ontologyLessons(t)[i]
		run, _ := tutorialLessonByID(id)
		q := run.ask
		if review {
			q = run.review
		}
		_, facts, engine, err := tutorialAnswer(&Server{}, anyone(), l, run, q)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		return facts, engine
	}
	// supply: one new coin for Bob is enough
	if f, _ := answer("supply", true); f["steps"] != "1" || f["trace"] != "mint_to_bob" || f["bob"] != "4" || f["total_supply"] != "10" {
		t.Errorf("supply, review: %v", f)
	}
	// verdicts: the budget the question names is the one the engine stopped at
	if f, _ := answer("verdicts", false); f["states"] != "2000" || f["method"] != "partial" {
		t.Errorf("verdicts: %v", f)
	}
	// counterexample: both questions say the engine gives two steps
	for _, review := range []bool{false, true} {
		if f, _ := answer("counterexample", review); f["steps"] != "2" {
			t.Errorf("counterexample: %v", f)
		}
	}
	// failure: the worker does not come back later either. From the end of the
	// refund the only thing that can happen is a new order, until the line is full.
	_, engine := answer("failure", false)
	end := engine["result"].(map[string]any)["final_marking"].(map[string]any)
	raw, _ := catalogNetByCID("z4EBG9j1qU2XaDD1FYHHmCE2NhMQ4k5hkhJs5hKomZvd6r9batP")
	var net map[string]any
	json.Unmarshal(raw, &net)
	for id, n := range end {
		placeOf(net, id)["initial"] = []any{n}
	}
	left, taken := "orders/enqueue", []string{}
	for range 2 {
		args, _ := json.Marshal(map[string]any{"net": net, "sequence": taken})
		if got := strings.Join(names(call(t, "pflow_fire", string(args))["enabled"]), " "); got != left {
			t.Errorf("after the refund and %d new orders, what can happen is %q", len(taken), got)
		}
		taken = append(taken, left)
	}
	args, _ := json.Marshal(map[string]any{"net": net, "sequence": taken})
	if last := call(t, "pflow_fire", string(args)); last["fired"] != true || len(names(last["enabled"])) != 0 || counts(last["marking"])["workers/available"] != "1" {
		t.Errorf("a full line after the refund: %v", last["enabled"])
	}
	// what-if: the shop was never short of bikes, in any of the runs
	_, engine = answer("what-if", false)
	for _, raw := range engine["result"].(map[string]any)["finals"].([]any) {
		table := raw.(map[string]any)
		least := slices.Index(names(table["columns"]), "final_min")
		for _, row := range table["rows"].([]any) {
			if cells := row.([]any); cells[0] == "bikes_waiting" && !(cells[least].(float64) > 0) {
				t.Errorf("what-if: a run ended with no bikes waiting: %v", cells)
			}
		}
	}
	// song-position: bar 4 is where the lesson says, and the reply is the only way on
	if f, _ := answer("song-position", false); f["held"] != "bar4" || f["enabled"] != "to_bar6" {
		t.Errorf("song-position: %v", f)
	}
	// song-loop: with the word loop out, the way to the end goes through the outro, and only once
	if f, _ := answer("song-loop", true); !strings.HasSuffix(f["trace"], "to_bar9, then again, then to_arrangement_close, then to_section_outro") {
		t.Errorf("song-loop, review: %v", f)
	}
	// song-unheard: what is not heard is the close, and from the close it is everything else
	if f, _ := answer("song-unheard", false); f["dead"] != "to_arrangement_close and to_section_outro" || f["states"] != "7" {
		t.Errorf("song-unheard: %v", f)
	}
	if f, _ := answer("song-unheard", true); !strings.Contains(f["dead"], "to_bar0") || strings.Contains(f["dead"], "outro") {
		t.Errorf("song-unheard, review: %v", f)
	}
	// song-turns: the two basses are proved apart from the arcs, and the other pair meets at the start of the reply
	_, engine = answer("song-turns", false)
	if v := engine["result"].(map[string]any)["verdicts"].([]any)[0].(map[string]any); v["method"] != "structural" {
		t.Errorf("song-turns: the method is %v", v["method"])
	}
	if f, _ := answer("song-turns", true); f["steps"] != "4" || !strings.HasSuffix(f["trace"], "to_bar6") {
		t.Errorf("song-turns, review: %v", f)
	}
	// lean: the file is the one Lean accepted, and it says so only as far as that goes
	f, engine := answer("lean", false)
	source, _ := engine["result"].(map[string]any)["lean_source"].(string)
	if kept := keptCertificate(source); kept != "catalog/certs/token-supply.lean" || !strings.Contains(f["lean"], kept) {
		t.Errorf("lean: the kept certificate is %q; %s", kept, f["lean"])
	}
	if n := len(engine["args"].(map[string]any)["net"].(map[string]any)["transitions"].(map[string]any)); n != 12 {
		t.Errorf("lean: the lesson says twelve steps, and the net has %d", n)
	}
	accepted := strings.Contains(f["lean"], "read this file here and accepted it")
	if checked := engine["result"].(map[string]any)["checked"]; accepted != (checked == "pass") {
		t.Errorf("lean: checked is %v and the line says %q", checked, f["lean"])
	}
	for _, checked := range []string{"pending", "skipped", "anything"} {
		f, err := leanSaid(map[string]any{"checked": checked, "lean_source": "no such file"})
		if err != nil || !strings.Contains(f["lean"], "nothing in it counts as proved") || strings.Contains(f["lean"], "accept") {
			t.Errorf("checked %s reads as %q (%v)", checked, f["lean"], err)
		}
	}
	if _, err := leanSaid(map[string]any{"checked": "fail"}); err == nil {
		t.Error("a file Lean rejected is narrated")
	}
}

// Every path of the placement table has lessons now. A server whose ontology lags the table still says which path has
// none, where it is asked for and where the answers lead to it.
func TestTutorialPathWithNoLessonsIsSaid(t *testing.T) {
	st := tutorState(t)
	short := &tutorialState{table: st.table}
	for _, s := range st.paths {
		if s.Path.ID != "F" {
			short.paths = append(short.paths, s)
		}
	}
	c := &tutorialCall{state: short, syllabus: short.path("A"), in: map[string]any{"path": "F"}}
	if err := c.checkPath(); err == nil || !strings.Contains(err.Error(), "Your track, taken apart") || !strings.Contains(err.Error(), "A (First verdict), B (Contracts)") {
		t.Errorf("path F with no lessons: %v", err)
	}
	c = &tutorialCall{state: short, syllabus: short.path("A"), s: &Server{}, r: anyone(), in: map[string]any{"answers": map[string]any{"goal": "music"}}}
	if err := c.checkPath(); err != nil {
		t.Fatal(err)
	}
	var err error
	if c.at, err = c.progress(); err != nil {
		t.Fatal(err)
	}
	out, err := c.place()
	if err != nil {
		t.Fatal(err)
	}
	if note := fmt.Sprint(out.(map[string]any)["path_note"]); !strings.Contains(note, "has no lessons here yet") || !strings.Contains(note, "D (Prove it)") {
		t.Errorf("a path with no lessons is not said: %v", note)
	}
}

// Path F is about one track, by the net its own language's tool made: every lesson runs on it, and what a lesson leaves
// out is said (docs/personas.md L1.lessons).
func TestTutorialTrackPath(t *testing.T) {
	s := tutorState(t).path("your track, taken apart")
	if s == nil || s.Path.ID != "F" {
		t.Fatal("no path F")
	}
	if len(s.Lessons) != 5 {
		t.Errorf("%d lessons", len(s.Lessons))
	}
	for _, l := range s.Lessons {
		if l.CID != lostOutroCID {
			t.Errorf("%s runs on %s", l.ID, l.CID)
		}
		if !slices.Equal(l.Paths, []string{"F"}) || len(l.Levels) != 0 {
			t.Errorf("%s: paths %v, levels %v", l.ID, l.Paths, l.Levels)
		}
	}
	// the net says nothing about notes, sound, tempo or how long a stretch lasts, and the first lesson says so
	first, _ := tutorialLessonByID(s.Lessons[0].ID)
	for _, w := range []string{"Notes", "sounds", "tempo", "how long each stretch lasts", "nothing about how it sounds"} {
		if !strings.Contains(first.simplify, w) {
			t.Errorf("the first lesson does not say that %q is left out: %s", w, first.simplify)
		}
	}
}

// reproduceGolden is go-pflow's run in the "reproduce" lesson. The page's
// JavaScript and pflow-rs's wasm are held to it, bit for bit, by
// public/syllabus_test.ts: that is what the lesson says about three languages.
const reproduceGolden = "../../testdata/tab-teach/reproduce.json"

func TestTutorialReproduceGolden(t *testing.T) {
	i := slices.IndexFunc(ontologyLessons(t), func(l ontology.Lesson) bool { return l.ID == "reproduce" })
	l := ontologyLessons(t)[i]
	run, _ := tutorialLessonByID("reproduce")
	m, err := modelOf(l, run, run.ask)
	if err != nil {
		t.Fatal(err)
	}
	// The lesson's two seeds, sampled far more finely than the lesson does: the
	// counts are whole numbers, so it is the moments they change that tell two runs apart.
	runs := []any{}
	for _, seed := range []float64{1, 2} {
		args := map[string]any{"net": m.net, "t_end": run.ask.args["t_end"], "points": float64(401), "seed": seed}
		text, _ := json.Marshal(args)
		result := call(t, "pflow_ssa", string(text))
		runs = append(runs, map[string]any{"t_end": args["t_end"], "points": args["points"], "seed": seed, "series": result["series"]})
	}
	got, err := json.Marshal(map[string]any{"net": m.net, "runs": runs})
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("PFLOW_UPDATE_CATALOG") == "1" {
		if err := os.WriteFile(reproduceGolden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if want, err := os.ReadFile(reproduceGolden); err != nil || string(want) != string(got) {
		t.Errorf("%s is not go-pflow's run (run `make catalog`): %v", reproduceGolden, err)
	}
}

// Every lesson's IRIs resolve inside the vendored copy, so nothing the tool
// links to is missing from the ontology it came from.
func TestTutorialTeachesOntologyTerms(t *testing.T) {
	cat, err := ontology.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range cat.Lessons {
		if l.Teaches.IRI == "" || l.Teaches.Label == "" || l.Teaches.Definition == "" {
			t.Errorf("%s teaches a term with no label or definition: %+v", l.ID, l.Teaches)
		}
	}
}

// sameAnswer compares two answers exactly, or, for a continuous run, with its
// numbers within 1e-9 (the engine note says why).
func sameAnswer(a, b any, continuous bool) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k := range x {
			if !sameAnswer(x[k], y[k], continuous) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !sameAnswer(x[i], y[i], continuous) {
				return false
			}
		}
		return true
	case float64:
		y, ok := b.(float64)
		return ok && (x == y || continuous && math.Abs(x-y) < 1e-9)
	}
	return a == b
}

// ownerOf is the account a token's pages belong to, as tabCaller names it.
func ownerOf(t *testing.T, s *Server, token string) string {
	t.Helper()
	r, _ := http.NewRequest("POST", "/mcp", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	owner, _, err := tabCaller(s, r)
	if err != nil {
		t.Fatal(err)
	}
	return owner
}

// tutorialGolden is what a linked page receives for one lesson: the net, then
// the reveal. scripts/shell-smoke.ts replays it into the real page.
const tutorialGolden = "../../testdata/tab-teach/tutorial.json"

func TestTutorialDeliversToALinkedPage(t *testing.T) {
	_, srv := tabServer(t)
	id := newTab(t, srv, "alice")
	ch, closeStream := frames(t, srv, "alice", id)
	defer closeStream()
	next(t, ch, "hello")
	page := &fakeShellPage{level: "model", answer: func(map[string]any) map[string]any { return map[string]any{"ok": true} }}
	page.run(t, srv.URL, "alice", id, ch)

	call := func(args string) map[string]any {
		t.Helper()
		out, isErr := tabTool(t, srv, "alice", "pflow_tour", `{"tutorial":`+args+`}`)
		if isErr {
			t.Fatalf("%s: %v", args, out)
		}
		return out
	}
	const at = `"lesson":"stuck","progress":{"learned":["tokens","enabled"]}`
	call(`{"op":"lesson","deliver":"page",` + at + `}`)
	page.mu.Lock()
	sent, _ := json.Marshal(page.seen)
	page.mu.Unlock()
	if strings.Contains(string(sent), "two moves") {
		t.Errorf("the page was shown the answer before the guess: %s", sent)
	}
	out := call(`{"op":"predict","prediction":"b","deliver":"page",` + at + `}`)
	if tour := out["tour"].(map[string]any); tour["delivered"] != "page" {
		t.Errorf("the reveal did not reach the page: %v", tour["page"])
	}
	if steps, _ := json.Marshal(out["tour"]); strings.Contains(string(steps), "node:") {
		t.Errorf("the outcome level has no canvas, and the reveal points at one: %s", steps)
	}
	call(`{"op":"predict","prediction":"b","deliver":"page","depth":"model",` + at + `}`)

	page.mu.Lock()
	seen := page.seen
	page.mu.Unlock()
	kinds := []string{}
	for i, ev := range seen {
		kinds = append(kinds, ev["type"].(string))
		ev["request_id"] = "r" + string(rune('1'+i))
	}
	if strings.Join(kinds, " ") != "show tour tour" {
		t.Fatalf("the page saw %v, want show, then a tour for each guess", kinds)
	}
	holdFrames(t, tutorialGolden, seen)
}
