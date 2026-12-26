package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/pflow-xyz/pflow-xyz/internal/ontology"
	"github.com/pflow-xyz/pflow-xyz/internal/seal"
	"github.com/pflow-xyz/pflow-xyz/internal/static"
	"github.com/pflow-xyz/pflow-xyz/internal/tutorial"
)

// pflow_tour's `tutorial` argument (docs/ONBOARDING-DESIGN.md section 6,
// docs/roadmap-rubric.md item 1.4): four ops that teach pflow as data. The
// answer comes back in the call and the person's own assistant narrates it, so
// no sign-in, no page and no store are needed. Only delivery to a linked page
// is behind pflow:tabs (tutorialNeedsPage, and tabCaller again on the way).
//
//	place    four questions, and with answers a starting point
//	menu     what can be learned next: the syllabus net's enabled set
//	lesson   one lesson's question, with no answer in it
//	predict  the learner's choice; only now does the engine run and the reveal come back
//
// What can happen next is internal/tutorial's net. What a lesson asks is
// mcp_tutorial_lessons.go.

// Every path is data over the same four ops: its lessons, their order and what
// they need come from the ontology, and each path is a syllabus net of its own.

const tutorialPath = "A" // the path a call takes when it names none

type tutorialState struct {
	paths []*tutorial.Syllabus // the paths that have lessons, in the ontology's order
	table *tutorial.Table
}

// tutorialPathNotes say what a path does not have yet.
var tutorialPathNotes = map[string]string{
	"B": "Two more lessons belong on this path and are not here yet: making a contract's code from the model, and checking that the code conforms to it. They run on your own machine, so they wait for a package with a pinned version. Until then nothing on this path says anything about a contract's code, only about its model.",
}

// path is the syllabus of a path, by id or by title.
func (st *tutorialState) path(name string) *tutorial.Syllabus {
	slug := func(s string) string { return strings.ReplaceAll(strings.ToLower(s), " ", "-") }
	for _, s := range st.paths {
		if name == s.Path.ID || slug(name) == slug(s.Path.Label) {
			return s
		}
	}
	return nil
}

// byCID is the syllabus with a content ID.
func (st *tutorialState) byCID(cid any) *tutorial.Syllabus {
	for _, s := range st.paths {
		if cid == s.CID {
			return s
		}
	}
	return nil
}

// titles is every path with lessons, as "A (First verdict), B (Contracts)".
func (st *tutorialState) titles() string {
	out := make([]string, len(st.paths))
	for i, s := range st.paths {
		out[i] = fmt.Sprintf("%s (%s)", s.Path.ID, s.Path.Label)
	}
	return strings.Join(out, ", ")
}

var loadTutorial = sync.OnceValues(func() (*tutorialState, error) {
	cat, err := ontology.Load()
	if err != nil {
		return nil, err
	}
	paths := []*tutorial.Syllabus{}
	for _, p := range cat.Paths {
		s, err := tutorial.New(cat, p.ID)
		if err != nil {
			return nil, err
		}
		if len(s.Lessons) > 0 {
			paths = append(paths, s)
		}
	}
	publicFS, err := static.Public()
	if err != nil {
		return nil, err
	}
	raw, err := fs.ReadFile(publicFS, "placement.json")
	if err != nil {
		return nil, err
	}
	table, err := tutorial.ParseTable(raw)
	if err != nil {
		return nil, err
	}
	return &tutorialState{paths, table}, nil
})

var (
	tutorialOps     = []string{"place", "menu", "lesson", "predict"}
	tutorialDeliver = []string{"auto", "page", "inline"}
	tutorialFields  = []string{"op", "answers", "path", "progress", "lesson", "prediction", "depth", "words", "deliver", "tab"}
)

// wordRungs is the vocabulary ladder, plainest first: what each rung may use.
var wordRungs = []struct{ id, use string }{
	{"plain", "everyday words only: things, amounts, steps, what can happen"},
	{"build", "place, transition, token, arc, weight, marking"},
	{"types", "invariant, bounded, deadlock, reachable marking, the type of a port"},
	{"compose", "open net, boundary, port, link, gluing two nets"},
	{"category", "cospan, pushout, functor, monoidal category"},
}

// teacherRules is the same text in every answer, so how a lesson is told does
// not depend on what an assistant remembers of a prompt.
var teacherRules = []string{
	"Engine facts and your words are separate: everything under engine re-runs, everything else is narration. Label which is which.",
	"Do not state the answer before predict has returned it.",
	"Use only the vocabulary of the words rung, and name the next rung's term in passing.",
	"A surprise is a good thing. Say so.",
	"If the person says they know this already, offer the challenge: any enabled lesson takes a prediction with no lesson first.",
	"Never claim the model is correct, only that the results re-run.",
}

