// Package plain says an engine's answer in plain words (docs/roadmap-rubric.md
// item 3.2), for the hosted tools.
//
// The sentences are data: public/plain-answers.json has one for every property
// kind the verifier takes and every status it answers with. This package fills
// them from a verdict and from the model's own words. public/petri-plain.js
// does the same for the site, function for function, and
// testdata/plain-cases.json holds the two to each other. A sentence belongs in
// the table, never here.
package plain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// How many of a thing one sentence lists before it says how many more there are.
const (
	mostSteps  = 12
	mostThings = 8
	mostTotals = 3
)

// Table is public/plain-answers.json, as far as the tools use it.
type Table struct {
	Version    int                                     `json:"version"`
	Lead       map[string]string                       `json:"lead"`
	Questions  map[string]map[string]map[string]string `json:"questions"`
	Kinds      map[string]map[string]string            `json:"kinds"`
	Why        map[string]string                       `json:"why"`
	How        map[string]string                       `json:"how"`
	Situations map[string]string                       `json:"situations"`
	Words      struct {
		Amount string            `json:"amount"`
		Times  string            `json:"times"`
		Total  string            `json:"total"`
		And    string            `json:"and"`
		List   string            `json:"list"`
		Totals string            `json:"totals"`
		Steps  string            `json:"steps"`
		Step   string            `json:"step"`
		Ops    map[string]string `json:"ops"`
	} `json:"words"`
	ModelNote string `json:"model_note"`
}

// Load reads the table.
func Load(raw []byte) (*Table, error) {
	t := &Table{}
	if err := json.Unmarshal(raw, t); err != nil {
		return nil, fmt.Errorf("plain answers: %w", err)
	}
	if t.Version != 1 || len(t.Kinds) == 0 || t.ModelNote == "" {
		return nil, errors.New("plain answers: not a version 1 table")
	}
	return t, nil
}

var slot = regexp.MustCompile(`\{(\w+)\}`)

func fill(text string, slots map[string]string) string {
	return slot.ReplaceAllStringFunc(text, func(m string) string {
		if v, ok := slots[m[1:len(m)-1]]; ok {
			return v
		}
		return m
	})
}

// num is a number with its thousands grouped.
func num(n float64) string {
	if n != math.Trunc(n) || math.Abs(n) >= 1<<53 {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	s := strconv.FormatInt(int64(math.Abs(n)), 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if n < 0 {
		return "-" + s
	}
	return s
}

var (
	underscores = regexp.MustCompile(`_+`)
	camel       = regexp.MustCompile(`([a-z0-9])([A-Z])`)
)

// idWords is an id read as words: "in_section_outro" is "in section outro".
func idWords(id string) string {
	if w := strings.TrimSpace(camel.ReplaceAllString(underscores.ReplaceAllString(id, " "), "$1 $2")); w != "" {
		return w
	}
	return id
}

// ---- the model's own words ----

// Vocabulary gives elements of a net other names, by id: the shape
// pflow_bundle_net's `members` has. A term "group/word" is said as its word.
type Vocabulary struct {
	Places      map[string][]string
	Transitions map[string][]string
}

// ReadVocabulary reads a caller's map. Each value is a term or a list of terms;
// fields other than places and transitions are ignored, so a `members` object
// can be given whole.
func ReadVocabulary(v any) (*Vocabulary, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("an object {places: {id: term}, transitions: {id: term}}")
	}
	read := func(field string) (map[string][]string, error) {
		raw, given := m[field]
		if !given || raw == nil {
			return nil, nil
		}
		els, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s: an object from an id to a term or a list of terms", field)
		}
		out := make(map[string][]string, len(els))
		for id, t := range els {
			list, isList := t.([]any)
			if !isList {
				list = []any{t}
			}
			for _, x := range list {
				s, ok := x.(string)
				if !ok {
					return nil, fmt.Errorf("%s.%s: a term or a list of terms", field, id)
				}
				out[id] = append(out[id], s)
			}
		}
		return out, nil
	}
	places, err := read("places")
	if err != nil {
		return nil, err
	}
	transitions, err := read("transitions")
	if err != nil {
		return nil, err
	}
	return &Vocabulary{Places: places, Transitions: transitions}, nil
}

