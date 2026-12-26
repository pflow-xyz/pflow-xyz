package leancert

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pflow-xyz/go-pflow/verify"
)

// hostileNet names its places, transitions and itself with text that would
// run code if it reached the elaborator unescaped.
func hostileNet() map[string]any {
	evil := []string{
		"x\n#eval IO.println \"pwned\"",
		"»#eval IO.Process.run {cmd := \"id\"}",
		"-/ #eval IO.println 1 /-",
		"«",
		"run_cmd Lean.logInfo \"x\"",
		"a --\n#exit",
	}
	places := map[string]any{}
	for _, id := range evil {
		places[id] = map[string]any{"initial": []any{1.0}, "x": 0.0, "y": 0.0}
	}
	places["sink"] = map[string]any{"initial": []any{0.0}, "x": 0.0, "y": 0.0}
	trans := map[string]any{"initialize": map[string]any{"x": 0.0, "y": 0.0}, "go\n#eval 1": map[string]any{"x": 0.0, "y": 0.0}}
	arcs := []any{}
	for _, id := range evil[:2] {
		arcs = append(arcs,
			map[string]any{"@type": "Arrow", "source": id, "target": "go\n#eval 1", "weight": []any{1.0}},
		)
	}
	arcs = append(arcs, map[string]any{"@type": "Arrow", "source": "go\n#eval 1", "target": "sink", "weight": []any{1.0}})
	return map[string]any{"@context": "https://pflow.xyz/schema", "@type": "PetriNet",
		"name": "-/ #eval IO.println \"title\" /- --", "places": places, "transitions": trans, "arcs": arcs}
}

func TestLintAcceptsGoldens(t *testing.T) {
	for _, c := range loadCases(t) {
		if c.Refused {
			continue
		}
		b, err := os.ReadFile("testdata/" + c.Name + ".lean")
		if err != nil {
			t.Fatal(err)
		}
		if err := Lint(string(b)); err != nil {
			t.Errorf("%s: %v", c.Name, err)
		}
	}
}

func TestLintRefusesCode(t *testing.T) {
	base := "import PflowLean.Core\n\nopen Pflow\n"
	for _, bad := range []string{
		"#eval IO.println 1\n",
		"run_cmd pure ()\n",
		"import Lean\n",
		"import PflowLean.Core.Extra\n",
		"set_option maxHeartbeats 0\n",
		"theorem x : True := sorry\n",
		"axiom bad : False\n",
		"unsafe def f := 1\n",
		"@[implemented_by g] def f := 1\n",
		"macro \"x\" : term => `(1)\n",
		"/- a -/ #eval 1\n",
		"/- /- nested -/ -/ initialize foo : Nat ← pure 1\n",
		"def «a» := 1 #eval 2\n",
	} {
		if err := Lint(base + bad); err == nil {
			t.Errorf("Lint accepted %q", bad)
		}
	}
	for _, ok := range []string{
		"/- #eval IO.println 1 -/\n",
		"-- #eval 1\n",
		"def «#eval IO.println 1» := 1\n",
		"/-- `run_cmd` -/ def a := 1\n",
		"/- /- #eval -/ #eval -/\n",
	} {
		if err := Lint(base + ok); err != nil {
			t.Errorf("Lint refused %q: %v", ok, err)
		}
	}
}

