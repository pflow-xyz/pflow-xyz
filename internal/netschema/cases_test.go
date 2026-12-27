package netschema

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/pflow-xyz/go-pflow/parser"
)

// Case is one shared vector: a document and the verdicts of the schema and of
// the editor's validator (public/petri-validate_schema_test.ts replays the
// editor's half). Fires, when present, is a firing sequence from the initial
// marking, replayed by every engine. Engines that vendor the schema replay the file too.
type Case struct {
	Name   string          `json:"name"`
	Schema bool            `json:"schema"`
	Editor bool            `json:"editor"`
	Why    string          `json:"why"`
	Fires  []Firing        `json:"fires"`
	Doc    json.RawMessage `json:"doc"`
}

// Firing is one step: the transition, and every place's tokens per colour after
// it, or a null marking where the transition is not enabled.
type Firing struct {
	Transition string           `json:"transition"`
	Marking    map[string][]int `json:"marking"`
}

func loadCases(t *testing.T) []Case {
	t.Helper()
	raw, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []Case `json:"cases"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) == 0 {
		t.Fatal("no cases")
	}
	return f.Cases
}

func TestSchemaVerdicts(t *testing.T) {
	s := compile(t)
	names := map[string]bool{}
	for _, c := range loadCases(t) {
		if names[c.Name] {
			t.Errorf("case %q is listed twice", c.Name)
		}
		names[c.Name] = true
		if c.Schema != c.Editor && c.Why == "" {
			t.Errorf("%s: the schema and the editor disagree, and no why says which is right", c.Name)
		}
		var doc any
		if err := json.Unmarshal(c.Doc, &doc); err != nil {
			t.Fatalf("%s: %v", c.Name, err)
		}
		err := s.Validate(doc)
		if got := err == nil; got != c.Schema {
			t.Errorf("%s: schema says valid=%v, the vector says %v (%v)", c.Name, got, c.Schema, err)
		}
	}
}

// TestFiringVectors replays the firing vectors through go-pflow's firing rule
// (metamodel). deno replays them through public/petri-sim.js, and go-pflow and
// pflow-rs, which vendor the file, through their own engines.
func TestFiringVectors(t *testing.T) {
	fired := 0
	for _, c := range loadCases(t) {
		if c.Fires == nil {
			continue
		}
		m, colors, err := parser.ModelFromJSON(c.Doc)
		if err != nil {
			t.Errorf("%s: %v", c.Name, err)
			continue
		}
		mk := m.InitialMarking()
		for i, f := range c.Fires {
			fired++
			if got := m.Enabled(f.Transition, mk); got != (f.Marking != nil) {
				t.Errorf("%s: step %d: enabled = %v, the vector says %v", c.Name, i, got, !got)
				break
			}
			if f.Marking == nil {
				continue
			}
			mk = m.Fire(f.Transition, mk)
			seen := 0
			for place, tokens := range f.Marking {
				ids := []string{place}
				if colors != nil {
					ids = colors.Expanded[place]
				}
				for k, n := range tokens {
					// A colour copy no arc touches is dropped from the model.
					got, kept := mk[ids[k]]
					if !kept {
						continue
					}
					seen++
					if got != n {
						t.Errorf("%s: step %d: %s holds %d, the vector says %d", c.Name, i, ids[k], got, n)
					}
				}
			}
			if seen != len(mk) {
				t.Errorf("%s: step %d: the vector names %d of the model's %d places", c.Name, i, seen, len(mk))
			}
		}
	}
	if fired == 0 {
		t.Fatal("no firing vectors")
	}
}
