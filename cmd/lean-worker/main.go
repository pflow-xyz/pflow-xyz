// Command lean-worker runs pflow_lean's Lean checks for a pflow.xyz server
// on another machine (docs/lean-service.md). It long-polls the server's
// worker endpoint for a job (a net and properties, never Lean text), writes
// the certificate file with its own copy of internal/leancert, refuses it
// unless it hashes to the job's sha256 and passes leancert.Lint, runs the
// kernel in the prebuilt pflow-lean copies (PFLOW_LEAN_DIR,
// PFLOW_LEAN_VERIFY_DIR) through PFLOW_LEAN_LAKE, and posts the outcome.
//
// Limits: -cgroup-mem puts each check in its own cgroup with that memory cap
// (the system unit delegates its cgroup; see docs/lean-service.md), and the
// worker kills a check's whole cgroup at -timeout. -server may be
// unix:/path, a socket that forwards to the server, so the worker (and Lean)
// can run with no network at all.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pflow-xyz/pflow-xyz/internal/leancert"
)

func main() {
	host, _ := os.Hostname()
	server := flag.String("server", os.Getenv("PFLOW_LEAN_SERVER"), "the server's worker endpoint, e.g. http://10.77.0.1:8099")
	tokenFile := flag.String("token-file", os.Getenv("PFLOW_LEAN_WORKER_TOKEN_FILE"), "file holding the worker token")
	name := flag.String("name", host, "this worker's name, reported with each result")
	slots := flag.Int("slots", 2, "checks run at once")
	timeout := flag.Duration("timeout", 5*time.Minute, "longest a single check may run")
	once := flag.Bool("once", false, "check that the copies are built and exit")
	cgMem := flag.Int64("cgroup-mem", 0, "run each check in its own cgroup with this memory cap in bytes (0: off)")
	flag.Parse()

	checker := leancert.CheckerFromEnv()
	checker.Timeout = *timeout
	requires := []string{}
	if checker.Dir != "" {
		requires = append(requires, leancert.RequiresCore)
	}
	if checker.VerifyDir != "" {
		requires = append(requires, leancert.RequiresVerify)
	}
	if len(requires) == 0 {
		log.Fatal("lean-worker: set PFLOW_LEAN_DIR (and PFLOW_LEAN_VERIFY_DIR for Mathlib files)")
	}
	if *cgMem > 0 {
		cg, err := newCheckCgroups(*cgMem)
		if err != nil {
			log.Fatalf("lean-worker: %v", err)
		}
		checker.Prepare = cg.prepare
	}
	if *once {
		fmt.Printf("lean-worker %s: codegen for pflow-lean %s, packages %v\n", *name, leancert.LibraryVersion, requires)
		return
	}
	b, err := os.ReadFile(*tokenFile)
	if err != nil {
		log.Fatalf("lean-worker: token: %v", err)
	}
	token := strings.TrimSpace(string(b))
	if *server == "" || token == "" {
		log.Fatal("lean-worker: -server and a token are required")
	}
	client := &http.Client{Timeout: 40 * time.Second}
	base := strings.TrimRight(*server, "/")
	if sock, ok := strings.CutPrefix(base, "unix:"); ok {
		var d net.Dialer
		client.Transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return d.DialContext(ctx, "unix", sock)
		}}
		base = "http://lean-server"
	}
	w := &worker{server: base, token: token, name: *name, requires: requires, checker: checker, client: client}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	log.Printf("lean-worker %s: pflow-lean %s, packages %v, %d slots, server %s", *name, leancert.LibraryVersion, requires, *slots, w.server)
	var wg sync.WaitGroup
	for i := 0; i < *slots; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); w.loop(ctx) }()
	}
	wg.Wait()
}

type worker struct {
	server, token, name string
	requires            []string
	checker             *leancert.Checker
	client              *http.Client
}

func (w *worker) loop(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		c, err := w.claim(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("claim: %v (retrying in %s)", err, backoff)
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return
			}
			if backoff < time.Minute {
				backoff *= 2
			}
			continue
		}
		backoff = time.Second
		if c == nil {
			continue
		}
		w.run(ctx, c)
	}
}

func (w *worker) post(ctx context.Context, path string, body any) (*http.Response, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.server+path, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+w.token)
	req.Header.Set("Content-Type", "application/json")
	return w.client.Do(req)
}

func (w *worker) claim(ctx context.Context) (*leancert.Claim, error) {
	resp, err := w.post(ctx, "/lean/v1/claim", map[string]any{"worker": w.name,
		"versions": []string{leancert.LibraryVersion}, "requires": w.requires})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNoContent:
		return nil, nil
	case http.StatusOK:
	default:
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	var c leancert.Claim
	if err := json.NewDecoder(io.LimitReader(resp.Body, leancert.MaxJobNetBytes+64<<10)).Decode(&c); err != nil {
		return nil, err
	}
	if c.Spec == nil || !leancert.ValidKey(c.Key) || c.Key != c.Spec.SourceSHA {
		return nil, errors.New("the server sent a malformed job")
	}
	return &c, nil
}

func (w *worker) run(ctx context.Context, c *leancert.Claim) {
	start := time.Now()
	var out leancert.Outcome
	src, err := c.Spec.Regenerate()
	if err != nil {
		out = leancert.Outcome{Checked: leancert.CheckSkipped, Output: "worker refused the job: " + err.Error()}
	} else {
		out = w.checker.Check(ctx, src)
	}
	wall := time.Since(start)
	log.Printf("job %s: %s in %s", c.Key[:12], out.Checked, wall.Round(time.Millisecond))
	body := map[string]any{"job": c.Key, "lease": c.Lease, "worker": w.name, "checked": out.Checked,
		"check_output": out.Output, "wall_ms": wall.Milliseconds()}
	for i := 0; i < 5; i++ {
		resp, err := w.post(context.WithoutCancel(ctx), "/lean/v1/complete", body)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode < 500 {
				if resp.StatusCode >= 300 {
					log.Printf("job %s: server answered %s", c.Key[:12], resp.Status)
				}
				return
			}
		}
		time.Sleep(time.Duration(i+1) * 2 * time.Second)
	}
	log.Printf("job %s: could not post the result", c.Key[:12])
}
