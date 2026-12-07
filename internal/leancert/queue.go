package leancert

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Queue holds remote Lean checks on the server that takes requests: jobs
// wait here until a worker claims one, and finished results are kept (in
// memory and, with a Dir, on disk) under the file's sha256, so the same net
// and properties are answered from the cache.
type Queue struct {
	Dir          string        // results are written here as <key>.json; empty keeps them in memory only
	MaxPending   int           // jobs waiting or running (default 64)
	MaxPerClient int           // of those, from one client address (default 4)
	Lease        time.Duration // how long a claimed job is the worker's (default 6m)
	MaxClaims    int           // a job lost this many times is failed (default 3)
	PendingTTL   time.Duration // a job no worker claims in this long is failed (default 30m)

	mu      sync.Mutex
	jobs    map[string]*queued
	order   []string // pending keys, oldest first
	results map[string]*RemoteResult
	wake    chan struct{} // closed and replaced when a job is queued
}

type queued struct {
	spec       *JobSpec
	client     string
	created    time.Time
	lease      string
	leaseUntil time.Time
	worker     string
	claims     int
	done       chan struct{}
}

// RemoteResult is a finished check.
type RemoteResult struct {
	Key      string    `json:"job"`
	Checked  string    `json:"checked"`
	Output   string    `json:"check_output,omitempty"`
	Worker   string    `json:"worker,omitempty"`
	WallMS   int64     `json:"wall_ms,omitempty"`
	Version  string    `json:"version"`
	Requires string    `json:"requires"`
	Finished time.Time `json:"finished"`
}

// Claim is a job handed to a worker.
type Claim struct {
	Key   string   `json:"job"`
	Lease string   `json:"lease"`
	Spec  *JobSpec `json:"spec"`
}

// Job states.
const (
	JobPending = "pending"
	JobRunning = "running"
	JobDone    = "done"
	JobUnknown = "unknown"
)

var (
	ErrQueueFull  = errors.New("the Lean queue is full; try again in a few minutes")
	ErrClientFull = errors.New("too many Lean checks waiting from this client; wait for one to finish")
	ErrBadLease   = errors.New("no such job, or its lease was given to another worker")
)

func (q *Queue) init() {
	if q.jobs == nil {
		q.jobs = map[string]*queued{}
		q.results = map[string]*RemoteResult{}
		q.wake = make(chan struct{})
	}
	if q.MaxPending <= 0 {
		q.MaxPending = 64
	}
	if q.MaxPerClient <= 0 {
		q.MaxPerClient = 4
	}
	if q.Lease <= 0 {
		q.Lease = 6 * time.Minute
	}
	if q.MaxClaims <= 0 {
		q.MaxClaims = 3
	}
	if q.PendingTTL <= 0 {
		q.PendingTTL = 30 * time.Minute
	}
}

// Submit queues a check. It returns the cached result when there is one,
// and joins a job already waiting for the same file.
func (q *Queue) Submit(spec *JobSpec, client string) (string, *RemoteResult, error) {
	if err := spec.Validate(); err != nil {
		return "", nil, err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.init()
	key := spec.SourceSHA
	if r := q.resultLocked(key); r != nil {
		if r.Checked != CheckSkipped {
			return key, r, nil
		}
		delete(q.results, key) // skipped is not an answer: try again
	}
	if _, ok := q.jobs[key]; ok {
		return key, nil, nil
	}
	q.expireLocked(time.Now())
	if len(q.jobs) >= q.MaxPending {
		return "", nil, ErrQueueFull
	}
	n := 0
	for _, j := range q.jobs {
		if j.client == client {
			n++
		}
	}
	if n >= q.MaxPerClient {
		return "", nil, ErrClientFull
	}
	q.jobs[key] = &queued{spec: spec, client: client, created: time.Now(), done: make(chan struct{})}
	q.order = append(q.order, key)
	close(q.wake)
	q.wake = make(chan struct{})
	return key, nil, nil
}

// Wait blocks until the job is finished or ctx ends.
func (q *Queue) Wait(ctx context.Context, key string) *RemoteResult {
	q.mu.Lock()
	q.init()
	if r := q.resultLocked(key); r != nil {
		q.mu.Unlock()
		return r
	}
	j, ok := q.jobs[key]
	q.mu.Unlock()
	if !ok {
		return nil
	}
	select {
	case <-j.done:
		q.mu.Lock()
		defer q.mu.Unlock()
		return q.resultLocked(key)
	case <-ctx.Done():
		return nil
	}
}

// Status says where a job is.
func (q *Queue) Status(key string) (string, *RemoteResult) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.init()
	if r := q.resultLocked(key); r != nil {
		return JobDone, r
	}
	if j, ok := q.jobs[key]; ok {
		if j.lease != "" {
			return JobRunning, nil
		}
		return JobPending, nil
	}
	return JobUnknown, nil
}

