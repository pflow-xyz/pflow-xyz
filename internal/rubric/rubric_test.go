package rubric

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const root = "../.."

// needCheckout skips under Bazel, whose sandbox has none of the test sources
// this package reads; `go test ./...`, which CI runs, has them all.
func needCheckout(t *testing.T) {
	t.Helper()
	if os.Getenv("TEST_WORKSPACE") != "" {
		t.Skip("needs the whole checkout: `make test` runs this one")
	}
}

func load(t *testing.T) (*Checks, Evidence) {
	t.Helper()
	needCheckout(t)
	c, e, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return c, e
}

func readRepo(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The matrix on the page is the one the recorded results give.
func TestPersonasMatrixIsCurrent(t *testing.T) {
	c, e := load(t)
	page := readRepo(t, PageFile)
	want, err := Splice(page, Render(c, e))
	if err != nil {
		t.Fatal(err)
	}
	if page != want {
		t.Errorf("the matrix in %s is stale: run `make matrix-write` (or `make matrix` to run and record the tests again) and commit it", PageFile)
	}
}

// Every check of personas.md section 2 is here, and no other.
func TestChecksAreThePagesChecks(t *testing.T) {
	c, _ := load(t)
	page := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^- \*\*([DCPVLA]\d)\.\*\*`).FindAllStringSubmatch(readRepo(t, PageFile), -1) {
		page[m[1]] = true
		if c.Checks[m[1]] == "" {
			t.Errorf("%s has check %s and %s does not", PageFile, m[1], ChecksFile)
		}
	}
	for id := range c.Checks {
		if !page[id] {
			t.Errorf("%s has check %s and %s does not", ChecksFile, id, PageFile)
		}
	}
	if len(page) != 24 {
		t.Errorf("read %d checks off the page", len(page))
	}
}

// A claim waits only on an item the roadmap has, in Phase 2 or 3.
func TestWaitsNameRoadmapItems(t *testing.T) {
	c, _ := load(t)
	roadmap := readRepo(t, "docs/roadmap-rubric.md")
	for _, cl := range c.Claims {
		for _, item := range cl.Waits {
			if !regexp.MustCompile(`^[23]\.\d$`).MatchString(item) || !strings.Contains(roadmap, "\n### "+item+" ") {
				t.Errorf("claim %s waits on %q, which is not a Phase 2 or 3 item of the roadmap", cl.ID, item)
			}
		}
	}
}

// jsString is a string literal of a script: "…", '…' or a template.
var jsString = regexp.MustCompile("\"(?:[^\"\\\\\\n]|\\\\.)*\"|'(?:[^'\\\\\\n]|\\\\.)*'|`(?:[^`\\\\]|\\\\.)*`")

// saysStep reports whether a script has the step's name as a string, reading
// each ${…} of a template as anything.
func saysStep(script, step string) bool {
	for _, lit := range jsString.FindAllString(script, -1) {
		body := lit[1 : len(lit)-1]
		if lit[0] != '`' {
			if s, err := strconv.Unquote(`"` + strings.ReplaceAll(body, `\'`, `'`) + `"`); err == nil {
				body = s
			}
			if body == step {
				return true
			}
			continue
		}
		parts := regexp.MustCompile(`\$\{[^{}]*\}`).Split(body, -1)
		if len(strings.TrimSpace(strings.Join(parts, ""))) < 8 {
			continue // `${id}` alone would match every step
		}
		for i := range parts {
			parts[i] = regexp.QuoteMeta(parts[i])
		}
		if regexp.MustCompile("^" + strings.Join(parts, ".*") + "$").MatchString(step) {
			return true
		}
	}
	return false
}

// Every test the claims name is in the sources, so a renamed or deleted test
// cannot leave its last result standing.
func TestNamedTestsExist(t *testing.T) {
	c, e := load(t)
	named := map[string]bool{}
	goSources := map[string]string{}
	for _, name := range c.Tests() {
		named[name] = true
		test, err := ParseTest(name)
		if err != nil {
			t.Fatal(err)
		}
		ok := false
		switch test.Kind {
		case "go":
			if goSources[test.In] == "" {
				files, _ := filepath.Glob(filepath.Join(root, test.In, "*_test.go"))
				for _, f := range files {
					raw, _ := os.ReadFile(f)
					goSources[test.In] += string(raw)
				}
			}
			top, _, _ := strings.Cut(test.Name, "/")
			ok = strings.Contains(goSources[test.In], "\nfunc "+top+"(t *testing.T)")
		case "deno":
			ok = saysStep(readRepo(t, test.In), test.Name) && strings.Contains(readRepo(t, "Makefile"), " "+test.In)
		case "smoke":
			ok = saysStep(readRepo(t, SmokeFile(test.In)), test.Name)
		}
		if !ok {
			t.Errorf("%s names %s, which is not there (or not in the Makefile): name the test that decides the claim now", ChecksFile, name)
		}
	}
	if e.Results != nil {
		for name := range e.Results.Outcomes {
			if !named[name] {
				t.Errorf("%s has a result for %s, which no claim names: run `make matrix`", ResultsFile, name)
			}
		}
	}
}

func TestSaysStep(t *testing.T) {
	script := "ok(a, \"a tab opens\"); ok(b, `${label}: a result opens`); ok(c, `${x}`); ok(d, 'it\\'s here');"
	for step, want := range map[string]bool{
		"a tab opens": true, "card one: a result opens": true, "it's here": true,
		"a tab closes": false, "a result opens and shuts": false, "anything at all": false,
	} {
		if got := saysStep(script, step); got != want {
			t.Errorf("saysStep(%q) = %v", step, got)
		}
	}
}

func evidence(outcomes map[string]string) Evidence {
	return Evidence{
		Results:   &Results{Outcomes: outcomes, Smokes: map[string]string{"shell": "s1"}},
		SmokeSums: map[string]string{"shell": "s1"},
	}
}

// A claim passes on one thing only: every test it names passed, in the script
// that is here now.
func TestDecide(t *testing.T) {
	e := evidence(map[string]string{"go:a:TestOK": "pass", "go:a:TestBad": "fail", "smoke:shell:it opens": "pass"})
	moved := evidence(e.Results.Outcomes)
	moved.SmokeSums = map[string]string{"shell": "s2"}
	for name, c := range map[string]struct {
		claim Claim
		in    Evidence
		want  State
	}{
		"passed":                      {Claim{Tests: []string{"go:a:TestOK"}}, e, Pass},
		"one of two failed":           {Claim{Tests: []string{"go:a:TestOK", "go:a:TestBad"}}, e, Fail},
		"one of two never ran":        {Claim{Tests: []string{"go:a:TestOK", "go:a:TestSkipped"}}, e, NotRun},
		"failed and never ran":        {Claim{Tests: []string{"go:a:TestSkipped", "go:a:TestBad"}}, e, Fail},
		"no results at all":           {Claim{Tests: []string{"go:a:TestOK"}}, Evidence{}, NotRun},
		"a smoke step":                {Claim{Tests: []string{"smoke:shell:it opens"}}, e, Pass},
		"a smoke that changed since":  {Claim{Tests: []string{"smoke:shell:it opens"}}, moved, NotRun},
		"a gap that is still there":   {Claim{Gap: "no", Tests: []string{"go:a:TestOK"}}, e, Fail},
		"a gap whose test failed":     {Claim{Gap: "no", Tests: []string{"go:a:TestBad"}}, e, Fail},
		"a gap whose test never ran":  {Claim{Gap: "no", Tests: []string{"go:a:TestSkipped"}}, e, NotRun},
		"an item that is not built":   {Claim{Waits: []string{"2.2"}}, e, Waits},
		"another repository":          {Claim{Elsewhere: "the book"}, e, NotRun},
		"a run nobody has recorded":   {Claim{Recorded: "cold-agent"}, e, NotRun},
		"a person's call":             {Claim{Judgment: "taste"}, e, Judgment},
		"a claim with nothing behind": {Claim{}, e, NotRun},
	} {
		if got, why := c.in.Decide(c.claim); got != c.want {
			t.Errorf("%s: %s (%s), want %s", name, got, why, c.want)
		}
	}
}

// A cell is the worst of its claims, so no pass can hide a claim that is not.
func TestCellIsItsWorstClaim(t *testing.T) {
	c, _ := load(t)
	pass := map[string]string{}
	for _, name := range c.Tests() {
		pass[name] = "pass"
	}
	c.Claims = append([]Claim(nil), c.Claims...)
	base := Evidence{Results: &Results{Outcomes: pass}}
	for _, cell := range Matrix(c, base) {
		worst := Pass
		for _, d := range cell.Claims {
			for _, s := range States {
				if s == d.State || s == worst {
					worst = s
					break
				}
			}
		}
		if cell.State != worst {
			t.Errorf("%s is %s and its worst claim is %s", cell.Key, cell.State, worst)
		}
	}
	// with nothing run, nothing passes
	for _, cell := range Matrix(c, Evidence{}) {
		if cell.State == Pass {
			t.Errorf("%s passes with no result", cell.Key)
		}
	}
	// one failure takes down every cell that rests on it, and only those
	const one = "go:cmd/webserver:TestMCPEveryRefusalNamesTheNextStep"
	pass[one] = "fail"
	for _, cell := range Matrix(c, base) {
		rests := false
		for _, d := range cell.Claims {
			for _, name := range d.Tests {
				rests = rests || name == one
			}
		}
		if rests && cell.State != Fail {
			t.Errorf("%s rests on a failed test and is %s", cell.Key, cell.State)
		}
	}
}

func TestChecksFileIsHeldToItsShape(t *testing.T) {
	needCheckout(t)
	raw := readRepo(t, ChecksFile)
	for what, edit := range map[string][2]string{
		"a cell with no claim":     {`"D/Tutorial": ["D2.lessons", "D5.class"]`, `"D/Tutorial": []`},
		"a claim that is not one":  {`"V/Landing": ["V2.one"]`, `"V/Landing": ["V2.two"]`},
		"another persona's check":  {`"V/Landing": ["V2.one"]`, `"V/Landing": ["V2.one", "A3.next"]`},
		"two fates":                {`"recorded": "cold-agent"`, `"recorded": "cold-agent", "judgment": "x"`},
		"a test that is no test":   {`"go:internal/tutorial:TestProgressIsAStateNotAnOrder"`, `"rust:internal/tutorial:x"`},
		"a field nothing reads":    {`"recorded": "cold-agent"`, `"recorded": "cold-agent", "status": "pass"`},
		"a check with no claim":    {`"C2": "a generated contract`, `"C9": "nothing", "C2": "a generated contract`},
		"a record nothing decides": {`"recorded": "cold-agent"`, `"recorded": "my word"`},
	} {
		edited := strings.Replace(raw, edit[0], edit[1], 1)
		if edited == raw {
			t.Errorf("%s: the edit changed nothing", what)
		}
		if _, err := ParseChecks([]byte(edited)); err == nil {
			t.Errorf("accepted %s", what)
		}
	}
	if _, err := ParseResults([]byte(`{"outcomes":{"go:a:TestX":"skip"}}`)); err == nil {
		t.Error("a skipped test was accepted as an outcome")
	}
}

const coldAgentSample = `{"format":1,"date":"2027-01-05","server":"https://pflow.xyz/mcp","build":"abc","initialize_sha256":"00","client":"a client 1.0","model":"a-model",
 "tasks":[{"task":"teach","calls":[{"tool":"pflow_tour","arguments":["tutorial"],"refused":false}]},
          {"task":"check","calls":[{"tool":"pflow_edit","arguments":["ops"],"refused":false},{"tool":"pflow_verify","arguments":["net","properties"],"refused":false}]}]}`

func TestColdAgentRun(t *testing.T) {
	for what, c := range map[string]struct {
		old, new string
		want     State
	}{
		"both right":                    {"", "", Pass},
		"the tour with no tutorial":     {`["tutorial"]`, `[]`, Fail},
		"a refused first call":          {`"arguments":["ops"],"refused":false`, `"arguments":["ops"],"refused":true`, Fail},
		"the wrong first tool":          {`"tool":"pflow_edit"`, `"tool":"pflow_skill"`, Fail},
		"a question that was not asked": {`"task":"check"`, `"task":"other"`, NotRun},
	} {
		run, err := ParseColdAgent([]byte(strings.Replace(coldAgentSample, c.old, c.new, 1)))
		if err != nil {
			t.Fatal(err)
		}
		if got, why := run.Decide(); got != c.want {
			t.Errorf("%s: %s (%s), want %s", what, got, why, c.want)
		}
	}
	for _, bad := range []string{`{}`, strings.Replace(coldAgentSample, `"build":"abc"`, `"build":""`, 1), strings.Replace(coldAgentSample, `"format":1`, `"format":1,"person":"x"`, 1)} {
		if _, err := ParseColdAgent([]byte(bad)); err == nil {
			t.Errorf("accepted %.80s", bad)
		}
	}
}

func TestSplice(t *testing.T) {
	page := "a\n" + Begin + "\nold\n" + End + "\nb\n"
	got, err := Splice(page, "new\n")
	if err != nil || got != "a\n"+Begin+"\n\nnew\n\n"+End+"\nb\n" {
		t.Errorf("%q %v", got, err)
	}
	if again, _ := Splice(got, "new\n"); again != got {
		t.Error("writing twice changes the page")
	}
	if _, err := Splice("no markers", "x"); err == nil {
		t.Error("a page with no markers was accepted")
	}
}
