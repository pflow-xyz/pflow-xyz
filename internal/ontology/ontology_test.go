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
	if len(c.Parts) != 13 || len(c.Lessons) != 19 || len(c.Levels) != 5 || len(c.Paths) != 5 {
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
