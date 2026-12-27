// SPDX-License-Identifier: MIT

package notation

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"

	pflowparser "github.com/pflow-xyz/go-pflow/parser"
	"github.com/pflow-xyz/go-pflow/petri"
	"github.com/pflow-xyz/go-pflow/reachability"
)

// The read-back (docs/roadmap-rubric.md item 2.1): a net said back in plain
// words, so the person who described a system can compare what the model says
// with what they meant. It is a third rendering of a net, beside the JSON-LD
// and the notation's text, and like them it is computed: the same net gives the
// same words, whatever order its JSON is written in, and no language model is
// asked.
//
// It never judges. It has no pass and no fail, and nothing here may say that a
// model is right (readback_test.go holds the wording to a word list); the
// comparison is the person's, or their own AI's.
//
// Everything is read from go-pflow's own net, unfolded by colour, which is what
// its firing rule runs on: a default weight, a null capacity or a missing colour
// means here what it means there. The words avoid the modelling vocabulary: a
// place is a thing the model keeps count of, a transition is a step, and a
// capacity is a limit.

// ReadBackNote goes with every read-back: whose words they are, and whose
// judgment the comparison is.
const ReadBackNote = "These words are the engine's output: code wrote them from the model, and no language model was asked. " +
	"Comparing them with what was meant is the person's judgment, or their own AI's; the engine does not make that comparison."

const (
	// ReadBackStates bounds the search for what can happen.
	ReadBackStates = 2000
	// ReadBackMaxText is the longest text, in bytes: a bigger net is said with
	// more left out, and the text says what.
	ReadBackMaxText = 4000
	// ReadBackMaxScenario is the longest run a caller may give.
	ReadBackMaxScenario = 1000

	// readBackMoves is the longest run the engine picks.
	readBackMoves = 8
	// readBackWork bounds the search by the work it is, so that reading a very
	// large net back takes a second or two and not minutes (stateCost). It
	// depends on the net alone, never on the clock, so the answer does too.
	readBackWork = 40_000_000
	// readBackIDs is the most ids in one list of CanHappen.
	readBackIDs = 50
)

// ReadBackOptions are the choices a caller has.
type ReadBackOptions struct {
	// Scenario is a run to replay instead of the one the engine picks.
	Scenario []string
	// Places and Steps are names to use instead of the net's own, by id.
	Places, Steps map[string]string
}

// ReadBack is a net in plain words, with the facts the words were made from.
type ReadBack struct {
	Text      string         `json:"text"`
	Note      string         `json:"note"`
	CanHappen CanHappen      `json:"can_happen"`
	Scenario  *Scenario      `json:"scenario,omitempty"`
	LeftOut   map[string]int `json:"left_out,omitempty"` // how many of each the text or a list does not name
}

// CanHappen is the vacuity check: which steps some run reaches. Yes and Never
// are facts of the search; Unknown is every step the search had not seen happen
// when it stopped, and is never a no.
type CanHappen struct {
	Yes      []string `json:"yes"`
	Never    []string `json:"never"`
	Unknown  []string `json:"unknown"`
	States   int      `json:"states"`
	Complete bool     `json:"complete"`
}

// Scenario is one run, replayed by the engine's firing rule.
type Scenario struct {
	ChosenBy string               `json:"chosen_by"` // "engine" or "caller"
	Sequence []string             `json:"sequence"`
	Fired    bool                 `json:"fired"`
	FailedAt *int                 `json:"failed_at,omitempty"`
	Failed   string               `json:"failed_transition,omitempty"`
	Marking  reachability.Marking `json:"marking"` // what is reached, in the engine's names
}

// UnknownStepError is a scenario that names a step the net does not have.
type UnknownStepError struct{ Step string }

func (e *UnknownStepError) Error() string { return fmt.Sprintf("%q is not a transition", e.Step) }

// rbArc is one arc of a step after unfolding: a place, a colour and a count.
type rbArc struct {
	node   string // the unfolded place
	place  string
	colour int
	n      float64
}

type rbStep struct {
	id                      string
	takes, puts, needs, not []rbArc
}

