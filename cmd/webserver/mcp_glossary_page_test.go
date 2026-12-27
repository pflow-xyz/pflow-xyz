package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/pflow-xyz/pflow-xyz/internal/ontology"
)

// The page's results name the same terms the tools' answers do, and link them
// to the same pages (docs/roadmap-rubric.md item 2.2). There is one table: the
// Go one in mcp_glossary.go. public/petri-terms.js is written from it, with the
// labels and IRIs of the ontology's locked copy:
//
//	go test ./cmd/webserver -run TestPageTermsAreCurrent
//	PFLOW_UPDATE_TERMS=1 go test ./cmd/webserver -run TestPageTermsAreCurrent   (make terms)
//
// The first fails when the file is stale, the second rewrites it.
const pageTermsFile = "../../public/petri-terms.js"

// pageTerms is petri-terms.js. A slug the locked ontology does not have is an
// error, never a link to nowhere.
func pageTerms(kinds map[string]string, fields map[string][]fieldTerm) ([]byte, error) {
	c, err := ontology.Load()
	if err != nil {
		return nil, err
	}
	terms := map[string]any{}
	use := func(where, slug string) error {
		t, ok := c.Concept(slug)
		if !ok || t.Label == "" || t.IRI != "https://ontology.pflow.xyz/term/"+slug {
			return fmt.Errorf("%s: the ontology's copy has no concept %q", where, slug)
		}
		terms[slug] = map[string]string{"label": t.Label, "iri": t.IRI}
		return nil
	}
	ofKind := map[string]string{}
	for kind, slug := range kinds {
		if slug == "" {
			continue
		}
		if err := use(kind, slug); err != nil {
			return nil, err
		}
		ofKind[kind] = slug
	}
	ofField := map[string]map[string]string{}
	for tool, list := range fields {
		ofField[tool] = map[string]string{}
		for _, f := range list {
			if err := use(tool+"."+f.field, f.term); err != nil {
				return nil, err
			}
			if ofField[tool][f.field] == "" { // a field about several terms links the first
				ofField[tool][f.field] = f.term
			}
		}
	}
	var buf bytes.Buffer
	buf.WriteString("// Generated from cmd/webserver/mcp_glossary.go and the locked ontology by `make terms`: do not edit by hand.\n" +
		"// The terms a result uses, with the page that explains each (petri-term-links.js draws the links).\n")
	for _, v := range []struct {
		name, about string
		value       any
	}{
		{"TERMS", "term -> its label and its page", terms},
		{"KIND_TERMS", "a verdict's property kind -> its term", ofKind},
		{"FIELD_TERMS", "tool -> a field of its answer -> its term", ofField},
	} {
		text, err := json.MarshalIndent(v.value, "", "    ") // sorted keys, and <, > and & escaped
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&buf, "\n/** %s */\nexport const %s = %s;\n", v.about, v.name, text)
	}
	return buf.Bytes(), nil
}

func TestPageTermsAreCurrent(t *testing.T) {
	want, err := pageTerms(glossaryKinds, glossaryFields)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("PFLOW_UPDATE_TERMS") == "1" {
		if err := os.WriteFile(pageTermsFile, want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(pageTermsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("public/petri-terms.js is stale: run `make terms`")
	}
}

func TestPageTermsRefuseATermTheOntologyLacks(t *testing.T) {
	if _, err := pageTerms(map[string]string{"stuck": "no-such-term"}, nil); err == nil {
		t.Error("a property kind may name a term the ontology does not have")
	}
	if _, err := pageTerms(nil, map[string][]fieldTerm{"pflow_fire": {{"marking", "no-such-term"}}}); err == nil {
		t.Error("a field may name a term the ontology does not have")
	}
}
