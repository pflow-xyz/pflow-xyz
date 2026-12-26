// Package ontology reads the part of the pflow ontology this repo carries: the
// catalog's parts (everyday names, conservation laws, book chapters, the net
// each is at its defaults), the tutorial's lessons and the glossary's names. The file is cut from one
// ontology release by scripts/ontology-sync.py and held to ontology.lock; it is
// never edited here, so the connector cannot say something about a part that
// https://ontology.pflow.xyz does not.
package ontology

import (
	_ "embed"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

const (
	base   = "https://ontology.pflow.xyz/"
	ns     = base + "ns#"
	skos   = "http://www.w3.org/2004/02/skos/core#"
	rdfs   = "http://www.w3.org/2000/01/rdf-schema#"
	schema = "https://schema.org/"
	rdfTyp = "http://www.w3.org/1999/02/22-rdf-syntax-ns#type"
)

//go:embed catalog.nt
var catalogNT []byte

// Copy is the vendored file as it is, for the lock test.
func Copy() []byte { return catalogNT }

// Part is one ready-made part's term.
type Part struct {
	ID       string   // the id pflow_bundle_parts gives it
	IRI      string   // its term
	Title    string   // skos:prefLabel
	Names    []string // skos:altLabel: what a person might call it. Judgment, sorted
	Laws     []string // what it conserves at its defaults; empty when the catalog states no law
	Chapters []int    // the book chapters that work through it; empty when none does
	CID      string   // the net it is at its defaults
	Seal     string   // the sealing contract that CID was computed under
}

// Lesson is one step of a learning path. What it asks and what the engine
// answers are not here: the tutorial holds the first and runs the second.
type Lesson struct {
	ID       string
	IRI      string
	Label    string
	Payoff   string
	Teaches  Concept
	Needs    []string // lesson ids, in path order
	Levels   []string // the adoption levels it counts toward (L0, L1)
	Paths    []string
	Chapter  int
	CID      string // empty for the lesson that runs the person's own net
	Tools    []string
	Position int
	Minutes  int
}

// Concept is a glossary concept.
type Concept struct{ IRI, Label, Definition string }

// Level is an adoption level, in the order of its notation.
type Level struct{ ID, IRI, Label, Definition string }

// Path is a learning path.
type Path struct{ ID, IRI, Label, Description string }

// Catalog is the vendored copy, read.
type Catalog struct {
	Parts   []Part   // by id
	Lessons []Lesson // by position
	Levels  []Level
	Paths   []Path
	// Concepts is every glossary concept, by IRI: its label, and its definition
	// for one a lesson teaches.
	Concepts []Concept
}

// Concept is a glossary concept by the last part of its IRI ("deadlock").
func (c *Catalog) Concept(slug string) (Concept, bool) {
	iri := base + "term/" + slug
	i := sort.Search(len(c.Concepts), func(i int) bool { return c.Concepts[i].IRI >= iri })
	if i < len(c.Concepts) && c.Concepts[i].IRI == iri {
		return c.Concepts[i], true
	}
	return Concept{}, false
}

// Part is the term of one part, by its id.
func (c *Catalog) Part(id string) (Part, bool) {
	for _, p := range c.Parts {
		if p.ID == id {
			return p, true
		}
	}
	return Part{}, false
}

// Load reads the vendored copy once.
var Load = sync.OnceValues(func() (*Catalog, error) { return parse(catalogNT) })

type node map[string][]string

var (
	tripleLine = regexp.MustCompile(`^<([^>]+)> <([^>]+)> (.+) \.$`)
	literal    = regexp.MustCompile(`^("(?:[^"\\]|\\.)*")`)
	minutes    = regexp.MustCompile(`^PT(\d+)M$`)
)

func parse(nt []byte) (*Catalog, error) {
	graph := map[string]node{}
	for i, line := range strings.Split(strings.TrimSpace(string(nt)), "\n") {
		m := tripleLine.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("ontology copy, line %d: not a triple", i+1)
		}
		value := strings.TrimSuffix(strings.TrimPrefix(m[3], "<"), ">")
		if lit := literal.FindString(m[3]); lit != "" {
			v, err := strconv.Unquote(lit)
			if err != nil {
				return nil, fmt.Errorf("ontology copy, line %d: %v", i+1, err)
			}
			value = v
		}
		if graph[m[1]] == nil {
			graph[m[1]] = node{}
		}
		graph[m[1]][m[2]] = append(graph[m[1]][m[2]], value)
	}

	c := &Catalog{}
	var missing []string
	one := func(iri, prop string) string {
		v := graph[iri][prop]
		if len(v) != 1 {
			missing = append(missing, fmt.Sprintf("%s has %d of %s", iri, len(v), prop))
			return ""
		}
		return v[0]
	}
	ints := func(iri, prop string) []int {
		out := []int{}
		for _, v := range graph[iri][prop] {
			n, err := strconv.Atoi(v)
			if err != nil {
				missing = append(missing, fmt.Sprintf("%s: %s is %q", iri, prop, v))
			}
			out = append(out, n)
		}
		sort.Ints(out)
		return out
	}
	notations := func(iris []string) []string {
		out := []string{}
		for _, i := range iris {
			out = append(out, one(i, skos+"notation"))
		}
		sort.Strings(out)
		return out
	}
	is := func(iri, class string) bool {
		for _, t := range graph[iri][rdfTyp] {
			if t == ns+class {
				return true
			}
		}
		return false
	}

	for iri, n := range graph {
		switch {
		case strings.HasPrefix(iri, base+"term/"):
			t := Concept{IRI: iri, Label: one(iri, skos+"prefLabel")}
			if d := n[skos+"definition"]; len(d) == 1 {
				t.Definition = d[0]
			}
			c.Concepts = append(c.Concepts, t)
		case is(iri, "NetPattern"):
			net := one(iri, ns+"defaultInstance")
			p := Part{
				ID: one(iri, skos+"notation"), IRI: iri, Title: one(iri, skos+"prefLabel"),
				Names: append([]string{}, n[skos+"altLabel"]...), Laws: []string{}, Chapters: ints(iri, ns+"coveredInChapter"),
				CID: one(net, ns+"modelCID"), Seal: one(net, ns+"sealedUnder"),
			}
			for _, law := range n[ns+"hasInvariant"] {
				p.Laws = append(p.Laws, one(law, ns+"constraintExpr"))
			}
			sort.Strings(p.Names)
			sort.Strings(p.Laws)
			c.Parts = append(c.Parts, p)
		case is(iri, "Lesson"):
			concept := one(iri, schema+"teaches")
			l := Lesson{
				ID: one(iri, skos+"notation"), IRI: iri, Label: one(iri, rdfs+"label"), Payoff: one(iri, schema+"description"),
				Teaches: Concept{IRI: concept, Label: one(concept, skos+"prefLabel"), Definition: one(concept, skos+"definition")},
				Needs:   notations(n[schema+"competencyRequired"]), Levels: notations(n[ns+"adoptionLevel"]), Paths: notations(n[ns+"inPath"]),
				Tools: append([]string{}, n[ns+"tool"]...),
			}
			sort.Strings(l.Tools)
			if at := ints(iri, schema+"position"); len(at) == 1 {
				l.Position = at[0]
			}
			if ch := ints(iri, ns+"coveredInChapter"); len(ch) > 0 {
				l.Chapter = ch[0]
			}
			if m := minutes.FindStringSubmatch(one(iri, schema+"timeRequired")); m != nil {
				l.Minutes, _ = strconv.Atoi(m[1])
			}
			if net := n[ns+"exampleNet"]; len(net) > 0 {
				l.CID = one(net[0], ns+"modelCID")
			}
			c.Lessons = append(c.Lessons, l)
		case is(iri, "AdoptionLevel"):
			c.Levels = append(c.Levels, Level{ID: one(iri, skos+"notation"), IRI: iri, Label: one(iri, skos+"prefLabel"), Definition: one(iri, skos+"definition")})
		case is(iri, "LearningPath"):
			c.Paths = append(c.Paths, Path{ID: one(iri, skos+"notation"), IRI: iri, Label: one(iri, rdfs+"label"), Description: one(iri, schema+"description")})
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("ontology copy: %s", strings.Join(missing, "; "))
	}
	sort.Slice(c.Parts, func(i, j int) bool { return c.Parts[i].ID < c.Parts[j].ID })
	sort.Slice(c.Lessons, func(i, j int) bool { return c.Lessons[i].Position < c.Lessons[j].Position })
	sort.Slice(c.Levels, func(i, j int) bool { return c.Levels[i].ID < c.Levels[j].ID })
	sort.Slice(c.Concepts, func(i, j int) bool { return c.Concepts[i].IRI < c.Concepts[j].IRI })
	sort.Slice(c.Paths, func(i, j int) bool { return c.Paths[i].ID < c.Paths[j].ID })
	at := map[string]int{}
	for i, l := range c.Lessons {
		at[l.ID] = i
	}
	for _, l := range c.Lessons {
		sort.Slice(l.Needs, func(i, j int) bool { return at[l.Needs[i]] < at[l.Needs[j]] })
	}
	return c, nil
}