// Claim hands the oldest pending job this worker can run to it, waiting
// until ctx ends when there is none. versions and requires name what the
// worker has built; empty means any.
func (q *Queue) Claim(ctx context.Context, worker string, versions, requires []string) *Claim {
	for {
		q.mu.Lock()
		q.init()
		q.expireLocked(time.Now())
		for i, key := range q.order {
			j := q.jobs[key]
			if !in(versions, j.spec.Version) || !in(requires, j.spec.Requires) {
				continue
			}
			q.order = append(q.order[:i:i], q.order[i+1:]...)
			j.lease = newLease()
			j.leaseUntil = time.Now().Add(q.Lease)
			j.worker = worker
			j.claims++
			c := &Claim{Key: key, Lease: j.lease, Spec: j.spec}
			q.mu.Unlock()
			return c
		}
		wake := q.wake
		q.mu.Unlock()
		select {
		case <-wake:
		case <-time.After(30 * time.Second): // leases expire without a new job
		case <-ctx.Done():
			return nil
		}
	}
}

// Complete records a worker's result for the job it holds.
func (q *Queue) Complete(key, lease, worker string, out Outcome, wall time.Duration) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.init()
	j, ok := q.jobs[key]
	if !ok || j.lease == "" || j.lease != lease {
		return ErrBadLease
	}
	switch out.Checked {
	case CheckPass, CheckFail, CheckSkipped:
	default:
		return errors.New("checked: pass, fail or skipped")
	}
	if len(out.Output) > 4000 {
		out.Output = out.Output[:4000] + "…"
	}
	r := &RemoteResult{Key: key, Checked: out.Checked, Output: out.Output, Worker: worker,
		WallMS: wall.Milliseconds(), Version: j.spec.Version, Requires: j.spec.Requires, Finished: time.Now().UTC()}
	q.finishLocked(key, j, r)
	return nil
}

func (q *Queue) finishLocked(key string, j *queued, r *RemoteResult) {
	// A skipped check (timeout, a worker without the package) is not cached
	// on disk: the next request may find a worker that can run it.
	q.results[key] = r
	if q.Dir != "" && r.Checked != CheckSkipped {
		if b, err := json.Marshal(r); err == nil {
			tmp := filepath.Join(q.Dir, key+".json.tmp")
			if os.WriteFile(tmp, b, 0o600) == nil {
				_ = os.Rename(tmp, filepath.Join(q.Dir, key+".json"))
			}
		}
	}
	delete(q.jobs, key)
	for i, k := range q.order {
		if k == key {
			q.order = append(q.order[:i:i], q.order[i+1:]...)
			break
		}
	}
	close(j.done)
	if len(q.results) > 4096 { // the disk keeps them; memory keeps the recent ones
		for k := range q.results {
			if k != key {
				delete(q.results, k)
			}
			if len(q.results) <= 2048 {
				break
			}
		}
	}
}

// expireLocked puts back jobs whose worker went quiet, and fails one lost
// too often.
func (q *Queue) expireLocked(now time.Time) {
	for key, j := range q.jobs {
		if j.lease == "" && now.Sub(j.created) > q.PendingTTL {
			q.finishLocked(key, j, &RemoteResult{Key: key, Checked: CheckSkipped,
				Output:  "no Lean worker picked this check up; try again later",
				Version: j.spec.Version, Requires: j.spec.Requires, Finished: now.UTC()})
			continue
		}
		if j.lease == "" || now.Before(j.leaseUntil) {
			continue
		}
		if j.claims >= q.MaxClaims {
			q.finishLocked(key, j, &RemoteResult{Key: key, Checked: CheckSkipped,
				Output:  "no worker finished this check (claimed " + itoa(j.claims) + " times)",
				Version: j.spec.Version, Requires: j.spec.Requires, Finished: now.UTC()})
			continue
		}
		j.lease, j.worker = "", ""
		q.order = append([]string{key}, q.order...)
	}
}

func (q *Queue) resultLocked(key string) *RemoteResult {
	if r, ok := q.results[key]; ok {
		return r
	}
	if q.Dir == "" || !ValidKey(key) {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(q.Dir, key+".json"))
	if err != nil {
		return nil
	}
	var r RemoteResult
	if json.Unmarshal(b, &r) != nil || r.Key != key {
		return nil
	}
	q.results[key] = &r
	return &r
}

func in(list []string, s string) bool {
	if len(list) == 0 {
		return true
	}
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func newLease() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
