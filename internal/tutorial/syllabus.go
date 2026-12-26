// Package tutorial is the part of the pflow tutorial that is a mechanism: the
// syllabus as a Petri net, a learner's progress as a marking of it, and the
// placement table (docs/ONBOARDING-DESIGN.md sections 5 and 6,
// docs/roadmap-rubric.md item 1.4). Which lesson can come next is the engine's
// enabled set, never a list somebody keeps.
//
// The net is generated from the ontology's lessons (internal/ontology):
//
//	place knows.<lesson>, shaky.<lesson>, reached.<level>   capacity 1
//	learn.<lesson>.hit | .miss      a prediction that matched the engine, or did not
//	learn.<lesson>.taught           a lesson with no net: nothing checks what is said
//	review.<lesson>                 clears shaky after a variant is predicted right
//	reach.<level>                   fires when the level's lessons are known
//
// A prerequisite is a read arc (needed, not used up) and an inhibitor from
// knows.<lesson> lets a lesson happen once.
package tutorial

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/pflow-xyz/go-pflow/parser"
	"github.com/pflow-xyz/go-pflow/petri"
	"github.com/pflow-xyz/go-pflow/reachability"

	"github.com/pflow-xyz/pflow-xyz/internal/ontology"
	"github.com/pflow-xyz/pflow-xyz/internal/seal"
)

// Outcomes of a prediction, the last part of a learn transition's name.
const (
	Hit    = "hit"
	Miss   = "miss"
	Taught = "taught"
)

// Syllabus is one learning path as a net.
type Syllabus struct {
	Path    ontology.Path
	Lessons []ontology.Lesson // by position
	Levels  []ontology.Level  // the levels this path's lessons count toward
	CID     string            // of the net with nothing learned
	doc     map[string]any
}

// Free reports a lesson that nothing checks: it has no net of its own.
func Free(l ontology.Lesson) bool { return l.CID == "" }

func transitionsOf(l ontology.Lesson) []string {
	if Free(l) {
		return []string{"learn." + l.ID + "." + Taught}
	}
	return []string{"learn." + l.ID + "." + Hit, "learn." + l.ID + "." + Miss}
}

// New builds the syllabus of one path from the ontology's lessons.
func New(cat *ontology.Catalog, path string) (*Syllabus, error) {
	s := &Syllabus{}
	for _, p := range cat.Paths {
		if p.ID == path {
			s.Path = p
		}
	}
	if s.Path.ID == "" {
		return nil, fmt.Errorf("the ontology has no path %q", path)
	}
	onPath := map[string]bool{}
	for _, l := range cat.Lessons {
		if contains(l.Paths, path) {
			s.Lessons = append(s.Lessons, l)
			onPath[l.ID] = true
		}
	}
	for _, l := range s.Lessons {
		for _, need := range l.Needs {
			if !onPath[need] {
				return nil, fmt.Errorf("lesson %s needs %s, which is not on path %s", l.ID, need, path)
			}
		}
	}
	for _, lv := range cat.Levels {
		if len(s.LessonsOf(lv.ID)) > 0 {
			s.Levels = append(s.Levels, lv)
		}
	}
	s.build()
	var err error
	if s.CID, err = sealDoc(s.doc); err != nil {
		return nil, err
	}
	return s, nil
}

// LessonsOf is the lessons a level asks for, in path order.
func (s *Syllabus) LessonsOf(level string) []string {
	var out []string
	for _, l := range s.Lessons {
		if contains(l.Levels, level) {
			out = append(out, l.ID)
		}
	}
	return out
}

// Lesson is one lesson of the path, by id.
func (s *Syllabus) Lesson(id string) (ontology.Lesson, bool) {
	for _, l := range s.Lessons {
		if l.ID == id {
			return l, true
		}
	}
	return ontology.Lesson{}, false
}

// IDs is every lesson id, in path order.
func (s *Syllabus) IDs() []string {
	out := make([]string, len(s.Lessons))
	for i, l := range s.Lessons {
		out[i] = l.ID
	}
	return out
}

