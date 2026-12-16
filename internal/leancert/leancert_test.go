package leancert

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pflow-xyz/go-pflow/verify"
)

var update = flag.Bool("update", false, "rewrite the golden .lean and .json files")

type testCase struct {
	Name       string            `json:"name"`
	Net        map[string]any    `json:"net"`
	Properties []verify.Property `json:"properties"`
	Refused    bool              `json:"refused"`
	Mathlib    bool              `json:"mathlib"` // restate over Mathlib: the file needs the verify package
	MaxStates  int               `json:"max_states,omitempty"`
}

func loadCases(t *testing.T) []testCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cs []testCase
	if err := json.Unmarshal(raw, &cs); err != nil {
		t.Fatal(err)
	}
	return append(cs, generatedCases()...)
}

func golden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/leancert -update)", err)
	}
	if string(want) != string(got) {
		t.Errorf("%s drifted from the codegen (run go test ./internal/leancert -update and review the diff)", path)
	}
}

// TestGolden: codegen is deterministic and its output is reviewed, byte for
// byte, in testdata/<case>.lean and testdata/<case>.json.
func TestGolden(t *testing.T) {
	for _, c := range loadCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			opt := Options{Mathlib: c.Mathlib, MaxStates: c.MaxStates}
			res, err := Generate(c.Net, c.Properties, opt)
			if c.Refused {
				var r *Refusal
				if !errors.As(err, &r) {
					t.Fatalf("want a refusal, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			again, _ := Generate(c.Net, c.Properties, opt)
			if again.LeanSource != res.LeanSource {
				t.Fatal("codegen is not deterministic")
			}
			// Core alone unless the file needs the verification package.
			wantReq := RequiresCore
			if c.Mathlib {
				wantReq = RequiresVerify
			}
			if res.Requires != wantReq || needsVerify(res.LeanSource) != (wantReq == RequiresVerify) {
				t.Fatalf("requires %s (imports verify: %v), want %s", res.Requires, needsVerify(res.LeanSource), wantReq)
			}
			golden(t, filepath.Join("testdata", c.Name+".lean"), []byte(res.LeanSource))
			props, _ := json.MarshalIndent(res.Properties, "", "  ")
			golden(t, filepath.Join("testdata", c.Name+".json"), append(props, '\n'))
		})
	}
}

// TestGoldenChecksInLean runs the kernel on every golden file: Core-only
// files against a built pflow-lean (PFLOW_LEAN_DIR), the others against its
// built verification package (PFLOW_LEAN_VERIFY_DIR). CI provides both.
func TestGoldenChecksInLean(t *testing.T) {
	ch := CheckerFromEnv()
	if ch.Dir == "" {
		t.Skip("PFLOW_LEAN_DIR unset: no pflow-lean to check against")
	}
	ch.Timeout = 3 * time.Minute
	for _, c := range loadCases(t) {
		if c.Refused {
			continue
		}
		if c.Mathlib && ch.VerifyDir == "" {
			t.Logf("%s: skipped, PFLOW_LEAN_VERIFY_DIR unset", c.Name)
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("testdata", c.Name+".lean"))
			if err != nil {
				t.Fatal(err)
			}
			out := ch.Check(context.Background(), string(src))
			if out.Checked != CheckPass {
				t.Fatalf("%s: %s\n%s", c.Name, out.Checked, out.Output)
			}
		})
	}
}

func TestRefusals(t *testing.T) {
	base := func() map[string]any {
		return map[string]any{
			"places":      map[string]any{"a": map[string]any{"initial": []any{1.0}}},
			"transitions": map[string]any{"t": map[string]any{}},
			"arcs":        []any{map[string]any{"source": "a", "target": "t", "weight": []any{1.0}}},
		}
	}
	for name, mut := range map[string]func(map[string]any){
		"guard":   func(d map[string]any) { d["transitions"].(map[string]any)["t"].(map[string]any)["guard"] = "a > 0" },
		"data":    func(d map[string]any) { d["places"].(map[string]any)["a"].(map[string]any)["kind"] = "data" },
		"colours": func(d map[string]any) { d["token"] = []any{"red", "blue"} },
	} {
		d := base()
		mut(d)
		_, err := Generate(d, []verify.Property{{Kind: verify.KindBounded}}, Options{})
		var r *Refusal
		if !errors.As(err, &r) {
			t.Errorf("%s: want a refusal, got %v", name, err)
		}
	}
	if _, err := Generate(base(), []verify.Property{{Kind: verify.KindBounded}}, Options{}); err != nil {
		t.Errorf("plain net refused: %v", err)
	}
	// Read arcs, inhibitor arcs and binding capacities are stated (ANet), not refused.
	for name, mut := range map[string]func(map[string]any){
		"capacity": func(d map[string]any) {
			// t consumes one token and puts back two: the capacity binds.
			d["places"].(map[string]any)["a"].(map[string]any)["capacity"] = []any{2.0}
			d["arcs"] = append(d["arcs"].([]any), map[string]any{"source": "t", "target": "a", "weight": []any{2.0}})
		},
		"inhibitor": func(d map[string]any) {
			d["arcs"] = append(d["arcs"].([]any), map[string]any{"source": "a", "target": "t", "weight": []any{3.0}, "inhibitTransition": true})
		},
		"read": func(d map[string]any) {
			d["arcs"] = append(d["arcs"].([]any), map[string]any{"source": "t", "target": "a", "weight": []any{1.0}, "inhibitTransition": true})
		},
	} {
		d := base()
		mut(d)
		res, err := Generate(d, []verify.Property{{Kind: verify.KindBounded}}, Options{})
		if err != nil {
			t.Errorf("%s: refused: %v", name, err)
			continue
		}
		if !strings.Contains(res.LeanSource, "abbrev net : ANet T") {
			t.Errorf("%s: the Lean net is not an ANet", name)
		}
	}
}

func TestLeanNames(t *testing.T) {
	got := leanNames([]string{"ok", "rec", "a-b", "p1", "x«y", ""}, "p")
	want := []string{"ok", "p1_", "«a-b»", "p1", "p4", "p5"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("leanNames[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