// counts is an amount as nets and markings write it: a number, or one per colour.
type counts []float64

func (c *counts) UnmarshalJSON(raw []byte) error {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	*c = countsOf(v)
	return nil
}

func countsOf(v any) counts {
	list, ok := v.([]any)
	if !ok {
		list = []any{v}
	}
	out := make(counts, len(list))
	for i, x := range list {
		out[i], _ = x.(float64)
	}
	return out
}

func (c counts) sum() (n float64) {
	for _, x := range c {
		n += x
	}
	return n
}

type element struct {
	Label   any    `json:"label"`
	Initial counts `json:"initial"`
}

// Words are the names of one net's parts.
type Words struct {
	t      *Table
	places map[string]element
	place  map[string]string
	step   map[string]string
	tokens []string // the colours as the net writes them
	colors []string // and their short names
	onOff  bool
}

func vocabTerm(entry []string, and string) (term, full string, ok bool) {
	say := func(s string) string {
		if strings.ContainsFunc(s, unicode.IsSpace) {
			return s
		}
		return idWords(s)
	}
	var terms, fulls []string
	for _, e := range entry {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if i := strings.Index(e, "/"); i > 0 && i < len(e)-1 {
			w := say(strings.TrimSpace(e[i+1:]))
			terms, fulls = append(terms, w), append(fulls, say(e[:i])+" "+w)
			continue
		}
		terms, fulls = append(terms, say(e)), append(fulls, say(e))
	}
	return strings.Join(terms, and), strings.Join(fulls, and), len(terms) > 0
}

func names(els map[string]element, vocab map[string][]string, and string) map[string]string {
	type both struct{ name, full string }
	base, count := map[string]both{}, map[string]int{}
	for id, e := range els {
		name, full, ok := vocabTerm(vocab[id], and)
		if !ok {
			label, _ := e.Label.(string)
			if name = strings.TrimSpace(label); name == "" {
				name = idWords(id)
			}
			full = name
		}
		base[id] = both{name, full}
		count[name]++
	}
	out, second := map[string]string{}, map[string]int{}
	for id, b := range base {
		out[id] = b.name
		if count[b.name] > 1 {
			out[id] = b.full
		}
		second[out[id]]++
	}
	for id, name := range out {
		if second[name] > 1 {
			// two parts with one name are told apart by their ids
			base[id] = both{name: name + " (" + id + ")"}
		} else {
			base[id] = both{name: name}
		}
	}
	for id, b := range base {
		out[id] = b.name
	}
	return out
}

// WordsOf is the words for a net's parts. vocab may be nil.
func (t *Table) WordsOf(net []byte, vocab *Vocabulary) (*Words, error) {
	var doc struct {
		Places      map[string]element `json:"places"`
		Transitions map[string]element `json:"transitions"`
		Token       []any              `json:"token"`
		Arcs        []struct {
			Weight *counts `json:"weight"`
		} `json:"arcs"`
	}
	if err := json.Unmarshal(net, &doc); err != nil {
		return nil, err
	}
	if vocab == nil {
		vocab = &Vocabulary{}
	}
	w := &Words{t: t, places: doc.Places, onOff: true,
		place: names(doc.Places, vocab.Places, t.Words.And), step: names(doc.Transitions, vocab.Transitions, t.Words.And)}
	for _, c := range doc.Token {
		s := fmt.Sprint(c)
		w.tokens = append(w.tokens, s)
		w.colors = append(w.colors, s[strings.LastIndex(s, "/")+1:])
	}
	// An on/off model never holds two of anything at the start and moves things
	// one at a time, so "exactly 1 here" and "this is so" are the same claim, and
	// a place is said by its name alone. In any other model the amount is said.
	for _, p := range doc.Places {
		if len(p.Initial) > 1 || p.Initial.sum() > 1 {
			w.onOff = false
		}
	}
	for _, a := range doc.Arcs {
		if a.Weight != nil && slices.ContainsFunc(*a.Weight, func(n float64) bool { return n > 1 }) {
			w.onOff = false
		}
	}
	return w, nil
}

