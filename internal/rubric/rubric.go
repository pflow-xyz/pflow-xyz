// Package rubric decides the persona matrix of docs/personas.md from recorded
// test results (docs/roadmap-rubric.md item 3.5).
//
// checks.json says what settles each part of each check: named tests, a
// roadmap item that is not built, another repository, a person's record or a
// person's judgment. results.json says what those tests did when they last
// ran. Render turns the two into the block of docs/personas.md between Begin
// and End, and this package's tests fail when that block is stale, so the
// matrix cannot say pass where a mechanism does not. `make matrix` runs the
// tests, records them and writes the block (cmd/rubric-matrix).
package rubric

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Where the files are, from the repository's root.
const (
	ChecksFile    = "internal/rubric/checks.json"
	ResultsFile   = "internal/rubric/results.json"
	ColdAgentFile = "internal/rubric/cold-agent.json"
	PageFile      = "docs/personas.md"
)

// State is what is known of a claim or a cell.
type State string

const (
	Pass     State = "pass"
	Fail     State = "fail"
	Waits    State = "waits"
	NotRun   State = "not run"
	Judgment State = "judgment"
)

// States is every state, in the order that decides a cell: the first of these
// that any of its claims is in is the cell's.
var States = []State{Fail, Waits, NotRun, Judgment, Pass}

// Claim is the part of a check that one mechanism settles. See checks.json.
type Claim struct {
	ID        string   `json:"id"`
	Says      string   `json:"says"`
	Tests     []string `json:"tests,omitempty"`
	Gap       string   `json:"gap,omitempty"`
	Waits     []string `json:"waits,omitempty"`
	Elsewhere string   `json:"elsewhere,omitempty"`
	Recorded  string   `json:"recorded,omitempty"`
	Judgment  string   `json:"judgment,omitempty"`
}

// Check is the claim's check: "D1" for "D1.words".
func (c Claim) Check() string { id, _, _ := strings.Cut(c.ID, "."); return id }

