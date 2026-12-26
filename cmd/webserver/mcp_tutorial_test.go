package main

import (
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pflow-xyz/pflow-xyz/internal/ontology"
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
	var have []string
	for _, l := range tutorialLessons {
		have = append(have, l.id)
	}
	if got, want := strings.Join(have, " "), strings.Join(st.syllabus.IDs(), " "); got != want {
		t.Fatalf("lessons here: %s; in the ontology: %s", got, want)
	}
	for _, l := range st.syllabus.Lessons {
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
	st := tutorState(t)
	for _, l := range st.syllabus.Lessons {
		run, _ := tutorialLessonByID(l.ID)
		if tutorial.Free(l) {
			continue
		}
		answers := map[string]bool{}
		for name, q := range map[string]tutorialQuestion{"lesson": run.ask, "review": run.review} {
			right, facts, engine, err := tutorialAnswer(&Server{}, nil, l, run, q)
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
			net := engine["args"].(map[string]any)["net"].(map[string]any)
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
	l, _ := st.syllabus.Lesson("rates")
	run, _ := tutorialLessonByID("rates")
	_, _, engine, err := tutorialAnswer(&Server{}, nil, l, run, run.ask)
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
	for _, l := range tutorialLessons {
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
	st := tutorState(t)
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
	learned := []string{}
	for _, l := range st.syllabus.Lessons {
		run, _ := tutorialLessonByID(l.ID)
		p, _ := json.Marshal(map[string]any{"learned": learned})
		for _, depth := range shellLevels {
			leaks("lesson "+l.ID+" at "+depth, tutor(t, `{"op":"lesson","lesson":"`+l.ID+`","depth":"`+depth+`","progress":`+string(p)+`}`), run)
		}
		if !tutorial.Free(l) {
			_, out := mcpCall(t, &Server{}, toolCall("pflow_tour", `{"tutorial":{"op":"predict","lesson":"`+l.ID+`","prediction":"zz","progress":`+string(p)+`}}`))
			if out["result"].(map[string]any)["isError"] != true {
				t.Errorf("%s took a prediction that is not one of its choices", l.ID)
			}
			leaks("a refused prediction on "+l.ID, out, run)
			shaky, _ := json.Marshal(map[string]any{"learned": append(learned, l.ID), "shaky": []string{l.ID}})
			leaks("review of "+l.ID, tutor(t, `{"op":"lesson","lesson":"`+l.ID+`","progress":`+string(shaky)+`}`), run)
		}
		learned = append(learned, l.ID)
	}
}

// A stranger with no account goes from nothing to both levels: guess, reveal,
// carry the progress. The path ends where the syllabus net says it does.
func TestTutorialWalksPathAAnonymously(t *testing.T) {
	st := tutorState(t)
	menu := tutor(t, `{}`)
	progress, cid, enabled := standing(t, menu)
	if strings.Join(enabled, " ") != "tokens" || cid != st.syllabus.CID {
		t.Fatalf("a start offers %v at %s", enabled, cid)
	}
	for i := 0; len(enabled) > 0; i++ {
		if i > 20 {
			t.Fatal("the walk does not end")
		}
		id := enabled[0]
		l, _ := st.syllabus.Lesson(id)
		lesson := tutor(t, `{"op":"lesson","lesson":"`+id+`","progress":`+progress+`}`)
		if q := lesson["lesson"].(map[string]any)["question"].(map[string]any); q["text"] == "" {
			t.Fatalf("%s asks nothing", id)
		}
		guess, want := `"a kitchen that runs out of plates"`, "taught"
		if !tutorial.Free(l) {
			run, _ := tutorialLessonByID(id)
			right, _, _, err := tutorialAnswer(&Server{}, nil, l, run, run.ask)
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
			delete(again, "provenance") // both are put around an answer by tools/call; the engine did not say them
			delete(again, "glossary")
			if !sameAnswer(engine["result"], any(again), engine["tool"] == "pflow_simulate") {
				t.Errorf("%s: %s answers differently when the caller runs it", id, engine["tool"])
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
		if !strings.Contains(out["path_note"].(string), "has no lessons here yet") {
			t.Errorf("a path with no lessons is not said: %v", out["path_note"])
		}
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

const syllabusFile = catalogDir + "/syllabus.jsonld"

// The syllabus is a net anyone can open: public/catalog/syllabus.jsonld is the
// net the tool runs, and its CID reads like a stored net. `make catalog`
// writes the file from the ontology's lessons.
func TestSyllabusFileIsCurrent(t *testing.T) {
	st := tutorState(t)
	want, err := netFileBytes(st.syllabus.Net(tutorial.Marking{}))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(catalogPublic, syllabusFile)
	if os.Getenv("PFLOW_UPDATE_CATALOG") == "1" {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(want) {
		t.Fatalf("public/%s is not the syllabus the tool runs (run `make catalog`): %v", syllabusFile, err)
	}
	if !strings.Contains(readRepoFile(t, "public/files.bzl"), `"`+syllabusFile+`"`) {
		t.Errorf("public/files.bzl does not list %q", syllabusFile)
	}
	s := &Server{storage: NewFSStorage(filepath.Join(t.TempDir(), "store"))}
	_, out := mcpCall(t, s, toolCall("pflow_get", `{"cid":"`+st.syllabus.CID+`"}`))
	net, _ := structured(t, out)["net"].(map[string]any)
	if net == nil || net["name"] != "Syllabus: First verdict" {
		t.Errorf("pflow_get %s: %v", st.syllabus.CID, out["result"])
	}
	// and the tools a learner is taught read it: at the start, only tokens can be learned
	args, _ := json.Marshal(map[string]any{"net": net})
	info := call(t, "pflow_info", string(args))
	if got := strings.Join(names(info["enabled"]), " "); got != "learn.tokens.hit learn.tokens.miss" {
		t.Errorf("pflow_info says %s can happen first", got)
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