func (s *Syllabus) build() {
	places, transitions, arcs := map[string]any{}, map[string]any{}, []any{}
	place := func(id string, x, y int) {
		places[id] = map[string]any{"@type": "Place", "initial": []any{0}, "capacity": []any{1}, "x": x, "y": y}
	}
	transition := func(id string, x, y int) {
		transitions[id] = map[string]any{"@type": "Transition", "x": x, "y": y}
	}
	arc := func(source, target string, inhibit bool) {
		arcs = append(arcs, map[string]any{"@type": "Arrow", "source": source, "target": target, "weight": []any{1}, "inhibitTransition": inhibit})
	}
	// An inhibitor drawn out of a transition is the editor's read arc: it needs
	// the token and moves nothing.
	once := func(t, done string) { arc(done, t, true); arc(t, done, false) }
	needs := func(t, known string) { arc(t, known, true) }

	const row = 150
	for i, l := range s.Lessons {
		y := 80 + i*row
		knows, shaky := "knows."+l.ID, "shaky."+l.ID
		place(knows, 420, y)
		for j, t := range transitionsOf(l) {
			transition(t, 220, y+j*60)
			once(t, knows)
			for _, need := range l.Needs {
				needs(t, "knows."+need)
			}
			if strings.HasSuffix(t, "."+Miss) {
				arc(t, shaky, false)
			}
		}
		if !Free(l) {
			place(shaky, 420, y+60)
			transition("review."+l.ID, 580, y+60)
			arc(shaky, "review."+l.ID, false)
		}
	}
	for i, lv := range s.Levels {
		y := 80 + i*row
		transition("reach."+lv.ID, 760, y)
		place("reached."+lv.ID, 920, y)
		once("reach."+lv.ID, "reached."+lv.ID)
		for _, id := range s.LessonsOf(lv.ID) {
			needs("reach."+lv.ID, "knows."+id)
		}
	}
	s.doc = map[string]any{
		"@context": "https://pflow.xyz/schema", "@type": "PetriNet", "@version": "1.1",
		"name": "Syllabus: " + s.Path.Label, "token": []any{"https://pflow.xyz/tokens/black"},
		"places": places, "transitions": transitions, "arcs": arcs,
	}
}

// Progress is what a learner carries from call to call: lesson ids and nothing
// about the person.
type Progress struct {
	Learned []string
	Shaky   []string
}

// Marking is a marking of the syllabus.
type Marking map[string]int

