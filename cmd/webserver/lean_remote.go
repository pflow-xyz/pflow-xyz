package main

// Remote Lean checks (docs/lean-service.md). With PFLOW_LEAN_WORKER_ADDR set,
// pflow_lean runs no Lean here: it queues the job (the net and properties,
// never Lean text) and a worker on another machine pulls it over a second
// listener that binds only that address (the WireGuard one on pflow.dev, so
// it is not public) and answers only to PFLOW_LEAN_WORKER_TOKEN. The worker
// writes the file again with its own codegen, checks it and posts the result.

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pflow-xyz/pflow-xyz/internal/leancert"
)

var leanQueue *leancert.Queue

// configureLeanRemote starts the worker listener when PFLOW_LEAN_WORKER_ADDR
// and a token (PFLOW_LEAN_WORKER_TOKEN, or a file named by
// PFLOW_LEAN_WORKER_TOKEN_FILE) are set. It retries the bind, since the
// WireGuard address may come up after the service.
func configureLeanRemote(dataDir string, getenv func(string) string) {
	addr := strings.TrimSpace(getenv("PFLOW_LEAN_WORKER_ADDR"))
	if addr == "" {
		return
	}
	token := strings.TrimSpace(getenv("PFLOW_LEAN_WORKER_TOKEN"))
	if f := strings.TrimSpace(getenv("PFLOW_LEAN_WORKER_TOKEN_FILE")); token == "" && f != "" {
		if b, err := os.ReadFile(f); err == nil {
			token = strings.TrimSpace(string(b))
		}
	}
	if len(token) < 32 {
		log.Printf("lean remote: PFLOW_LEAN_WORKER_ADDR is set but the worker token is missing or under 32 characters; remote checks are off")
		return
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host == "" || host == "0.0.0.0" || host == "::" {
		log.Printf("lean remote: PFLOW_LEAN_WORKER_ADDR must name one address (the WireGuard one), not %q; remote checks are off", addr)
		return
	}
	dir := filepath.Join(dataDir, "lean-results")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Printf("lean remote: %v; results stay in memory", err)
		dir = ""
	}
	leanQueue = &leancert.Queue{Dir: dir}
	srv := &http.Server{Handler: leanWorkerHandler(leanQueue, token), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		for {
			ln, err := net.Listen("tcp", addr)
			if err != nil {
				log.Printf("lean remote: listen %s: %v (retrying)", addr, err)
				time.Sleep(15 * time.Second)
				continue
			}
			log.Printf("lean remote: worker endpoint on %s", addr)
			if err := srv.Serve(ln); err != nil {
				log.Printf("lean remote: %v (restarting)", err)
				time.Sleep(5 * time.Second)
			}
		}
	}()
}

type leanClaimRequest struct {
	Worker   string   `json:"worker"`
	Versions []string `json:"versions"`
	Requires []string `json:"requires"`
}

type leanCompleteRequest struct {
	Job     string `json:"job"`
	Lease   string `json:"lease"`
	Worker  string `json:"worker"`
	Checked string `json:"checked"`
	Output  string `json:"check_output"`
	WallMS  int64  `json:"wall_ms"`
}

func leanWorkerHandler(q *leancert.Queue, token string) http.Handler {
	auth := func(r *http.Request) bool {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		return subtle.ConstantTimeCompare([]byte(got), []byte(token)) == 1
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /lean/v1/claim", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req leanClaimRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || req.Worker == "" || len(req.Worker) > 64 {
			http.Error(w, "body: {worker, versions, requires}", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		c := q.Claim(ctx, req.Worker, req.Versions, req.Requires)
		if c == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(c)
	})
	mux.HandleFunc("POST /lean/v1/complete", func(w http.ResponseWriter, r *http.Request) {
		if !auth(r) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var req leanCompleteRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			http.Error(w, "body: {job, lease, worker, checked, check_output, wall_ms}", http.StatusBadRequest)
			return
		}
		err := q.Complete(req.Job, req.Lease, req.Worker, leancert.Outcome{Checked: req.Checked, Output: req.Output},
			time.Duration(req.WallMS)*time.Millisecond)
		if errors.Is(err, leancert.ErrBadLease) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

// remoteLeanCheck queues the file's job and waits for the answer while the
// MCP call has time; past that it answers pending with the job to poll.
func remoteLeanCheck(r *http.Request, q *leancert.Queue, spec *leancert.JobSpec) (leancert.Outcome, string, *leancert.RemoteResult) {
	key, res, err := q.Submit(spec, clientAddr(r))
	if err != nil {
		return leancert.Outcome{Checked: leancert.CheckSkipped, Output: err.Error()}, "", nil
	}
	if res == nil {
		wait := 40 * time.Second
		if dl, ok := r.Context().Deadline(); ok {
			if left := time.Until(dl) - 5*time.Second; left < wait {
				wait = left
			}
		}
		if wait > 0 {
			ctx, cancel := context.WithTimeout(r.Context(), wait)
			res = q.Wait(ctx, key)
			cancel()
		}
	}
	if res == nil {
		return leancert.Outcome{Checked: leancert.CheckPending,
			Output: "queued for a Lean worker; poll pflow_lean_status with this job"}, key, nil
	}
	return leancert.Outcome{Checked: res.Checked, Output: res.Output}, key, res
}
