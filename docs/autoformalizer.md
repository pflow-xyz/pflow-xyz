# pflow as an autoformalizer

Direction set by Matt on 2026-12-03. pflow.xyz is an **autoformalizer**: describe a system, the pflow tools build the
model, the engine checks it, and a Lean proof comes back that Lean itself checks. "Proofs as a service."

This page is the design behind the copy on `public/index.html`, `public/mcp.html`, the shell's Connect window,
`public/llms.txt` and the connector listing. It supersedes the 2026-11-23 lead (a catalog of objects, an ontology built
from nets) as the pitch; the catalog survives as the *library of formalized, proved models* (gate 2 in
[`connector-directory/checklist.md`](connector-directory/checklist.md)).

## The loop

The status column is [`public/status.json`](../public/status.json)'s, the one file every surface is held to
(`cmd/webserver/status_test.go`). Its sentence for the proof step, used word for word on every page:

> The properties that hold come back as a Lean file that Lean itself checks: what the model conserves is proved for a net of any size, "never stuck" is proved for nets small enough to enumerate, and a net too large to enumerate answers "unknown", never a pass.

| Step | What happens | Who does it | Status |
|---|---|---|---|
| Describe | The person says what the system does, in plain words | the person, to their own AI | live |
| Build | The assistant writes a model with `pflow_edit` or joins parts with `pflow_bundle_*`; `pflow_edit` says the model back in plain words (the read-back, below) | the person's AI, over MCP | live |
| Check | The engine answers: deadlocks, what is conserved, bounds, a replayable counterexample | go-pflow, deterministic | live (`pflow_verify`, `pflow_reachability`, `pflow_invariants`, `pflow_bundle_prove`) |
| Prove | The properties that hold are written out as a Lean file that imports `pflow-lean`; Lean checks it | deterministic codegen, then the Lean kernel on a separate worker | live (`pflow_lean`, `pflow_lean_status`) |

Two rules shape every line of copy:

1. **The proof is about the model.** pflow promises consistent, re-runnable results, not that the model is the right
   one. The fidelity question ("does the model say what I meant?") is the person's, and the Build step is built for it:
   the model is short enough to read, and the read-back says it in plain words. Never write "guaranteed correct".
2. **No server-side model calls.** The person brings their own AI; the sites never call a model. The checking and
   the proving are deterministic code. Only the describing and the building use a model, and it is the person's.

## The read-back: "here is what your model says"

After Build, code writes a plain-words account of the net (`internal/notation/readback.go`): what it keeps count of,
what each step takes and puts, the limits, which steps can ever happen, and one replayed run. `pflow_edit` returns it
with every edit, `pflow_info` when asked (`read_back`, and `scenario` for a run of your own), and `POST /api/notation`
returns the same words to a page.

- **It is the engine's output.** The same net gives the same text, no language model is asked, and the answer says so.
- **It is not a verdict.** There is no pass and no fail. The person compares it with what they meant, or their own AI
  does and calls that its judgment. A test refuses wording that judges the model.
- **Unknown stays unknown.** "Can never happen" is said only when the search finished.
- **It is short.** A big net is said with parts left out, and the text and `left_out` say what.

## The net is the spec

The same pattern runs through the whole stack ("net as oracle"):

- the **net** is the specification, and the only thing that gets proved;
- an **implementation** (a contract, a program, a service) is checked against the net by a conformance suite;
- a proof about the net plus a passing conformance run says something an implementation's own tests cannot.

An unproved implementation is not claimed to be proved. The Lean file states theorems about the net and nothing else.

## Showcase: one net, many implementations, all checked against it

[pflow-rs](https://github.com/pflow-xyz/pflow-rs) generates Solidity (EVM), Solana (Anchor) and CosmWasm contracts and
a CEL validator from one net. Conformance version 6 judges every backend against what the net's firing rule says, over a
bounded part of the net's reachability graph, and asserts the net's own invariants after every step. A failing trace is
a concrete transaction anyone can replay. See
[conformance-v6.md](https://github.com/pflow-xyz/pflow-rs/blob/main/docs/conformance-v6.md) and
[backends.md](https://github.com/pflow-xyz/pflow-rs/blob/main/docs/backends.md). That document says plainly that a
proof is a third witness "not built" when it was written; the proof step above is that witness, for the net.
Contracts are generated from a model and checked against it by pflow-rs, from a source checkout; its code generators are not on crates.io yet.

## What the proof step says and does not say

`pflow_lean` is live. Its output:

- **A real proof:** conservation laws and the bounds that follow from them (a weighting `y` with `y·C = 0`, checked by
  `decide`, for a net of any size), and "never stuck" or "never reaches" for nets whose reachable states can be
  enumerated and are few enough (64 markings).
- **A replayable refutation:** a property that fails comes back as a concrete firing sequence.
- **Unknown, with no Lean written:** a net too big to enumerate. A search that stopped is never reported as a pass.
- **Unchecked:** the file is written and Lean has not accepted it (the check is still pending, or it was skipped).
  `if_lean_passes` is what the file states. Only a file the kernel accepted answers proved or refuted.
- **Refused:** guards and data places, as `pflow_bundle_prove` refuses them; also more than one token colour.
  Read arcs, inhibitor arcs and capacities are stated in the Lean net (pflow-lean's `ANet`): they only restrict
  when a transition may fire, so a conservation law still holds with no enumeration, and the enumeration and the
  firing sequences use the same firing rule as the engine.

Nothing shows a hand-written Lean file as a tool's output.

## Where the proofs live

[book.pflow.xyz](https://book.pflow.xyz) holds the worked Lean (no Mathlib, Lean 4) and the argument for why the
net-as-oracle split is exact. The [blog](https://blog.stackdump.com) tells the story of how the backends and the oracle
fit together. Only public, reuse-licensed sources are cited.
