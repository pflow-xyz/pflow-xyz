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
	CheckPending = "pending" // queued for a remote worker (Queue)
)

// Checker runs the Lean kernel on a generated file against prebuilt copies
// of pflow-lean: one of Core (`lake build PflowLean.Core` in the checkout),
// and one of the verification package (`lake exe cache get && lake build` in
// its verify/ directory) for files that need Mathlib. Each is built once,
// ahead of time; a file is checked in the one its imports name.
type Checker struct {
	Dir       string        // the pflow-lean checkout; empty: checking is off
	VerifyDir string        // the built verify/ package; empty: files that need it are skipped
	Lake      string        // the lake binary (default: PATH, then ~/.elan/bin/lake)
	Timeout   time.Duration // default 50s, inside the MCP call's 60s
	// Prepare, when set, is called on each lake command before it starts
	// (a worker puts it in its own cgroup with a memory cap). Its cleanup
	// runs after the command ends; its cancel, when not nil, replaces the
	// kill sent when the check times out.
	Prepare func(cmd *exec.Cmd) (cleanup func(), cancel func() error, err error)
}

// CheckerFromEnv reads PFLOW_LEAN_DIR, PFLOW_LEAN_VERIFY_DIR and PFLOW_LEAN_LAKE.
func CheckerFromEnv() *Checker {
	return &Checker{Dir: os.Getenv("PFLOW_LEAN_DIR"), VerifyDir: os.Getenv("PFLOW_LEAN_VERIFY_DIR"),
		Lake: os.Getenv("PFLOW_LEAN_LAKE")}
}

// needsVerify reports whether a generated file imports the verification
// package rather than Core alone.
func needsVerify(src string) bool {
	for _, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(line, "import "+verifyModule) {
			return true
		}
	}
	return false
}

// Outcome is what the kernel said.
type Outcome struct {
	Checked string `json:"checked"`
	Output  string `json:"output,omitempty"` // Lean's messages on failure, or why it was skipped
}

// Settle fits each property's status to what the kernel said. Generate writes
// what the file states; that is a result only once the kernel accepts the
// file. After a fail a certificate certifies nothing (unknown). After any
// answer but pass or fail (pending, skipped, or one not known here) it is
// unchecked, with the status it would have in IfPasses. A property with no
// certificate keeps its unknown. It reports whether any is left unchecked.
func (r *Result) Settle(checked string) (unchecked bool) {
	if checked == CheckPass {
		return false
	}
	for i := range r.Properties {
		p := &r.Properties[i]
		if p.Certificate == "" {
			continue
		}
		if checked == CheckFail {
			p.Status, p.Note = Unknown, "the Lean kernel rejected the file"
			continue
		}
		p.IfPasses, p.Status = p.Status, Unchecked
		unchecked = true
	}
	return unchecked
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

// Check runs `lake env lean <file>` in the prebuilt copy the file needs.
func (c *Checker) Check(ctx context.Context, src string) Outcome {
	if src == "" {
		return Outcome{Checked: CheckSkipped, Output: "nothing to check: no property has a Lean certificate"}
	}
	dir, built, unset, unbuilt := "", "", "", ""
	if c != nil {
		dir = c.Dir
	}
	built = filepath.Join(dir, ".lake", "build", "lib", "lean", "PflowLean", "Core.olean")
	unset = "no Lean checker on this server (PFLOW_LEAN_DIR unset)"
	unbuilt = "pflow-lean is not built at PFLOW_LEAN_DIR (run lake build PflowLean.Core there)"
	if needsVerify(src) {
		if c != nil {
			dir = c.VerifyDir
		}
		built = filepath.Join(dir, ".lake", "build", "lib", "lean", "PflowLeanVerify.olean")
		unset = "the file needs pflow-lean's verification package (Mathlib), and this server has none (PFLOW_LEAN_VERIFY_DIR unset)"
		unbuilt = "the verification package is not built at PFLOW_LEAN_VERIFY_DIR (run lake exe cache get && lake build there)"
	}
	if dir == "" {
		return Outcome{Checked: CheckSkipped, Output: unset}
	}
	if _, err := os.Stat(built); err != nil {
		return Outcome{Checked: CheckSkipped, Output: unbuilt}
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
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second // lake's children may hold the pipe after a kill
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if c.Prepare != nil {
		cleanup, cancelFn, perr := c.Prepare(cmd)
		if perr != nil {
			return Outcome{Checked: CheckSkipped, Output: "could not set up the check: " + perr.Error()}
		}
		if cancelFn != nil {
			cmd.Cancel = cancelFn
		}
		defer cleanup()
	}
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