// TestHostileNamesStayInert: whatever the ids and name say, the file the
// codegen writes passes Lint, and the remote spec regenerates it exactly.
func TestHostileNamesStayInert(t *testing.T) {
	doc := hostileNet()
	props := []verify.Property{{Kind: "bounded"}, {Kind: "deadlock-free"}}
	res, err := Generate(doc, props, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Lint(res.LeanSource); err != nil {
		t.Fatalf("%v\n%s", err, res.LeanSource)
	}
	spec, err := NewJobSpec(doc, props, Options{}, res)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(spec)
	var back JobSpec
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	src, err := back.Regenerate()
	if err != nil {
		t.Fatal(err)
	}
	if src != res.LeanSource {
		t.Fatal("regenerated file differs")
	}
	if os.Getenv("LEANCERT_WRITE_HOSTILE") != "" {
		_ = os.WriteFile(os.Getenv("LEANCERT_WRITE_HOSTILE"), []byte(src), 0o644)
	}
}

func TestRegenerateRefusesTamperedJob(t *testing.T) {
	c := loadCases(t)[0]
	res, err := Generate(c.Net, c.Properties, Options{})
	if err != nil {
		t.Fatal(err)
	}
	spec, err := NewJobSpec(c.Net, c.Properties, Options{}, res)
	if err != nil {
		t.Fatal(err)
	}
	other := *spec
	other.SourceSHA = strings.Repeat("0", 64)
	if _, err := other.Regenerate(); err == nil {
		t.Error("a job whose sha256 does not match the codegen was accepted")
	}
	other = *spec
	other.Version = "v9.9.9"
	if _, err := other.Regenerate(); err == nil {
		t.Error("a job for another pflow-lean version was accepted")
	}
	other = *spec
	other.Properties = make([]verify.Property, MaxJobProperties+1)
	if err := other.Validate(); err == nil {
		t.Error("too many properties accepted")
	}
	other = *spec
	other.Net = json.RawMessage(`{"places":{"` + strings.Repeat("a", MaxJobIDBytes+1) + `":{}}}`)
	if err := other.Validate(); err == nil {
		t.Error("an over-long id accepted")
	}
}

func testSpec(t *testing.T, i int) *JobSpec {
	t.Helper()
	c := loadCases(t)[0]
	props := append([]verify.Property{}, c.Properties...)
	props = append(props, verify.Property{Kind: "bounded"})
	props = props[:1+i%len(props)]
	res, err := Generate(c.Net, props, Options{MaxStates: 100 + i})
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewJobSpec(c.Net, props, Options{MaxStates: 100 + i}, res)
	if err != nil {
		t.Fatal(err)
	}
	s.SourceSHA = SourceKey(res.LeanSource + strings.Repeat(" ", i)) // distinct keys for the queue
	return s
}

func TestQueueFlow(t *testing.T) {
	dir := t.TempDir()
	q := &Queue{Dir: dir, MaxPerClient: 2, MaxPending: 3}
	s := testSpec(t, 0)
	key, res, err := q.Submit(s, "a")
	if err != nil || res != nil || key != s.SourceSHA {
		t.Fatalf("submit: %v %v", res, err)
	}
	if k2, _, _ := q.Submit(s, "b"); k2 != key {
		t.Fatal("the same file queued twice")
	}
	if st, _ := q.Status(key); st != JobPending {
		t.Fatalf("status %s", st)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if c := q.Claim(ctx, "w", []string{"v0.0.0"}, nil); c != nil {
		t.Fatal("claimed a job for another version")
	}
	c := q.Claim(context.Background(), "w", []string{LibraryVersion}, nil)
	if c == nil || c.Key != key {
		t.Fatal("no claim")
	}
	if st, _ := q.Status(key); st != JobRunning {
		t.Fatalf("status %s", st)
	}
	if err := q.Complete(key, "wrong", "w", Outcome{Checked: CheckPass}, time.Second); err != ErrBadLease {
		t.Fatalf("bad lease: %v", err)
	}
	done := make(chan *RemoteResult)
	go func() { done <- q.Wait(context.Background(), key) }()
	if err := q.Complete(key, c.Lease, "w", Outcome{Checked: CheckPass}, time.Second); err != nil {
		t.Fatal(err)
	}
	if r := <-done; r == nil || r.Checked != CheckPass || r.Worker != "w" {
		t.Fatalf("wait: %+v", r)
	}
	// The cache answers from disk in a fresh queue.
	q2 := &Queue{Dir: dir}
	if _, r, _ := q2.Submit(s, "a"); r == nil || r.Checked != CheckPass {
		t.Fatal("cached result not found on disk")
	}
	// Caps: per client, then overall.
	if _, _, err := q.Submit(testSpec(t, 1), "c"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := q.Submit(testSpec(t, 2), "c"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := q.Submit(testSpec(t, 3), "c"); err != ErrClientFull {
		t.Fatalf("per-client cap: %v", err)
	}
	if _, _, err := q.Submit(testSpec(t, 4), "d"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := q.Submit(testSpec(t, 5), "e"); err != ErrQueueFull {
		t.Fatalf("queue cap: %v", err)
	}
}

func TestQueueLeaseExpiry(t *testing.T) {
	q := &Queue{Lease: 10 * time.Millisecond, MaxClaims: 2}
	s := testSpec(t, 0)
	key, _, _ := q.Submit(s, "a")
	for i := 0; i < 2; i++ {
		if c := q.Claim(context.Background(), "w", nil, nil); c == nil {
			t.Fatalf("claim %d", i)
		}
		time.Sleep(20 * time.Millisecond)
	}
	q.mu.Lock()
	q.expireLocked(time.Now())
	q.mu.Unlock()
	st, r := q.Status(key)
	if st != JobDone || r.Checked != CheckSkipped {
		t.Fatalf("a job lost twice: %s %+v", st, r)
	}
	// Skipped is not cached as an answer: a new request queues it again.
	if _, r, _ := q.Submit(s, "a"); r != nil {
		t.Fatal("skipped result served from cache")
	}
}

// Only a pass leaves a certificate proved or refuted: a fail voids it, and
// anything else (pending, skipped, a word not known here) is unchecked.
func TestSettle(t *testing.T) {
	for checked, want := range map[string][3]string{ // the status of a proved, a refuted and an uncertified property
		CheckPass:    {Proved, Refuted, Unknown},
		CheckFail:    {Unknown, Unknown, Unknown},
		CheckPending: {Unchecked, Unchecked, Unknown},
		CheckSkipped: {Unchecked, Unchecked, Unknown},
		"":           {Unchecked, Unchecked, Unknown},
		"new-word":   {Unchecked, Unchecked, Unknown},
	} {
		r := &Result{Properties: []PropResult{
			{Status: Proved, Certificate: CertInvariant},
			{Status: Refuted, Certificate: CertWitness},
			{Status: Unknown, Note: "too big"},
		}}
		unchecked := r.Settle(checked)
		if unchecked != (want[0] == Unchecked) {
			t.Errorf("%q: unchecked %v", checked, unchecked)
		}
		for i, was := range []string{Proved, Refuted, ""} {
			p := r.Properties[i]
			if p.Status != want[i] {
				t.Errorf("%q: property %d is %q, want %q", checked, i, p.Status, want[i])
			}
			if p.Status != Unchecked {
				was = ""
			}
			if p.IfPasses != was {
				t.Errorf("%q: property %d: if_lean_passes %q, want %q", checked, i, p.IfPasses, was)
			}
		}
		if r.Properties[2].Note != "too big" {
			t.Errorf("%q: the uncertified property lost its note", checked)
		}
	}
}