// tutorialNeedsPage is the scope split: a pflow_tour call needs pflow:tabs
// unless it is a tutorial call that does not ask for page delivery. The gate
// (requiredScopes) and the handler read the same arguments with it.
func tutorialNeedsPage(args map[string]any) bool {
	t, ok := args["tutorial"].(map[string]any)
	return !ok || t["deliver"] == "page"
}

func oneOf(field string, v any, allowed []string, fallback string) (string, error) {
	if v == nil {
		return fallback, nil
	}
	s, _ := v.(string)
	if !slices.Contains(allowed, s) {
		return "", fmt.Errorf("%s: one of %s", field, strings.Join(allowed, ", "))
	}
	return s, nil
}

func mcpTutorial(s *Server, r *http.Request, args map[string]any) (any, error) {
	for k := range args {
		if k != "tutorial" {
			return nil, fmt.Errorf("pflow_tour: %s: tutorial goes alone. steps and action drive a linked page's own tour; the tutorial's page is tutorial.tab", k)
		}
	}
	in, ok := args["tutorial"].(map[string]any)
	if !ok {
		return nil, errors.New(`tutorial: an object such as {"op":"menu"}; op is one of place, menu, lesson, predict`)
	}
	for k := range in {
		if !slices.Contains(tutorialFields, k) {
			return nil, fmt.Errorf("tutorial: no field %q (it takes %s)", k, strings.Join(tutorialFields, ", "))
		}
	}
	st, err := loadTutorial()
	if err != nil {
		return nil, err
	}
	op, err := oneOf("tutorial.op", in["op"], tutorialOps, "menu")
	if err != nil {
		return nil, err
	}
	c := &tutorialCall{state: st, syllabus: st.path(tutorialPath), s: s, r: r, in: in}
	if c.deliver, err = oneOf("tutorial.deliver", in["deliver"], tutorialDeliver, "auto"); err != nil {
		return nil, err
	}
	if c.depth, err = oneOf("tutorial.depth", in["depth"], shellLevels, "outcome"); err != nil {
		return nil, err
	}
	rungs := make([]string, len(wordRungs))
	for i, w := range wordRungs {
		rungs[i] = w.id
	}
	if c.words, err = oneOf("tutorial.words", in["words"], rungs, "plain"); err != nil {
		return nil, err
	}
	if err := c.checkPath(); err != nil {
		return nil, err
	}
	if c.deliver == "page" {
		if op != "lesson" && op != "predict" {
			return nil, fmt.Errorf("tutorial.deliver: %s returns data only; page delivery is for lesson and predict", op)
		}
		// The gate already asked for the scope; refuse before the engine runs.
		if _, _, err := tabCaller(s, r); err != nil {
			return nil, err
		}
	}
	if c.at, err = c.progress(); err != nil {
		return nil, err
	}
	switch op {
	case "place":
		return c.place()
	case "lesson":
		return c.lesson()
	case "predict":
		return c.predict()
	}
	return c.envelope(c.at, map[string]any{"paths": c.paths()})
}

type tutorialCall struct {
	state                 *tutorialState
	syllabus              *tutorial.Syllabus // of the path this call is on
	s                     *Server
	r                     *http.Request
	in                    map[string]any
	deliver, depth, words string
	at                    tutorial.Marking
}

// checkPath settles which path a call is on: the one it names, else the one its
// progress was made on, else the first.
func (c *tutorialCall) checkPath() error {
	if v, ok := c.in["path"]; ok && v != nil {
		path, _ := v.(string)
		if s := c.state.path(path); s != nil {
			c.syllabus = s
			return nil
		}
		if title, ok := c.state.table.Paths[path]; ok {
			return fmt.Errorf("tutorial.path: path %s (%s) has no lessons here yet; the paths that do are %s", path, title, c.state.titles())
		}
		return fmt.Errorf("tutorial.path: no path %.40q; the paths are %s", path, c.state.titles())
	}
	if p, ok := c.in["progress"].(map[string]any); ok {
		if s := c.state.byCID(p["syllabus"]); s != nil {
			c.syllabus = s
		}
	}
	return nil
}

