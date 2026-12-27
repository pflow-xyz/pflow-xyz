package plain

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const root = "../../"

func table(t *testing.T) *Table {
	t.Helper()
	raw, err := os.ReadFile(root + "public/plain-answers.json")
	if err != nil {
		t.Fatal(err)
	}
	tab, err := Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	return tab
}

type sharedCase struct {
	Name       string          `json:"name"`
	Net        string          `json:"net"`
	Goal       string          `json:"goal"`
	States     int             `json:"states"`
	Vocabulary json.RawMessage `json:"vocabulary"`
	Verdict    *Verdict        `json:"verdict"`
	Totals     *struct {
		Laws      []Law `json:"laws"`
		Truncated bool  `json:"truncated"`
	} `json:"totals"`
	Search *Search `json:"search"`
	Text   *string `json:"text"`
}

func say(t *testing.T, tab *Table, nets map[string]json.RawMessage, c sharedCase) *string {
	t.Helper()
	net := []byte(nets[c.Net])
	var file string
	if json.Unmarshal(net, &file) == nil {
		var err error
		if net, err = os.ReadFile(filepath.Join(root, file)); err != nil {
			t.Fatal(err)
		}
	}
	var vocab *Vocabulary
	if c.Vocabulary != nil {
		var v any
		if err := json.Unmarshal(c.Vocabulary, &v); err != nil {
			t.Fatal(err)
		}
		var err error
		if vocab, err = ReadVocabulary(v); err != nil {
			t.Fatal(err)
		}
	}
	words, err := tab.WordsOf(net, vocab)
	if err != nil {
		t.Fatal(err)
	}
	ask := Ask{Words: words, States: c.States, Goal: c.Goal}
	var a *Answer
	switch {
	case c.Verdict != nil:
		a = tab.Verdict(c.Verdict, ask)
	case c.Totals != nil:
		a = tab.Totals(c.Totals.Laws, c.Totals.Truncated, ask)
	case c.Search != nil:
		a = tab.Searched(*c.Search, ask)
	}
	if a == nil {
		return nil
	}
	s := tab.Text(a)
	return &s
}

// The site and the tools say the same thing: public/petri-plain_test.ts reads
// the same file. PFLOW_UPDATE_PLAIN=1 rewrites the texts.
func TestSharedCases(t *testing.T) {
	const file = root + "testdata/plain-cases.json"
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Nets  map[string]json.RawMessage `json:"nets"`
		Cases []json.RawMessage          `json:"cases"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	tab := table(t)
	asked := map[string]bool{}
	updated := raw
	for _, rc := range doc.Cases {
		var c sharedCase
		if err := json.Unmarshal(rc, &c); err != nil {
			t.Fatal(err)
		}
		got := say(t, tab, doc.Nets, c)
		if c.Verdict != nil {
			kind := c.Verdict.Property.Kind
			if c.Verdict.Property.Bound > 0 && kind == "bounded" {
				kind = "bounded.limit"
			}
			asked[kind+" "+c.Verdict.Status] = true
		}
		enc := func(s *string) []byte {
			var b bytes.Buffer
			e := json.NewEncoder(&b)
			e.SetEscapeHTML(false)
			if err := e.Encode(s); err != nil {
				t.Fatal(err)
			}
			return bytes.TrimSpace(b.Bytes())
		}
		if string(enc(got)) == string(enc(c.Text)) {
			continue
		}
		if os.Getenv("PFLOW_UPDATE_PLAIN") == "" {
			t.Errorf("%s:\n got %s\nwant %s", c.Name, enc(got), enc(c.Text))
			continue
		}
		at := bytes.LastIndex(rc, []byte(`"text": `))
		line := append(append(bytes.Clone(rc[:at]), []byte(`"text": `)...), append(enc(got), '}')...)
		updated = bytes.Replace(updated, rc, line, 1)
	}
	if !bytes.Equal(updated, raw) {
		if err := os.WriteFile(file, updated, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for kind := range tab.Kinds {
		for _, status := range []string{"proved", "refuted", "unknown"} {
			if kind != "totals" && !asked[kind+" "+status] {
				t.Errorf("no shared case for %s %s", kind, status)
			}
		}
	}
}

func TestLoadRefusesAnotherTable(t *testing.T) {
	for _, raw := range []string{`{}`, `{"version":2}`, `not json`} {
		if _, err := Load([]byte(raw)); err == nil {
			t.Errorf("%s was read as a table", raw)
		}
	}
}

func TestVocabularyThatCannotBeRead(t *testing.T) {
	for _, raw := range []string{`[]`, `"a"`, `{"places": []}`, `{"places": {"a": 1}}`, `{"transitions": {"a": ["b", 2]}}`} {
		var v any
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadVocabulary(v); err == nil {
			t.Errorf("%s was read as a vocabulary", raw)
		}
	}
}