// Names are the names of the places and of the steps, by id.
func (w *Words) Names() (places, steps map[string]string) { return w.place, w.step }

func quote(s string) string {
	if strings.ContainsAny(s, ",;:+=") {
		return `"` + s + `"`
	}
	return s
}

// split is a place and, in "CoffeeBeans.brown", its colour. The hosted engine
// writes the colour as the net does: "CoffeeBeans.https://pflow.xyz/tokens/brown".
func (w *Words) split(id string) (place, color string, ok bool) {
	if _, ok := w.place[id]; ok {
		return id, "", true
	}
	for i, t := range w.tokens {
		if p, found := strings.CutSuffix(id, "."+t); found {
			if _, ok := w.place[p]; ok {
				return p, w.colors[i], true
			}
		}
	}
	if i := strings.LastIndex(id, "."); i > 0 {
		if _, ok := w.place[id[:i]]; ok {
			return id[:i], id[i+1:], true
		}
	}
	return "", "", false
}

func (w *Words) knowsPlace(id string) bool { _, _, ok := w.split(id); return ok }
func (w *Words) knowsStep(id string) bool  { _, ok := w.step[id]; return ok }

func (w *Words) placeName(id string) string {
	place, color, ok := w.split(id)
	switch {
	case !ok:
		return quote(id)
	case color != "":
		return quote(w.place[place] + " (" + color + ")")
	}
	return quote(w.place[place])
}

func (w *Words) stepName(id string) string {
	if s, ok := w.step[id]; ok {
		return s
	}
	return idWords(id)
}

func (w *Words) stepQuoted(id string) string { return quote(w.stepName(id)) }

func (w *Words) amount(id string, c counts, bare bool) string {
	if bare && len(c) == 1 && c[0] == 1 {
		return w.placeName(id)
	}
	each := make([]string, len(c))
	for i, n := range c {
		each[i] = num(n)
	}
	return fill(w.t.Words.Amount, map[string]string{"name": w.placeName(id), "n": strings.Join(each, "/")})
}

func (w *Words) situation(target map[string]counts) string {
	var out []string
	for _, id := range sorted(target) {
		out = append(out, w.amount(id, target[id], w.onOff && len(target) == 1))
	}
	return strings.Join(out, w.t.Words.And)
}

func (w *Words) held(marking map[string]counts) (out []string) {
	for _, id := range sorted(marking) {
		if marking[id].sum() != 0 {
			out = append(out, w.amount(id, marking[id], w.onOff))
		}
	}
	return out
}

func above(marking map[string]counts, bound float64) (out []string) {
	for _, id := range sorted(marking) {
		if slices.ContainsFunc(marking[id], func(n float64) bool { return n > bound }) {
			out = append(out, id)
		}
	}
	return out
}

func at(c counts, i int) float64 {
	if i >= 0 && i < len(c) {
		return c[i]
	}
	return 0
}

// isStart is whether a marking is the one the net starts in.
func (w *Words) isStart(marking map[string]counts) bool {
	for id, c := range marking {
		place, color, ok := w.split(id)
		if !ok {
			return false
		}
		start := w.places[place].Initial
		if color != "" {
			if i := slices.Index(w.colors, color); i < 0 || at(start, i) != c.sum() {
				return false
			}
			continue
		}
		for i := range max(len(c), len(start)) {
			if at(c, i) != at(start, i) {
				return false
			}
		}
	}
	return len(marking) > 0
}

var (
	ruleParts = regexp.MustCompile(`"[^"]*"|[A-Za-z_][A-Za-z0-9_.:~]*|\d+|==|!=|<=|>=|\S`)
	digits    = regexp.MustCompile(`^\d+$`)
)

// rule is "alice + bob == total" with the model's words in it.
func (w *Words) rule(expr string) string {
	parts := ruleParts.FindAllString(expr, -1)
	for i, p := range parts {
		id := p
		if len(p) > 1 && p[0] == '"' {
			id = p[1 : len(p)-1]
		}
		if w.knowsPlace(id) {
			parts[i] = w.placeName(id)
		} else if digits.MatchString(p) {
			n, _ := strconv.ParseFloat(p, 64)
			parts[i] = num(n)
		} else if op, ok := w.t.Words.Ops[p]; ok {
			parts[i] = op
		}
	}
	return strings.Join(parts, " ")
}