// progress is the marking the caller carries. A lesson is the same lesson on
// every path it is on, so progress made on another path counts for the lessons
// the two share.
func (c *tutorialCall) progress() (tutorial.Marking, error) {
	var p tutorial.Progress
	if v, ok := c.in["progress"]; ok && v != nil {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, errors.New("tutorial.progress: the progress object an earlier answer returned, or leave it out to start")
		}
		for k := range m {
			if k != "syllabus" && k != "learned" && k != "shaky" {
				return nil, fmt.Errorf("tutorial.progress: no field %q (it takes syllabus, learned, shaky)", k)
			}
		}
		from := c.syllabus
		if cid, ok := m["syllabus"]; ok && cid != nil {
			if from = c.state.byCID(cid); from == nil {
				return nil, fmt.Errorf("tutorial.progress: this server does not run syllabus %.80v; for path %s (%s) the current one is %s. Lesson ids carry over: send the same learned and shaky lists with that syllabus", cid, c.syllabus.Path.ID, c.syllabus.Path.Label, c.syllabus.CID)
			}
		}
		for key, into := range map[string]*[]string{"learned": &p.Learned, "shaky": &p.Shaky} {
			if m[key] == nil {
				continue
			}
			list, err := stringList(m[key], "tutorial.progress."+key)
			if err != nil {
				return nil, err
			}
			*into = list
		}
		if from != c.syllabus {
			if _, err := from.At(p); err != nil {
				return nil, fmt.Errorf("tutorial.%v", err)
			}
			p = c.syllabus.Shared(p)
		}
	}
	at, err := c.syllabus.At(p)
	if err != nil {
		return nil, fmt.Errorf("tutorial.%v", err)
	}
	return at, nil
}

// paths is every path a learner can take, for the calls that choose one.
func (c *tutorialCall) paths() []any {
	out := []any{}
	for _, s := range c.state.paths {
		minutes := 0
		for _, l := range s.Lessons {
			minutes += l.Minutes
		}
		row := map[string]any{"path": s.Path.ID, "title": s.Path.Label, "about": s.Path.Description, "lessons": len(s.Lessons), "minutes": minutes}
		if note := tutorialPathNotes[s.Path.ID]; note != "" {
			row["not_here_yet"] = note
		}
		out = append(out, row)
	}
	return out
}

// envelope is what every op returns: where the learner stands, by the engine,
// and the teacher's packet; more is the op's own part.
func (c *tutorialCall) envelope(m tutorial.Marking, more map[string]any) (map[string]any, error) {
	s := c.syllabus
	next, err := s.Next(m)
	if err != nil {
		return nil, err
	}
	cid, err := s.StateCID(m)
	if err != nil {
		return nil, err
	}
	entry := func(l ontology.Lesson) map[string]any {
		kind := "choice"
		if tutorial.Free(l) {
			kind = "free"
		}
		return map[string]any{"lesson": l.ID, "title": l.Label, "teaches": l.Teaches.IRI, "payoff": l.Payoff, "kind": kind, "minutes": l.Minutes}
	}
	enabled, review, blocked, levels := []any{}, []any{}, []any{}, []any{}
	for _, l := range next.Open {
		enabled = append(enabled, entry(l))
	}
	for _, l := range next.Review {
		review = append(review, entry(l))
	}
	for _, l := range s.Lessons {
		if needs, ok := next.Blocked[l.ID]; ok {
			blocked = append(blocked, map[string]any{"lesson": l.ID, "title": l.Label, "needs": needs})
		}
	}
	stop := "Stopping is always fine: nothing is stored and nothing is graded."
	for _, lv := range s.Levels {
		row := map[string]any{"level": lv.ID, "name": lv.Label, "means": lv.Definition, "reached": m["reached."+lv.ID] > 0}
		if m["reached."+lv.ID] > 0 {
			stop = fmt.Sprintf("%s (%s) is reached, so this is a good place to stop. Keeping progress is enough to carry on another day.", lv.Label, lv.ID)
		} else {
			needs := []string{}
			for _, id := range s.LessonsOf(lv.ID) {
				if m["knows."+id] == 0 {
					needs = append(needs, id)
				}
			}
			row["needs"] = needs
		}
		levels = append(levels, row)
	}
	p := s.Progress(m)
	standing := map[string]any{
		"path": s.Path.ID, "path_title": s.Path.Label,
		"syllabus": s.CID, "seal": seal.SealVersion,
		"progress":     map[string]any{"syllabus": s.CID, "learned": p.Learned, "shaky": p.Shaky},
		"progress_cid": cid,
		"enabled":      enabled, "review": review, "blocked": blocked, "levels": levels,
		"stop_here_if": stop,
	}
	if note := tutorialPathNotes[s.Path.ID]; note != "" {
		standing["not_here_yet"] = note
	}
	out := map[string]any{"tutorial": standing, "teacher": c.teacher()}
	for k, v := range more {
		out[k] = v
	}
	return out, nil
}

func (c *tutorialCall) teacher() map[string]any {
	i := slices.IndexFunc(wordRungs, func(w struct{ id, use string }) bool { return w.id == c.words })
	t := map[string]any{
		"voice": "Short, concrete and curious. One idea at a time, then the question, then wait for the person's own guess.",
		"words": c.words, "words_use": wordRungs[i].use, "depth": c.depth, "rules": teacherRules,
	}
	if i+1 < len(wordRungs) {
		t["next_rung"] = wordRungs[i+1].use
	}
	return t
}

