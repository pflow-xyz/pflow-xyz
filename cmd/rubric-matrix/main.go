// Command rubric-matrix records what the tests behind the persona rubric do
// and writes the matrix into docs/personas.md (docs/roadmap-rubric.md item
// 3.5; internal/rubric decides it).
//
//	go run ./cmd/rubric-matrix                         write the page from the recorded results
//	go run ./cmd/rubric-matrix -record go,deno,smoke   run those tests first and record them
//
// Run it from the repository's root. A kind of test that is not recorded this
// time keeps its last record. A test that is skipped or never reached gets no
// record, which reads as "not run". The Go tests that need Lean are skipped
// without PFLOW_LEAN_DIR (docs/lean-service.md); the smokes need Chrome.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pflow-xyz/pflow-xyz/internal/rubric"
)

func main() {
	record := flag.String("record", "", "the kinds of test to run and record: a comma list of go, deno and smoke")
	flag.Parse()
	if err := run(*record); err != nil {
		fmt.Fprintln(os.Stderr, "rubric-matrix:", err)
		os.Exit(1)
	}
}

func run(record string) error {
	checks, ev, err := rubric.Load(".")
	if err != nil {
		return err
	}
	res := ev.Results
	if res == nil {
		res = &rubric.Results{}
	}
	if res.Runs == nil {
		res.Runs = map[string]rubric.Run{}
	}
	if res.Outcomes == nil {
		res.Outcomes = map[string]string{}
	}
	if res.Smokes == nil {
		res.Smokes = map[string]string{}
	}
	named := checks.Tests()
	for name := range res.Outcomes {
		if !slices.Contains(named, name) {
			delete(res.Outcomes, name)
		}
	}
	if record != "" {
		commit, err := cleanCommit()
		if err != nil {
			return err
		}
		// The Go tests embed internal/static/public, a copy of public/ that git
		// ignores: left from another commit it would be the wrong pages' results.
		if out, err := exec.Command("make", "build").CombinedOutput(); err != nil {
			return fmt.Errorf("make build: %v: %s", err, tail(out))
		}
		for _, kind := range strings.Split(record, ",") {
			runKind, ok := map[string]func(map[string][]string) (map[string]string, error){"go": runGo, "deno": runDeno, "smoke": runSmokes}[kind]
			if !ok {
				return fmt.Errorf("-record %s: a kind is go, deno or smoke", kind)
			}
			where := map[string][]string{}
			for _, name := range named {
				if t, _ := rubric.ParseTest(name); t.Kind == kind {
					where[t.In] = append(where[t.In], t.Name)
				}
			}
			got, err := runKind(where)
			if err != nil {
				return fmt.Errorf("%s: %w", kind, err)
			}
			res.Runs[kind] = rubric.Run{Commit: commit, Date: time.Now().UTC().Format("2006-01-02")}
			for in, names := range where {
				for _, name := range names {
					key := kind + ":" + in + ":" + name
					delete(res.Outcomes, key)
					switch got[key] {
					case "pass", "fail":
						res.Outcomes[key] = got[key]
					}
					if got[key] != "pass" {
						fmt.Printf("%-8s %s\n", map[string]string{"fail": "FAILED"}[got[key]]+map[bool]string{true: "not run"}[got[key] == ""], key)
					}
				}
				if kind == "smoke" {
					if res.Smokes[in], err = rubric.SmokeSum(".", in); err != nil {
						return err
					}
				}
			}
		}
		raw, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			return err
		}
		// Names have < and > in them; keep them readable in the diff.
		raw = []byte(strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&").Replace(string(raw)))
		if err := os.WriteFile(rubric.ResultsFile, append(raw, '\n'), 0o644); err != nil {
			return err
		}
	}
	ev.Results = res
	page, err := os.ReadFile(rubric.PageFile)
	if err != nil {
		return err
	}
	next, err := rubric.Splice(string(page), rubric.Render(checks, ev))
	if err != nil {
		return err
	}
	if err := os.WriteFile(rubric.PageFile, []byte(next), 0o644); err != nil {
		return err
	}
	n := rubric.Counts(rubric.Matrix(checks, ev))
	fmt.Printf("%s: %d pass, %d judgment, %d waits, %d fail, %d not run\n", rubric.PageFile, n[rubric.Pass], n[rubric.Judgment], n[rubric.Waits], n[rubric.Fail], n[rubric.NotRun])
	return nil
}

