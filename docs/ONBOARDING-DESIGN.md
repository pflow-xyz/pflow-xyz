# pflow onboarding: self-serve discovery and a tutorial that is itself a net

Design spec. No code. Status: **proposed**, for Matt's taste calls (section 11).
Written 2026-12-01 by val run `e3109167`. Roadmap key in project-datum: `pflow-onboarding`.
Public sources only; nothing here comes from an employer or a private repo.

**Phase.** pflow is bootstrapping (the space is not built yet), so this spec ranks groundwork
above features: a versioned schema, one installable package and one tutorial that runs end to end come before
any new surface. **Axioms and imperatives it serves:** one source, many views (axiom 4: lessons are
generated from the ontology, never kept by hand); structural, not checked (3: the curriculum is a net the engine
verifies); playing is the point (10: no score, no fail state); open by default (11); pflow #1 (outcomes in
headline copy, Petri nets as the engine), #2 (consistent, not right), #3 (connector goal), #7 (pflow is the L1).

**What this is not.** It is not a growth plan (axiom 2). Nothing here chases sign-ups, a launch or a
competitor. It makes the product *legible and ready* for whoever arrives on their own.

---

## 1. Findings from the survey

What exists today, measured on 2026-12-01 (live registries queried; repos read at the commits named).

| Area | Finding | Consequence |
|---|---|---|
| Front door | `pflow.xyz/` opens **straight into the IDE shell**: no landing page, shell on by default, no server-side model calls (pflow-xyz `caf3e9f`; `docs/ide-shell.md` section 9). Examples and Connect windows (`public/petri-shell-guide.js`) take the landing's place. Six curated examples replay with no model (`public/examples.json`). | The self-ID flow lives in the Connect window. Imperative pflow #4 still says "landing opens on a chat"; the code has moved on (taste call T1). |
| MCP | `https://pflow.xyz/mcp`: 45 tools (36 base + 9 tab-push), **stateless** Streamable HTTP, no sign-in except `pflow_save` and the tab tools (OAuth scope `pflow:tabs`). `initialize` returns `instructions` text; no `prompts` capability. | Tutorial state cannot live on the server: it must travel in the call. The anonymous path cannot use the tab tools as they stand. |
| `pflow_tour` | Lives in **pflow-xyz** `cmd/webserver/tabs_teach.go`, not petri-pilot (petri-pilot is a code generator and has no tour; its MCP endpoint also fails to connect today with HTTP 405). A tour is up to 30 steps, each an event (`show`, `level`, `highlight`, `annotate`, `focus`) plus a `say` line; step 1 runs now; Back / Next / End or `action` next, back, end. It **needs a linked page** and the `pflow:tabs` scope. It has no notion of a lesson, a prerequisite or progress. | A tutorial mode must work with no page and no sign-in, and keep progress somewhere. |
| Ontology | `ontology.pflow.xyz` 0.5.0, CC0, 8,373 triples, MCP + SPARQL, no auth. 92 SKOS concepts, 62 `Component`, 27 `Chapter`, **9 `NetPattern`** (queue, resource-pool, saga, workflow x5, state-machine). **Zero triples carry a net CID** (queried: no predicate containing `cid`). | "A catalog of objects, each a runnable net" is the direction, not yet the state: terms and patterns exist, but no term points at a net you can run. This is the single biggest gap for the North Star. |
| Ontology Ask | The explorer's Ask box calls Gemini behind GitHub sign-in (off in production: no key). | Out of the onboarding path. Nothing here may depend on it. |
| Schema | `https://pflow.xyz/schema` is one mutable `@context` URL. The sealing contract has a version (`SealVersion` 2, 2026-11-24, `docs/model-identity.md`) but the **document does not name it** and no compatibility promise is written down. Sealing v2 moved the editor CID of the coffee-shop example. | A net's CID is only stable "under contract version N". Lessons must pin the version (section 7.2). |
| go-pflow | Tag `v0.36.0` (2026-11-04) resolves on proxy.golang.org; includes `codegen/solidity` and an ERC-20 example. `main` is 31 commits past it; CHANGELOG "Unreleased" holds the composite and saga work. `README` Compatibility section lists parity goldens, not a promise. | Closest to publishable. |
| pflow-rs | crates.io: **9 of 29 crates**, all `0.3.0`, all published 2026-02-26 (`pflow-metamodel` 2024). Not published: `pflow-solidity`, `pflow-cel`, `pflow-compose`, `pflow-verify`, `pflow-reachability`, `pflow-eventlog`, `pflow-mining`, `pflow-cli`, others. Workspace `Cargo.toml` says `0.3.0`; **git tags run to `v0.11.0`**; 219 commits since the last publish. The published `pflow` 0.3.0 has no `solidity` or `cel` feature, though `docs/solidity.md` tells you to enable one. | The Rust README's L2 path cannot be followed from crates.io. Three version numbers disagree. |
| npm | `@pflow-xyz/pflow-wasm` 0.3.0, `@pflow-xyz/pflow-mcp` 0.4.0 (a local stdio MCP; tested, with 0.4.1 fixes noted), `@pflow-xyz/engine` 0.1.0, `@pflow-xyz/pflow-xyz` 1.26.0. | A JS route into L2 exists and needs no Go or Rust toolchain. |
| Proofs | `book-pflow-xyz/proofs`: **one** Lean file on main (`InvariantLift.lean`: P-invariants lift across pushout), core Lean only, no mathlib. Generated Lean (`pflow-polyglot` `proof.lean`: 1-safety, invariants, `unique_deadlock`) is kernel-checked. The "Tense" formalization layers are on unmerged branches. I found **no "bisimulation" in go-pflow, pflow-rs or book main**. | L3 is real but thin; do not promise a bisimulation oracle in public copy until it is on a main branch. |
| Connector listing | `docs/connector-directory/` has two gates: **canvas** (building) and **library** ("a concept query returns a model, its invariants and theorem links, with a CID", closed). Matt submits. | The tutorial and the library gate are the same work (section 8). |
| Audience research | `pflow-audience-research-2026-11-24.md`: adults 18+ are the prime user, because Claude's consumer terms are 18+; a no-AI no-account "Play" rung is safe for anyone; a vocabulary ladder (Play, Build, Types, Compose, Category) separate from the outcome/model/math detail level. | Adopted below: the persona floor is "adult, high-school maths"; kids via an adult at the keyboard. |