func (c *tutorialCall) place() (any, error) {
	table := c.state.table
	var given map[string]string
	switch v := c.in["answers"].(type) {
	case nil:
		questions := []any{}
		for _, q := range table.Questions {
			choices := []any{}
			for _, a := range q.Answers {
				choices = append(choices, map[string]any{"id": a.ID, "text": a.Text})
			}
			questions = append(questions, map[string]any{"id": q.ID, "text": q.Text, "choices": choices, "default": q.Default})
		}
		return c.envelope(c.at, map[string]any{
			"questions": questions,
			"note":      "Any question can be skipped and takes its default. The answers go back as tutorial.answers, for example {\"goal\":\"workflow\",\"depth\":\"built\"}; the part after #place= in a pflow.xyz link is accepted as it is.",
		})
	case string:
		var err error
		if given, err = table.ParseFragment(v); err != nil {
			return nil, fmt.Errorf("tutorial.%v", err)
		}
	case map[string]any:
		given = map[string]string{}
		for k, a := range v {
			s, ok := a.(string)
			if !ok {
				return nil, fmt.Errorf("tutorial.answers.%s: the id of one of the answers, as text", k)
			}
			given[k] = s
		}
	default:
		return nil, errors.New(`tutorial.answers: an object such as {"goal":"workflow"}, or a link's fragment as text`)
	}
	p, err := table.Place(given)
	if err != nil {
		return nil, fmt.Errorf("tutorial.%v", err)
	}
	// What the person asked for, unless this call names another depth or rung.
	if c.in["depth"] == nil {
		c.depth = p.Depth
	}
	if c.in["words"] == nil {
		c.words = p.Words
	}
	more := map[string]any{"placement": p, "paths": c.paths()}
	// The answers choose the path, unless this call names one itself.
	if c.in["path"] == nil {
		if s := c.state.path(p.Path); s != nil {
			c.syllabus = s
		} else {
			here := c.syllabus.Path
			more["path_note"] = fmt.Sprintf("Path %s (%s) has no lessons here yet. Path %s (%s) is where these answers start; the paths with lessons are %s.", p.Path, p.PathTitle, here.ID, here.Label, c.state.titles())
		}
		if c.at, err = c.progress(); err != nil {
			return nil, err
		}
	}
	// Someone who starts past Explore is offered its lessons as challenges: one
	// prediction each, no lesson first.
	if first := c.syllabus.LessonsOf("L0"); p.Entry != "L0" && len(first) > 0 {
		more["offered_challenges"] = first
	}
	return c.envelope(c.at, more)
}

// pick is the lesson a call names, if the syllabus lets it happen now.
func (c *tutorialCall) pick() (ontology.Lesson, tutorialLesson, bool, error) {
	s := c.syllabus
	id, _ := c.in["lesson"].(string)
	l, ok := s.Lesson(id)
	run, have := tutorialLessonByID(id)
	if !ok || !have {
		for _, other := range c.state.paths {
			if _, ok := other.Lesson(id); ok && have {
				return l, run, false, fmt.Errorf("tutorial.lesson: %s is not on path %s (%s), it is on path %s (%s): give path %q with it", id, s.Path.ID, s.Path.Label, other.Path.ID, other.Path.Label, other.Path.ID)
			}
		}
		return l, run, false, fmt.Errorf("tutorial.lesson: no lesson %q; the lessons are %s", id, strings.Join(s.IDs(), ", "))
	}
	next, err := s.Next(c.at)
	if err != nil {
		return l, run, false, err
	}
	is := func(list []ontology.Lesson) bool {
		return slices.ContainsFunc(list, func(x ontology.Lesson) bool { return x.ID == id })
	}
	if is(next.Open) {
		return l, run, false, nil
	}
	if is(next.Review) {
		return l, run, true, nil
	}
	if needs := next.Blocked[id]; len(needs) > 0 {
		return l, run, false, fmt.Errorf("tutorial.lesson: %s builds on %s. Someone who knows those already can skip ahead: predict on each is a challenge, one question with no lesson first", id, strings.Join(needs, ", "))
	}
	open := []string{}
	for _, x := range next.Open {
		open = append(open, x.ID)
	}
	if len(open) == 0 {
		return l, run, false, fmt.Errorf("tutorial.lesson: %s is done, and so is every other lesson; op menu shows the whole path, and progress left out starts it again", id)
	}
	return l, run, false, fmt.Errorf("tutorial.lesson: %s is done; the lessons that can come next are %s", id, strings.Join(open, ", "))
}