type reader struct {
	net     *petri.PetriNet // unfolded
	colours []string        // short names; nil when the net has one colour
	base    func(string) (string, int)
	steps   []*rbStep // in the order they can first come up
	byID    map[string]*rbStep
	places  []string // in the order the steps mention them
	unused  []string // places no step touches
	label   map[string]string
	count   map[string][]float64 // at the start
	limit   map[string][]float64
	rate    map[string]float64
	name    string
	strays  int  // arcs that do not join a place and a transition
	odd     bool // an amount that is not a whole number ≥ 0
}

// Read writes a net's read-back. raw is the net's JSON-LD.
func Read(raw []byte, opt ReadBackOptions) (*ReadBack, error) {
	r, err := newReader(raw)
	if err != nil {
		return nil, err
	}
	for id := range r.count {
		if name := opt.Places[id]; name != "" {
			r.label[id] = name
		}
	}
	for id := range r.byID {
		if name := opt.Steps[id]; name != "" {
			r.label["\x00"+id] = name
		}
	}
	for _, t := range opt.Scenario {
		if r.byID[t] == nil {
			return nil, &UnknownStepError{t}
		}
	}
	if len(opt.Scenario) > ReadBackMaxScenario {
		return nil, fmt.Errorf("a scenario is at most %d steps", ReadBackMaxScenario)
	}
	out := &ReadBack{Note: ReadBackNote}
	out.Scenario = r.run(nil)
	can := r.canHappen(out.Scenario.Sequence)
	if opt.Scenario != nil {
		out.Scenario = r.run(opt.Scenario)
	}

	// The first size that fits. The last is cut at a line if it must be.
	sizes := []rbSize{
		{nThings: 8, nSteps: 12, nItems: 6, nMoves: 8, nChars: 60},
		{nThings: 6, nSteps: 8, nItems: 4, nMoves: 6, nChars: 40},
		{nThings: 3, nSteps: 5, nItems: 2, nMoves: 4, nChars: 20},
	}
	for i, size := range sizes {
		w := &rbWriter{reader: r, rbSize: size, left: map[string]int{}}
		w.names()
		out.Text, out.LeftOut = w.text(can, out.Scenario), w.left
		if len(out.Text) <= ReadBackMaxText {
			break
		}
		if i == len(sizes)-1 {
			out.Text = cutLines(out.Text, ReadBackMaxText)
		}
	}
	for _, l := range []struct {
		key string
		ids *[]string
	}{{"can_happen.yes", &can.Yes}, {"can_happen.never", &can.Never}, {"can_happen.unknown", &can.Unknown}} {
		if n := len(*l.ids); n > readBackIDs {
			out.LeftOut[l.key] = n - readBackIDs
			*l.ids = (*l.ids)[:readBackIDs]
		}
	}
	out.CanHappen = *can
	if len(out.LeftOut) == 0 {
		out.LeftOut = nil
	}
	return out, nil
}

func cutLines(s string, max int) string {
	const end = "The rest is left out here: the model is too large to say in a few lines.\n"
	cut := strings.LastIndexByte(s[:max-len(end)], '\n') + 1
	return s[:cut] + end
}

