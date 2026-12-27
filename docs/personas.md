# pflow: a product review and a persona rubric

Design lens, not a growth plan. Status: **proposed**, for Matt's taste calls.
Written 2026-12-13 by val run `c4ec8ae3`. It feeds `pflow-onboarding` in project-datum and refines section 4
(Personas) of [`ONBOARDING-DESIGN.md`](ONBOARDING-DESIGN.md). It keeps that document's placement answers (`goal`)
working; the mapping is in section 6.

Read against pflow-xyz `322376e` (this is also the deployed build: `x-build-revision` on `/health`), the live
`https://pflow.xyz/mcp`, `ontology.pflow.xyz` 0.6.0 (live SPARQL), and book-pflow-xyz `61fbb6c`. Public sources only;
nothing from an employer.

**How to use this page.** Each persona ends in rubric checks of the form "a newcomer of this type can X within Y
without Z". A change to any pflow surface is judged by which checks it moves from fail to pass and which it breaks.
The yardstick is fidelity to the idea and a cozy design space (few decisions, no sharp edges, checks that explain
themselves). It is not sign-ups.

---

## 1. Review: what pflow is today

### 1.1 What it offers

| Surface | What is there today | Evidence |
|---|---|---|
| **pflow.xyz** (editor/IDE) | `/` opens straight into the IDE shell. No landing page. The shell has three levels of detail: outcome, model and math. The center bar has an **Examples** window (six saved nets, each replaying one recorded question offline) and a **Connect your Claude** window (the loop, connector URL, `claude mcp add`, offline `npx @pflow-xyz/pflow-mcp`). The Ask input is an offline keyword router. Results carry a provenance footer: Rerun, Copy MCP call, Copy link. | `docs/ide-shell.md` section 9; `public/petri-shell-guide.js`; `public/examples.json` |
| **Connector** `pflow.xyz/mcp` | 48 tools, stateless, no sign-in except `pflow_save` and the 9 tab tools (`pflow:tabs`). Single nets: edit, check, verify, reachability, invariants, simulate (ODE/SSA/SDE), what-if, optimize, game search. Compositions: 11 `pflow_bundle_*` tools (one is a 13-part catalog) and `pflow_canvas`. Also `pflow_artifact`, an engine-baked page to publish as is. **`pflow_lean` is live**: a call on 2026-12-13 returned `checked: pass` against pflow-lean v0.1.1, with an exhaustive deadlock-freedom proof and a P-invariant proof. | live tool list; live `pflow_lean` call |
| **Teaching** | `pflow_tour`, `_show`, `_level`, `_highlight`, `_annotate` and `_focus` drive a *linked* page. You need sign-in, the same account in the page and in the connector, and File > Link to Claude. There are no lessons, no progress and no placement. | `public/mcp.html` "Teaching in a linked page"; `pflow_tour` schema |
| **Ontology** | 0.6.0, CC0, 8,866 triples, a separate MCP server and SPARQL with no auth. 9 `NetPattern`s. **Zero triples carry a net CID or an `exampleNet`**. There is no `Lesson` class yet. | live SPARQL, 2026-12-13 |
| **Book** | Reframed in December 2026: chapter 1 is "A Model You Can Check", with two reading tracks (model / play). Chapter 18 rebuilds "From Description to Checked Model" around the live MCP tools, with printed calls. Lean proofs live in `proofs/`. It is CC0. | `REFOCUS-2026-12.md`; `chapters/` |
| **Libraries** | go-pflow `v0.36.0` resolves on the Go proxy. Most pflow-rs crates, including `pflow-solidity` and `pflow-cel`, are not on crates.io. npm has `@pflow-xyz/pflow-wasm`, `pflow-mcp`, `engine` and `pflow-xyz`. | ONBOARDING-DESIGN section 9; pflow-rs README ("not on crates.io") |

### 1.2 The path a newcomer actually takes

**In the browser, with no AI.**
1. pflow.xyz paints the editor at level **model**, the shell's default (`petri-shell.js:135`). The first thing on screen is a net canvas. The pitch ("describe a system, get back a proof that has been checked") is in the tab title and inside the Connect window. It is not on the first screen.
2. Examples opens six cards (coffee shop, tic-tac-toe, enzyme kinetics, predator-prey, producer-consumer, USDC bridge). A card opens the net with one question computed in the browser. This step works well and needs no account.
3. After that, nothing suggests an order or a next step except Connect.

**Through the connector.**
1. Paste one URL into Claude (or run one `claude mcp add` line). No sign-in. This is the cleanest step in the product.
2. Claude reads the `initialize` instructions. They open with *"snap parts together into a system you can run and check. Compositions (a PetriNetBundle: subnets, the ports…)"*. They do not mention the describe, build, check, prove loop, `pflow_lean`, or a first step for a newcomer.
3. The person describes a system. The assistant builds it with `pflow_edit` and checks it. The verdicts are honest: "unknown" is never reported as yes, failures come with replayable counterexamples, and refusals name what was refused. An answer that comes back through `pflow_artifact` is the strongest moment in the product.
4. To be *taught* in the page, the person must sign in, open pflow.xyz in a second window and link it. A phone-only or anonymous person cannot be taught in the page.

### 1.3 Gaps and sharp edges