// lessonModel is what a question is about: a net, or a composition and the net
// it flattens to. It is the lesson's catalog net, with the one change a review
// makes.
type lessonModel struct {
	net    map[string]any
	cid    string         // of net
	bundle map[string]any // the composition, for a lesson whose tool reads one
}

// args is the start of an engine call on the model.
func (m lessonModel) args() map[string]any {
	if m.bundle != nil {
		return map[string]any{"bundle": m.bundle}
	}
	return map[string]any{"net": m.net}
}

func modelOf(l ontology.Lesson, run tutorialLesson, q tutorialQuestion) (lessonModel, error) {
	var m lessonModel
	raw, ok := catalogNetByCID(l.CID)
	if !ok {
		return m, fmt.Errorf("the catalog has no net %s for lesson %s", l.CID, l.ID)
	}
	if err := json.Unmarshal(raw, &m.net); err != nil {
		return m, err
	}
	m.cid = l.CID
	if run.instances != nil {
		var err error
		if m.bundle, err = compositionOf(run.instances); err != nil {
			return m, err
		}
	}
	if q.change == nil && q.instances == nil {
		return m, nil
	}
	name, _ := m.net["name"].(string)
	if q.instances != nil {
		var err error
		if m.bundle, err = compositionOf(q.instances); err != nil {
			return m, err
		}
		if m.net, err = flatNetOf(m.bundle); err != nil {
			return m, err
		}
	} else {
		q.change(m.net)
	}
	m.net["name"] = name + ", changed"
	text, err := json.Marshal(m.net)
	if err != nil {
		return m, err
	}
	m.cid, _, err = seal.SealJSONLD(text)
	return m, err
}

// compositionOf is the composition pflow_bundle_example makes of some parts,
// with its default links.
func compositionOf(instances []any) (map[string]any, error) {
	out, err := mcpBundleExample(nil, nil, map[string]any{"instances": instances})
	if err != nil {
		return nil, err
	}
	view, err := clientView(out)
	if err != nil {
		return nil, err
	}
	bundle, ok := view["bundle"].(map[string]any)
	if !ok {
		return nil, errors.New("pflow_bundle_example returned no bundle")
	}
	return bundle, nil
}

// flatNetOf is the net a composition flattens to, as pflow_bundle_net writes it.
func flatNetOf(bundle map[string]any) (map[string]any, error) {
	out, err := mcpBundleNet(nil, nil, map[string]any{"bundle": bundle})
	if err != nil {
		return nil, err
	}
	view, err := clientView(out)
	if err != nil {
		return nil, err
	}
	net, ok := view["net"].(map[string]any)
	if !ok {
		return nil, errors.New("pflow_bundle_net returned no net")
	}
	return net, nil
}

func (c *tutorialCall) question(run tutorialLesson, review bool) tutorialQuestion {
	if review {
		return run.review
	}
	return run.ask
}

// lessonOut is a lesson as a learner meets it: everything but the answer.
func (c *tutorialCall) lessonOut(l ontology.Lesson, run tutorialLesson, review bool) (map[string]any, map[string]any, error) {
	q := c.question(run, review)
	out := map[string]any{
		"lesson": l.ID, "title": l.Label, "payoff": l.Payoff, "review": review,
		"teaches":         map[string]any{"iri": l.Teaches.IRI, "label": l.Teaches.Label},
		"book_chapter":    l.Chapter,
		"setup":           []string{run.setup.at(c.depth)},
		"simplifications": []string{run.simplify},
	}
	question := map[string]any{"id": l.ID, "kind": "choice", "text": q.text, "choices": q.choices}
	if tutorial.Free(l) {
		question["kind"] = "free"
		delete(question, "choices")
		out["question"] = question
		return out, nil, nil
	}
	if review {
		question["id"] = l.ID + ".review"
	}
	out["question"] = question
	m, err := modelOf(l, run, q)
	if err != nil {
		return nil, nil, err
	}
	described := map[string]any{"cid": m.cid, "net": m.net}
	if m.cid == l.CID {
		// A catalog net opens by its CID; a changed one is only in this answer.
		described["open"] = "https://pflow.xyz/?cid=" + m.cid
	}
	out["net"] = described
	if m.bundle != nil {
		out["bundle"] = m.bundle // the parts and the links; net is what they flatten to
	}
	return out, m.net, nil
}

func (c *tutorialCall) lesson() (any, error) {
	l, run, review, err := c.pick()
	if err != nil {
		return nil, err
	}
	out, net, err := c.lessonOut(l, run, review)
	if err != nil {
		return nil, err
	}
	more := map[string]any{"lesson": out}
	// Showing a net replaces what is on the person's canvas (the page keeps it),
	// so only an explicit page delivery does it, never auto.
	if c.deliver == "page" {
		if net == nil {
			more["page"] = map[string]any{"sent": false, "note": "this lesson has no net to show: the person's own system is next"}
		} else {
			page, err := mcpShow(c.s, c.r, c.withTab(map[string]any{"view": "canvas", "net": net, "note": l.Label}))
			if err != nil {
				return nil, err
			}
			more["page"] = page
		}
	}
	return c.envelope(c.at, more)
}

