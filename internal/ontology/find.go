package ontology

import (
	"sort"
	"strings"
	"unicode"
)

// Match is a part found by plain words: the label that matched best, the words
// of the question it has, and those no label of the part has. A person sees
// both, because a part that shares a word is not always the thing they meant.
type Match struct {
	Part     Part
	Label    string   // the part's title or everyday name that has the most of the words
	Words    []string // the words of the question some label of this part has
	Missing  []string // the words none has
	Exact    bool     // the question is one of its labels
	labelHit int
}

// words that say nothing about which part is meant.
var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields("a an the and or of for to in on at by with from is are be it its that this some my our your me i we you want need find something thing kind like then when where which how what do does can part parts model net") {
		stop[w] = true
	}
}

// stem folds the endings an everyday phrase varies in (retry, retries,
// retrying; approve, approval), so a match is by word and not by spelling.
// Both sides go through it, so it only has to be consistent.
func stem(w string) string {
	for _, s := range []string{"ing", "ies", "als", "al", "ers", "er", "ed", "es", "s", "e", "y"} {
		if len(w)-len(s) >= 4 && strings.HasSuffix(w, s) {
			w = strings.TrimSuffix(w, s)
			break
		}
	}
	if n := len(w); n > 4 && w[n-1] == w[n-2] { // batching, batch; stopping, stop
		w = w[:n-1]
	}
	return strings.TrimSuffix(w, "y")
}

func split(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// index is the stems of a label, and of each pair of neighbours written as one
// word ("back off" is also "backoff").
func index(label string) map[string]bool {
	out := map[string]bool{}
	ws := split(label)
	for i, w := range ws {
		out[stem(w)] = true
		if i+1 < len(ws) {
			out[stem(w+ws[i+1])] = true
		}
	}
	return out
}

// Find is the parts whose labels have the most of the phrase's words: the title,
// the id and the everyday names, nothing else. It returns every part tied at
// the top, an exact label first, and nothing when no word matches.
func (c *Catalog) Find(phrase string) []Match {
	type asked struct{ word, stem string }
	var ask []asked
	seen := map[string]bool{}
	for _, w := range split(phrase) {
		if s := stem(w); !stop[w] && !seen[s] {
			seen[s] = true
			ask = append(ask, asked{w, s})
		}
	}
	whole := strings.Join(split(phrase), " ")
	best := 0
	var out []Match
	for _, p := range c.Parts {
		m := Match{Part: p, Words: []string{}, Missing: []string{}}
		hit := map[string]bool{}
		for _, label := range append([]string{p.Title, p.ID}, p.Names...) {
			if strings.Join(split(label), " ") == whole && whole != "" {
				m.Exact, m.Label = true, label
			}
			n := 0
			idx := index(label)
			for _, a := range ask {
				if idx[a.stem] {
					hit[a.word] = true
					n++
				}
			}
			if n > m.labelHit {
				m.labelHit = n
				if !m.Exact {
					m.Label = label
				}
			}
		}
		for _, a := range ask {
			if hit[a.word] {
				m.Words = append(m.Words, a.word)
			} else {
				m.Missing = append(m.Missing, a.word)
			}
		}
		if len(m.Words) == 0 && !m.Exact {
			continue
		}
		if len(m.Words) > best {
			best = len(m.Words)
		}
		out = append(out, m)
	}
	top := out[:0]
	for _, m := range out {
		if m.Exact || len(m.Words) == best {
			top = append(top, m)
		}
	}
	sort.SliceStable(top, func(i, j int) bool {
		if top[i].Exact != top[j].Exact {
			return top[i].Exact
		}
		return top[i].labelHit > top[j].labelHit
	})
	return top
}
