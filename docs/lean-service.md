# Lean checks on a worker machine

pflow.dev answers `pflow_lean` but runs no Lean: its 3.8 GB cannot hold the
Mathlib copy (7.6 GB on disk, 1.9 GB to check a file) or a large certificate
(2.2 GB, minutes). A worker on another machine (gir) does the checking.

## Flow

1. `pflow_lean` generates the file as before and keys it by its sha256.
2. With `PFLOW_LEAN_WORKER_ADDR` set, it queues a job (`internal/leancert/queue.go`):
   the net, the properties, the options, the pflow-lean version and the key.
   **No Lean text is queued or sent.** A cached result answers at once.
3. `cmd/lean-worker` long-polls `POST /lean/v1/claim` on that address (a second
   listener, bound to one address only, pflow.dev's WireGuard `10.77.0.1`; it
   is not behind nginx and not public) with a bearer token.
4. The worker writes the file again with its own codegen
   (`JobSpec.Regenerate`), refuses it unless the bytes hash to the job's key,
   runs `leancert.Lint`, then `lake env lean` in its prebuilt copy, and posts
   `POST /lean/v1/complete`.
5. The call waits up to ~40 s; past that it answers `checked: pending` with a
   `job`, and `pflow_lean_status` gives the result.

## What keeps a job from running code

- A job is a net and properties only, checked against size caps
  (`MaxJob*` in `remote.go`: 256 KB of JSON, 500 places, 500 transitions,
  4000 arcs, ids of 128 bytes, 50 properties, 20000 search states).
- Ids become Lean names only as plain identifiers or `«quoted»` names
  (`leanNames`; `«`, `»` and control characters are refused), and every text
  that lands in a comment goes through `comment()`. Ids that spell a command
  word (`initialize`, `macro`, ...) are quoted.
- The worker runs only a file its own codegen wrote for that net, and
  `Lint` refuses any import but pflow-lean's and any command that runs code
  (`#eval`, `run_cmd`, `initialize`, `macro`, `set_option`, `axiom`, `sorry`, `IO`, ...)
  outside comments and quoted names.
- Each check runs under `systemd-run --user` with `MemoryMax=4G`,
  `MemorySwapMax=0` and `RuntimeMaxSec=300` (the worker's `PFLOW_LEAN_LAKE`
  wrapper), and the worker stops it at `-timeout`.
- Queue caps: 64 jobs waiting, 4 per client address; a job no worker claims
  in 30 min, or lost three times, answers skipped.

## Worker setup (gir)

- `~/lean-worker/<version>/pflow-lean` (Core built) and `.../pflow-lean/verify`
  (`lake exe cache get && lake build`), Lean from elan.
- `~/lean-worker/bin/lean-worker` built from the same commit as the server
  (`GOOS=linux GOARCH=amd64 go build ./cmd/lean-worker`); a different codegen
  makes every job answer skipped with "the server and worker builds differ".
- `~/lean-worker/bin/lake-sandbox`: `systemd-run --user --wait --pipe --quiet
  --collect --same-dir -p MemoryMax=4G -p MemorySwapMax=0 -p RuntimeMaxSec=300
  -- ~/.elan/bin/lake "$@"`.
- A systemd user service `lean-worker.service` with the env file
  `~/.config/lean-worker/env` and the token in `~/.config/lean-worker/token` (0600).