// clientView is a tool's answer as a client reads it.
func clientView(v any) (map[string]any, error) {
	text, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	return out, json.Unmarshal(text, &out)
}

// tutorialAnswer runs the lesson's engine call and reads the answer from its
// result. An engine that answers what the lesson was not written for is an
// error: the words around it would be wrong.
func tutorialAnswer(s *Server, r *http.Request, l ontology.Lesson, run tutorialLesson, q tutorialQuestion) (right tutorialChoice, facts map[string]string, engine map[string]any, err error) {
	m, err := modelOf(l, run, q)
	if err != nil {
		return right, nil, nil, err
	}
	ask := func(tool string, extra map[string]any) (map[string]any, map[string]any, error) {
		args := m.args()
		for k, v := range extra {
			args[k] = v
		}
		out, err := tutorialEngines[tool](s, r, args)
		if err != nil {
			return nil, nil, err
		}
		result, err := clientView(out)
		return args, result, err
	}
	args, result, err := ask(run.tool, q.args)
	if err != nil {
		return right, nil, nil, err
	}
	engine = map[string]any{"tool": run.tool, "args": args, "engine_version": "go-pflow " + goPflowPinned, "result": result}
	if run.tool == "pflow_simulate" {
		// go-pflow's ODE adds up the transitions in map order, so the last bits differ from run to run.
		engine["note"] = "A continuous run repeats to about 12 digits, not to the last bit. This lesson reads its peaks to one decimal."
	}
	var second map[string]any
	if q.second != nil {
		tool := q.second.tool
		if tool == "" {
			tool = run.tool
		}
		extra, err := q.second.args(result)
		if err != nil {
			return right, nil, nil, fmt.Errorf("lesson %s: %v", l.ID, err)
		}
		var secondArgs map[string]any
		if secondArgs, second, err = ask(tool, extra); err != nil {
			return right, nil, nil, err
		}
		engine[q.second.as] = map[string]any{"tool": tool, "args": secondArgs, "result": second}
	}
	value, facts, err := q.read(result, second)
	if err != nil {
		return right, nil, nil, fmt.Errorf("lesson %s: %v", l.ID, err)
	}
	for _, choice := range q.choices {
		if choice.value == value && value == q.expect {
			return choice, facts, engine, nil
		}
	}
	return right, nil, nil, fmt.Errorf("lesson %s: the engine answers %q, which this lesson was not written for; the other lessons are not affected", l.ID, value)
}

func fillFacts(text string, facts map[string]string) string {
	for k, v := range facts {
		text = strings.ReplaceAll(text, "{"+k+"}", v)
	}
	return text
}

// wordFor names the idea in passing, which is the next rung's term. Its
// definition is written with formulas, so it is quoted only at the math depth.
func wordFor(l ontology.Lesson, depth string) string {
	name := strings.ToLower(l.Teaches.Label)
	if l.Teaches.Label == strings.ToUpper(l.Teaches.Label) {
		name = l.Teaches.Label // an abbreviation, such as SSA
	}
	switch depth {
	case "math":
		first, _, _ := strings.Cut(l.Teaches.Definition, ". ")
		return fmt.Sprintf("%s: %s.", l.Teaches.Label, strings.TrimSuffix(first, "."))
	case "model":
		return fmt.Sprintf("The word for it is %s.", name)
	}
	return fmt.Sprintf("People who work with these models call it: %s.", name)
}