// cleanCommit is HEAD, refused when anything but this command's own output has
// changed since: a record names the commit whose tests ran.
func cleanCommit() (string, error) {
	out, err := exec.Command("git", "status", "--porcelain").Output()
	if err != nil {
		return "", fmt.Errorf("git status: %w", err)
	}
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if len(line) > 3 && line[3:] != rubric.ResultsFile && line[3:] != rubric.PageFile {
			return "", fmt.Errorf("commit first: %s is not committed, and the record names the commit its tests ran on", line[3:])
		}
	}
	head, err := exec.Command("git", "rev-parse", "HEAD").Output()
	return strings.TrimSpace(string(head)), err
}

func keys(m map[string][]string) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func runGo(where map[string][]string) (map[string]string, error) {
	got := map[string]string{}
	for _, pkg := range keys(where) {
		tops := map[string]bool{}
		for _, name := range where[pkg] {
			top, _, _ := strings.Cut(name, "/")
			tops[regexp.QuoteMeta(top)] = true
		}
		var pattern []string
		for top := range tops {
			pattern = append(pattern, top)
		}
		sort.Strings(pattern)
		cmd := exec.Command("go", "test", "-json", "-count=1", "-run", "^("+strings.Join(pattern, "|")+")$", "./"+pkg)
		cmd.Stderr = os.Stderr
		out, runErr := cmd.Output()
		events := 0
		sc := bufio.NewScanner(bytes.NewReader(out))
		sc.Buffer(nil, 16<<20)
		for sc.Scan() {
			var ev struct{ Action, Test string }
			if json.Unmarshal(sc.Bytes(), &ev) != nil || ev.Test == "" {
				continue
			}
			events++
			if ev.Action == "pass" || ev.Action == "fail" {
				got["go:"+pkg+":"+ev.Test] = ev.Action
			}
		}
		if events == 0 {
			return nil, fmt.Errorf("no test of ./%s ran (%v): %s", pkg, runErr, tail(out))
		}
	}
	return got, nil
}

func runDeno(where map[string][]string) (map[string]string, error) {
	got := map[string]string{}
	dir, err := os.MkdirTemp("", "rubric-deno-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for _, file := range keys(where) {
		report := filepath.Join(dir, "junit.xml")
		os.Remove(report)
		out, runErr := exec.Command("deno", "test", "--allow-read", "--junit-path="+report, file).CombinedOutput()
		raw, err := os.ReadFile(report)
		if err != nil {
			return nil, fmt.Errorf("no test of %s ran (%v): %s", file, runErr, tail(out))
		}
		var doc struct {
			Suites []struct {
				Cases []struct {
					Name    string    `xml:"name,attr"`
					Failure *struct{} `xml:"failure"`
					Error   *struct{} `xml:"error"`
					Skipped *struct{} `xml:"skipped"`
				} `xml:"testcase"`
			} `xml:"testsuite"`
		}
		if err := xml.Unmarshal(raw, &doc); err != nil {
			return nil, err
		}
		for _, s := range doc.Suites {
			for _, c := range s.Cases {
				switch {
				case c.Skipped != nil:
				case c.Failure != nil || c.Error != nil:
					got["deno:"+file+":"+c.Name] = "fail"
				default:
					got["deno:"+file+":"+c.Name] = "pass"
				}
			}
		}
	}
	return got, nil
}

// runSmokes runs the smokes through scripts/smoke-gate.sh with SMOKE_STEPS=1,
// which makes each print the steps that held as well as the ones that did not,
// so a step a smoke never reached is not taken for a pass.
func runSmokes(where map[string][]string) (map[string]string, error) {
	got := map[string]string{}
	dir, err := os.MkdirTemp("", "rubric-smoke-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	cmd := exec.Command("scripts/smoke-gate.sh")
	cmd.Env = append(os.Environ(), "SMOKE_STEPS=1", "SMOKES="+strings.Join(keys(where), " "), "TMPDIR="+dir)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	runErr := cmd.Run()
	for smoke, names := range where {
		logs, _ := filepath.Glob(filepath.Join(dir, "pflow-smoke.*", smoke+".log"))
		if len(logs) != 1 {
			return nil, fmt.Errorf("the %s smoke left no log (%v)", smoke, runErr)
		}
		raw, err := os.ReadFile(logs[0])
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			key := "smoke:" + smoke + ":" + name
			for _, line := range strings.Split(string(raw), "\n") {
				if line == "  FAIL "+name || strings.HasPrefix(line, "  FAIL "+name+": ") {
					got[key] = "fail"
				}
				if line == "  ok "+name && got[key] == "" {
					got[key] = "pass"
				}
			}
		}
	}
	return got, nil
}

func tail(out []byte) string {
	if len(out) > 1500 {
		out = out[len(out)-1500:]
	}
	return string(out)
}
