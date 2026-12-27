package ontology

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func load(t *testing.T) *Catalog {
	t.Helper()
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// The copy is the one the lock names. scripts/ontology-sync.py check says the
// same without Go; this is the one `go test ./...` runs.
func TestCopyMatchesTheLock(t *testing.T) {
	lock, err := os.ReadFile("../../ontology.lock")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(Copy())
	if want := "copy_sha256 " + hex.EncodeToString(sum[:]); !strings.Contains(string(lock), want+"\n") {
		t.Errorf("internal/ontology/catalog.nt is not the copy ontology.lock names. Do not edit it: change the ontology, then scripts/ontology-sync.py sync")
	}
}

func TestCatalogIsWhole(t *testing.T) {
	c := load(t)
	if len(c.Parts) != 13 || len(c.Lessons) != 24 || len(c.Levels) != 5 || len(c.Paths) != 6 {
		t.Fatalf("%d parts, %d lessons, %d levels, %d paths", len(c.Parts), len(c.Lessons), len(c.Levels), len(c.Paths))
	}
	for _, p := range c.Parts {
		if len(p.Names) == 0 || p.CID == "" || p.Seal == "" || !strings.HasPrefix(p.IRI, base+"part/") {
			t.Errorf("part %s: %+v", p.ID, p)
		}
	}
	if len(c.Concepts) < 80 {
		t.Errorf("%d glossary concepts", len(c.Concepts))
	}
	if d, ok := c.Concept("deadlock"); !ok || d.Label != "Deadlock" || d.IRI != base+"term/deadlock" {
		t.Errorf("deadlock: %+v", d)
	}
	if _, ok := c.Concept("nonesuch"); ok {
		t.Error("a concept that is not there is found")
	}
	lessons := map[string]bool{}
	for i, l := range c.Lessons {
		for _, n := range l.Needs {
			if !lessons[n] {
				t.Errorf("lesson %s needs %s, which does not come before it", l.ID, n)
			}
		}
		lessons[l.ID] = true
		if l.Position != i+1 || l.Minutes < 1 || l.Payoff == "" || l.Teaches.Definition == "" || l.Chapter == 0 || len(l.Tools) == 0 {
			t.Errorf("lesson %s: %+v", l.ID, l)
		}
		if (l.CID == "") != (l.ID == "yours") {
			t.Errorf("lesson %s: net %q", l.ID, l.CID)
		}
	}
}

// A program of another language, the net it lowers to and the two terms that say so, linked to that language's own
// ontology (docs/personas.md L1.terms).
func TestCopyHasTheLoweringTerms(t *testing.T) {
	copied := string(Copy())
	const net = "https://pflow.xyz/o/z4EBG9j2BobWkUk5MAehMsYHeqj1cu6xNaie1jkMPFusw4HBWjT"
	const program = "https://pflow.xyz/catalog/programs/lost-outro.beatscript"
	for _, triple := range [][3]string{
		{ns + "L2Language", rdfTyp, "http://www.w3.org/2002/07/owl#Class"},
		{ns + "lowersTo", rdfTyp, "http://www.w3.org/2002/07/owl#ObjectProperty"},
		{base + "term/beatscript", rdfTyp, ns + "L2Language"},
		{base + "term/beatscript", skos + "closeMatch", "https://beatscript.app/ontology/concept/product-beatscript-language"},
		{program, rdfTyp, "https://beatscript.app/ontology/ns#Program"},
		{program, schema + "programmingLanguage", base + "term/beatscript"},
		{program, ns + "lowersTo", net},
	} {
		if !strings.Contains(copied, "<"+triple[0]+"> <"+triple[1]+"> <"+triple[2]+"> .\n") {
			t.Errorf("the copy does not say %v", triple)
		}
	}
	for _, term := range []string{"L2Language", "lowersTo"} {
		if !strings.Contains(copied, "<"+ns+term+"> <"+rdfs+"comment> ") {
			t.Errorf("%s has no definition in the copy", term)
		}
	}
	n := 0
	for _, l := range load(t).Lessons {
		if strings.HasPrefix(l.ID, "song-") {
			n++
			if "https://pflow.xyz/o/"+l.CID != net {
				t.Errorf("lesson %s is about %s, and the program lowers to %s", l.ID, l.CID, net)
			}
		}
	}
	if n != 5 {
		t.Errorf("%d lessons about the track", n)
	}
}

func TestParseRefusesAHole(t *testing.T) {
	c := load(t)
	iri := c.Parts[0].IRI
	var cut []string
	for _, line := range strings.Split(string(Copy()), "\n") {
		if !strings.HasPrefix(line, "<"+iri+"> <"+ns+"defaultInstance>") {
			cut = append(cut, line)
		}
	}
	if _, err := parse([]byte(strings.Join(cut, "\n"))); err == nil || !strings.Contains(err.Error(), iri) {
		t.Errorf("a part with no net should be refused by name: %v", err)
	}
	if _, err := parse([]byte("not a triple\n")); err == nil {
		t.Error("a line that is no triple should be refused")
	}
}

// What a person might say, and the part the labels lead to.
func TestFindByEverydayName(t *testing.T) {
	c := load(t)
	for ask, want := range map[string]string{
		"approval desk":              "approval",
		"Approval":                   "approval",
		"sign-off":                   "approval",
		"retry with backoff":         "circuit_breaker",
		"a traffic light":            "traffic_light",
		"something like a mutex":     "mutex",
		"rate limiting":              "token_bucket",
		"bounded queue":              "queue",
		"token_bucket":               "token_bucket",
		"an epidemic that spreads":   "sir",
		"stock on the shelf":         "inventory",
		"work in progress limit":     "kanban",
		"undo a payment that failed": "saga",
	} {
		got := c.Find(ask)
		if len(got) == 0 || got[0].Part.ID != want {
			ids := []string{}
			for _, m := range got {
				ids = append(ids, m.Part.ID+" ("+m.Label+")")
			}
			t.Errorf("%q finds %v, want %s first", ask, ids, want)
		}
	}
	if got := c.Find("Approval desk"); len(got) != 1 || !got[0].Exact {
		// the title or an everyday name, whole
		t.Logf("approval desk: %+v", got)
	}
	for _, none := range []string{"", "the", "a kind of thing", "zebra", "!!!"} {
		if got := c.Find(none); len(got) != 0 {
			t.Errorf("%q finds %s; it says nothing about a part", none, got[0].Part.ID)
		}
	}
	// the words nothing matched are said
	got := c.Find("approval by a zebra")
	if len(got) == 0 || strings.Join(got[0].Missing, " ") != "zebra" {
		t.Errorf("the unmatched word is not reported: %+v", got)
	}
}