func (c *tutorialCall) predict() (any, error) {
	l, run, review, err := c.pick()
	if err != nil {
		return nil, err
	}
	q := c.question(run, review)
	said, _ := c.in["prediction"].(string)
	said = strings.TrimSpace(said)

	if tutorial.Free(l) {
		if said == "" || len(said) > maxTabNoteBytes {
			return nil, fmt.Errorf("tutorial.prediction: the person's own words, up to %d bytes: %s", maxTabNoteBytes, q.text)
		}
		return c.taught(l, run, q)
	}
	ids := make([]string, len(q.choices))
	i := -1
	for j, choice := range q.choices {
		ids[j] = choice.ID
		if strings.EqualFold(choice.ID, said) {
			i = j
		}
	}
	if i < 0 {
		return nil, fmt.Errorf("tutorial.prediction: one of %s, the choices of this question: %s", strings.Join(ids, ", "), q.text)
	}
	right, facts, engine, err := tutorialAnswer(c.s, c.r, l, run, q)
	if err != nil {
		return nil, err
	}
	hit := right.ID == q.choices[i].ID
	outcome := tutorial.Miss
	if hit {
		outcome = tutorial.Hit
	}
	at, fired := c.at, []string{}
	switch {
	case !review:
		at, fired, err = c.syllabus.Fire(c.at, "learn."+l.ID+"."+outcome)
	case hit:
		at, fired, err = c.syllabus.Fire(c.at, "review."+l.ID)
	}
	if err != nil {
		return nil, err
	}

	opening := fmt.Sprintf("The guess was: %s. The engine agrees.", q.choices[i].Text)
	if !hit {
		opening = fmt.Sprintf("The guess was: %s. The engine says: %s. That gap is the interesting part.", q.choices[i].Text, right.Text)
	}
	// The steps are what pflow_tour takes in a call, so they are typed as one.
	reveal := map[string]any{"say": fillFacts(q.reveal.at(c.depth), facts)}
	if c.depth != "outcome" { // at the outcome level a page has no canvas to point at
		targets := make([]any, len(q.targets))
		for i, target := range q.targets {
			targets[i] = target
		}
		reveal["type"], reveal["targets"] = "highlight", targets
	}
	steps := []any{
		map[string]any{"say": opening},
		reveal,
		map[string]any{"say": wordFor(l, c.depth)},
	}
	lesson, _, err := c.lessonOut(l, run, review)
	if err != nil {
		return nil, err
	}
	more := map[string]any{
		"lesson": lesson, "engine": engine, "outcome": outcome, "fired": fired,
		"prediction": q.choices[i], "answer": right,
		"tour": c.deliverTour(l.Label, steps),
	}
	if !hit {
		more["note"] = fmt.Sprintf("A miss is not a mark against anyone. \"%s\" is now offered for review: op lesson on %s asks another question about the same system.", l.Label, l.ID)
		if review {
			more["note"] = fmt.Sprintf("\"%s\" stays open for review, and can be tried again at any time.", l.Label)
		}
	}
	return c.envelope(at, more)
}

// taught records a lesson nothing can check: the person's own system.
func (c *tutorialCall) taught(l ontology.Lesson, run tutorialLesson, q tutorialQuestion) (any, error) {
	at, fired, err := c.syllabus.Fire(c.at, "learn."+l.ID+"."+tutorial.Taught)
	if err != nil {
		return nil, err
	}
	lesson, _, err := c.lessonOut(l, run, false)
	if err != nil {
		return nil, err
	}
	calls := []any{}
	for _, tool := range l.Tools {
		why := map[string]string{
			"pflow_edit":   "builds the model from a list of edits, in the person's own names",
			"pflow_verify": "the verdict on that model: deadlock-free, conserves and bounded are good first questions",
		}[tool]
		calls = append(calls, map[string]any{"tool": tool, "does": why})
	}
	return c.envelope(at, map[string]any{
		"lesson": lesson, "outcome": tutorial.Taught, "fired": fired,
		"note":       "Recorded as taught, not as a hit or a miss: no engine checked these words. Anything said about them is the assistant's judgment until a model of the system has its own verdict.",
		"next_calls": calls,
		"tour":       c.deliverTour(l.Label, []any{map[string]any{"say": q.reveal.at(c.depth)}}),
	})
}

func (c *tutorialCall) withTab(args map[string]any) map[string]any {
	if tab, ok := c.in["tab"].(string); ok && tab != "" {
		args["tab"] = tab
	}
	return args
}

// deliverTour is the reveal as a tour: always in the answer, and pushed to the
// person's linked page when the call may do that and one is there. auto never
// asks for a sign-in; tabCaller is what says whether this caller has a page.
func (c *tutorialCall) deliverTour(title string, steps []any) map[string]any {
	tour := map[string]any{"title": title, "steps": steps, "delivered": "inline"}
	if c.deliver == "inline" || c.s == nil || c.s.tabs == nil {
		return tour
	}
	owner, _, err := tabCaller(c.s, c.r)
	if err != nil {
		if c.deliver == "page" {
			tour["page"] = map[string]any{"sent": false, "note": err.Error()}
		}
		return tour
	}
	if c.deliver == "auto" && !c.s.tabs.live(owner) {
		return tour
	}
	push := func(steps []any) map[string]any {
		// the first line only speaks, so it also sets the depth: no step is without words
		first := map[string]any{"type": "level", "level": c.depth, "say": steps[0].(map[string]any)["say"]}
		leveled := append([]any{first}, steps[1:]...)
		out, err := mcpTour(c.s, c.r, c.withTab(map[string]any{"title": title, "steps": leveled}))
		if err != nil {
			return map[string]any{"sent": false, "note": err.Error()}
		}
		page, _ := out.(map[string]any)
		return page
	}
	page := push(steps)
	if res, _ := page["result"].(map[string]any); res != nil && res["ok"] == false {
		// The lesson's net is not on that canvas, so nothing there can be
		// highlighted: the page still gets the words.
		words := []any{}
		for _, st := range steps {
			words = append(words, map[string]any{"say": st.(map[string]any)["say"]})
		}
		page = push(words)
	}
	res, _ := page["result"].(map[string]any)
	if page["sent"] == true && res != nil && res["ok"] != false {
		tour["delivered"] = "page"
	}
	tour["page"] = page
	return tour
}