// total is {a: 1, b: 2} = 5 as words.
func (w *Words) total(l Law) string {
	var sum strings.Builder
	for _, id := range sorted(l.Coefficients) {
		c := l.Coefficients[id]
		if c == 0 {
			continue
		}
		one := w.placeName(id)
		if math.Abs(c) != 1 {
			one = fill(w.t.Words.Times, map[string]string{"n": num(math.Abs(c)), "name": one})
		}
		switch {
		case sum.Len() > 0 && c < 0:
			sum.WriteString(" - ")
		case sum.Len() > 0:
			sum.WriteString(" + ")
		case c < 0:
			sum.WriteString("- ")
		}
		sum.WriteString(one)
	}
	return fill(w.t.Words.Total, map[string]string{"sum": sum.String(), "n": num(l.Value)})
}

func sorted[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (t *Table) listed(items []string, most int, sep string) string {
	if len(items) <= most {
		return strings.Join(items, sep)
	}
	return strings.Join(items[:most], sep) + sep + t.more(len(items)-most)
}

func (t *Table) more(n int) string {
	return fill(t.How["more"], map[string]string{"n": num(float64(n))})
}

func each(ids []string, name func(string) string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = name(id)
	}
	return out
}

// ---- one verdict ----

// Verdict is the verifier's, as its JSON has it.
type Verdict struct {
	Property struct {
		Kind   string            `json:"kind"`
		Expr   string            `json:"expr"`
		Target map[string]counts `json:"target"`
		Places []string          `json:"places"`
		Bound  float64           `json:"bound"`
	} `json:"property"`
	Status         string `json:"status"`
	Method         string `json:"method"`
	Detail         string `json:"detail"`
	Evidence       string `json:"evidence"`
	Counterexample *struct {
		Trace   []string          `json:"trace"`
		Marking map[string]counts `json:"marking"`
	} `json:"counterexample"`
}

// How is how the thing found comes about.
type How struct {
	Intro string
	Steps []string
	More  int
}

// Answer is one answer in plain words, in the order it is said.
type Answer struct {
	Kind, Status, Lead, Say, Why string
	How                          *How
	Left                         string
}

// Ask is what a verdict is told with.
type Ask struct {
	Words  *Words
	States int    // how many situations the search saw
	Goal   string // the question (public/goals.json id) it answers, or ""
}

const already = "(already satisfied at the initial marking)"

func idsAfter(text, head, sep, tail string, known func(string) bool) []string {
	if !strings.HasPrefix(text, head) || !strings.HasSuffix(text, tail) || len(text) < len(head)+len(tail) {
		return nil
	}
	var ids []string
	for _, id := range strings.Split(text[len(head):len(text)-len(tail)], sep) {
		if id == "" {
			continue
		}
		if !known(id) {
			return nil
		}
		ids = append(ids, id)
	}
	return ids
}

func (t *Table) howOf(w *Words, v *Verdict, intro string) *How {
	var trace []string
	start := false
	if ce := v.Counterexample; ce != nil {
		trace = ce.Trace
		start = len(trace) == 0 && w.isStart(ce.Marking)
	}
	if v.Status == "proved" {
		const head = "firing sequence: "
		if v.Evidence == head+already {
			// a search that stopped can say so of a later situation: look at the start itself
			trace, start = nil, w.isStart(v.Property.Target)
		} else {
			trace, start = idsAfter(v.Evidence, head, " → ", "", w.knowsStep), false
		}
	}
	switch {
	case len(trace) > 0:
		return &How{Intro: intro, Steps: each(trace[:min(len(trace), mostSteps)], w.stepName), More: max(0, len(trace)-mostSteps)}
	case start:
		return &How{Intro: t.How["start"]}
	}
	return &How{Intro: t.How["unsaid"]}
}