| # | Sharp edge | Where | Hurts |
|---|---|---|---|
| S1 | **The Prove step is live, but every surface says it is coming.** `mcp.html` contradicts itself: its tool list describes `pflow_lean` as working, and its "On the way" section says it is not available. README, `llms.txt` and the Connect window also say "coming". | `public/mcp.html`, `README.md`, `public/llms.txt`, `petri-shell-guide.js:30` | Verifier, Agent |
| S2 | **The pitch changes from surface to surface.** The title, README, `mcp.html` and Connect window pitch an autoformalizer. The MCP `initialize` text, which an AI client reads first, pitches composition and uses "PetriNetBundle" in its second sentence. Imperative pflow #1 keeps Petri nets out of headline copy. | `cmd/webserver/mcp.go` instructions | Agent, Describer |
| S3 | **The first screen shows the engine.** There is no landing, the default level is `model`, and the outcome level is one click away but not the default. Imperative pflow #4 still says "landing opens on a chat" (taste call T1 is open). | `petri-shell.js` | Describer, Teacher variant |
| S4 | **"Claude can teach you through it" works only when signed in and linked.** `pflow_tour` has no lessons, no prerequisites and no progress, and needs `pflow:tabs`. | `tabs_teach.go`, `tabs_scope_test.go` | Describer, Agent |
| S5 | **The catalog is not runnable yet, and there are two of them.** The ontology's 9 patterns point at no net. The 13 runnable parts in `pflow_bundle_parts` live on pflow.xyz/mcp and are not ontology terms. Neither links to the other. This breaks axiom 4 (one source, many views) and is the largest gap from the north star. | live SPARQL; `pflow_bundle_parts` | everyone |
| S6 | **Jargon is not defined where it first appears.** Tool text uses marking, P-invariant, quasi-live, siphon, port, idiom and PetriNetBundle. `mcp.html` defines CID and net, but no surface links a term to its glossary entry (book appendix D, ontology term pages). | tool descriptions, `mcp.html` | Describer, Process owner |
| S7 | **There is no fidelity aid.** (Built since: the read-back, `internal/notation/readback.go`, roadmap item 2.1.) Imperative pflow #1 promises "a fidelity verdict". Today the burden is "the model is short enough to read". The ontology roadmap's faithfulness checks (read-back, scenario run, vacuity) are marked PROPOSED. | `docs/autoformalizer.md`; ontology `ROADMAP.md` Phase 4 | Describer, Process owner |
| S8 | **L2 from registries is mostly not possible.** The showcase (Solidity, Anchor, CosmWasm and CEL from one net, judged by conformance v6) needs a pflow-rs checkout. | crates.io; pflow-rs README | Contract builder |
| S9 | **Three different things are called "Ask".** (The editor's is "Find a check" since 2026-12-26.) The editor's Ask is an offline keyword router. The ontology explorer's Ask is a model behind GitHub sign-in and is off in production. "Ask Claude" means the person's own AI. | `petri-ask.js`; ontology `README.md` | Describer |
| S10 | **No way in for an L2 user.** No pflow surface mentions BeatScript or Layer-2 languages. BeatScript-to-net (`net@1`) is a proposed roadmap item (project-datum 6707). | Connect window LINKS; datum | L2 composer |

### 1.4 What is strong (keep it)

- **An honest engine.** A search that stopped answers "unknown", never yes. Failures come back as firing sequences you can replay. Refusals name the element (guards, data places). This is "consistent, not right" built into the tools, not only stated in the copy.
- **A real Prove step.** `pflow_lean` is deterministic codegen. The kernel runs on a separate worker that regenerates the file from the net itself. A fail voids every certificate in the file.
- **No account and no AI at L0.** The examples replay offline and are content-addressed. Phone layout and accessibility work (WCAG pinch-zoom, keyboard linking) are taken seriously.
- **The three levels (outcome, model, math) already exist** as the UI's spine. The depth setting the teaching imperative asks for is half built.
- **Copy discipline.** "Consistent, not right", open source and "the proof is about the model" appear on every surface.
- **Parity and identity.** Byte-exact SSA and CID agreement across Go, JS and Rust. Provenance footers. ViewSpec links that replay with no model.
- **`pflow_artifact`**, together with "do not hand-roll such a page", keeps an assistant from presenting its own verdicts as the engine's.
- **Connector setup**: one URL, no sign-in to start, an offline `npx` twin.

---

## 2. The personas

Six personas: five people and one AI client. Names are archetypes, not people. Every person is an adult; a child takes
part only with an adult at the keyboard (audience research, adopted in ONBOARDING-DESIGN). The fields:

- **Brings**: background and fluency with AI.
- **First question**: what they would type first.
- **Job**: what they want pflow to do for them, construction or analysis.
- **Entry**: adoption level, with L0 to L4 as in ONBOARDING-DESIGN section 3.
- **Depth**: outcome, model or math.
- **Delights** and **Loses**: what keeps them and what drives them away.
- **Checks**: the rubric checks for this persona.

### Prime persona: **The Describer**

| | |
|---|---|
| **Brings** | Adult with high-school maths. Uses Claude most days. No formal methods and no code needed. Has a real system in mind: a club's sign-up queue, a small shop's order flow, a board game's rules, a household rota. |
| **First question** | "Here's how our sign-up works. Can it get stuck, and what never changes?" |
| **Job** | Analysis first, with light construction (the model is the thing they build, by talking). |
| **Entry** | L0 for five minutes on an example, then L1 (the connector). Stops at L1, sometimes L3a (keeps a counterexample or a Lean file as a receipt). |
| **Depth** | Outcome by default, with model one click away. Math only on request. |
| **Delights** | "It showed me the exact moves that jam it." A link and an ID they can send someone. The engine's sentences are visibly separate from the assistant's. |
| **Loses** | A canvas of circles and boxes as the first thing on screen. "Marking", "P-invariant" or "quasi-live" with no definition. Being asked to sign in before seeing value. Not knowing whether the model says what they meant. |

**Teaching variant (folds in ONBOARDING-DESIGN's P5 Educator).** The same person running L0 for a class or a child:
nothing to sign into, works on a projector, the AI is driven by the adult. It needs the same surfaces and checks, plus
delivery to a group, so it is a mode of the Describer, not a separate persona.

**Checks**
- **D1.** A Describer can open pflow.xyz cold and get an engine verdict, with the move sequence that produced it, on an example within **5 minutes**, without an account, an AI, or a Petri-net term on the first screen.
- **D2.** After pasting one URL into Claude, a Describer can describe their own system and get back a verdict, a link that opens it and a CID within **15 minutes**, without signing in or reading a tool name.
- **D3.** Every term above outcome level that the page or the assistant uses is **one click** from a plain definition and a runnable example net, without leaving the flow.
- **D4.** In every answer a Describer can tell which sentences came from the engine and which from the assistant, **without asking**.
- **D5.** A Describer can stop at any point and keep what they have (a link or a CID), **without an account**. In the teaching variant, a class can compare progress as one string.

**Why the Describer is prime.** The north star has two halves: the auto-formalizer (plain words in, checked model out)
and the catalog (each explained object a runnable net Claude can teach you through). The Describer is the only persona
who exercises both at once. They formalize their own system, and they learn each idea through a net as it comes up.
They are also the teaching floor (an adult with high-school maths), so every other persona is this path with the depth
turned up. That is the "pick one prime segment, scale the UI up and down" imperative taken literally. Their path also
uses only what is live: the connector, the engine, Lean and `pflow_artifact`. It does not touch the weakest area
(packages, S8), so designing for them improves the product now rather than waiting on groundwork.

Two strong alternatives, and why they come second:
- **The Contract builder** fits construction and codegen well. But blockchain is one domain among several, and their
  path is gated on publishing packages. Designing for them first would bias the vocabulary toward Solidity.
- **The Verifier** is already the best-served persona (section 4.2). Putting them first would raise the floor and leave
  S3, S4 and S6 in place.

### **The Contract builder**

| | |
|---|---|
| **Brings** | Smart-contract or backend developer (Solidity, Rust or Go). Fluent with AI, often through Claude Code. Has been bitten by a supply or locking bug. |
| **First question** | "Can any sequence of calls change total supply? Show me." |
| **Job** | Construction: a contract that is a derived artifact of a net, with conformance vectors to show it. |
| **Entry** | L1 (offered the L0 basics as a skippable challenge), then L2 and L3a. |
| **Depth** | Model, with math for invariants. |
| **Delights** | "Supply can't change, and not because a check says so: the wiring makes it impossible." The same net yields Solidity, Anchor and CosmWasm, with conformance traces they can replay. A Lean file that passes. |
| **Loses** | `cargo add pflow-solidity` fails. A guard refused with no hint of where guards are handled. Copy that hints the contract is "correct". |

**Checks**
- **C1.** A Contract builder can see that a token net conserves supply and get a Lean file that **passes** within **10 minutes**, without installing anything.
- **C2.** They can go from that net to a generated contract with passing conformance vectors within **30 minutes** of a registry install (`go get`, `cargo add` or `npm i`), without cloning a repo.
- **C3.** When the hosted tools refuse a guard or data place, the refusal names the element *and* the path that handles it, so they never have to guess.
- **C4.** No surface says the contract is correct, only that it conforms to the net and that the net's properties are proved.

### **The Process owner**

| | |
|---|---|
| **Brings** | Operations lead, systems architect or analyst. Thinks in queues, approvals, retries and SLAs. Uses AI in chat. Some has event logs. |
| **First question** | "If payment fails halfway, where does the order end up? Which steps can run at the same time?" |
| **Job** | Both: compose a system from parts (construction), then ask what-if questions and find failure paths (analysis). Process mining is the second half. |
| **Entry** | L1, then L4 (composition). L2 is Go `eventlog`/`mining` only when logs are in play. |
| **Depth** | Outcome for answers, model for compositions. The categorical views only if they ask. |
| **Delights** | Three parts snapped together, with only the legal joins lit up. The failed-payment run replays. A part named in their own words ("approval desk", "circuit breaker"). |
| **Loses** | Cospans, spiders and operads on the first composition page. Finding that `mine.pflow.xyz` is only a roadmap after they have prepared a log. |

**Checks**
- **P1.** A Process owner can compose a queue, a worker pool and a saga from the parts catalog and see which joins are legal within **15 minutes**, without meeting a categorical term unless they raise the depth.
- **P2.** They can replay a failure scenario and get, in plain words, where it stops and why, with the replay one click away.
- **P3.** They can look up a pattern by its everyday name and get a runnable net in **one step** (one tool call or one click).
- **P4.** They can tell from the first page they read whether event-log mining works today, without hitting a dead end.

### **The Verifier**

| | |
|---|---|
| **Brings** | Formal-methods practitioner or researcher, or a sceptical engineer. Knows Lean, model checking or Petri nets. Uses AI warily. |
| **First question** | "What exactly do you prove, by what method, and can I re-run it without trusting you?" |
| **Job** | Analysis: claims that a stranger can re-check, with honest "unknown"s. |
| **Entry** | L1 straight to L3 (Lean, the verdict taxonomy, parity). |
| **Depth** | Math. |
| **Delights** | "Unknown" is a verdict. A refutation replays byte for byte in Go, Rust and JS. A kernel-checked file regenerated on a separate worker. EXISTS / PROPOSED / JUDGMENT marks in the ontology roadmap. |
| **Loses** | One page saying both "Lean is live" and "Lean is coming" (S1). A CID cited with no sealing version. Any hint of overclaiming. |

**Checks**
- **V1.** A Verifier can reproduce any verdict shown on any surface from its provenance (tool, arguments, engine version) within **10 minutes**, using only public code.
- **V2.** They can find in **one place** what is live and what is coming, with no surface contradicting another.
- **V3.** They can get a kernel-checked Lean file for a small net, and an "unknown" (never a pass) for a net too large to enumerate.
- **V4.** Before citing a CID, they can see which sealing contract version it was computed under, without reading code.

### **The L2 composer**

| | |
|---|---|
| **Brings** | A person who already makes things in a Layer-2 language on pflow (BeatScript is the first). Musician or tinkerer. Fluent with AI through the BeatScript MCP. No interest in nets as such. |
| **First question** | "Why do these two parts never clash? Can my arrangement get stuck?" |
| **Job** | Analysis of their own L2 work. Sometimes construction: sharing a structure by CID, or composing it with another L2. |
| **Entry** | L1 (their program already lowers to a net, once `net@1` exists), sometimes L4. |
| **Depth** | Their L2's own vocabulary. pflow's model or math level only on request (axiom 6: nothing from L1 leaks up). |
| **Delights** | "My call-and-response is a token passed between decks, and the engine says they never clash." |
| **Loses** | Being dropped into JSON-LD and places. No way to get from BeatScript to pflow in the first place (S10). |

**Checks**
- **L1.** An L2 composer can see a program from their language as a pflow net, by CID, within **10 minutes**, without learning pflow's JSON-LD.
- **L2.** They can ask one structural question about their program and get an engine verdict worded in their language's terms.
- **L3.** Below the math level, no answer uses an L1 term their language does not use.

### **The Cold agent** (the person's own AI)

| | |
|---|---|
| **Brings** | An AI client (Claude or another) that has just connected to `pflow.xyz/mcp` and has never seen pflow. It reads `initialize`, tool descriptions, `llms.txt` and errors, and nothing else. pflow makes no model calls, so this agent is the only "teacher" the product has. |
| **First question** | (from its person) "Teach me what this can do." / "Check this system I'll describe." |
| **Job** | Choose tools, narrate results honestly, and recover from errors without help. |
| **Entry** | Every level, on its person's behalf. |
| **Depth** | Whatever its person was placed at. It needs to be told which, because it cannot see the page. |
| **Delights** | One sentence that says where to start. Tools whose answers carry their provenance. Errors that name the next step. |
| **Loses** | Instructions that lead with jargon (S2). Contradictory status (S1). A teaching tool that refuses because nobody is signed in (S4). |

**Checks**
- **A1.** From the `initialize` text alone, a Cold agent picks the right first tool for "teach me" and for "check my system", without trial calls.
- **A2.** Every claim it may make about a model has a tool that returns it with provenance, so it never has to compose a verdict itself.
- **A3.** Every error answer names a next step, so it can recover without asking its person.
- **A4.** What is live, and what needs sign-in, reads the same in `initialize`, tool descriptions, `llms.txt` and `mcp.html`.

---

## 3. Depth and adoption at a glance

| Persona | Prime? | Job | Entry, then stop | Default depth | Words |
|---|---|---|---|---|---|
| Describer | **yes** | analysis (+ build by talking) | L0, then L1 (L3a) | outcome | plain |
| Contract builder | | construction | L1, then L2, L3a | model | build / types |
| Process owner | | both | L1, then L4 (L2 Go for logs) | outcome / model | build / compose |
| Verifier | | analysis | L1, then L3 | math | types / category |
| L2 composer | | analysis (+ share) | L1 (L4) | their L2 | their L2's own |
| Cold agent | | carries the others | any | as placed | as placed |

---

## 4. Rubric matrix

### 4.1 From mechanisms

What the tests say, not what a reader thinks: each check of section 2 is split into claims, and each claim names what
decides it (`internal/rubric/checks.json`). "Landing" and "Connector setup" mean what they mean in 4.2. The tests ran in
this repository; what needs the live site or another repository is named and not claimed.

<!-- rubric-matrix:begin (written by `make matrix`; change internal/rubric/checks.json, not this) -->

**22 pass, 3 judgment, 3 waiting on an item, 0 fail, 8 not run**, of 36 cells.

A cell is **pass** only when every claim behind it passes. Otherwise it is the first of these that any claim is in: **fail**, **waits** (its mechanism belongs to a roadmap item that is not built), **not run** (it did not run here, or nobody has recorded it) or **judgment** (no mechanism can decide it). The minutes in the checks are targets: nothing here measures them, so no cell claims them.

- Go tests last recorded 2026-12-27 at `ec99c3f`.
- deno tests last recorded 2026-12-27 at `ec99c3f`.
- browser smokes last recorded 2026-12-27 at `ec99c3f`.

| Persona | Landing | Connector setup | Editor / IDE | MCP tutorial | Ontology | Book |
|---|---|---|---|---|---|---|
| **Describer** | **pass** (4 claims) | **judgment**: D2.meant (3 of 4 pass) | **pass** (5 claims) | **pass** (2 claims) | **waits on 2.3**: D3.ask; not run: D3.served (needs the live site ontology.pflow.xyz) (1 of 3 pass) | **not run**: D3.book (needs book-pflow-xyz, its generated links (trylinks.py)) |
| **Contract builder** | **pass** (2 claims) | **pass** (4 claims) | **waits on 3.1**: C2.install (1 of 2 pass) | **waits on 3.1**: C2.install (1 of 2 pass) | **pass** (2 claims) | **not run**: C2.book (needs book-pflow-xyz, chapter 14) |
| **Process owner** | **pass** (1 claim) | **pass** (2 claims) | **pass** (3 claims) | **pass** (1 claim) | **not run**: P3.served (needs the live site ontology.pflow.xyz) (1 of 2 pass) | **judgment**: P4.book |
| **Verifier** | **pass** (1 claim) | **pass** (4 claims) | **pass** (2 claims) | **pass** (1 claim) | **not run**: V4.served (needs the live site ontology.pflow.xyz) (1 of 2 pass) | **not run**: V3.book (needs book-pflow-xyz, its proofs workflow) |
| **L2 composer** | **pass** (1 claim) | **pass** (3 claims) | **pass** (2 claims) | **pass** (1 claim) | **pass** (1 claim) | **judgment**: L1.book |
| **Cold agent** | **pass** (1 claim) | **not run**: A1.run (not recorded) (4 of 5 pass) | **pass** (2 claims) | **pass** (2 claims) | **not run**: A2.terms (needs the live site ontology.pflow.xyz (its MCP server)) | **not run**: A1.chapters (needs the live site ontology.pflow.xyz and book-pflow-xyz) (1 of 2 pass) |

**What decides each claim**

| Claim | It says | Decided by | Now |
|---|---|---|---|
| D1.words | nothing on the first screen is a modelling term | shell smoke: no modelling term is on the first screen; `public/petri-place_test.ts`: placement: nothing the first screen can show uses a modelling term | pass |
| D1.cold | a first visit opens on the outcome level, and the first example opens with no account and no model call | shell smoke: a first visit opens on the outcome level, with no canvas; shell smoke: the first thing to open is an example, as a plain link; links smoke: card coffee-shop: a result opens; links smoke: card coffee-shop: saved version, reproduced with no model call; `TestNoModelRoutes` | pass |
| D1.verdict | each example shows what the engine answers today, not a stored picture of it | `public/examples_test.ts`: examples.json: every curated view replays to the digests it was recorded with | pass |
| D1.moves | an example shows the move sequence that produced its verdict | `public/examples_test.ts`: examples.json: an example shows the moves behind its verdict, in order and in plain words, and the net can make them; links smoke: card two-philosophers: the moves behind the verdict are shown in order; links smoke: card two-philosophers: Go replays each move on the canvas, and goes back to the start | pass |
| D2.chain | build, check, link and CID answer a caller with no sign-in, and the refuted property comes with its moves | `TestRubricOwnSystemNeedsNoSignIn` | pass |
| D2.meant | the model says what the person meant, and no tool name reached them | a person | **judgment**: the person's own AI turns words into the model, in a conversation pflow does not see |
| D2.lessons | the first path runs start to end with no sign-in and no page, in plain words | `TestTutorialWalksEveryPathAnonymously`; `TestTutorialPlainLinesArePlain`; `TestTutorialOnlyPredictReveals`; `TestSyllabusNeverWallsAnyoneOff` | pass |
| D3.nets | every catalog part and lesson has a net that seals to the CID its term states | `TestEveryPartHasItsTerm`; `TestCatalogNetsSealToTheirCIDs`; `TestTutorialTeachesOntologyTerms` | pass |
| D3.answers | a tool answer that uses a modelling term names it, with the term's page in the ontology | `TestMCPAnswersNameTheirTerms`; `TestMCPArtifactSummaryNamesItsTerms`; `TestGlossaryTablesAreWhole` | pass |
| D3.page | a modelling term on the page links to its definition and its net | links smoke: card two-philosophers: the first use of a term links to the page that explains it; `public/petri-term-links_test.ts`: a report links the fields the server's glossary names, for the command that answers with them, and only those; `TestPageTermsAreCurrent` | pass |
| D3.served | a term's page gives its definition and a net that shows it | the live site ontology.pflow.xyz | **not run** |
| D3.ask | the ontology has a plain-words way in | item 2.3 | **waits** |
| D3.book | a chapter's terms open a net | book-pflow-xyz, its generated links (trylinks.py) | **not run** |
| D4.answers | an engine answer carries its provenance, and a refusal does not | `TestMCPAnswersCarryProvenance`; `TestMCPArtifactSummaryCarriesProvenance`; `TestMCPRefusalCarriesNoProvenance` | pass |
| D4.page | a result on the page names the engine that made it | links smoke: card coffee-shop: the footer's version is the spec's engine | pass |
| D5.keep | an unsaved model travels in a link, with no account | `TestRubricOwnSystemNeedsNoSignIn`; links smoke: copy link, unsaved small net: /?data=&lt;permalink&gt;#view= | pass |
| D5.class | the same lessons learned give one progress CID, whatever the order | `TestProgressIsAStateNotAnOrder` | pass |
| C1.supply | the hosted tools find a token net's supply law and write a Lean file for it | `TestRubricTokenNetConservesSupply` | pass |
| C1.kernel | the Lean kernel accepts that file | `TestGoldenSupplyChecksInLean` | pass |
| C1.first | the contract goal opens on a supply net and its Lean file | shell smoke: the contract goal opens at the model level; shell smoke: the contract goal offers the token supply, and its link keeps the placement; shell smoke: its Lean file is served, and the page says what accepted it | pass |
| C2.hosted | the contract path has hosted lessons | `TestTutorialWalksEveryPathAnonymously`; `TestTutorialLessonsMatchTheOntology` | pass |
| C2.install | a generated contract passes its vectors from a registry install | item 3.1 | **waits** |
| C2.book | chapter 14's listing builds | book-pflow-xyz, chapter 14 | **not run** |
| C3.path | a refused guard or data place names the path that handles it | `TestMCPEveryRefusalNamesTheNextStep`; `TestMCPBundleNetGuardRefusalNamesThePath`; `TestRubricDataPlaceRefusalNamesThePath` | pass |
| C4.promise | the connector promises consistent results, not right ones | `TestStatusFileIsWellFormed`; `TestStatusSurfacesAgree` | pass |
| C4.words | a word list refuses "correct" in contract copy | `TestContractCopyNeverSaysCorrect` | pass |
| C4.terms | each token standard that states a supply law has a net and a certificate | `TestCertificatesAreCurrent`; `TestSupplyNetsKeepTheirLaw` | pass |
| P1.joins | picking a port shows the joins the server allows, and a part can be found and composed | canvas smoke: picking a port lights its targets; canvas smoke: the legal targets come from pflow_bundle_candidates; `TestFindReturnsAModelWithACID` | pass |
| P1.plain | the composition page opens on parts and joins, with no categorical term | views smoke: desktop: a first visit opens on the parts, at the outcome level; views smoke: desktop, first open: no modelling term is on screen; views smoke: desktop, first open: nor one of the page's own; views smoke: desktop, a port picked: no modelling term is on screen; views smoke: phone: a first visit opens on the parts, at the outcome level; views smoke: phone, first open: no modelling term is on screen; views smoke: phone, first open: nor one of the page's own | pass |
| P2.words | a failed run is told in plain words with the replay one click away | views smoke: desktop: a failed run is told in words; views smoke: desktop: the server's own words, unchanged; views smoke: desktop, a failed run: no modelling term is on screen; views smoke: desktop: the replay is one click away; views smoke: phone: a failed run is told in words; views smoke: phone: the replay is one click away; `TestReadBackWords`; `TestReadBackAgreesWithTheEngine` | pass |
| P2.lessons | the systems path has lessons | `TestTutorialWalksEveryPathAnonymously`; `TestTutorialLessonsMatchTheOntology` | pass |
| P3.find | an everyday name returns a net with a CID in one call | `TestFindReturnsAModelWithACID`; `TestFindSaysWhatItMatched`; `TestFindByEverydayName` | pass |
| P3.term | each part is an ontology term with that net | `TestEveryPartHasItsTerm`; `TestCopyMatchesTheLock` | pass |
| P3.served | the served ontology has those terms | the live site ontology.pflow.xyz | **not run** |
| P4.first | the first page says where mining stands, in the status file's words | shell smoke: the workflow goal says where mining stands, in the status file's words; `TestStatusSurfacesAgree` | pass |
| P4.book | chapters 5, 10 and 11 answer a process owner's questions | a person | **judgment**: whether a chapter teaches its reader is a reading, not a test |
| V1.connector | the call an answer names gives the same verdict again, on the engine go.mod pins | `TestRubricVerdictReplaysFromItsProvenance`; `TestProvenanceEngineIsGoMods` | pass |
| V1.page | a view on the page replays from its link, and says so when it differs | `public/examples_test.ts`: examples.json: every curated view replays to the digests it was recorded with; links smoke: copy link: the copied link opens in a fresh page; links smoke: tampered digest: the chip says so | pass |
| V1.lessons | the prove path has lessons | `TestTutorialWalksEveryPathAnonymously`; `TestTutorialLessonsMatchTheOntology` | pass |
| V2.one | one file says what is live, the server bears it out, and no surface contradicts it | `TestStatusSurfacesAgree`; `TestStatusLiveStepsHaveEvidence`; `TestStatusOpenGatesHaveEvidence`; `TestStatusOnTheWayIsTheClosedGates`; `TestStatusFileIsServed` | pass |
| V3.kernel | the Lean kernel accepts a small net's file | `TestGoldenChecksInLean/mutex` | pass |
| V3.unknown | a net too large to enumerate answers unknown, never a pass | `TestRubricTooLargeANetIsUnknown` | pass |
| V3.book | the book's Lean proofs build | book-pflow-xyz, its proofs workflow | **not run** |
| V4.connector | every answer states the sealing version of its CIDs | `TestMCPAnswersCarryProvenance` | pass |
| V4.page | the page states the sealing version beside a CID | links smoke: card two-philosophers: the footer states the sealing version beside the CID; links smoke: card coffee-shop: the footer claims no sealing version for a net it cannot seal to its CID; `public/petri-seal-check_test.ts`: sealedVersion: a net that seals to its CID gives the version; one that does not gives nothing; `public/petri-seal-check_test.ts`: the footer states the version beside the CID when the record has it, and never guesses from a link | pass |
| V4.term | each catalog net's term states the sealing contract it was sealed under | `TestEveryPartHasItsTerm` | pass |
| V4.served | the served release is the one its manifest states | the live site ontology.pflow.xyz | **not run** |
| L1.first | the music goal opens their path, not an honest "not yet" | shell smoke: the music goal opens on a track; shell smoke: and its path is the one about a track; shell smoke: with the music goal no modelling term is on the first screen; `TestTutorialPlace` | pass |
| L1.cid | a program of their language opens as a net by CID, with their labels | links smoke: card lost-outro: the verdict names the outro as the program does; links smoke: card lost-outro: the way to the loop, step by step, in the program's words; `public/examples_test.ts`: examples.json: the track opens in its program's words, says the outro is never reached, and links the program; `TestProgramNetsAreHeldToTheirCID`; `TestLostOutroSpeaksTheProgramsWords` | pass |
| L1.lessons | the track path has lessons | `TestTutorialTrackPath`; `TestTutorialWalksEveryPathAnonymously`; `TestTutorialLessonsMatchTheOntology` | pass |
| L1.terms | the ontology has the lowering terms | `TestCopyHasTheLoweringTerms` | pass |
| L1.book | chapter 21 takes a BeatScript reader to a net | a person | **judgment**: whether a chapter teaches its reader is a reading, not a test |
| L2.words | a verdict is worded in the program's own terms | links smoke: card lost-outro: at the outcome level it answers in plain words first; links smoke: card lost-outro: the engine's own answer is one closed part; links smoke: card lost-outro: and holds the engine's answer unchanged; `public/petri-plain_test.ts`: all nine example cards open with a plain first line, and nothing they say uses a word of the model depth; `TestSharedCases`; `TestPlainWordsWithAVocabulary`; `TestPlainWordsAddAFieldAndChangeNone` | pass |
| L3.words | a word list refuses an L1 term in every plain sentence, and anywhere on a card at the outcome level | links smoke: card lost-outro: nothing on it uses a word of the model depth; links smoke: card two-philosophers: nothing on it uses a word of the model depth; `public/petri-plain_test.ts`: no sentence of the table uses a word of the model depth; `public/petri-plain_test.ts`: every kind and status, asked of the catalog and the examples: no word of the model depth, and an unknown never reads as an answer; `TestPlainWordsEveryKindOverTheCatalog` | pass |
| A1.text | the initialize text opens with the loop and says where to start for both questions | `TestStatusInitializeLeadsWithTheLoop` | pass |
| A1.run | a cold agent picks the right first tool for both questions, with no trial call | a recorded run (`internal/rubric/cold-agent.json`; format in `internal/rubric/coldagent.go`) | **not run**: not recorded |
| A1.lessons | "teach me" is a menu line, and the tutorial answers with no sign-in and no page | `TestPromptLearnPflow`; `TestTutorialWalksEveryPathAnonymously`; `TestTutorialRunsWithTabPushOff` | pass |
| A1.depth | the agent is told the depth its person was placed at | `TestTutorialPlace`; `TestPlacementAgreesWithThePage` | pass |
| A1.book | a part's answer names its chapters, and an engine's answer names the term whose page does | `TestPartsCatalogCarriesTheTerms`; `TestMCPAnswersNameTheirTerms` | pass |
| A1.chapters | a term's page names its chapter, and the book's llms.txt lists the links back | the live site ontology.pflow.xyz and book-pflow-xyz | **not run** |
| A2.answers | each step's evidence tool answers with provenance | `TestStatusLiveStepsHaveEvidence`; `TestMCPAnswersCarryProvenance` | pass |
| A2.terms | a term's meaning comes from the ontology's own tools, with no sign-in | the live site ontology.pflow.xyz (its MCP server) | **not run** |
| A3.next | every tool's refusal names a next step | `TestMCPEveryRefusalNamesTheNextStep`; `TestNextStepRule` | pass |
| A4.same | live and sign-in read the same in initialize, the tool descriptions, llms.txt and mcp.html | `TestStatusSurfacesAgree`; `TestStatusSignInMatchesTheServer`; `TestRubricToolDescriptionsAgreeOnSignIn`; `TestMCPDocsListEveryTool` | pass |

<!-- rubric-matrix:end -->

### 4.2 The first matrix, 2026-12-13 (a reading, kept as history)

Each cell is **pass**, **partial** or **fail**, measured 2026-12-13 against the persona's checks, with one line of
evidence. "Landing" means the first thing each persona meets: pflow.xyz's first screen for people, `llms.txt` for the
agent. "Connector setup" covers adding the connector and the connector's own guidance (for the agent, the `initialize`
text).

| Persona | Landing | Connector setup | Editor / IDE | MCP tutorial mode | Ontology | Book |
|---|---|---|---|---|---|---|
| **Describer** | partial: examples replay offline, but the first screen is a model-level canvas and the pitch is inside a modal (S3) | **pass**: one URL, no sign-in to start | partial: an outcome level exists but is not the default; linking needs sign-in | **fail**: not built; `pflow_tour` needs a linked page and `pflow:tabs` (S4) | **fail**: a term explorer with no runnable net per term and no plain-words way in (S5) | partial: chapter 1 is "A Model You Can Check", but it is a 25-chapter book that no tool answer links to |
| **Contract builder** | partial: USDC Bridge is an example, but codegen is mentioned only in `llms.txt` | **pass**: `claude mcp add` one-liner; offline `npx` twin | partial: builds and checks nets; guards and data places refused; no codegen here | **fail**: path B not built | partial: components and dependencies queryable; no contract pattern carries a net | partial: chapters 12, 14 and 18 cover it; chapter 14 says its generated Go does not build. L2 itself fails (S8) |
| **Process owner** | partial: coffee-shop and producer-consumer examples; mining unreachable (`mine.pflow.xyz` is a roadmap) | **pass** | partial: Simulate what-if is good; `compose.html` led with categorical views (it opens on the parts since roadmap item 2.4) | **fail**: path C not built | partial: 9 patterns in their vocabulary (queue, saga, workflow), none runnable | **pass**: chapters 5, 10 and 11 (coffee shop, state machines, process mining) |
| **Verifier** | partial: "consistent, not right" and open source stated; Lean called "coming" though live (S1) | **pass**: documented limits; "unknown" never yes; stateless | **pass**: math level, provenance footer (Rerun, Copy MCP call), ViewSpec replay | **fail**: path D not built | **pass**: CC0, SPARQL, a versioned release, EXISTS/PROPOSED/JUDGMENT marks | **pass**: `proofs/` Lean, chapter 20 (dual implementation), appendix E |
| **L2 composer** | **fail**: no pflow surface mentions BeatScript or L2 (S10) | partial: the pflow connector works, but nothing lowers their program to a net yet | partial: opens any net; no L2 import | **fail**: path F not built | partial: 37 triples mention BeatScript; no lowering terms checked | **pass**: chapter 21 (BeatScript, a language on the same nets), with a hands-on path run against the live site |
| **Cold agent** | partial: `llms.txt` leads with the loop and no-model-calls, but says Lean is not live (S1) | partial: rich `initialize` text, but it leads with composition jargon, omits the loop and Lean, and gives no starting point (S2); no `prompts` capability | partial: can drive a page over tab push, only with sign-in and `pflow:tabs` | **fail**: no tutorial ops; `pflow_tour` refuses an anonymous call | **pass**: separate MCP, no auth, `describe_term` / `search_terms` / SPARQL | partial: the book has its own `llms.txt`; tool answers never cite a chapter |

**Reading the matrix.** The tutorial column fails for every persona, and every other column has at least one
partial. The Verifier is best served and the Describer, the prime persona, worst. Most of the gap is in S1 to S6: what
the surfaces say, what they show first, and how they link to each other, rather than missing engine work.

---

## 5. Top five design changes

Ranked by design value and coherence (how much each makes the product what it should be, and how much it falls out of
what exists), not by adoption. Each is tagged with the personas and imperatives it serves.

1. **Give every catalog object a runnable net, from one source.** Mint `ns:exampleNet` (net CID plus sealing
   version) on the 9 ontology patterns. Make the 13 `pflow_bundle_parts` parts ontology terms, so the tool reads the
   ontology instead of keeping its own list. Term pages and tool answers then link both ways: term to net, and
   verdict to term and book chapter. This makes "a catalog of objects, each a runnable net" true, and it is the base
   the tutorial's lessons stand on (ONBOARDING-DESIGN M1).
   *Serves:* Describer (D3), Process owner (P3), Verifier, Cold agent. *Imperatives:* north star; axiom 4 (one source,
   many views); pflow #7 (bundles at typed ports); connector gate 2 (the library).

2. **Tutorial mode that works anonymously, with no page.** Extend `pflow_tour` with `tutorial` ops (`place`, `menu`,
   `lesson`, `predict`) as ONBOARDING-DESIGN section 6 specifies. Delivery is inline by default, with page delivery
   only when a page is linked and the scope is granted. Ship path A ("First verdict") first, because it is the
   Describer's path. Predict-then-fire keeps back the answer by structure. Progress is a marking with a CID, carried by
   the caller.
   *Serves:* Describer (D2, D5), the teaching variant, Cold agent (A1). *Imperatives:* the north star's "Claude can
   teach you through"; axiom 3 (structural: the syllabus is a net the engine verifies); axiom 7 (no new tool); axiom 10
   (no score, no fail); BYO AI.

3. **One loop, one source, honest status.** Generate the loop statement and the live-or-coming status from one file.
   Use it in `initialize`, `llms.txt`, `mcp.html`, the Connect window, README and the connector listing. Mark Prove as
   live, since `pflow_lean` answered `checked: pass`. Open `initialize` with the loop and one sentence on where to
   start ("to teach someone from scratch, call `pflow_tour` with `tutorial.op = place`; to check a system, describe it
   and use `pflow_edit` then `pflow_verify` or `pflow_lean`"), and move composition detail after it. A drift test fails
   the build when a surface disagrees with the file, as `mcp_directory_test.go` already does for listing claims. This
   is the cheapest change with the largest coherence gain: the agent reads every surface first.
   *Serves:* Cold agent (A1, A4), Verifier (V2), Describer. *Imperatives:* pflow #1 (pitch as an auto-formalizer, no
   "Petri net" in the lead); pflow #2; axiom 4; axiom 3 (a drift test, not a review); axiom 8 (no contradictions).

4. **Open on the outcome and place the person.** Paint `/` at the **outcome** level, with the four-question placement
   chip from ONBOARDING-DESIGN section 5 in the space a landing would take. The answers stay in the URL fragment: no
   account, no model. The chip sets the level (the depth slider already exists) and the words rung. Every term above
   the current level links to its ontology term and example net (this uses change 1). Resolve T1 by updating
   imperative pflow #4 to "the IDE opens on placement and the outcome view".
   *Serves:* Describer (D1, D3), the teaching variant, Process owner (P1). *Imperatives:* "simplified but true", the
   high-school floor, one prime segment with the UI scaling up and down; axiom 8 (fewer decisions on the first screen);
   pflow #1.

5. **A fidelity read-back as a first-class check.** After Build, return a deterministic description of the model in
   plain words (generated from the net by code, not written by a model), plus the vacuity check (every named step can
   actually fire) and one scenario replay. The person compares that with what they meant. Copy says "here is what your
   model says". It never says "your model is right". This is the honest form of pflow #1's "fidelity verdict": the
   mechanism shows, and the person judges.
   *Serves:* Describer (D4), Process owner (P2), Verifier. *Imperatives:* pflow #1 (fidelity verdict); pflow #2
   (consistent, not right); the prime directive ("never present an LLM's label as an engine output"); ontology roadmap
   Phase 4 (approved faithfulness checks).

**Next in line, on purpose:** publishing the packages (go-pflow tag, pflow-rs crates and their three version numbers;
ONBOARDING-DESIGN M0). It is the Contract builder's blocker (C2, S8) and real groundwork. It ranks sixth because the
prime persona's path does not need it and M0 already covers it. Seventh is the L2 way in (S10), which waits on
BeatScript's `net@1`.

---

## 6. Mapping to ONBOARDING-DESIGN, and what changed

| This page | ONBOARDING-DESIGN | Placement `goal` |
|---|---|---|
| Describer (prime) | P1 Curious learner | `understand`, `unsure` |
| Describer, teaching variant | P5 Educator | `teach` (class delivery) |
| Contract builder | P2 Contract developer | `contract` |
| Process owner | P3 Systems and process architect | `workflow` |
| Verifier | P4 Formal-methods researcher | `prove` |
| L2 composer | P6 Musician from BeatScript | `music` |
| Cold agent | (new) | not placed; it carries the placement |

What changed, and why:
- **A prime persona is named.** ONBOARDING-DESIGN called P1 "the design floor". This page makes the Describer prime,
  and gives them AI fluency and a system of their own. The prime persona does not only learn: they formalize, so both
  halves of the north star rest on them.
- **The Educator is a mode, not a persona.** Their surfaces and checks are the Describer's plus group delivery. The
  `teach` answer still exists.
- **The Cold agent is added.** pflow makes no model calls, so the person's AI is the only teacher. Its inputs
  (`initialize`, descriptions, `llms.txt`, errors) are a design surface with their own rubric.
- **The BeatScript musician is generalized** to the L2 composer, per pflow #7: every L2 lowers to nets.

## 7. Method and limits

Read: pflow-xyz `README.md`, `ROADMAP.md` (headings), `docs/{ONBOARDING-DESIGN,autoformalizer,ide-shell}.md`,
`public/{index.html,mcp.html,llms.txt,examples.json,petri-shell-guide.js,petri-shell.js}`; ontology-pflow-xyz
`README.md` and `ROADMAP.md`; book-pflow-xyz `REFOCUS-2026-12.md`, `README.md` and the chapter list; project-datum
`pflow-onboarding:*` (6829 to 6835) and `pflow-roadmap:model-ide-inspecting` (6878). Live checks on 2026-12-13: the
MCP tool list and `initialize`; one `pflow_lean` call (a two-place cycle, deadlock-free and conserves, `checked:
pass`); three SPARQL queries on `ontology.pflow.xyz`; grep of the live `mcp.html` and `llms.txt` for status words.

Not checked: whether `/` on a phone defaults to the same level; the live ontology explorer's Ask box state (taken from
ONBOARDING-DESIGN's survey); whether the 37 BeatScript triples include any lowering terms; the claude.ai plan needed
to add a custom connector. The rubric times (5, 10, 15, 30 minutes) are design targets, not measurements. When the
tutorial ships, its event log (`op`, lesson, outcome, `progress_cid`, no text) mined against the syllabus net is the
mechanism that should replace these guesses ("products as instruments").
