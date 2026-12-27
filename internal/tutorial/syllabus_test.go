package tutorial

import (
	"encoding/json"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/pflow-xyz/go-pflow/parser"
	"github.com/pflow-xyz/go-pflow/reachability"
	"github.com/pflow-xyz/go-pflow/verify"

	"github.com/pflow-xyz/pflow-xyz/internal/ontology"
)

func pathA(t *testing.T) *Syllabus {
	t.Helper()
	cat, err := ontology.Load()
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(cat, "A")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// everyPath runs a check on each path of the ontology that has lessons.
func everyPath(t *testing.T, check func(t *testing.T, s *Syllabus)) {
	t.Helper()
	cat, err := ontology.Load()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, p := range cat.Paths {
		s, err := New(cat, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Lessons) > 0 {
			n++
			t.Run(p.ID, func(t *testing.T) { check(t, s) })
		}
	}
	if n != 6 {
		t.Errorf("%d paths have lessons", n)
	}
}

// A level is reached by lessons, so a path that counts toward one has all of its
// lessons: nobody is told they reached a level they saw half of.
func TestAPathHasAllOfALevelOrNoneOfIt(t *testing.T) {
	cat, _ := ontology.Load()
	everyPath(t, func(t *testing.T, s *Syllabus) {
		for _, lv := range s.Levels {
			for _, l := range cat.Lessons {
				if _, on := s.Lesson(l.ID); contains(l.Levels, lv.ID) && !on {
					t.Errorf("path %s counts toward %s without its lesson %s", s.Path.ID, lv.ID, l.ID)
				}
			}
		}
	})
}

// The curriculum is checked with the tools a learner is taught: the syllabus is
// 1-safe, every transition (so every lesson, review and level) fires in some
// reachable marking, and the state with everything learned and nothing shaky
// can still be reached from every state.
func TestSyllabusIsSafeAndEveryLessonIsLive(t *testing.T) {
	if s := pathA(t); len(s.Lessons) != 8 || len(s.Levels) != 2 {
		t.Fatalf("path A has %d lessons and %d levels", len(s.Lessons), len(s.Levels))
	}
	everyPath(t, safeAndLive)
}

func safeAndLive(t *testing.T, s *Syllabus) {
	// Without the declared capacities, so that 1-safe is a fact about the arcs
	// and not a limit the engine enforces.
	doc := s.Net(Marking{})
	for _, p := range doc["places"].(map[string]any) {
		delete(p.(map[string]any), "capacity")
	}
	for name, d := range map[string]map[string]any{"as written": s.Net(Marking{}), "without capacities": doc} {
		raw, _ := json.Marshal(d)
		net, err := parser.FromJSON(raw)
		if err != nil {
			t.Fatalf("%s: go-pflow cannot read the syllabus: %v", name, err)
		}
		props := []verify.Property{}
		for id := range net.Places {
			props = append(props, verify.Property{Kind: verify.KindInvariant, Expr: id + " <= 1"})
		}
		res := reachability.NewAnalyzer(net).WithMaxStates(200000).Analyze()
		if res.Truncated {
			t.Fatalf("%s: the state space was cut at %d", name, res.StateCount)
		}
		for id, most := range res.MaxTokens {
			if most > 1 {
				t.Errorf("%s: %s can hold %d", name, id, most)
			}
		}
		if !res.QuasiLive || len(res.DeadTrans) > 0 {
			t.Errorf("%s: these can never happen: %v", name, res.DeadTrans)
		}
		// The only place to stop moving is the end: everything learned, nothing
		// shaky, every level reached. No choice walls a lesson off.
		if len(res.DeadMarkings) != 1 {
			t.Fatalf("%s: %d markings with nothing left to do", name, len(res.DeadMarkings))
		}
		for id, n := range res.DeadMarkings[0].Marking {
			if want := !strings.HasPrefix(id, "shaky."); (n == 1) != want {
				t.Errorf("%s: the end has %s at %d", name, id, n)
			}
		}
		t.Logf("%s: %d states, %d places, %d transitions", name, res.StateCount, len(props), len(net.Transitions))
	}
}

// From every reachable state each lesson not yet learned can still be learned:
// no choice a learner makes walls off a lesson or a level.
func TestSyllabusNeverWallsAnyoneOff(t *testing.T) { everyPath(t, neverWalled) }

func neverWalled(t *testing.T, s *Syllabus) {
	rng := rand.New(rand.NewSource(1))
	for range 40 {
		m := Marking{}
		for step := 0; ; step++ {
			enabled, err := s.Enabled(m)
			if err != nil {
				t.Fatal(err)
			}
			if len(enabled) == 0 {
				break // a walk ends only when everything is done
			}
			if m, _, err = s.Fire(m, enabled[rng.Intn(len(enabled))]); err != nil {
				t.Fatal(err)
			}
			if step > 100 {
				t.Fatal("a walk through the syllabus does not end")
			}
		}
		p := s.Progress(m)
		if len(p.Learned) != len(s.Lessons) || len(p.Shaky) != 0 {
			t.Fatalf("a walk ended early: %v", m)
		}
		for _, lv := range s.Levels {
			if m["reached."+lv.ID] != 1 {
				t.Fatalf("a walk ended without %s: %v", lv.ID, m)
			}
		}
	}
}

// A lesson that needs something not on the path, or needs itself, does not build
// or is not live: the build fails, not a learner.
func TestSyllabusCatchesABrokenCurriculum(t *testing.T) {
	cat, _ := ontology.Load()
	broken := *cat
	broken.Lessons = append([]ontology.Lesson{}, cat.Lessons...)
	broken.Lessons[0].Needs = []string{"nowhere"}
	if _, err := New(&broken, "A"); err == nil || !strings.Contains(err.Error(), "nowhere") {
		t.Errorf("a missing prerequisite built: %v", err)
	}
	broken.Lessons[0].Needs = []string{broken.Lessons[1].ID} // a circle
	s, err := New(&broken, "A")
	if err != nil {
		t.Fatal(err)
	}
	net, _ := s.petri(Marking{})
	if res := reachability.NewAnalyzer(net).Analyze(); len(res.DeadTrans) == 0 {
		t.Error("two lessons that need each other are not reported as never happening")
	}
}

func TestProgressIsAStateNotAnOrder(t *testing.T) {
	s := pathA(t)
	walk := func(ts ...string) string {
		m := Marking{}
		for _, id := range ts {
			var err error
			if m, _, err = s.Fire(m, id); err != nil {
				t.Fatalf("%s: %v", id, err)
			}
		}
		cid, err := s.StateCID(m)
		if err != nil {
			t.Fatal(err)
		}
		// and the lists a learner carries come back to the same state
		back, err := s.At(s.Progress(m))
		if err != nil || !reflect.DeepEqual(back, m) {
			t.Fatalf("progress %v reads back as %v (%v)", s.Progress(m), back, err)
		}
		return cid
	}
	a := walk("learn.tokens.hit", "learn.enabled.hit", "learn.stuck.hit", "learn.weights.hit")
	b := walk("learn.tokens.hit", "learn.enabled.hit", "learn.weights.hit", "learn.stuck.hit")
	if a != b {
		t.Errorf("the same lessons in another order: %s and %s", a, b)
	}
	if c := walk("learn.tokens.hit", "learn.enabled.miss"); c == walk("learn.tokens.hit", "learn.enabled.hit") {
		t.Error("a shaky lesson has the same state as a sure one")
	}
	if c := walk("learn.tokens.hit", "learn.enabled.miss", "review.enabled"); c != walk("learn.tokens.hit", "learn.enabled.hit") {
		t.Error("a review does not lead to the state a hit leads to")
	}
	if walk() != s.CID {
		t.Error("nothing learned is not the syllabus itself")
	}
	x, err1 := s.At(Progress{Learned: []string{"enabled", "tokens"}})
	y, err2 := s.At(Progress{Learned: []string{"tokens", "enabled", "tokens"}})
	if err1 != nil || err2 != nil || !reflect.DeepEqual(x, y) {
		t.Errorf("order or a repeat changes the state: %v %v", x, y)
	}
}

func TestProgressThatCannotHaveHappenedIsRefused(t *testing.T) {
	s := pathA(t)
	for _, c := range []struct {
		p    Progress
		want string
	}{
		{Progress{Learned: []string{"stuck"}}, "without enabled"},
		{Progress{Learned: []string{"zebra"}}, "the lessons are tokens, enabled"},
		{Progress{Shaky: []string{"tokens"}}, "leave it out of shaky"},
		{Progress{Shaky: []string{"zebra"}}, "the lessons are"},
	} {
		if _, err := s.At(c.p); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, want %q", c.p, err, c.want)
		}
	}
}