func (t *Table) countWhy(key string, n int) string {
	switch {
	case n <= 0:
		return t.Why[key+".uncounted"]
	case key == "all" && n == 1:
		return t.Why["all.one"]
	}
	return fill(t.Why[key], map[string]string{"states": num(float64(n))})
}

func (t *Table) leadFor(goal, kind, status string) string {
	return t.Lead[t.Questions[goal][kind][status]]
}

func (t *Table) leadUnknown(goal string) string {
	if t.Questions[goal] == nil {
		return ""
	}
	return t.Lead["unknown"]
}

// Verdict is one verdict in plain words, or nil when the table does not know
// its kind, its status or its shape: the engine's own line is then all there is.
func (t *Table) Verdict(v *Verdict, ask Ask) *Answer {
	w, p := ask.Words, v.Property
	kind := p.Kind
	if kind == "bounded" && p.Bound > 0 {
		kind = "bounded.limit"
	}
	say := t.Kinds[kind]
	if kind == "totals" || say[v.Status] == "" {
		return nil
	}
	slots := map[string]string{"bound": num(p.Bound)}
	variant, intro, left := "", t.How["steps"], ""
	var marking map[string]counts
	if v.Counterexample != nil {
		marking = v.Counterexample.Marking
	}
	name := func(slot string, ids []string, say func(string) string) {
		if len(ids) == 0 {
			variant = "unnamed"
			return
		}
		slots[slot] = t.listed(each(ids, say), mostThings, t.Words.List)
	}
	// A question with nothing to ask about: the engine says so with no method,
	// and that can be said; anything else is not known here.
	nothingAsked := func() *Answer {
		if v.Status != "unknown" || v.Method != "" {
			return nil
		}
		return &Answer{Kind: kind, Status: v.Status, Lead: t.leadUnknown(ask.Goal), Say: t.Why["unusable"]}
	}
	switch kind {
	case "reachable", "unreachable":
		if len(p.Target) == 0 {
			return nothingAsked()
		}
		slots["situation"] = w.situation(p.Target)
	case "invariant":
		if strings.TrimSpace(p.Expr) == "" {
			return nothingAsked()
		}
		slots["rule"] = w.rule(p.Expr)
		if v.Status == "refuted" && v.Method == "structural" {
			variant = "never"
		}
	case "mutual-exclusion":
		if len(p.Places) == 0 {
			return nothingAsked()
		}
		slots["bound"] = num(max(p.Bound, 1))
		slots["things"] = t.listed(each(p.Places, w.placeName), mostThings, t.Words.List)
	case "conserves":
		if v.Status == "proved" && v.Detail == "net has no places" {
			variant = "empty"
		}
	}
	if v.Status == "refuted" {
		switch kind {
		case "bounded":
			name("things", idsAfter(v.Detail, "place(s) ", ", ", " grow without bound", w.knowsPlace), w.placeName)
			intro = t.How["grow"]
		case "bounded.limit":
			name("things", above(marking, p.Bound), w.placeName)
		case "live":
			name("steps", idsAfter(v.Detail, "transition(s) can never fire: ", ", ", "", w.knowsStep), w.stepQuoted)
		case "l4-live":
			name("steps", idsAfter(v.Detail, "not L4-live: ", ", ", "", w.knowsStep), w.stepQuoted)
		case "terminating":
			intro = t.How["loop"]
		case "deadlock-free":
			if held := w.held(marking); len(held) > 0 {
				left = fill(t.How["left"], map[string]string{"left": t.listed(held, mostThings, t.Words.List)})
			}
		}
	}
	text := say[v.Status]
	if s, ok := say[v.Status+"."+variant]; ok && variant != "" {
		text = s
	}
	out := &Answer{Kind: kind, Status: v.Status, Say: fill(text, slots), Left: left}
	if v.Status == "unknown" {
		out.Lead, out.Why = t.leadUnknown(ask.Goal), t.Why["unusable"] // no method: the engine never searched
		if v.Method != "" {
			out.Why = t.countWhy("stopped", ask.States)
		}
		return out
	}
	out.Lead = t.leadFor(ask.Goal, kind, v.Status)
	if variant == "empty" {
		return out
	}
	found := v.Status == "refuted" // something the search came upon, which has steps that lead to it
	if kind == "reachable" {
		found = v.Status == "proved"
	}
	switch {
	case v.Method == "structural":
		out.Why = t.Why["structure"]
	case (!found || kind == "live") && v.Method == "exhaustive":
		out.Why = t.countWhy("all", ask.States)
	}
	if found && kind != "live" && variant != "never" {
		out.How = t.howOf(w, v, intro)
	}
	return out
}

