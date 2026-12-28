package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/pflow-xyz/pflow-xyz/internal/leancert"
)

func readCertificates(t *testing.T) certsFile {
	t.Helper()
	var c certsFile
	if err := json.Unmarshal([]byte(readRepoFile(t, "public/"+certsIndex)), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// leanToolchain is the Lean that a pflow-lean checkout runs: lake reads the
// same file. A checkout without one leaves the answer unnamed, so it is refused.
func leanToolchain(dir string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "lean-toolchain"))
	if err != nil {
		return "", fmt.Errorf("PFLOW_LEAN_DIR does not say which Lean it runs: %v", err)
	}
	name := strings.TrimSpace(string(raw))
	if name == "" {
		return "", fmt.Errorf("%s/lean-toolchain is empty", dir)
	}
	return name, nil
}

func TestLeanToolchainIsRequired(t *testing.T) {
	dir := t.TempDir()
	if got, err := leanToolchain(dir); err == nil {
		t.Errorf("no lean-toolchain file reads as %q", got)
	}
	for text, want := range map[string]string{"\n": "", "leanprover/lean4:v4.33.0\n": "leanprover/lean4:v4.33.0"} {
		if err := os.WriteFile(filepath.Join(dir, "lean-toolchain"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := leanToolchain(dir); got != want || (err == nil) != (want != "") {
			t.Errorf("%q reads as %q, %v", text, got, err)
		}
	}
}

// PFLOW_UPDATE_CERTS=1 with PFLOW_LEAN_DIR set (make catalog-certs) writes the
// files, asking the Lean kernel about each one. Every other run holds what is
// committed to what the codegen writes, with the recorded answer in place of
// the kernel's: it counts only for the bytes it was given for.
func TestCertificatesAreCurrent(t *testing.T) {
	checker := leancert.CheckerFromEnv()
	checker.Timeout = 3 * time.Minute
	update := os.Getenv("PFLOW_UPDATE_CERTS") == "1"
	if update && checker.Dir == "" {
		t.Fatal("PFLOW_LEAN_DIR unset: a certificate is written only when the Lean kernel has accepted it")
	}
	var recorded certsFile
	toolchain := ""
	if update {
		var err error
		if toolchain, err = leanToolchain(checker.Dir); err != nil {
			t.Fatal(err)
		}
	} else {
		recorded = readCertificates(t)
	}
	files, err := buildCertificates(teachingNets(t), func(net, source string) (kernelAnswer, error) {
		if update {
			out := checker.Check(context.Background(), source)
			t.Logf("%s: %s", net, out.Checked)
			return kernelAnswer{out.Checked, time.Now().Format(time.DateOnly), toolchain}, nil
		}
		e, ok := recorded.entry(net)
		if !ok || e.Lean.SHA256 != leancert.SourceKey(source) {
			t.Errorf("%s: the recorded Lean answer is for other bytes (run `make catalog-certs`)", net)
		}
		return kernelAnswer{e.Lean.Checked, e.Lean.On, e.Lean.Toolchain}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	listed := readRepoFile(t, "public/files.bzl")
	for name, want := range files {
		file := filepath.Join(catalogPublic, name)
		if update {
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, want, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := os.ReadFile(file); err != nil || !bytes.Equal(got, want) {
			t.Errorf("public/%s is not what the codegen writes (run `make catalog-certs`): %v", name, err)
		}
		if !strings.Contains(listed, `"`+name+`"`) {
			t.Errorf("public/files.bzl does not list %q", name)
		}
	}
	onDisk, _ := filepath.Glob(filepath.Join(catalogPublic, catalogDir, "certs", "*"))
	if len(onDisk) != len(files)-1 {
		t.Errorf("%d files under public/%s/certs, %d certificates", len(onDisk), catalogDir, len(files)-1)
	}
	c := readCatalog(t)
	for _, e := range readCertificates(t).Certificates {
		found := false
		for _, n := range c.Teaching {
			found = found || n.ID == e.Net && n.Net.CID == e.CID
		}
		if !found {
			t.Errorf("%s names %s, which is not that net's CID in the catalog", e.Net, e.CID)
		}
	}
}

// A file the kernel did not accept is never a certificate, whatever it says;
// nor is one whose answer does not name its Lean.
func TestCertificatesNeedTheKernelsYes(t *testing.T) {
	for _, answer := range []string{leancert.CheckFail, leancert.CheckSkipped, ""} {
		if files, err := buildCertificates(teachingNets(t), func(string, string) (kernelAnswer, error) {
			return kernelAnswer{answer, "2026-01-01", "leanprover/lean4:v4.33.0"}, nil
		}); err == nil || files != nil {
			t.Errorf("an answer of %q wrote %d files", answer, len(files))
		}
	}
	if files, err := buildCertificates(teachingNets(t), func(string, string) (kernelAnswer, error) {
		return kernelAnswer{checked: leancert.CheckPass, on: "2026-01-01"}, nil
	}); err == nil || files != nil {
		t.Errorf("a pass that names no Lean wrote %d files", len(files))
	}
}

// The kernel is asked again about the committed bytes (.github/workflows/lean.yml),
// and it refuses the same proof of a law the net does not have.
func TestCertificatesCheckInLean(t *testing.T) {
	checker := leancert.CheckerFromEnv()
	if checker.Dir == "" {
		t.Skip("PFLOW_LEAN_DIR unset: no pflow-lean to check against")
	}
	checker.Timeout = 3 * time.Minute
	for _, e := range readCertificates(t).Certificates {
		source := readRepoFile(t, "public/"+e.File)
		if out := checker.Check(context.Background(), source); out.Checked != leancert.CheckPass {
			t.Errorf("%s: %s\n%s", e.File, out.Checked, out.Output)
		}
	}
	source := readRepoFile(t, "public/catalog/certs/token-supply.lean")
	broken := strings.Replace(source, "| .mint_to_bob, .total_supply => 1\n", "", 1)
	if broken == source {
		t.Fatal("the token supply file no longer has the arc this test takes out")
	}
	if out := checker.Check(context.Background(), broken); out.Checked != leancert.CheckFail {
		t.Errorf("a mint that forgets the supply: the kernel says %s", out.Checked)
	}
}

// saysCorrect finds the word a result here may not use. A net's properties are
// proved and a contract conforms to its net; nothing pflow does says that either
// is what somebody needed.
var saysCorrect = regexp.MustCompile(`(?i)\b(in)?correct|\bbug[- ]?free`)

func TestContractCopyNeverSaysCorrect(t *testing.T) {
	for _, bad := range []string{"The contract is correct.", "proves correctness", "bug-free"} {
		if !saysCorrect.MatchString(bad) {
			t.Errorf("the word list lets %q through", bad)
		}
	}
	texts := map[string]string{"catalog_certs.go": readRepoFile(t, "cmd/webserver/catalog_certs.go")}
	for _, f := range []string{certsIndex, "placement.json", "status.json", "examples.json"} {
		texts[f] = readRepoFile(t, "public/"+f)
	}
	for where, text := range texts {
		for _, at := range saysCorrect.FindAllStringIndex(text, -1) {
			t.Errorf("%s says %q: …%s…", where, text[at[0]:at[1]], text[max(0, at[0]-60):min(len(text), at[1]+40)])
		}
	}
}