func placementTable(t *testing.T) (*Table, string) {
	t.Helper()
	file, err := filepath.Abs("../../public/placement.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	table, err := ParseTable(raw)
	if err != nil {
		t.Fatal(err)
	}
	return table, filepath.Dir(file)
}

// The page and the tool place a person the same way, for every combination of
// answers, skipped ones included.
func TestPlacementAgreesWithThePage(t *testing.T) {
	table, public := placementTable(t)
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	combos := []map[string]string{{}}
	for _, q := range table.Questions {
		next := []map[string]string{}
		for _, c := range combos {
			next = append(next, c)
			for _, a := range q.Answers {
				with := map[string]string{q.ID: a.ID}
				for k, v := range c {
					with[k] = v
				}
				next = append(next, with)
			}
		}
		combos = next
	}
	in, _ := json.Marshal(combos)
	cmd := exec.Command(node, "--input-type=module", "-e", `
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const dir = process.argv[1];
const { place } = await import(pathToFileURL(dir + '/petri-place.js').href);
const table = JSON.parse(readFileSync(dir + '/placement.json', 'utf8'));
const combos = JSON.parse(readFileSync(0, 'utf8'));
console.log(JSON.stringify(combos.map((c) => place(table, c))));`, public)
	cmd.Stdin = strings.NewReader(string(in))
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var page []struct {
		Answers   map[string]string
		Given     []string
		Persona   string
		Level     string
		Start     []string
		Path      string
		Words     string
		Toolchain *string
		Example   *string
		Reasons   []string
	}
	if err := json.Unmarshal(out, &page); err != nil {
		t.Fatal(err)
	}
	if len(page) != len(combos) || len(combos) < 800 {
		t.Fatalf("%d combinations, %d placements from the page", len(combos), len(page))
	}
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	for i, c := range combos {
		got, err := table.Place(c)
		if err != nil {
			t.Fatal(err)
		}
		p := page[i]
		if got.Persona != p.Persona || got.Depth != p.Level || got.Path != p.Path || got.Words != p.Words || got.Toolchain != str(p.Toolchain) || got.Example != str(p.Example) ||
			!reflect.DeepEqual(got.Start, p.Start) || !reflect.DeepEqual(got.Reasons, p.Reasons) || !reflect.DeepEqual(got.Answers, p.Answers) || !reflect.DeepEqual(got.Given, p.Given) {
			t.Fatalf("%v: the tool says %+v, the page says %+v", c, got, p)
		}
	}
}

func TestPlacementReadsALinkAndRefusesUnknownAnswers(t *testing.T) {
	table, _ := placementTable(t)
	for _, link := range []string{"goal:contract,depth:built,code:go,ai:claude", "#place=goal:contract,depth:built,code:go,ai:claude"} {
		given, err := table.ParseFragment(link)
		if err != nil {
			t.Fatal(err)
		}
		p, err := table.Place(given)
		if err != nil || p.Persona != "P2" || p.Depth != "model" || p.Toolchain != "go" || len(p.Start) != 2 {
			t.Errorf("%s: %+v (%v)", link, p, err)
		}
	}
	if _, err := table.ParseFragment("contract"); err == nil || !strings.Contains(err.Error(), "goal:workflow") {
		t.Errorf("not a pair: %v", err)
	}
	if _, err := table.Place(map[string]string{"goal": "fly"}); err == nil || !strings.Contains(err.Error(), "the answers are understand") {
		t.Errorf("unknown answer: %v", err)
	}
	if _, err := table.Place(map[string]string{"age": "7"}); err == nil || !strings.Contains(err.Error(), "the questions are goal") {
		t.Errorf("unknown question: %v", err)
	}
	ids := []string{}
	for id := range table.Personas {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if strings.Join(ids, "") != "P1P2P3P4P5P6" {
		t.Errorf("personas %v", ids)
	}
}
