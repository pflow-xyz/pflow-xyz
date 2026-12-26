package tutorial

import (
	"encoding/json"
	"fmt"
	"strings"
)

// The placement table is public/placement.json, the one the page reads
// (public/petri-place.js place()). This is the same sum over the same weights;
// place_test.go holds the two to each other over every combination of answers.

// Answer is one answer to a placement question.
type Answer struct {
	ID        string         `json:"id"`
	Text      string         `json:"text"`
	Because   string         `json:"because"`
	Level     string         `json:"level"`
	Toolchain string         `json:"toolchain"`
	Assistant bool           `json:"assistant"`
	Weights   map[string]int `json:"weights"`
}

// Question is one of the four placement questions.
type Question struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Default string   `json:"default"`
	Answers []Answer `json:"answers"`
}

func (q Question) answer(id string) (Answer, bool) {
	for _, a := range q.Answers {
		if a.ID == id {
			return a, true
		}
	}
	return Answer{}, false
}

// Persona is one starting point.
type Persona struct {
	Name    string `json:"name"`
	Entry   string `json:"entry"`
	Path    string `json:"path"`
	Words   string `json:"words"`
	Level   string `json:"level"` // the depth it opens at when the person named none
	Example string `json:"example"`
	Note    string `json:"note"`
}

// Table is the placement table.
type Table struct {
	Version   int                `json:"version"`
	Questions []Question         `json:"questions"`
	Tie       string             `json:"tie"`
	Personas  map[string]Persona `json:"personas"`
	Paths     map[string]string  `json:"paths"`
	Levels    map[string]string  `json:"levels"`
}

// Placement is where some answers put a person.
type Placement struct {
	Answers   map[string]string `json:"answers"`
	Given     []string          `json:"given"`
	Persona   string            `json:"persona"`
	Name      string            `json:"name"`
	Entry     string            `json:"entry"`
	Start     []string          `json:"start"`
	Path      string            `json:"path"`
	PathTitle string            `json:"path_title"`
	Depth     string            `json:"depth"`
	Words     string            `json:"words"`
	Toolchain string            `json:"toolchain,omitempty"`
	Example   string            `json:"example,omitempty"`
	Note      string            `json:"note,omitempty"`
	Reasons   []string          `json:"reasons"`
}

// ParseTable reads the placement table.
func ParseTable(raw []byte) (*Table, error) {
	var t Table
	if err := json.Unmarshal(raw, &t); err != nil {
		return nil, fmt.Errorf("placement.json: %v", err)
	}
	if t.Version != 1 || len(t.Questions) == 0 || t.Personas[t.Tie].Path == "" {
		return nil, fmt.Errorf("placement.json: not a version 1 table")
	}
	return &t, nil
}

func (t *Table) question(id string) (Question, bool) {
	for _, q := range t.Questions {
		if q.ID == id {
			return q, true
		}
	}
	return Question{}, false
}

// ParseFragment reads answers written as a pflow.xyz link carries them:
// "goal:workflow,depth:built", with or without "#place=".
func (t *Table) ParseFragment(s string) (map[string]string, error) {
	s = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(s), "#"), "place=")
	out := map[string]string{}
	if s == "" {
		return out, nil
	}
	for _, pair := range strings.Split(s, ",") {
		q, a, ok := strings.Cut(pair, ":")
		if !ok {
			return nil, fmt.Errorf("answers: %.60q is not question:answer; a link's fragment reads goal:workflow,depth:built", pair)
		}
		out[strings.TrimSpace(q)] = strings.TrimSpace(a)
	}
	return out, nil
}

// Place is the starting point for some answers; a question left out takes its
// default. An answer the table does not have is refused with those it has.
func (t *Table) Place(given map[string]string) (Placement, error) {
	for id, a := range given {
		q, ok := t.question(id)
		if !ok {
			ids := make([]string, len(t.Questions))
			for i, q := range t.Questions {
				ids[i] = q.ID
			}
			return Placement{}, fmt.Errorf("answers: no question %q; the questions are %s", id, strings.Join(ids, ", "))
		}
		if _, ok := q.answer(a); !ok {
			ids := make([]string, len(q.Answers))
			for i, a := range q.Answers {
				ids[i] = a.ID
			}
			return Placement{}, fmt.Errorf("answers.%s: no answer %q; the answers are %s", id, a, strings.Join(ids, ", "))
		}
	}
	askedDepth := false
	p := Placement{Answers: map[string]string{}, Given: []string{}, Reasons: []string{}, Depth: "outcome", Start: []string{t.Levels["L0"]}}
	score := map[string]int{}
	for _, q := range t.Questions {
		a, said := q.answer(given[q.ID])
		if !said {
			a, _ = q.answer(q.Default)
		}
		p.Answers[q.ID] = a.ID
		if said {
			p.Given = append(p.Given, q.ID)
			// A reason is something the person said, never a default.
			if a.Because != "" {
				p.Reasons = append(p.Reasons, a.Because)
			}
		}
		for persona, w := range a.Weights {
			score[persona] += w
		}
		if a.Level != "" {
			p.Depth, askedDepth = a.Level, said
		}
		if a.Toolchain != "" {
			p.Toolchain = a.Toolchain
		}
		if a.Assistant && t.Levels["L1"] != "" {
			p.Start = append(p.Start, t.Levels["L1"])
		}
	}
	// The highest sum wins; a tie, or no weight at all, goes to the table's tie.
	best, holders := 0, 0
	p.Persona = t.Tie
	for id := range t.Personas {
		switch s := score[id]; {
		case s > best:
			best, holders, p.Persona = s, 1, id
		case s == best && s > 0:
			holders++
		}
	}
	if holders > 1 {
		p.Persona = t.Tie
	}
	who := t.Personas[p.Persona]
	p.Name, p.Entry, p.Path, p.PathTitle = who.Name, who.Entry, who.Path, t.Paths[who.Path]
	p.Words, p.Example, p.Note = who.Words, who.Example, who.Note
	if !askedDepth && who.Level != "" {
		p.Depth = who.Level
	}
	return p, nil
}
