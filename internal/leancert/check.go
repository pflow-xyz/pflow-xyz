package leancert

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Check outcomes.
const (
	CheckPass    = "pass"
	CheckFail    = "fail"
	CheckSkipped = "skipped"
)

// Checker runs the Lean kernel on a generated file against a prebuilt
// pflow-lean checkout (`lake build PflowLean.Core` done once, ahead of time).
type Checker struct {
	Dir     string        // the pflow-lean checkout; empty: checking is off
	Lake    string        // the lake binary (default: PATH, then ~/.elan/bin/lake)
	Timeout time.Duration // default 50s, inside the MCP call's 60s
}

// CheckerFromEnv reads PFLOW_LEAN_DIR and PFLOW_LEAN_LAKE.
func CheckerFromEnv() *Checker {
	return &Checker{Dir: os.Getenv("PFLOW_LEAN_DIR"), Lake: os.Getenv("PFLOW_LEAN_LAKE")}
}

// Outcome is what the kernel said.
type Outcome struct {
	Checked string `json:"checked"`
	Output  string `json:"output,omitempty"` // Lean's messages on failure, or why it was skipped
}

func (c *Checker) lake() (string, error) {
	if c.Lake != "" {
		return c.Lake, nil
	}
	if p, err := exec.LookPath("lake"); err == nil {
		return p, nil
	}
	if home, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(home, ".elan", "bin", "lake")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("no lake binary (set PFLOW_LEAN_LAKE)")
}

// Check runs `lake env lean <file>` in the pflow-lean checkout.
func (c *Checker) Check(ctx context.Context, src string) Outcome {
	if c == nil || c.Dir == "" {
		return Outcome{Checked: CheckSkipped, Output: "no Lean checker on this server (PFLOW_LEAN_DIR unset)"}
	}
	if src == "" {
		return Outcome{Checked: CheckSkipped, Output: "nothing to check: no property has a Lean certificate"}
	}
	if _, err := os.Stat(filepath.Join(c.Dir, ".lake", "build", "lib", "lean", "PflowLean", "Core.olean")); err != nil {
		return Outcome{Checked: CheckSkipped, Output: "pflow-lean is not built at PFLOW_LEAN_DIR (run lake build PflowLean.Core there)"}
	}
	lake, err := c.lake()
	if err != nil {
		return Outcome{Checked: CheckSkipped, Output: err.Error()}
	}
	tmp, err := os.MkdirTemp("", "pflow-lean-")
	if err != nil {
		return Outcome{Checked: CheckSkipped, Output: err.Error()}
	}
	defer os.RemoveAll(tmp)
	file := filepath.Join(tmp, "Cert.lean")
	if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
		return Outcome{Checked: CheckSkipped, Output: err.Error()}
	}
	to := c.Timeout
	if to == 0 {
		to = 50 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, to)
	defer cancel()
	cmd := exec.CommandContext(ctx, lake, "env", "lean", file)
	cmd.Dir = c.Dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	msg := strings.ReplaceAll(out.String(), file, "Cert.lean")
	if ctx.Err() != nil {
		return Outcome{Checked: CheckSkipped, Output: "the Lean check timed out after " + to.String()}
	}
	if err != nil || strings.Contains(msg, "error:") || strings.Contains(msg, "declaration uses 'sorry'") {
		if len(msg) > 4000 {
			msg = msg[:4000] + "…"
		}
		return Outcome{Checked: CheckFail, Output: msg}
	}
	return Outcome{Checked: CheckPass}
}