// Net is the syllabus with its initial marking set to m, as a pflow.xyz net.
func (s *Syllabus) Net(m Marking) map[string]any {
	text, err := json.Marshal(s.doc)
	if err != nil {
		panic(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(text, &doc); err != nil {
		panic(err)
	}
	for id, p := range doc["places"].(map[string]any) {
		p.(map[string]any)["initial"] = []any{float64(m[id])}
	}
	return doc
}

// StateCID is the content ID of a marking: the same lessons give the same CID
// in whatever order they were learned, so two people can compare one string.
func (s *Syllabus) StateCID(m Marking) (string, error) { return sealDoc(s.Net(m)) }

func sealDoc(doc map[string]any) (string, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return "", err
	}
	cid, _, err := seal.SealJSONLD(raw)
	return cid, err
}

func (s *Syllabus) petri(m Marking) (*petri.PetriNet, error) {
	raw, err := json.Marshal(s.Net(m))
	if err != nil {
		return nil, err
	}
	return parser.FromJSON(raw)
}

// At is the marking a learner's progress names. Progress the syllabus could
// not have reached is refused with what is missing.
func (s *Syllabus) At(p Progress) (Marking, error) {
	m := Marking{}
	for _, id := range p.Learned {
		if _, ok := s.Lesson(id); !ok {
			return nil, fmt.Errorf("progress.learned: no lesson %q; the lessons are %s", id, strings.Join(s.IDs(), ", "))
		}
		m["knows."+id] = 1
	}
	for _, id := range p.Learned {
		l, _ := s.Lesson(id)
		if miss := s.missing(l, m); len(miss) > 0 {
			return nil, fmt.Errorf("progress.learned has %s without %s, which it builds on: add what is missing, or leave %s out", id, strings.Join(miss, ", "), id)
		}
	}
	for _, id := range p.Shaky {
		l, ok := s.Lesson(id)
		if !ok {
			return nil, fmt.Errorf("progress.shaky: no lesson %q; the lessons are %s", id, strings.Join(s.IDs(), ", "))
		}
		if m["knows."+id] == 0 || Free(l) {
			return nil, fmt.Errorf("progress.shaky: %s is only shaky once it is in learned and its prediction was checked: leave it out of shaky", id)
		}
		m["shaky."+id] = 1
	}
	m, _, err := s.settle(m)
	return m, err
}

// Progress is the marking as the lists a learner carries, in path order.
func (s *Syllabus) Progress(m Marking) Progress {
	p := Progress{Learned: []string{}, Shaky: []string{}}
	for _, l := range s.Lessons {
		if m["knows."+l.ID] > 0 {
			p.Learned = append(p.Learned, l.ID)
		}
		if m["shaky."+l.ID] > 0 {
			p.Shaky = append(p.Shaky, l.ID)
		}
	}
	return p
}

// Shared is the part of some progress that is about lessons on this path: what
// a learner brings along from another one. A lesson's prerequisites are on every
// path the lesson is on (New refuses a path without them), so what is left is
// progress this path could have reached.
func (s *Syllabus) Shared(p Progress) Progress {
	keep := func(ids []string) []string {
		out := []string{}
		for _, id := range ids {
			if _, ok := s.Lesson(id); ok {
				out = append(out, id)
			}
		}
		return out
	}
	return Progress{Learned: keep(p.Learned), Shaky: keep(p.Shaky)}
}

func (s *Syllabus) missing(l ontology.Lesson, m Marking) []string {
	out := []string{}
	for _, need := range l.Needs {
		if m["knows."+need] == 0 {
			out = append(out, need)
		}
	}
	return out
}

// Enabled is every transition the engine says can fire at m, sorted.
func (s *Syllabus) Enabled(m Marking) ([]string, error) {
	net, err := s.petri(m)
	if err != nil {
		return nil, err
	}
	an := reachability.NewAnalyzer(net)
	out := []string{}
	for id := range net.Transitions {
		if ok, _ := an.CanFire([]string{id}); ok {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out, nil
}

// settle fires every reach.<level> the engine enables: a level is in hand as
// soon as its lessons are.
func (s *Syllabus) settle(m Marking) (Marking, []string, error) {
	fired := []string{}
	for range len(s.Levels) + 1 {
		enabled, err := s.Enabled(m)
		if err != nil {
			return nil, nil, err
		}
		next := ""
		for _, t := range enabled {
			if strings.HasPrefix(t, "reach.") {
				next = t
				break
			}
		}
		if next == "" {
			return m, fired, nil
		}
		if m, err = s.fire(m, next); err != nil {
			return nil, nil, err
		}
		fired = append(fired, next)
	}
	return nil, nil, errors.New("the syllabus keeps reaching levels")
}

func (s *Syllabus) fire(m Marking, t string) (Marking, error) {
	net, err := s.petri(m)
	if err != nil {
		return nil, err
	}
	ok, after := reachability.NewAnalyzer(net).CanFire([]string{t})
	if !ok {
		return nil, fmt.Errorf("%s is not enabled", t)
	}
	out := Marking{}
	for id, n := range after {
		if n > 0 {
			out[id] = n
		}
	}
	return out, nil
}

// Fire fires one transition and then any level it completes. It returns the
// new marking and everything that fired, in order.
func (s *Syllabus) Fire(m Marking, t string) (Marking, []string, error) {
	after, err := s.fire(m, t)
	if err != nil {
		return nil, nil, err
	}
	after, reached, err := s.settle(after)
	return after, append([]string{t}, reached...), err
}

// Next splits the lessons not yet learned into those the engine enables and
// those it does not, with what each of the second kind lacks.
type Next struct {
	Open    []ontology.Lesson
	Review  []ontology.Lesson
	Blocked map[string][]string
}

func (s *Syllabus) Next(m Marking) (Next, error) {
	enabled, err := s.Enabled(m)
	if err != nil {
		return Next{}, err
	}
	n := Next{Blocked: map[string][]string{}}
	for _, l := range s.Lessons {
		switch {
		case contains(enabled, "review."+l.ID):
			n.Review = append(n.Review, l)
		case contains(enabled, transitionsOf(l)[0]):
			n.Open = append(n.Open, l)
		case m["knows."+l.ID] == 0:
			n.Blocked[l.ID] = s.missing(l, m)
		}
	}
	return n, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