func newReader(raw []byte) (*reader, error) {
	net, err := pflowparser.FromJSON(raw)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Name        any                        `json:"name"`
		Transitions map[string]json.RawMessage `json:"transitions"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	r := &reader{byID: map[string]*rbStep{}, label: map[string]string{}, count: map[string][]float64{}, limit: map[string][]float64{}, rate: map[string]float64{}}
	r.name, _ = doc.Name.(string)
	for id, t := range doc.Transitions {
		var f struct {
			Rate *float64 `json:"rate"`
		}
		if json.Unmarshal(t, &f) == nil && f.Rate != nil && *f.Rate >= 0 && *f.Rate != 1 {
			r.rate[id] = *f.Rate
		}
	}
	exp, cm := net.ExpandColors()
	r.net = exp
	r.base = func(n string) (string, int) { return n, 0 }
	width := 1
	if cm != nil {
		width = len(cm.Colors)
		r.colours = append([]string(nil), cm.Colors...)
		for i, s := range pflowparser.ShortColorNames(net.Token) {
			if s != "" {
				r.colours[i] = s
			}
		}
		r.base = func(n string) (string, int) { ref := cm.Base[n]; return ref.Place, ref.Color }
	}
	odd := func(n float64) float64 {
		if n < 0 || n != math.Trunc(n) {
			r.odd = true
		}
		return n
	}
	for id, p := range net.Places {
		r.label[id] = labelOf(p.LabelText, id)
		r.count[id], r.limit[id] = make([]float64, width), make([]float64, width)
	}
	for n, p := range exp.Places {
		id, c := r.base(n)
		r.count[id][c] = odd(p.GetTokenCount())
		for _, v := range p.Capacity {
			r.limit[id][c] += odd(v)
		}
	}
	for id, t := range net.Transitions {
		r.label["\x00"+id] = labelOf(t.LabelText, id)
		r.byID[id] = &rbStep{id: id}
	}
	touched := map[string]bool{}
	for _, a := range net.Arcs {
		_, p1 := net.Places[a.Source]
		_, t1 := net.Transitions[a.Target]
		_, t2 := net.Transitions[a.Source]
		_, p2 := net.Places[a.Target]
		if !(p1 && t1) && !(t2 && p2) {
			r.strays++
		}
	}
	for _, a := range exp.Arcs {
		n := odd(a.GetWeightSum())
		if n == 0 {
			continue // the firing rule asks nothing and moves nothing
		}
		if s, ok := r.byID[a.Target]; ok && exp.Places[a.Source] != nil {
			if a.InhibitTransition {
				s.not = r.add(s.not, a.Source, n, lower)
			} else {
				s.takes = r.add(s.takes, a.Source, n, addUp)
			}
			id, _ := r.base(a.Source)
			touched[id] = true
		}
		if s, ok := r.byID[a.Source]; ok && exp.Places[a.Target] != nil {
			if a.InhibitTransition {
				s.needs = r.add(s.needs, a.Target, n, higher)
			} else {
				s.puts = r.add(s.puts, a.Target, n, addUp)
			}
			id, _ := r.base(a.Target)
			touched[id] = true
		}
	}
	for _, s := range r.byID {
		for _, l := range [][]rbArc{s.takes, s.puts, s.needs, s.not} {
			sort.Slice(l, func(i, j int) bool {
				if l[i].place != l[j].place {
					return l[i].place < l[j].place
				}
				return l[i].colour < l[j].colour
			})
		}
	}
	r.order()
	seen := map[string]bool{}
	for _, s := range r.steps {
		for _, l := range [][]rbArc{s.takes, s.needs, s.not, s.puts} {
			for _, a := range l {
				if !seen[a.place] {
					seen[a.place] = true
					r.places = append(r.places, a.place)
				}
			}
		}
	}
	for id := range net.Places {
		if !touched[id] {
			r.unused = append(r.unused, id)
		}
	}
	sort.Strings(r.unused)
	r.places = append(r.places, r.unused...)
	return r, nil
}

const (
	addUp = iota
	higher
	lower
)

// add merges a second arc on the same place the way the firing rule does: what
// is taken and put adds up. Conditions are each checked alone, so of two only
// the stricter says anything: the higher need, the lower ceiling.
func (r *reader) add(l []rbArc, node string, n float64, mode int) []rbArc {
	for i := range l {
		if l[i].node != node {
			continue
		}
		switch mode {
		case addUp:
			l[i].n += n
		case higher:
			l[i].n = math.Max(l[i].n, n)
		case lower:
			l[i].n = math.Min(l[i].n, n)
		}
		return l
	}
	id, c := r.base(node)
	return append(l, rbArc{node: node, place: id, colour: c, n: n})
}

func labelOf(l *string, id string) string {
	if l != nil && strings.TrimSpace(*l) != "" {
		return *l
	}
	return id
}

// order puts the steps in the order they can first come up, counting only what
// must be there and not how much: a reading order, not a claim about runs. Steps
// that share a turn are in id order; a step whose needs nothing supplies is last.
func (r *reader) order() {
	ids := make([]string, 0, len(r.byID))
	for id := range r.byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	have := map[string]bool{}
	for n, p := range r.net.Places {
		have[n] = p.GetTokenCount() > 0
	}
	for len(ids) > 0 {
		var now, later []string
		for _, id := range ids {
			ready := true
			for _, l := range [][]rbArc{r.byID[id].takes, r.byID[id].needs} {
				for _, a := range l {
					ready = ready && have[a.node]
				}
			}
			if ready {
				now = append(now, id)
			} else {
				later = append(later, id)
			}
		}
		if len(now) == 0 {
			now, later = later, nil
		}
		for _, id := range now {
			r.steps = append(r.steps, r.byID[id])
			for _, a := range r.byID[id].puts {
				have[a.node] = true
			}
		}
		ids = later
	}
}

func (r *reader) start() reachability.Marking {
	m := reachability.Marking{}
	for n, p := range r.net.Places {
		m[n] = int(p.GetTokenCount())
	}
	return m
}

// stateCost is the work of adding one state to a search, in arc visits: the
// firing rule reads every arc for every step, and a state is hashed over every
// counted thing, which costs about as much as thirty of those each.
func (r *reader) stateCost() int {
	return len(r.byID)*len(r.net.Arcs) + 30*len(r.net.Places) + 1
}

// canHappen is the vacuity check, on the search behind pflow_verify's `live`
// kind (go-pflow's reachability graph): a step enabled in a marking the search
// reached can happen, and so can the steps of ran, the engine's own run (which
// can go where a search that stopped at once did not); when the search was
// complete, every other step never does; when it was not, nothing is said about
// them.
func (r *reader) canHappen(ran []string) *CanHappen {
	c := &CanHappen{Yes: []string{}, Never: []string{}, Unknown: []string{}}
	seen := r.enabled(r.start())
	for _, t := range ran {
		seen[t] = true
	}
	// Expanding one state can add a state for every step, whatever the bound, so
	// that much is kept back; a net too large for one expansion is not searched.
	if max := min(ReadBackStates, readBackWork/r.stateCost()-len(r.byID)); max > 1 {
		res := reachability.NewAnalyzer(r.net).WithMaxStates(max).BuildGraph()
		for _, s := range res.Graph.States {
			for _, t := range s.Enabled {
				seen[t] = true
			}
		}
		c.States, c.Complete = res.StateCount, !res.Truncated
	} else {
		c.States, c.Complete = 1, len(seen) == 0
	}
	for _, s := range r.steps {
		switch {
		case seen[s.id]:
			c.Yes = append(c.Yes, s.id)
		case c.Complete:
			c.Never = append(c.Never, s.id)
		default:
			c.Unknown = append(c.Unknown, s.id)
		}
	}
	return c
}

// run replays a scenario by the engine's firing rule, the one pflow_fire plays.
// With none given it picks one: at each turn the enabled step used least so far,
// the earliest in reading order among those, until every step has been used,
// nothing can happen, or readBackMoves is reached.
func (r *reader) run(given []string) *Scenario {
	m := r.start()
	if given != nil {
		s := &Scenario{ChosenBy: "caller", Sequence: given, Fired: true}
		g := reachability.NewGraph(r.net, m)
		for i, t := range given {
			next := g.Fire(m, t)
			if next == nil {
				at := i
				s.Fired, s.FailedAt, s.Failed = false, &at, t
				break
			}
			m = next
		}
		s.Marking = m
		return s
	}
	s := &Scenario{ChosenBy: "engine", Sequence: []string{}, Fired: true}
	used := map[string]int{}
	most := max(1, min(readBackMoves, readBackWork/r.stateCost()))
	for len(s.Sequence) < most && len(used) < len(r.steps) {
		pick := ""
		on := r.enabled(m)
		for _, st := range r.steps {
			if on[st.id] && (pick == "" || used[st.id] < used[pick]) {
				pick = st.id
			}
		}
		if pick == "" {
			break
		}
		m = reachability.NewGraph(r.net, m).Fire(m, pick)
		used[pick]++
		s.Sequence = append(s.Sequence, pick)
	}
	s.Marking = m
	return s
}

func (r *reader) enabled(m reachability.Marking) map[string]bool {
	on := map[string]bool{}
	for _, t := range reachability.NewGraph(r.net, m).AddState(m).Enabled {
		on[t] = true
	}
	return on
}

// ---- the words ----

// rbSize is how much a text names before it says "and n more".
type rbSize struct{ nThings, nSteps, nItems, nMoves, nChars int }

type rbWriter struct {
	*reader
	rbSize
	left map[string]int
	say  map[string]string // place id, or "\x00" + step id, to its quoted name
}

// names gives every place and step the name the text uses: its label, or its id
// when it has none, with the id added when two of a kind would read the same.
func (w *rbWriter) names() {
	w.say = map[string]string{}
	seen := map[string]int{}
	short := map[string]string{}
	kind := func(key string) string {
		if strings.HasPrefix(key, "\x00") {
			return "s"
		}
		return "p"
	}
	for key, l := range w.label {
		short[key] = plain(l, w.nChars)
		seen[kind(key)+short[key]]++
	}
	for key, s := range short {
		w.say[key] = `"` + s + `"`
		id := strings.TrimPrefix(key, "\x00")
		if seen[kind(key)+s] > 1 && w.label[key] != id {
			w.say[key] += " (" + plain(id, w.nChars) + ")"
		}
	}
}

// plain is a label as one line of printable text, cut to n characters: it is
// the net author's text and goes between quotation marks.
func plain(s string, n int) string {
	s = strings.Join(strings.Fields(strings.Map(func(c rune) rune {
		switch {
		case unicode.IsSpace(c):
			return ' '
		case c == '"':
			return '\''
		case !unicode.IsPrint(c):
			return -1
		}
		return c
	}, s)), " ")
	if s == "" {
		return "(no name)"
	}
	if c := []rune(s); len(c) > n {
		return strings.TrimSpace(string(c[:n-1])) + "…"
	}
	return s
}

func number(n float64) string {
	if math.Abs(n) >= 1e15 {
		return strconv.FormatFloat(n, 'g', -1, 64)
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

func (w *rbWriter) amount(n float64, colour int) string {
	if w.colours == nil {
		return number(n)
	}
	return number(n) + " " + plain(w.colours[colour], w.nChars)
}

func and(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// list joins the first max items and says how many more there are; the ones not
// named are counted in left_out under key.
func (w *rbWriter) list(items []string, max int, key string) string {
	if len(items) > max {
		w.left[key] += len(items) - max
		items = append(append([]string(nil), items[:max]...), fmt.Sprintf("%d more", len(items)-max))
	}
	return and(items)
}

func (w *rbWriter) stepNames(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = w.say["\x00"+id]
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func (w *rbWriter) text(can *CanHappen, sc *Scenario) string {
	var b strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	para := func() { b.WriteByte('\n') }

	if strings.TrimSpace(w.name) != "" {
		line(`Here is what your model "%s" says.`, plain(w.name, w.nChars))
	} else {
		line("Here is what your model says.")
	}
	if len(w.places)+len(w.steps) == 0 {
		line("Nothing yet: it keeps count of nothing and has no steps.")
		return b.String()
	}
	para()
	line("It keeps count of %s and has %s.", plural(len(w.places), "thing", "things"), plural(len(w.steps), "step", "steps"))
	if w.colours != nil {
		var kinds []string
		for _, c := range w.colours {
			kinds = append(kinds, plain(c, w.nChars))
		}
		line("It tells %s apart: %s.", plural(len(kinds), "kind", "kinds"), w.list(kinds, w.nItems, "kinds"))
	}
	if len(w.places) > 0 {
		line("At the start, %s", w.holds(w.count))
		w.limits(line)
	}
	if len(w.unused) > 0 {
		var names []string
		for _, id := range w.unused {
			names = append(names, w.say[id])
		}
		line("No step uses %s.", w.list(names, w.nItems, "unused things"))
	}

	if len(w.steps) > 0 {
		para()
		line("The steps:")
		for i, s := range w.steps {
			if i == w.nSteps {
				w.left["steps"] = len(w.steps) - i
				line("- %s not listed here.", plural(len(w.steps)-i, "more step is", "more steps are"))
				break
			}
			line("- %s", w.step(s))
		}
		w.speeds(line)
		para()
		w.vacuity(line, can)
		w.scenario(line, sc)
	}
	if w.strays > 0 {
		line("%s ignored, for not joining a thing and a step of this model.", plural(w.strays, "connection is", "connections are"))
	}
	if w.odd {
		line("Some amounts here are not whole numbers. What can happen, and the run, are worked out in whole numbers.")
	}
	return b.String()
}

// holds says what each place has: `"a" holds 2 and "b" holds 1. "c" is empty.`
func (w *rbWriter) holds(count map[string][]float64) string {
	var full, empty []string
	for _, id := range w.places {
		var parts []string
		for c, n := range count[id] {
			if n != 0 {
				parts = append(parts, w.amount(n, c))
			}
		}
		if len(parts) == 0 {
			empty = append(empty, w.say[id])
		} else {
			full = append(full, w.say[id]+" holds "+w.list(parts, w.nItems, "kinds"))
		}
	}
	switch {
	case len(full) == 0:
		return "everything is empty."
	case len(empty) == 0:
		return w.list(full, w.nThings, "things") + "."
	case len(empty) == 1:
		return w.list(full, w.nThings, "things") + "; " + empty[0] + " is empty."
	case len(empty) <= w.nItems:
		return w.list(full, w.nThings, "things") + "; " + and(empty) + " are empty."
	}
	return w.list(full, w.nThings, "things") + fmt.Sprintf("; the other %d are empty.", len(empty))
}

func (w *rbWriter) limits(line func(string, ...any)) {
	var capped []string
	for _, id := range w.places {
		var parts []string
		for c, n := range w.limit[id] {
			if n > 0 {
				parts = append(parts, w.amount(n, c))
			}
		}
		if len(parts) > 0 {
			capped = append(capped, w.say[id]+" holds at most "+w.list(parts, w.nItems, "kinds"))
		}
	}
	if len(capped) == 0 {
		line("Nothing has an upper limit.")
		return
	}
	rest := ""
	switch n := len(w.places) - len(capped); {
	case n == 1:
		rest = " The other one has no upper limit."
	case n > 1:
		rest = fmt.Sprintf(" The other %d have no upper limit.", n)
	}
	line("%s; a step that would go past a limit cannot happen.%s", w.list(capped, w.nThings, "limits"), rest)
}

func (w *rbWriter) step(s *rbStep) string {
	taken := map[string]bool{}
	var takes, puts, needs, not []string
	for _, a := range s.takes {
		taken[a.place] = true
		takes = append(takes, w.amount(a.n, a.colour)+" from "+w.say[a.place])
	}
	for _, a := range s.puts {
		back := " in "
		if taken[a.place] {
			back = " back in "
		}
		puts = append(puts, w.amount(a.n, a.colour)+back+w.say[a.place])
	}
	for _, a := range s.needs {
		needs = append(needs, w.amount(a.n, a.colour)+" in "+w.say[a.place])
	}
	for _, a := range s.not {
		not = append(not, w.ceiling(a))
	}
	var t string
	switch {
	case len(takes) == 0 && len(puts) == 0:
		t = " moves nothing."
	case len(takes) == 0:
		t = " takes nothing and puts " + w.list(puts, w.nItems, "step details") + "."
	case len(puts) == 0:
		t = " takes " + w.list(takes, w.nItems, "step details") + " and puts nothing back."
	default:
		t = " takes " + w.list(takes, w.nItems, "step details") + ", and puts " + w.list(puts, w.nItems, "step details") + "."
	}
	if len(needs) > 0 {
		t += " It needs " + w.list(needs, w.nItems, "step details") + " and leaves it there."
	}
	if len(not) > 0 {
		t += " It can only happen while " + w.list(not, w.nItems, "step details") + "."
	}
	return w.say["\x00"+s.id] + t
}

// ceiling is an inhibitor's condition: fewer than n.
func (w *rbWriter) ceiling(a rbArc) string {
	switch {
	case a.n == 1 && w.colours == nil:
		return w.say[a.place] + " is empty"
	case a.n == 1:
		return w.say[a.place] + " holds no " + plain(w.colours[a.colour], w.nChars)
	}
	return w.say[a.place] + " holds fewer than " + w.amount(a.n, a.colour)
}

func (w *rbWriter) speeds(line func(string, ...any)) {
	var parts []string
	for _, s := range w.steps {
		if n, ok := w.rate[s.id]; ok {
			parts = append(parts, w.say["\x00"+s.id]+" "+number(n))
		}
	}
	if len(parts) == 0 {
		return
	}
	line("Speeds, used only when the model is played over time: %s.", w.list(parts, w.nItems, "speeds"))
}

func (w *rbWriter) vacuity(line func(string, ...any), can *CanHappen) {
	switch {
	case len(can.Never)+len(can.Unknown) == 0 && len(w.steps) == 1:
		line("The step can happen.")
	case len(can.Never)+len(can.Unknown) == 0:
		line("Every step can happen in some run.")
	case len(can.Yes) == 0 && len(can.Unknown) == 0:
		line("No step can ever happen.")
	default:
		if len(can.Yes) > 0 {
			line("%s can happen in some run.", w.list(w.stepNames(can.Yes), w.nItems, "steps that can happen"))
		}
		if len(can.Never) > 0 {
			line("%s can never happen, in any run.", w.list(w.stepNames(can.Never), w.nItems, "steps that never happen"))
		}
		if len(can.Unknown) > 0 {
			line("Unknown whether %s can happen: the search stopped after %s.", w.list(w.stepNames(can.Unknown), w.nItems, "steps not known"), plural(can.States, "situation", "situations"))
		}
	}
}

func (w *rbWriter) scenario(line func(string, ...any), sc *Scenario) {
	done := sc.Sequence
	if sc.FailedAt != nil {
		done = done[:*sc.FailedAt]
	}
	moves := w.stepNames(done)
	if len(moves) > w.nMoves {
		w.left["moves"] = len(moves) - w.nMoves
		moves = append(moves[:w.nMoves:w.nMoves], fmt.Sprintf("%d more", len(moves)-w.nMoves))
	}
	played := strings.Join(moves, ", then ")
	after := map[string][]float64{}
	for id, v := range w.count {
		after[id] = make([]float64, len(v))
	}
	for n, v := range sc.Marking {
		id, c := w.base(n)
		after[id][c] = float64(v)
	}
	ends := " Nothing more can happen then."
	if len(w.enabled(sc.Marking)) > 0 {
		ends = " More can happen from there."
	}
	who := "One possible run"
	if sc.ChosenBy == "caller" {
		who = "The run you gave"
	}
	switch {
	case sc.FailedAt != nil:
		if len(done) > 0 {
			line("%s: %s. Then %s", who, played, w.holds(after))
		}
		line("%s stops at step %d: %s cannot happen then, because %s.", who, *sc.FailedAt+1, w.say["\x00"+sc.Failed], w.list(w.blocked(sc.Failed, sc.Marking), w.nItems, "reasons"))
	case len(done) == 0 && sc.ChosenBy == "caller":
		line("The run you gave has no steps.")
	case len(done) == 0: // the line above says that no step can ever happen
	default:
		line("%s: %s. Then %s%s", who, played, w.holds(after), ends)
	}
}

// blocked says why the firing rule refuses a step in a marking: every condition
// that is not met.
func (w *rbWriter) blocked(id string, m reachability.Marking) []string {
	s := w.byID[id]
	var why []string
	has := func(a rbArc) string { return w.amount(float64(m[a.node]), a.colour) }
	taken := map[string]int{}
	for _, a := range s.takes {
		taken[a.node] = int(a.n)
		if m[a.node] < int(a.n) {
			why = append(why, fmt.Sprintf("it takes %s from %s, which holds %s", w.amount(a.n, a.colour), w.say[a.place], has(a)))
		}
	}
	for _, a := range s.needs {
		if m[a.node] < int(a.n) {
			why = append(why, fmt.Sprintf("it needs %s in %s, which holds %s", w.amount(a.n, a.colour), w.say[a.place], has(a)))
		}
	}
	for _, a := range s.not {
		if m[a.node] >= int(a.n) {
			why = append(why, fmt.Sprintf("it can only happen while %s, and it holds %s", w.ceiling(a), has(a)))
		}
	}
	for _, a := range s.puts {
		if lim := int(w.limit[a.place][a.colour]); lim > 0 && m[a.node]-taken[a.node]+int(a.n) > lim {
			why = append(why, fmt.Sprintf("%s would go past its limit of %s", w.say[a.place], w.amount(float64(lim), a.colour)))
		}
	}
	if len(why) == 0 {
		why = append(why, "the engine's rule does not allow it")
	}
	return why
}