---

## 2. Principles that bind this design

1. **A mechanism decides, the model narrates.** Whether a prediction was right, whether a lesson is open, whether a level is reached: all computed by the engine or by net firing. Claude (the learner's own) supplies words only. Anything Claude says is labelled the assistant's; anything the engine returned carries the tool, args and engine version that reproduce it.
2. **No server-side model calls.** The learner brings their own AI. The tutorial tools return data. (Matt, 2026-11-24.)
3. **No accounts to start.** Every tutorial op works anonymously. Sign-in is needed only for the two things that already need it: saving a net (public) and driving a linked page.
4. **Simplified but true.** High-school floor, adults. A lesson may leave things out; it may not say anything the engine would contradict. Each lesson has a `simplifications` field naming what it left out, shown on request (depth up).
5. **Every stopping point has a payoff.** A level is finished when you could stop and have something.
6. **No score, no fail.** A surprise is the good moment (it is where the counterexample appears). Nothing is graded; "shaky" is a pointer to a replay, not a mark.
7. **Compose, don't sprawl.** No new tool: the tutorial extends `pflow_tour`. No new server. No new data store: the syllabus is generated from the ontology, progress is a CID.
8. **Consistent, not right.** Copy never says pflow guarantees correct models; it says results re-run and proofs re-check (pflow #2).
9. **Contribution policy.** The repo takes feature requests, not outside code or PRs. L4 is therefore "compose, publish and propose", not "open a PR" (section 3, L4).

---

## 3. Adoption levels

Each level is a stopping point with a payoff. Levels are cumulative but not required: L0 to L1 skips nothing a person needs.

| Level | Name | You do | You get (the payoff) | Needs | Ready today? |
|---|---|---|---|---|---|
| **L0** | Explore | Open pflow.xyz. Play the token game on a curated example; ask its offline goal router "can it get stuck?" | **A true answer about a real system in five minutes**: the engine's verdict and the exact sequence of moves that jams it. | A browser. No account, no AI, no install. | Yes (examples replay with no model). Missing: a guided order. |
| **L1** | Converse | Add the connector to your own Claude (one URL). Describe a system in words. | **Your own system, checked**: a model Claude built with you, an engine verdict (deadlock? what is conserved? what moves if one rate changes?), a link that opens it, and a CID anyone can recompute. Optionally link a pflow.xyz page and Claude walks you through it (sign-in). | Any MCP client with an AI you already use. | Yes, except guidance: nothing tells a newcomer where to start. |
| **L2** | Build | Take the model into code: `go get`, `cargo add` or `npm i`; generate Solidity, CEL guards (Anchor and CosmWasm via their repos); run the engine in your program. | **Code that is a derived artifact of your net**: a generated contract whose conformance vectors agree with the net's own trace, or a program that embeds the engine and gets byte-identical results to the browser. | A toolchain (Go, Rust or Node). | **Not from crates.io** (section 9). Go: yes. |
| **L3** | Prove | Read a verdict's method (structural, exhaustive, witness); keep a refutation's trace; generate the Lean file; check a ZK proof of one transition. | **A claim a stranger can re-check without trusting you**: a kernel-checked theorem about your net, or a proof record that `check_proof` re-verifies. | Lean 4 (optional); Rust for ZK. | Partly: verdicts yes, generated Lean in pflow-polyglot only, ZK yes in pflow-rs; the oracle named in the brief is not on a main branch. |
| **L4** | Compose and propose | Join parts into a composition (nets of nets) at typed ports; publish it by CID; propose a net or lesson for the catalog. | **Your part in the catalog**: a composition whose links the engine judged legal, citable by CID, and a proposal the maintainers can fold in. | Nothing beyond L1; the person's own work. | Composition yes (`pflow_bundle_*`, canvas building). Catalog proposal path does not exist (section 3.1). |

### 3.1 Why L4 is "propose", not "PR"

The contribution policy takes no outside code. The catalog, though, is data (ontology terms and nets), and
nets are content-addressed. So L4's contribution is: publish a composition (it has a CID), then file a feature
request naming the CID and the concept it teaches. A maintainer (Matt, or the factory under his taste calls)
decides whether it joins the ontology. The ontology release is CC0 and cannot be taken back (ontology README), so
joining is a deliberate act. Taste call T6 asks whether that is the intended door.

### 3.2 Refinements to the brief's levels

- **L1 has an optional upgrade, not a new level:** linking a pflow.xyz page (sign-in) so Claude can drive the views. Keeping it inside L1 avoids a level whose payoff is only "nicer".
- **L2 is per toolchain**, not one thing: Go (`go-pflow`), Rust (`pflow-rs`), JS (`@pflow-xyz/pflow-wasm`). A person stops at one; the tutorial picks by what they answered (section 5).
- **L3 splits three ways, each a stopping point:** 3a read verdicts and keep counterexamples (no install), 3b Lean, 3c ZK. Most people who reach L3 stop at 3a.
- **A "Teach" mode is not a level.** An educator runs L0 and L1 for others (persona P5).

---

## 4. Personas

Six, keyed to what the person wants. Names are labels, not people. Age floor: adult, or a child with an adult at the keyboard (audience research section 4).

| | P1 Curious learner | P2 Contract developer | P3 Systems and process architect | P4 Formal-methods researcher | P5 Educator | P6 Musician from BeatScript |
|---|---|---|---|---|---|---|
| **Wants** | To understand how a thing works: a queue, a board game, a recipe, a money flow. Not to learn a formalism. | Confidence a token or protocol cannot lose funds; contracts that match their spec. | To know if a workflow deadlocks, how a failure ripples, what changes if one rate moves; to see mined processes. | Claims that can be re-checked, with honest "unknown"s; cross-implementation agreement. | A lesson a class can follow with no accounts; something that works on a projector. | To see why their arrangement behaves as it does; to share the structure, not just the sound. |
| **Entry** | L0 | L1 (challenge past tokens) | L1 | L1, straight at the verdict taxonomy | L0 | L1 (their program already is a net) |
| **Path** | A "First verdict" | B "Contracts" | C "Systems" | D "Prove it" | E "Teach it" (A, no AI at L0) | F "Your track is a net" |
| **First aha** | "It told me the exact moves that get it stuck." | "Total supply can't change, and not because a check says so: the wiring makes it impossible." | "Three parts, and it lit only the joins that are legal; the failed-payment run replayed." | "`unknown` is a verdict, and the refutation replays byte for byte in Go, Rust and JS." | "The class's progress is one string; everyone's board is the same net." | "My call-and-response is a token passed between decks, and the engine can say they never clash." |
| **Stops at** | L0 or L1 | L2, sometimes L3a | L1, L2 (Go: eventlog, mining) | L3 | L1 (teaches others) | L1, sometimes L4 |
| **Cares about** | Plain words, no jargon | Generated code, conformance | Compose, what-if | Method, reproducibility | Floor, projector, no sign-in | Their own music |

Notes per persona:

- **P1** is the design floor. Everything else is a path off it. Default depth `outcome`, words `plain`.
- **P2** is the strongest L2 pull and the one most exposed to the package gap (section 9). Smart contracts also fit the connector listing's use case ("find deadlocks and prove what a system conserves before building it").
- **P3** includes process mining. Honest status: `mine.pflow.xyz` is a landing page and roadmap only; the engine is go-pflow `eventlog` and `mining`. Path C therefore ends at Go for now and says so.
- **P4** is the audience for the "consistent, not right" copy: they will check the claim, so the claim must be exactly "re-runnable and re-checkable".
- **P5** needs the Play rung with no AI and no account; any AI step is adult-driven (Claude's consumer terms are 18+). Never aim the AI link at a child.
- **P6** depends on BeatScript programs lowering to nets (BeatScript imperative 3, pflow imperative 7). **I did not verify** that a BeatScript-to-pflow-net export exists today; if it does not, path F is a roadmap item (T5 asks whether it ships in the first cut). Since then `beatscript net` does this, and path F is built on one program (`docs/roadmap-rubric.md` item 3.3).

---

## 5. Self-identification flow

Goal: place a person on a persona, a level, a path, a depth and a vocabulary in four questions, with no account and no model.

### 5.1 The questions

Asked in order; any can be skipped (a skip takes the default in brackets). Stable ids so the same table drives the page, the MCP tool and tests.

| id | Question | Answers (-> effect) |
|---|---|---|
| `goal` | What would you like to do? | `understand` (P1) / `contract` (P2) / `workflow` (P3) / `prove` (P4) / `teach` (P5) / `music` (P6) / `unsure` (P1) |
| `depth` | How much of the inside do you want to see? | `answer` -> depth outcome / `built` -> model / `math` -> math  [answer] |
| `code` | How do you feel about code? | `none` / `read` / `write: go` / `write: rust` / `write: js` / `write: solidity`  [none] -> sets the L2 toolchain |
| `ai` | Do you already use an AI assistant that can connect to tools? | `claude` / `other` / `none` -> L1 available, or L0 only  [none] |

A fifth line is **not a question**: "Using this with a child or a class? An adult should drive the assistant; the token game needs no AI." It is shown when `goal=teach` or the person says so (audience research: neutral, no age gate).

### 5.2 Placement is a table, not a model

A persona score is a sum over a fixed weight table, kept as data (`docs/onboarding/placement.json` once built). Ties go to P1.
The result is shown with its reasons and is correctable:

```
Start here: Explore, then Converse   ·   Path: First verdict   ·   Words: plain   ·   Depth: outcome
Because: you want to understand a system; you want the answer, not the inside; you have Claude.   [change]
```

Rules that follow from the audience research: the choice is a correctable chip; Claude may suggest a change but never switches silently; the engine's results read the same at every depth, only the words and the visible detail change.

### 5.3 Where it appears

1. **pflow.xyz, Connect window (first thing in it).** Four selects and the chip. The answer is kept in the URL fragment (`#place=goal:contract,depth:built,code:go,ai:claude`), not on a server and not in a cookie: shareable, resettable, no account. (A saved fragment is a "profile" in the audience research's sense, with no store behind it.)
2. **MCP, first step of tutorial mode.** `pflow_tour {tutorial:{op:"place"}}` with no answers returns the four questions as data for the learner's own Claude to ask in conversation; with `answers` it returns the placement. A client that already holds a fragment can pass it.
3. **`llms.txt` / the connector `instructions`.** They tell an agent to call `place` first when the person has not said what they want (section 8).

### 5.4 What placement returns

A placement is a *starting marking* of the tutorial net (section 6): which lessons are offered as a challenge (so an expert is never walled), the first path, the depth and the words rung. It is not stored.

---

## 6. Tutorial mode for the pflow MCP

### 6.1 Extend `pflow_tour`, do not add a tool

Sprawl check: a tutorial needs a lesson, steps, narration and a view of the page; `pflow_tour` already has steps and `say` lines.
Adding `pflow_learn` would duplicate its delivery half. So `pflow_tour` gains one optional argument, `tutorial`, mutually exclusive with `steps` and `action`.
One consequence needs a decision (T2): `pflow_tour` today needs a linked page and the `pflow:tabs` scope. In tutorial mode it must work without either.

- **No page, no sign-in (default):** the tool returns the tour as data (`delivered: "inline"`); the learner's Claude narrates, and may publish `pflow_artifact` for a visual.
- **Linked page and scope (`deliver: "page"` or `auto` when a page is linked):** the reveal is also pushed as a normal tour event; `pflow_level` is set to the depth.

This moves the scope check from "the tool" to "the `page` delivery", and `cmd/webserver/tabs_scope_test.go`'s rule ("every tab tool needs `pflow:tabs`") changes with it. That is a real security-relevant edit and gets its own test (an anonymous `tutorial` call must not reach `teachPush`).

### 6.2 The tutorial is a net

Per the standing rule "make the procedure a net": the syllabus is a Petri net in the pflow.xyz format, and the engine, not prose, decides what can happen next.

| Net element | Meaning |
|---|---|
| place `knows.<lesson>` (capacity 1) | You have done the lesson. Capacity 1 makes it fire once. |
| place `shaky.<lesson>` (capacity 1) | A prediction surprised you; a review is offered. |
| place `reached.<level>` (capacity 1) | A level's payoff is in hand. |
| transition `learn.<lesson>.hit` / `.miss` | Commit a prediction, then the engine's answer is revealed. Hit: prediction matched. Miss: it did not. |
| transition `review.<lesson>` | Clear `shaky` after a variant is predicted correctly. |
| transition `reach.<level>` | Graduation: fires when its required lessons are known. |
| arc from `knows.<prereq>` into `learn.*` | **Read arc**: a prerequisite is needed, not used up. |
| inhibitor arc from `knows.<lesson>` to `learn.<lesson>.*` | A lesson cannot fire twice. |

- **Prerequisites are places, lessons are transitions, progress is the marking** (as specified in the brief).
- **"What can I learn next" is the set of enabled transitions.** The tool returns it from the engine's enabled-set, not from a list in a prompt.
- **A challenge is free**: any enabled lesson accepts a prediction without being taught. A hit marks it learned. This is the no-walls rule.
- The syllabus is **generated** from ontology `ns:Lesson` objects (section 6.7) by a build step; it is never hand-kept.
- The engine proves the curriculum itself sound, in CI, with the tools the learner uses: `pflow_verify` shows the syllabus is 1-safe, every `learn.*` transition is live from the empty marking (no unreachable lesson), and every level is reachable. A lesson added with a missing prerequisite fails the build. This is the structural-not-checked rule applied to the curriculum.

Read-arc and inhibitor support in the editor's net format is assumed from `llms.txt` ("read arc, inhibitor") and `docs/pflow-notation.md`; the first implementation task is a test that this exact syllabus shape loads and verifies on both the Go and wasm engines.

### 6.3 Progress: a marking with a CID, carried by the caller

The server is stateless, so progress travels in each call and comes back in each answer.

```
progress = { "syllabus": "<cid of the syllabus net>",
             "learned":  ["tokens", "enabled"],
             "shaky":    [] }
```

- `progress_cid` = the CID of the syllabus document with `initial` set to this marking and **no `parents` field**. Same set of lessons learned, same CID, in any order. That makes it a *state* identity: a class handout, a thing you can paste into a new conversation, a value two people can compare.
- `trail_cid` = the same, plus `parents` (newest first, as the schema already allows) when the order matters. Optional.
- A person resumes by pasting `progress` (or a `progress_cid` of a saved net). Saving through `pflow_save` is the only thing that needs sign-in, and saved nets are public, so the tool says so before it suggests saving. A progress record holds lesson ids only: no name, no text.
- The CID is computed under a named sealing contract version (`SealVersion` 2 today). The syllabus records it. A reader on another version gets the version in the answer and can replay with `SealJSONLDV1`.

### 6.4 The predict-then-fire loop

One lesson is two calls. Structure, not trust, keeps the answer back.

1. **`lesson`**: returns the lesson's net (CID, to put on the canvas or open via `pflow_links`), one **question**, the **choices**, the depth-appropriate **setup lines**, and *no answer and no reveal*.
2. **`predict`**: carries the learner's choice. Only now does the tool call the engine, fire `learn.<lesson>.hit` or `.miss` on the syllabus, and return the **reveal** and the new progress.

There is no endpoint that returns a reveal without a prediction, so there is nothing for Claude to leak by accident.
(Claude could compute the answer with the other tools. That is fine: this is play, and the aim is a surprise, not a lock.)

Prediction kinds, because only some can be checked by a mechanism:

| Kind | Checked by | Marks hit/miss? |
|---|---|---|
| `choice` | The engine (the lesson names the tool, args and the predicate over its result) | Yes |
| `number` | The engine, within a stated tolerance | Yes |
| `free` | Nothing. Claude can comment. | **No.** Recorded as `taught`, never as hit or miss, and labelled "the assistant's judgment". |

A **miss** is not an error. The reveal leads with the engine's trace of what happened, replayable with `pflow_fire`, then `shaky.<lesson>` is set and `review.<lesson>` is offered with a *variant*: the same net with one change derived from a seed in the syllabus (a weight, a marking), so the learner tests the idea, not the memory of the answer.

### 6.5 Depth and words

- `depth`: `outcome` | `model` | `math`, the shell's existing levels (`pflow_level`). Each lesson carries up to three versions of every `say` and a `show` list per depth. Depth is **not** part of progress; changing it mid-lesson changes only what you are told and shown. A lesson may carry `depthMin` (a math-only lesson is hidden below `math` and is not required for any level).
- `words` (optional second axis, from the audience research; T3): `plain` | `build` | `types` | `compose` | `category`. The returned prompt packet names the allowed vocabulary rung. A deterministic check on the *assistant's reply* is out of this design's scope (the packet only instructs).
- Default depth and words come from `place`.

### 6.6 Interface

Existing arguments are unchanged (`steps`, `title`, `action`, `tab`). New:

```jsonc
// pflow_tour input, tutorial mode (mutually exclusive with steps / action)
{
  "tutorial": {
    "op": "place | menu | lesson | predict",   // default "menu"
    "answers":    { "goal": "contract", "depth": "built", "code": "write: go", "ai": "claude" },  // op=place
    "path":       "first-verdict",             // optional filter for menu; set by place
    "progress":   { "syllabus": "z4EB...", "learned": ["tokens"], "shaky": [] },   // omit = empty
    "lesson":     "stuck",                     // op=lesson, op=predict
    "prediction": "b",                         // op=predict: a choice id, a number, or free text
    "evidence":   { "kind": "digest", "value": "sha256:..." },   // op=predict, for local lessons (7.3)
    "depth":      "outcome | model | math",
    "words":      "plain | build | types | compose | category",
    "deliver":    "auto | page | inline",      // default auto
    "tab":        "<tab id>"                   // as today, only for page delivery
  }
}
```

Output, common envelope (all ops). Every field under `engine` is reproducible; everything under `teacher` is instruction to the assistant.

```jsonc
{
  "tutorial": {
    "syllabus": "z4EB...",                    // CID of the syllabus net (contract version in `seal`)
    "seal": 2,
    "progress": { "syllabus": "z4EB...", "learned": ["tokens","enabled"], "shaky": [] },
    "progress_cid": "z4EB...",
    "enabled":  [ { "lesson": "stuck", "teaches": "https://ontology.pflow.xyz/term/liveness",
                    "payoff": "find the exact move sequence that jams a system",
                    "kind": "choice", "minutes": 4 } ],
    "blocked":  [ { "lesson": "bounded", "needs": ["stuck"] } ],
    "levels":   [ { "level": "L0", "reached": true },
                  { "level": "L1", "reached": false, "needs": ["stuck", "yours"] } ],
    "stop_here_if": "L0 reached: you can read a verdict. To keep going, connect your assistant (L1)."
  },
  "engine":  { "tool": "pflow_fire", "args": {...}, "engine_version": "go-pflow v0.36.0", "result": {...} },
  "lesson":  { ... },                          // op=lesson | predict
  "tour":    { "title": "...", "steps": [ ... ], "delivered": "inline | page" },
  "teacher": { "voice": "...", "words": "plain", "depth": "outcome", "rules": [ ... ] }
}
```

Per op:

| op | In | Out (besides the envelope) |
|---|---|---|
| `place` | none (returns the four questions) or `answers` | Without answers: `questions` (ids, text, choices, defaults). With: `placement` {persona, level, path, depth, words, reasons[]} and a starting `progress` with `offered_challenges`. |
| `menu` | `progress`, optional `path` | `enabled`, `blocked`, `levels` only. Pure function of (syllabus, marking). |
| `lesson` | `lesson`, `progress`, `depth` | `lesson`: net CID, `question` {id, kind, text, choices[]}, `setup` (say lines at depth), `simplifications` (shown at depth math or on request). **No answer.** |
| `predict` | `lesson`, `prediction` (+ `evidence`) | `engine` (the call and its result), `outcome` hit / miss / taught, `reveal` as a `tour`, new `progress` and `progress_cid`, `fired` (the transitions fired on the syllabus), and the new `enabled`. |

Errors (all with a way forward, in the house style): unknown lesson; lesson not enabled (`blocked.needs` lists the missing ones, and says a *challenge* is still available if the person wants to skip ahead); syllabus CID this server does not know (the answer returns the current syllabus CID and the migration, section 7.2).

`teacher.rules` is fixed text, the same in every answer, so behaviour does not depend on a model remembering a prompt:
(1) engine facts and your words are separate; label which is which; (2) do not state the answer before `predict`; (3) use only the `words` rung's vocabulary and name the next rung's term in passing; (4) a surprise is a good thing, say so; (5) if the person says they know this, offer the challenge; (6) never claim the model is correct, only that results re-run.

### 6.7 Where lessons live: the ontology, one source

A lesson is an ontology object, so the syllabus, the llms.txt links, the book cross-links and the connector's library query are all views of it.

```turtle
ns:Lesson rdfs:subClassOf schema:LearningResource .
lesson:stuck a ns:Lesson ;
  ns:teaches          term:liveness ;              # a glossary concept that already exists
  ns:requires         lesson:enabled ;
  ns:exampleNet       ns:netCid "z4EB..." ;        # the missing predicate: a runnable net
  ns:sealVersion      2 ;
  ns:payoff           "find the exact move sequence that jams a system"@en ;
  ns:question         [ ns:kind "choice" ; ns:engineTool "pflow_reachability" ; ns:expect "deadlock_found" ] ;
  ns:inLevel          ns:L0 ;  ns:inPath path:first-verdict ;
  ns:bookChapter      <https://book.pflow.xyz/ch13-topology-driven-verification.html> .
```

This is also what makes "an ontology built from nets, each object a runnable net" true: **minting `ns:exampleNet` for the existing 9 patterns and the glossary concepts is the real work.** Lessons are the first objects to carry one.

### 6.8 Path A: First verdict (L0 to L1), for P1 and P5

Lesson nets marked *(mint)* are tiny teaching nets stored once and pinned by CID; the others are existing examples. **Caution:** the coffee-shop landing example's editor CID moved under sealing v2, so the lessons use nets whose CID did not move (`producer-consumer`, `usdc-bridge`) or mint new ones; the pinned CID is recomputed on the build's sealing version and checked.

| Lesson | Teaches | Net | Prediction (kind) | Engine call | Needs |
|---|---|---|---|---|---|
| `tokens` | place, token, transition | vending machine *(mint)* | After `insert-coin` fires once, how many tokens are in `credit`? (choice) | `pflow_fire` | none |
| `enabled` | when a transition can fire | producer-consumer (`z4EBG9jDW9ike1…`) | Which transitions are enabled now? (choice) | `pflow_info` / `pflow_fire` | tokens |
| `weights` | arc weight as a recipe | coffee recipe *(mint)* | Can it make a drink with 1 bean? (choice) | `pflow_fire` | enabled |
| `conserved` | invariants, conservation | usdc-bridge (`z4EBG9jC6HtPf…`) | Does the total across places ever change? (choice) | `pflow_invariants` | enabled |
| `stuck` | deadlock, reachability | two philosophers *(mint)* | Can it get stuck? (choice) | `pflow_reachability` | enabled |
| `bounded` | capacity, bounded | producer-consumer | Can the buffer ever hold more than 3? (choice) | `pflow_verify` | stuck |
| `rates` | what-if | enzyme or SIR (existing) | If this rate doubles, does the peak rise or fall? (choice) | `pflow_what_if` / `pflow_simulate` | weights, conserved |
| `yours` | model something you care about | none: Claude builds it with the person | Free (taught); then the engine runs a verdict on the result | `pflow_edit` then `pflow_check` and `pflow_verify` | conserved, stuck |

Levels: `reach.L0` reads `tokens`, `enabled` (doable in the browser alone, no AI). `reach.L1` reads `stuck` and `yours` (you talked to an engine about your own system and hold its CID). `weights`, `conserved`, `bounded`, `rates` are breadth, required for nothing: wide walls, no gates.

First aha: `stuck`. Reveal at depth `outcome`: "Yes: if both philosophers pick up their left fork at once, nobody can move. Here is that exact sequence" (the engine's counterexample, replayable). Same reveal at depth `math`: the reachability graph, the dead marking, and "this is a siphon that cannot refill".

### 6.9 Path B: Contracts (L1 to L2), for P2

The hosted MCP can run a plain net but not a token model with guards (the composition tool `pflow_bundle_net` refuses guards and data places, and the editor's format cannot express them). So path B has two halves, and the join between them is designed, not hidden.

| Lesson | Where | Teaches | Prediction (kind) | Check | Needs |
|---|---|---|---|---|---|
| `tokens`, `enabled` | hosted | as path A | challenge: offered first, one question each | engine | none |
| `supply` | hosted | an account-and-supply net: mint, burn, transfer over three accounts | Does any transfer change the total supply? (choice) | `pflow_invariants` | enabled |
| `guard` | hosted | a balance check as an arc weight | A transfer of 5 from an account holding 3: enabled? (choice) | `pflow_fire` | enabled |
| `generate` | **local** | the net becomes a contract | What does the generated `transfer` require? (choice, from the spec text) | digest of the generated source, deterministic per package version | supply, guard |
| `conform` | **local** | the contract agrees with the net | How many vectors agree? (number) | pflow-rs `conformance` v6 count, or the Go equivalent | generate |
| `guards-cel` | **local** | the same guard as a CEL expression | Same trace, same verdict? (choice) | conformance vectors | conform |

`reach.L2` reads `generate` and `conform`.

**The join.** A `local` lesson's `predict` carries `evidence`: a digest of the command's deterministic output. The syllabus holds the expected digest per `(package, version)`. The tool compares digests; it runs nothing and trusts nothing it cannot recompute, and the answer says "checked by digest, not run". A determined person can fake a digest. That is acceptable: nothing is graded, and the payoff is the thing the person now holds. It does mean the local lessons cannot go live until a package is pinned (section 9): the digest table needs a published version to point at.

First aha: `supply`. "The total can't change, and no check does that: it falls out of how the arcs are wired." (It is the P-invariant the engine finds, and `generate` then shows the contract carrying the same property.)

### 6.10 Paths C to F (sketch only; each is a lesson list generated from the same ontology)

Built since (roadmap item 2.5): B's hosted half, C, D and E. Where they differ from the sketch: `what-if` adds one of
something rather than changing a rate, because that is the tool's own question; C has no lesson that counts toward a
level past L0; D has no `zk` lesson; and E is the whole of path A plus `classroom`. F is still blocked.

- **C Systems** (P3): `compose` (queue + pool + saga from `pflow_bundle_example`), `legal-links` (`pflow_bundle_candidates`), `failure` (`pflow_bundle_run` failed-payment), `whatif` (rates). Ends at L1; L2 hands to Go `eventlog` and `mining`.
- **D Prove it** (P4): `verdicts` (proved / refuted / unknown and the method), `counterexample` (replay a refutation), `reproduce` (same seed, same doubles in Go, JS and Rust), `lean` (generate the Lean file and read `invariant_lift`), `zk` (one transition, 128 bytes).
- **E Teach it** (P5): path A at L0 only, plus a `classroom` lesson whose artifact is a `progress_cid` the whole class can compare.
- **F Your track is a net** (P6): `track-as-net`, `token-pass` (call-and-response), `never-clash` (a verdict about two parts), `share` (a composition by CID). Blocked on the BeatScript export check (section 4). Built since as "Your track, taken apart", five lessons on one program: `song-position`, `song-parts`, `song-loop`, `song-unheard`, `song-turns` (`docs/roadmap-rubric.md` item 3.3).

### 6.11 What this replaces and what it keeps

It keeps `pflow_tour`'s steps, `say`, Back/Next/End, the 30-step cap and the page refusal rules untouched. It adds no tool. It adds one input object and no state.

---

## 7. Discoverability

### 7.1 For people

- `pflow.xyz` Connect window: the four questions and the chip (section 5), then one URL to paste.
- `pflow.xyz/mcp.html`: a "Start here" first paragraph, outcomes first: "Ask your assistant to teach you, or to check a system you describe." It keeps Petri nets as the engine, not the headline (pflow #1).
- Each ontology term page gets a "Learn this" link to its lesson, and each book chapter a "Try it" link to the lesson net. Both are generated from `ns:Lesson`.

### 7.2 For crawlers and agents (legible by default)

| Surface | Change |
|---|---|
| `https://pflow.xyz/llms.txt` | A **Learn** section: the one line that starts it (`pflow_tour` with `tutorial.op = "place"`), the syllabus CID and URL, and the ontology lessons query. Keep the existing text; link, do not duplicate (axiom 4). |
| `https://pflow.xyz/llms-full.txt` | A worked first call and answer for each op (section 6.6), generated from the same fixtures the tests use. |
| MCP `initialize` `instructions` (`cmd/webserver/mcp.go`) | Add a sentence near the start: "To teach someone from scratch, call pflow_tour with tutorial.op=place." This string is what an AI client reads first, so it is the highest-leverage discoverability line. Keep it under the length that fits the other guidance. |
| `pflow_tour` tool description | Name the tutorial argument, and say it needs no sign-in or page. |
| MCP `prompts` capability | One prompt, `learn-pflow` (arguments: none), so clients that surface prompts show a "teach me" entry. Optional (T4): it adds a capability the server does not declare today. |
| `pflow_skill` | Its generated skill gains a "when asked to teach, run the tutorial" step, so a saved skill keeps working across sessions. Per the standing rule, offer it, never save it silently. |
| Ontology | `ns:Lesson` (subclass of `schema:LearningResource`), `ns:exampleNet`, `ns:inLevel`, `ns:inPath`. Term pages emit JSON-LD with `teaches`, `educationalLevel`, `learningResourceType`, `assesses`, `hasPart`. Version the release (0.6.0) and say so in `llms.txt`. |
| JSON-LD on `pflow.xyz` pages | A `Course` (the syllabus) with `hasPart` lessons, each a `LearningResource` with `teaches` pointing at the term IRI. Same data as the MCP answer. |
| Sitemap and `robots.txt` | List the syllabus and lesson term pages. |
| Registries | Check, at build time, the current MCP server-card / well-known conventions and the Claude connector directory's requirements. **I did not verify the 2026 specs** and will not guess field names here. |

### 7.3 Prompt data (Matt's 2026-11-24 direction)

The sites exist to learn what people ask their AI to do with the tools. In tutorial mode the useful, safe record is structural: `(op, lesson id, outcome, progress_cid, depth, words)` with no text and no identity, in the form `docs/design/agent-first-analysis.md` already uses for compositions ("command sequence, no text"). Anything beyond that, and anything about an account flagged as possibly a minor, is out (audience research section 4).

---

## 8. Claude connector directory

The two gates in `docs/connector-directory/checklist.md` map onto this work directly.

- **Gate 2, the library ("Reference docs").** Its conditions: a concept query returns a model, its invariants and theorem links with a CID; the query is a tool **on `pflow.xyz/mcp`** (the ontology is a separate server and does not count); "verified" means something a check decides; a returned part goes straight into `pflow_bundle_*`. The tutorial delivers each: a lesson is exactly *concept, net CID, engine check, book chapter*. What is still missing is a **concept query tool on `pflow.xyz/mcp`**. Taste call T4b: fold it into `pflow_bundle_parts` (the 13-part catalog, which already exists and is the nearest thing) rather than a new tool.
- **The tutorial as a listing claim.** Add a gate `tutorial` to `listing.json` (`status: building`, `evidence_tool: pflow_tour`) with claim markers (`teach`, `tutorial`, `lesson`) so `cmd/webserver/mcp_directory_test.go` refuses copy that outruns the shipped tutorial. Add an example prompt: "Teach me what pflow can tell me about a system, starting from nothing." Copy leads with outcomes, not nets.
- **Still manual, still Matt's, still open (from the checklist, unchanged):** confirm the portal's category labels; decide the slug (permanent); icon size; a reviewer test account (only `pflow_save` needs sign-in); run every tool in Claude and in MCP Inspector; 3 to 5 PNG screenshots from real Claude, at least 1000px wide, with prompts given separately; support contact; company name and compliance acknowledgements.
- **New for tutorial mode:** the screenshots are of a tutorial turn; a reviewer needs no account (state that); every tutorial tool already carries `title` and read-only hints (the new ops are read-only; `pflow_tour` page delivery keeps its current annotation, so the annotation question for a tool that is now read-only in one mode and not in another needs a look at `TestDirectoryToolRules`).
- **Directory policy and age.** Claude's consumer terms are 18+. The listing and the tutorial say "for adults, with a child at your side if you like"; no AI step is aimed at under-18s (audience research).

---

## 9. Package readiness (what blocks L2)

### 9.1 What is actually published (checked 2026-12-01)

| Package | Registry | State |
|---|---|---|
| `github.com/pflow-xyz/go-pflow` | proxy.golang.org | `v0.36.0` (2026-11-04), includes `codegen/solidity` and the ERC-20 example. `main` is 31 commits ahead. **Resolves today.** |
| `pflow`, `pflow-core`, `pflow-solver`, `pflow-tokenmodel`, `pflow-dsl`, `pflow-macros`, `pflow-zk`, `pflow-zk-arkworks`, `pflow-mcp`, `pflow-metamodel` | crates.io | `0.3.0`, 2026-02-26 (metamodel 2024). 219 commits behind. |
| `pflow-solidity`, `pflow-cel`, `pflow-compose`, `pflow-verify`, `pflow-reachability`, `pflow-eventlog`, `pflow-mining`, `pflow-cli`, `pflow-learn`, `pflow-parser`, ... | crates.io | **Not published.** The Solidity and CEL steps of the Rust README cannot be followed from crates.io. |
| git tags (pflow-rs) vs `Cargo.toml` vs crates.io | | `v0.11.0` vs `0.3.0` vs `0.3.0`: three numbers. |
| `@pflow-xyz/pflow-wasm` 0.3.0, `@pflow-xyz/pflow-mcp` 0.4.0, `@pflow-xyz/engine` 0.1.0, `@pflow-xyz/pflow-xyz` 1.26.0 | npm | Published. |

### 9.2 Is the net format versioned, with a promise?

No, not in the sense a downstream user needs.

- `@context: https://pflow.xyz/schema` is **one mutable URL**. A document does not say which version of the vocabulary it uses.
- The **sealing contract** has a version (`SealVersion`, `SEAL_VERSION`, `composite.SealVersion`) and a written history (`docs/model-identity.md`, "Sealing contract versions"), and a reader can reproduce v1 (`SealJSONLDV1`). That is good and it is the right shape. But it lives in code and one doc; a net's CID is undefined without saying "under version N".
- Version 2 changed the CID of editor-opened nets with a `null` before a value. None of the 29 stored objects changed. It is a case of "greenfield is the cheapest time to break CIDs", and it was done with a reader for the old one. It was not announced as a policy.
- go-pflow's README says what is replayed (goldens), not what is promised. The CHANGELOG "bumps minor for a behaviour change", which is a habit, not a promise.

### 9.3 The minimum

Three things, in this order. Each is small and each unblocks something named.

1. **A versioned schema and a one-page compatibility promise.**
   - Serve `https://pflow.xyz/schema/v1` (immutable) and keep `/schema` as an alias for the latest, with the version in the document (`schemaVersion`). The sealing version becomes a property of the *context version*, not of a file or a code constant, so a document that names `v1` is unambiguous about how its CID is computed.
   - Promise, in one page (`docs/COMPATIBILITY.md`, mirrored in the ontology as terms): (a) a net valid under `v1` stays valid and keeps its CID under `v1`; (b) a change to sealing makes a new context version; (c) old versions are served forever with a reader; (d) the SSA, parser and CID goldens are the executable form of the promise and fail the build when they move; (e) pre-1.0 packages may break minors, and say so in the CHANGELOG.
   - Unblocks: lessons that pin `(context version, seal version)`, so a CID in a tutorial is a promise rather than a coincidence.
2. **One published package, kept honest: go-pflow.** It is the nearest. Tag the current `main` as the next minor (`v0.37.0`), put the CHANGELOG "Unreleased" under it, add the compatibility line to its README, and make `go install github.com/pflow-xyz/go-pflow/cmd/pflow@v0.37.0` the L2 front door, with `go get` and `codegen/solidity` for the contract path. A Rust crate follows only once its three version numbers agree (T7 asks which numbering wins) and `pflow-solidity` and `pflow-cel` are on crates.io; until then the Rust README's Solidity section should say "from a checkout", not "`cargo add`".
   - Unblocks: the `generate` lesson (path B) can pin a package version and a digest.
3. **One end-to-end tutorial that runs in CI.** Path B, `supply` to `conform`, as an executable test: it loads the pinned syllabus, fires each lesson with the expected prediction against the real tools, and checks the digest table against a fresh `go install`. If any step drifts, the build fails. This is the proof that L2 works for someone who is not us, and it is a regression test for the compatibility promise.
   - Unblocks: calling L2 "ready" in public copy. Until it passes, copy says L2 exists "from source".

Not in the minimum, on purpose: publishing all 29 crates, a Python package, a stable 1.0, the bisimulation oracle, any mobile app.

---

## 10. Sequence

Ordered by groundwork first (bootstrapping phase). Each item is independently shippable and each ends in something a person can use.

| Step | What | Done when | Depends |
|---|---|---|---|
| M0 | Versioned schema + `COMPATIBILITY.md`; go-pflow tagged; pflow-rs version numbers agreed | `/schema/v1` is immutable and a golden test pins it; `go install ...@v0.37.0` works from a clean machine | none |
| M1 | `ns:Lesson`, `ns:exampleNet`, syllabus generator; mint the 3 teaching nets; path A lessons as ontology objects | The syllabus net is generated, loads, and `pflow_verify` shows 1-safe and every lesson live | M0 (pin) |
| M2 | `pflow_tour` `tutorial` ops `place`, `menu`, `lesson`, `predict` for path A; scope split with its test | A learner with no account completes `stuck` through Claude; `tabs_scope_test.go` shows an anonymous call cannot reach the page | M1 |
| M3 | Connect window placement + `llms.txt`, `instructions`, `mcp.html` | A cold agent reads `llms.txt` or `initialize` and starts the tutorial unprompted (a recorded test) | M2 |
| M4 | Path B: hosted half (`supply`, `guard`) | Challenge-skip and the two lessons pass on the live server | M2 |
| M5 | Path B: local half with digests; the end-to-end CI test | The CI test is green on a clean machine | M0, M4 |
| M6 | `listing.json` tutorial gate; library-query decision (T4b); screenshots from real Claude | Matt can submit; he does it | M2 to M5 |
| M7 | Paths C to F | per path | M2 |

Estimate for greenfield pace: M0 to M2 are days of work for the factory, not weeks; M5 depends on a human-free package tag and so is not blocked on anyone but Matt's taste calls. I did not size M6: it depends on the canvas gate, which is separate and still open.

---

## 11. Open taste calls

Batched, each with a suggested default. Answering "approve all" takes the defaults.

| # | Question | Options | Suggested |
|---|---|---|---|
| T1 | `pflow.xyz` opens straight into the IDE with no landing chat (code), but imperative pflow #4 says a chat landing. Where does the onboarding questionnaire live? | (a) the IDE's Connect window; (b) restore a chat landing; (c) both | (a), and update imperative #4 |
| T2 | Tutorial must work without a linked page or sign-in. How? | (a) extend `pflow_tour` and split its scope by delivery mode; (b) a new `pflow_learn` tool; (c) keep tab-only, accept sign-in | (a): fewer tools |
| T3 | One slider or two? | (a) depth only (outcome / model / math); (b) depth plus a `words` rung | (b) from the audience research, with `words` hidden until asked |
| T4 | The `prompts` capability for a "teach me" menu entry (4a), and a concept-lookup tool on `pflow.xyz/mcp` for the library gate (4b) | 4a: yes / no. 4b: fold into `pflow_bundle_parts` / new tool / defer | 4a yes; 4b fold in |
| T5 | Does path F (BeatScript to net) ship in the first cut? | (a) first cut; (b) after A to E | (b) until the BeatScript export is confirmed |
| T6 | L4's door for contributors, given "no outside PRs" | (a) publish a composition CID and file a feature request; (b) a form that mails the CID; (c) no door yet | (a) |
| T7 | Which version number wins for pflow-rs (git `v0.11.0`, Cargo `0.3.0`, crates.io `0.3.0`)? | (a) keep the git tags and bump Cargo to `0.12`; (b) restart at `0.4.0` and delete the tags' meaning; (c) 1.0 for the core crates only | (a) |
| T8 | The first published package for L2 | (a) go-pflow first; (b) Rust first | (a): it already resolves |

---

## 12. Sources

Read 2026-12-01, public or in the repos named.

- pflow-xyz `caf3e9f`: `README.md`, `CLAUDE.md`, `public/llms.txt`, `public/mcp.html`, `public/examples.json`, `docs/ide-shell.md`, `docs/model-identity.md`, `docs/connector-directory/{checklist.md,listing.json}`, `cmd/webserver/{tabs_teach.go,mcp.go,mcp_registry.go}`.
- go-pflow `README.md`, `CHANGELOG.md`, tag `v0.36.0` (proxy.golang.org).
- pflow-rs `README.md`, `docs/solidity.md`, `docs/pflow-mcp-0.4.0-test-report.md`, `Cargo.toml`, tags; crates.io API; npm registry.
- ontology-pflow-xyz `README.md`, live `llms.txt`, live SPARQL.
- book-pflow-xyz `proofs/README.md`, `PROOF-ROADMAP.md`, chapter list.
- `pflow-audience-research-2026-11-24.md`, `server-llm-usage-2026-11-24.md` (workspace research notes).
- Sibling runs surveyed with `val_tmux_list_windows`; this branch touches one new file in `docs/` and nothing else.

What I could not check: the BeatScript-to-net export; whether read and inhibitor arcs verify identically in the Go and wasm engines for the syllabus shape; the 2026 MCP server-card and directory conventions; slug and category labels in the portal.
