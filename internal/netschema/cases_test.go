package netschema

import (
	"encoding/json"
	"os"
	"testing"
)

// Case is one shared vector: a document and the verdicts of the schema and of
// the editor's validator (public/petri-validate_schema_test.ts replays the
// editor's half). Engines that vendor the schema replay the file too.
type Case struct {
	Name   string          `json:"name"`
	Schema bool            `json:"schema"`
	Editor bool            `json:"editor"`
	Why    string          `json:"why"`
	Doc    json.RawMessage `json:"doc"`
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