// ---- totals that never change, and the situations a model can get into ----

// Law is a total that never changes: how many times each place counts, and what
// they come to.
type Law struct {
	Coefficients map[string]float64 `json:"coefficients"`
	Value        float64            `json:"value"`
}

// Totals is what pflow_invariants found.
func (t *Table) Totals(laws []Law, truncated bool, ask Ask) *Answer {
	kind := t.Kinds["totals"]
	if len(laws) == 0 {
		if truncated {
			return &Answer{Kind: "totals", Status: "unknown", Lead: t.leadUnknown(ask.Goal), Say: kind["unknown"], Why: t.Why["stopped.uncounted"]}
		}
		return &Answer{Kind: "totals", Status: "none", Say: kind["none"]}
	}
	said := make([]string, len(laws))
	for i, l := range laws {
		said[i] = ask.Words.total(l)
	}
	text, why := kind["proved"], t.Why["structure"]
	if len(laws) > 1 {
		text = kind["proved.many"]
	}
	if truncated {
		why += " " + t.Why["partlist"]
	}
	return &Answer{Kind: "totals", Status: "proved", Lead: t.leadFor(ask.Goal, "totals", "proved"),
		Say: fill(text, map[string]string{"totals": t.listed(said, mostTotals, t.Words.Totals)}), Why: why}
}

// Search is what a search of the situations found.
type Search struct {
	States   int      `json:"states"`
	Complete bool     `json:"complete"`
	Endless  bool     `json:"endless"` // something grows without limit
	Stops    int      `json:"stops"`   // situations in which no step can happen
	Never    []string `json:"never"`   // steps no run takes
}

// Searched is a search of the situations in plain words.
func (t *Table) Searched(r Search, ask Ask) *Answer {
	say, one := t.Situations, r.States == 1
	states := map[string]string{"states": num(float64(r.States))}
	var out []string
	switch {
	case r.Endless:
		out = append(out, say["endless"])
	case !r.Complete:
		out = append(out, fill(say["stopped"], states))
	case one:
		out = append(out, say["all.one"])
	default:
		out = append(out, fill(say["all"], states))
	}
	status := "unknown"
	if r.Complete && !r.Endless {
		status = "proved"
		switch {
		case r.Stops == 0 && one:
			out = append(out, say["goes_on.one"])
		case r.Stops == 0:
			out = append(out, say["goes_on"])
		case one:
			out = append(out, say["stops.one"])
		default:
			out = append(out, fill(say["stops"], map[string]string{"n": num(float64(r.Stops))}))
		}
		if len(r.Never) > 0 {
			out = append(out, fill(say["never"], map[string]string{"steps": t.listed(each(r.Never, ask.Words.stepQuoted), mostThings, t.Words.List)}))
		}
	}
	return &Answer{Kind: "situations", Status: status, Say: strings.Join(out, " ")}
}

// Text is an answer as one string.
func (t *Table) Text(a *Answer) string {
	var parts []string
	add := func(s string) {
		if s != "" {
			parts = append(parts, s)
		}
	}
	add(a.Lead)
	add(a.Say)
	add(a.Why)
	if a.How != nil {
		steps := make([]string, 0, len(a.How.Steps)+1)
		for i, s := range a.How.Steps {
			steps = append(steps, fill(t.Words.Step, map[string]string{"i": strconv.Itoa(i + 1), "step": s}))
		}
		if a.How.More > 0 {
			steps = append(steps, t.more(a.How.More))
		}
		if len(steps) > 0 {
			add(a.How.Intro + " " + strings.Join(steps, t.Words.Steps) + ".")
		} else {
			add(a.How.Intro)
		}
	}
	add(a.Left)
	return strings.Join(parts, " ")
}