func tutorialArg() map[string]any {
	paths := "the learning path (default A)"
	if st, err := loadTutorial(); err == nil {
		paths = "the learning path, by letter: " + st.titles() + ". Left out, it is the path the progress was made on, or A"
	}
	rungs := make([]string, len(wordRungs))
	for i, w := range wordRungs {
		rungs[i] = w.id
	}
	return map[string]any{
		"type":        "object",
		"description": "The tutorial, given alone (without steps, title, action or tab). It needs no sign-in and no linked page: every answer comes back as data.",
		"properties": map[string]any{
			"op":         map[string]any{"type": "string", "enum": tutorialOps, "description": "place: four short questions, or with answers a starting point. menu (the default): the lessons that can come next. lesson: one lesson's question, without its answer. predict: the person's guess, then the engine's answer and the reveal."},
			"answers":    map[string]any{"type": []any{"object", "string"}, "description": "op place: {goal, depth, code, ai}, each the id of one of the answers place lists; or the text after #place= in a pflow.xyz link"},
			"path":       map[string]any{"type": "string", "description": paths},
			"progress":   map[string]any{"type": "object", "description": "the progress object from the last answer, {syllabus, learned, shaky}; left out, nothing is learned yet. It holds lesson ids only, and nothing is stored on the server.", "properties": map[string]any{"syllabus": map[string]any{"type": "string"}, "learned": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}, "shaky": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}},
			"lesson":     map[string]any{"type": "string", "description": "ops lesson and predict: a lesson id from menu"},
			"prediction": map[string]any{"type": "string", "description": "op predict: the id of the choice the person made, or their own words for a free question"},
			"depth":      map[string]any{"type": "string", "enum": shellLevels, "description": "how much of the inside the lines show (default outcome). It changes the words, never the result."},
			"words":      map[string]any{"type": "string", "enum": rungs, "description": "the vocabulary the teacher packet names (default plain)"},
			"deliver":    map[string]any{"type": "string", "enum": tutorialDeliver, "description": "auto (the default) returns data, and also plays the reveal in the person's linked page when this connection has one; inline returns data only; page needs a linked page and the pflow:tabs scope, and shows the lesson's net there too"},
			"tab":        tabArg,
		},
	}
}

const tutorialAbout = "With `tutorial`, a short course in what pflow can say about a system, needing no sign-in and no page: each lesson is one small model and one question, " +
	"the person guesses, and only then does the engine answer (op predict is the only call that returns a reveal). The lessons that can come next are the enabled transitions of a Petri net, " +
	"and progress is a marking of it with a content ID, carried by the caller. "

// tutorialTool is pflow_tour on a server with tab push off: the tutorial, which
// never needed a page, and nothing else.
func tutorialTool() mcpTool {
	return mcpTool{
		Name:        "pflow_tour",
		Description: strings.TrimSpace(tutorialAbout),
		InputSchema: obj(map[string]any{"tutorial": tutorialArg()}, "tutorial"),
		run:         mcpTour,
	}
}

// ---- prompts ----

// learnPrompt is the one MCP prompt: clients that list prompts show it as a
// menu entry, and the person picks it.
var learnPrompt = map[string]any{
	"name":        "learn-pflow",
	"title":       "Teach me pflow",
	"description": "A short course in what pflow can tell you about a system, starting from nothing: you guess, an engine answers. No account needed.",
}

func mcpPrompt(name string) (map[string]any, *rpcError) {
	if name != learnPrompt["name"] {
		return nil, &rpcError{-32602, fmt.Sprintf("unknown prompt %.60q; prompts/list gives the prompts this server has", name)}
	}
	text := "Teach me what pflow can tell me about a system, starting from nothing. " +
		"Use pflow_tour with its tutorial argument: op \"place\" first, and ask me its questions one at a time; then op \"lesson\" for one lesson, " +
		"let me guess before you call op \"predict\", and carry the progress each answer returns into the next call. " +
		"Follow the teacher packet in each answer, and tell me which words are the engine's and which are yours."
	return map[string]any{
		"description": learnPrompt["description"],
		"messages":    []any{map[string]any{"role": "user", "content": map[string]any{"type": "text", "text": text}}},
	}, nil
}