// Checks is checks.json.
type Checks struct {
	About    string            `json:"_about"`
	Checks   map[string]string `json:"checks"`
	Claims   []Claim           `json:"claims"`
	Personas []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"personas"`
	Surfaces []string            `json:"surfaces"`
	Cells    map[string][]string `json:"cells"`
}

// Run is when one kind of test last ran, and on which commit.
type Run struct {
	Commit string `json:"commit"`
	Date   string `json:"date"`
}

// Results is results.json: what each named test did. A test that was skipped,
// or never reached, is not in Outcomes as a pass; Outcome says "not run".
type Results struct {
	Runs     map[string]Run    `json:"runs"`
	Outcomes map[string]string `json:"outcomes"`
	// Smokes is the sha256 of each smoke script its steps were read from. CI
	// runs the Go and deno tests on every push and has no browser, so a smoke
	// that has changed since it ran counts as not run.
	Smokes map[string]string `json:"smokes"`
}

func strict(raw []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(into)
}

// ParseChecks reads checks.json and refuses one that leaves a check, a cell
// or a claim undecided, or decides a claim twice.
func ParseChecks(raw []byte) (*Checks, error) {
	var c Checks
	if err := strict(raw, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", ChecksFile, err)
	}
	var bad []string
	say := func(f string, a ...any) { bad = append(bad, fmt.Sprintf(f, a...)) }
	claims, used, checked := map[string]Claim{}, map[string]bool{}, map[string]bool{}
	for _, cl := range c.Claims {
		if _, twice := claims[cl.ID]; twice {
			say("claim %s is there twice", cl.ID)
		}
		claims[cl.ID] = cl
		if c.Checks[cl.Check()] == "" {
			say("claim %s belongs to no check", cl.ID)
		}
		checked[cl.Check()] = true
		if cl.Says == "" {
			say("claim %s says nothing", cl.ID)
		}
		fates := 0
		for _, has := range []bool{len(cl.Tests) > 0, len(cl.Waits) > 0, cl.Elsewhere != "", cl.Recorded != "", cl.Judgment != ""} {
			if has {
				fates++
			}
		}
		if fates != 1 {
			say("claim %s must have exactly one of tests, waits, elsewhere, recorded, judgment", cl.ID)
		}
		if cl.Gap != "" && len(cl.Tests) == 0 {
			say("claim %s is a gap with no test that holds it", cl.ID)
		}
		if cl.Recorded != "" && cl.Recorded != "cold-agent" {
			say("claim %s waits for a record nothing reads: %s", cl.ID, cl.Recorded)
		}
		for _, name := range cl.Tests {
			if _, err := ParseTest(name); err != nil {
				say("claim %s: %v", cl.ID, err)
			}
		}
	}
	for id := range c.Checks {
		if !checked[id] {
			say("check %s has no claim", id)
		}
	}
	cells := 0
	for _, p := range c.Personas {
		for _, s := range c.Surfaces {
			cells++
			key := p.ID + "/" + s
			if len(c.Cells[key]) == 0 {
				say("cell %s has no claim", key)
			}
			for _, id := range c.Cells[key] {
				if _, ok := claims[id]; !ok {
					say("cell %s names %s, which is not a claim", key, id)
				} else if !strings.HasPrefix(id, p.ID) {
					say("cell %s rests on %s, another persona's check", key, id)
				}
				used[id] = true
			}
		}
	}
	if len(c.Cells) != cells {
		say("there are %d cells for %d places in the matrix", len(c.Cells), cells)
	}
	for id := range claims {
		if !used[id] {
			say("claim %s is behind no cell", id)
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return nil, fmt.Errorf("%s: %s", ChecksFile, strings.Join(bad, "; "))
	}
	return &c, nil
}

// ParseResults reads results.json.
func ParseResults(raw []byte) (*Results, error) {
	var r Results
	if err := strict(raw, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", ResultsFile, err)
	}
	for name, o := range r.Outcomes {
		if o != string(Pass) && o != string(Fail) {
			return nil, fmt.Errorf("%s: %s is %q; only pass and fail are recorded", ResultsFile, name, o)
		}
	}
	return &r, nil
}

// Test is a named test: Kind is go, deno or smoke; In is its package
// directory, its file or its smoke; Name is the test or the step.
type Test struct{ Kind, In, Name string }

// ParseTest reads "go:cmd/webserver:TestX".
func ParseTest(s string) (Test, error) {
	parts := strings.SplitN(s, ":", 3)
	if len(parts) != 3 || parts[1] == "" || parts[2] == "" {
		return Test{}, fmt.Errorf("%q does not name a test (kind:where:name)", s)
	}
	switch parts[0] {
	case "go", "deno", "smoke":
		return Test{parts[0], parts[1], parts[2]}, nil
	}
	return Test{}, fmt.Errorf("%q: a test is go, deno or smoke", s)
}

// SmokeFile is the script of a smoke.
func SmokeFile(smoke string) string { return "scripts/" + smoke + "-smoke.ts" }

// Tests is every test the claims name, once, sorted.
func (c *Checks) Tests() []string {
	seen := map[string]bool{}
	var out []string
	for _, cl := range c.Claims {
		for _, t := range cl.Tests {
			if !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	sort.Strings(out)
	return out
}

// Evidence is everything a matrix is decided from.
type Evidence struct {
	Results *Results
	// SmokeSums is the sha256 of each smoke script as it is now.
	SmokeSums map[string]string
	// ColdAgent is the recorded cold-agent run, nil when there is none.
	ColdAgent *ColdAgentRun
}

// Outcome is what a named test last did: Pass, Fail or NotRun.
func (e Evidence) Outcome(name string) State {
	t, err := ParseTest(name)
	if err != nil || e.Results == nil {
		return NotRun
	}
	if t.Kind == "smoke" && (e.Results.Smokes[t.In] == "" || e.Results.Smokes[t.In] != e.SmokeSums[t.In]) {
		return NotRun
	}
	switch e.Results.Outcomes[name] {
	case string(Pass):
		return Pass
	case string(Fail):
		return Fail
	}
	return NotRun
}

// Decide is a claim's state and, when it is not a pass, why.
func (e Evidence) Decide(c Claim) (State, string) {
	switch {
	case c.Judgment != "":
		return Judgment, c.Judgment
	case len(c.Waits) > 0:
		return Waits, "waits on " + strings.Join(c.Waits, " and ")
	case c.Elsewhere != "":
		return NotRun, "not run here: needs " + c.Elsewhere
	case c.Recorded != "":
		if e.ColdAgent == nil {
			return NotRun, "not recorded"
		}
		return e.ColdAgent.Decide()
	}
	if len(c.Tests) == 0 {
		return NotRun, "nothing decides it"
	}
	var failed, missing []string
	for _, name := range c.Tests {
		switch e.Outcome(name) {
		case Fail:
			failed = append(failed, name)
		case NotRun:
			missing = append(missing, name)
		}
	}
	switch {
	case len(failed) > 0 && c.Gap != "":
		return Fail, "the test that holds this gap fails: the gap may be closed, so read it and change " + ChecksFile
	case len(failed) > 0:
		return Fail, "failed: " + shortNames(failed)
	case len(missing) > 0:
		return NotRun, "not run: " + shortNames(missing)
	case c.Gap != "":
		return Fail, c.Gap
	}
	return Pass, ""
}

func shortNames(names []string) string {
	var out []string
	for _, n := range names {
		t, _ := ParseTest(n)
		out = append(out, t.String())
	}
	return strings.Join(out, "; ")
}

// String is the test as the page names it.
func (t Test) String() string {
	name := strings.ReplaceAll(t.Name, "|", `\|`)
	switch t.Kind {
	case "go":
		return "`" + name + "`"
	case "deno":
		return "`" + t.In + "`: " + escape(name)
	}
	return t.In + " smoke: " + escape(name)
}

func escape(s string) string { return strings.NewReplacer("<", "&lt;", ">", "&gt;").Replace(s) }

// Cell is one cell of the matrix.
type Cell struct {
	Key    string
	State  State
	Claims []Decided
}

// Decided is a claim with its state.
type Decided struct {
	Claim
	State State
	Why   string
}

// Matrix decides every cell, in the page's order.
func Matrix(c *Checks, e Evidence) []Cell {
	claims := map[string]Decided{}
	for _, cl := range c.Claims {
		s, why := e.Decide(cl)
		claims[cl.ID] = Decided{cl, s, why}
	}
	var out []Cell
	for _, p := range c.Personas {
		for _, s := range c.Surfaces {
			cell := Cell{Key: p.ID + "/" + s, State: NotRun}
			has := map[State]bool{}
			for _, id := range c.Cells[p.ID+"/"+s] {
				d := claims[id]
				cell.Claims = append(cell.Claims, d)
				has[d.State] = true
			}
			for _, st := range States {
				if has[st] {
					cell.State = st
					break
				}
			}
			out = append(out, cell)
		}
	}
	return out
}

// Counts is how many cells are in each state.
func Counts(cells []Cell) map[State]int {
	n := map[State]int{}
	for _, s := range States {
		n[s] = 0
	}
	for _, c := range cells {
		n[c.State]++
	}
	return n
}
