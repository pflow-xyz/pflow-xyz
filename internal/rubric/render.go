package rubric

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The generated block of docs/personas.md is between these two lines.
const (
	Begin = "<!-- rubric-matrix:begin (written by `make matrix`; change internal/rubric/checks.json, not this) -->"
	End   = "<!-- rubric-matrix:end -->"
)

var surfaceTitles = map[string]string{"Connector": "Connector setup", "Editor": "Editor / IDE", "Tutorial": "MCP tutorial"}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

// Render is the generated block, without its two marker lines.
func Render(c *Checks, e Evidence) string {
	var b strings.Builder
	cells := Matrix(c, e)
	n := Counts(cells)
	fmt.Fprintf(&b, "**%d pass, %d judgment, %d waiting on an item, %d fail, %d not run**, of %d cells.\n\n", n[Pass], n[Judgment], n[Waits], n[Fail], n[NotRun], len(cells))
	b.WriteString("A cell is **pass** only when every claim behind it passes. Otherwise it is the first of these that any claim is in: " +
		"**fail**, **waits** (its mechanism belongs to a roadmap item that is not built), **not run** (it did not run here, or nobody has recorded it) " +
		"or **judgment** (no mechanism can decide it). The minutes in the checks are targets: nothing here measures them, so no cell claims them.\n\n")
	for _, kind := range []struct{ id, name string }{{"go", "Go tests"}, {"deno", "deno tests"}, {"smoke", "browser smokes"}} {
		if e.Results != nil && e.Results.Runs[kind.id].Commit != "" {
			r := e.Results.Runs[kind.id]
			fmt.Fprintf(&b, "- %s last recorded %s at `%.7s`.\n", kind.name, r.Date, r.Commit)
		} else {
			fmt.Fprintf(&b, "- %s: never recorded.\n", kind.name)
		}
	}
	b.WriteString("\n| Persona |")
	for _, s := range c.Surfaces {
		title := surfaceTitles[s]
		if title == "" {
			title = s
		}
		b.WriteString(" " + title + " |")
	}
	b.WriteString("\n|---|" + strings.Repeat("---|", len(c.Surfaces)) + "\n")
	for i, p := range c.Personas {
		b.WriteString("| **" + p.Name + "** |")
		for j := range c.Surfaces {
			b.WriteString(" " + cellText(cells[i*len(c.Surfaces)+j]) + " |")
		}
		b.WriteString("\n")
	}
	b.WriteString("\n**What decides each claim**\n\n| Claim | It says | Decided by | Now |\n|---|---|---|---|\n")
	for _, cl := range c.Claims {
		state, why := e.Decide(cl)
		by := ""
		switch {
		case len(cl.Tests) > 0:
			by = shortNames(cl.Tests)
			if cl.Gap != "" {
				by = "a test that holds the gap: " + by
			}
		case len(cl.Waits) > 0:
			by = "item " + strings.Join(cl.Waits, " and item ")
		case cl.Elsewhere != "":
			by = cl.Elsewhere
		case cl.Recorded != "":
			by = "a recorded run (`" + ColdAgentFile + "`; format in `internal/rubric/coldagent.go`)"
		default:
			by = "a person"
		}
		now := "**" + string(state) + "**"
		switch {
		case state == Pass:
			now = "pass"
		case state == Fail, state == Judgment, cl.Recorded != "", len(cl.Tests) > 0:
			if why = strings.TrimPrefix(why, "not run: "); why != shortNames(cl.Tests) {
				now += ": " + why
			}
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", cl.ID, cl.Says, by, now)
	}
	return b.String()
}

// cellText is the cell's state, the claims that put it there, any other claim
// that does not pass, and how many do.
func cellText(c Cell) string {
	if c.State == Pass {
		return "**pass** (" + plural(len(c.Claims), "claim") + ")"
	}
	in := map[State][]string{}
	var items []string
	for _, d := range c.Claims {
		text := d.ID
		switch {
		case d.State == Fail && d.Gap != "", d.State == NotRun && len(d.Tests) == 0:
			text += " (" + strings.TrimPrefix(d.Why, "not run here: ") + ")"
		case d.State == Waits:
			for _, item := range d.Waits {
				if !slices.Contains(items, item) {
					items = append(items, item)
				}
			}
		}
		in[d.State] = append(in[d.State], text)
	}
	slices.Sort(items)
	label := func(s State) string {
		if s == Waits {
			return "waits on " + strings.Join(items, ", ")
		}
		return string(s)
	}
	out := "**" + label(c.State) + "**: " + strings.Join(in[c.State], ", ")
	for _, s := range States {
		if s != c.State && s != Pass && len(in[s]) > 0 {
			out += "; " + label(s) + ": " + strings.Join(in[s], ", ")
		}
	}
	if n := len(in[Pass]); n > 0 {
		out += fmt.Sprintf(" (%d of %d pass)", n, len(c.Claims))
	}
	return out
}

// Load reads what a matrix is decided from out of a checkout.
func Load(root string) (*Checks, Evidence, error) {
	var e Evidence
	read := func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(root, name)) }
	raw, err := read(ChecksFile)
	if err != nil {
		return nil, e, err
	}
	c, err := ParseChecks(raw)
	if err != nil {
		return nil, e, err
	}
	if raw, err = read(ResultsFile); err == nil {
		e.Results, err = ParseResults(raw)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, e, err
	}
	e.SmokeSums = map[string]string{}
	for _, name := range c.Tests() {
		if t, _ := ParseTest(name); t.Kind == "smoke" && e.SmokeSums[t.In] == "" {
			if e.SmokeSums[t.In], err = SmokeSum(root, t.In); err != nil {
				return nil, e, err
			}
		}
	}
	if raw, err = read(ColdAgentFile); err == nil {
		e.ColdAgent, err = ParseColdAgent(raw)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, e, err
	}
	return c, e, nil
}

// SmokeSum is the sha256 of a smoke's script.
func SmokeSum(root, smoke string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, SmokeFile(smoke)))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// Splice puts block between the page's markers.
func Splice(page, block string) (string, error) {
	i, j := strings.Index(page, Begin), strings.Index(page, End)
	if i < 0 || j < i || strings.Count(page, Begin) != 1 || strings.Count(page, End) != 1 {
		return "", fmt.Errorf("%s must have one line %q and, after it, one line %q", PageFile, Begin, End)
	}
	return page[:i+len(Begin)] + "\n\n" + strings.TrimSpace(block) + "\n\n" + page[j:], nil
}
