# pflow as an autoformalizer

Direction set by Matt on 2026-12-03. pflow.xyz is an **autoformalizer**: describe a system, the pflow tools build the
model, the engine checks it, and a Lean proof comes back that Lean itself checks. "Proofs as a service."

This page is the design behind the copy on `public/index.html`, `public/mcp.html`, the shell's Connect window,
`public/llms.txt` and the connector listing. It supersedes the 2026-11-23 lead (a catalog of objects, an ontology built
from nets) as the pitch; the catalog survives as the *library of formalized, proved models* (gate 2 in
[`connector-directory/checklist.md`](connector-directory/checklist.md)).

## The loop

| Step | What happens | Who does it | Status |
|---|---|---|---|
| Describe | The person says what the system does, in plain words | the person, to their own AI | live |
| Build | The assistant writes a model with `pflow_edit` or joins parts with `pflow_bundle_*` | the person's AI, over MCP | live |
| Check | The engine answers: deadlocks, what is conserved, bounds, a replayable counterexample | go-pflow, deterministic | live (`pflow_verify`, `pflow_reachability`, `pflow_invariants`, `pflow_bundle_prove`) |
| Prove | The properties that hold are written out as a Lean file that imports `pflow-lean`; Lean checks it | deterministic codegen, then the Lean checker | **not live**: `pflow_lean`, val run 40c899a0 |

Two rules shape every line of copy:

1. **The proof is about the model.** pflow promises consistent, re-runnable results, not that the model is the right
   one. The fidelity question ("does the model say what I meant?") is the person's, and the Build step is built for it:
   the model is short enough to read. Never write "guaranteed correct".
2. **No server-side model calls.** The person brings their own AI; the sites never call a model. The checking and
   the proving are deterministic code. Only the describing and the building use a model, and it is the person's.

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

## What the proof step will and will not say

Planned output of `pflow_lean` (val run 40c899a0 builds it; this page changes when it lands):

- **A real proof:** conservation laws (a weighting `y` with `y·C = 0`, checked by `decide`), and "never stuck" or
  "never exceeds N" for nets whose reachable states can be enumerated and are few enough to.
- **A replayable refutation:** a property that fails comes back as a concrete firing sequence.
- **Unknown, with no Lean written:** a net too big to enumerate. A search that stopped is never reported as a pass.
- **Refused:** guards and data places, as `pflow_bundle_prove` refuses them.

Until then, the page copy says "coming" and nothing shows a hand-written Lean file as a tool's output.

## Where the proofs live

[book.pflow.xyz](https://book.pflow.xyz) holds the worked Lean (no Mathlib, Lean 4) and the argument for why the
net-as-oracle split is exact. The [blog](https://blog.stackdump.com) tells the story of how the backends and the oracle
fit together. Only public, reuse-licensed sources are cited.
