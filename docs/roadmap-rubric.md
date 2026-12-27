# pflow: a roadmap against the persona rubric

Status: **approved** 2026-12-14. Matt took all nine taste calls at their suggested defaults. Written 2026-12-14 by val run `c1de7da1`.
The rubric is [`personas.md`](personas.md) (commit `82eb1cf`): six personas, their checks (D1 to D5, C1 to C4, P1 to
P4, V1 to V4, L1 to L3, A1 to A4) and a persona × surface matrix of 36 cells. Today 10 cells pass, 18 are partial and
8 fail. This roadmap moves all 36 to pass in three phases. It is a design plan. It has no adoption, sign-up or
marketing goals, and none of its items is ranked by them.

Read against: pflow-xyz `322376e` (also the deployed build, `x-build-revision` on `/health`, checked today), go-pflow
`e0fab7c`, pflow-rs `402034b`, ontology-pflow-xyz `df7c9ff` (0.6.0, live), book-pflow-xyz `61fbb6c`, pflow-lean
`9536812`, pflow-native `207043a`, mine-pflow-xyz `4556856`, the live connector at `pflow.xyz/mcp` (48 tools), and
project-datum's `pflow-onboarding:*` (6829 to 6835, 6885), `pflow-roadmap:*` (6818, 6878) and `l2-languages:*` items.
Public sources only.

## Assessment

pflow's engine is ahead of its surfaces. The checks are honest (a search that stopped answers "unknown"), the results
agree byte for byte across Go, JS and Rust, the Lean step is live and kernel-checked on a separate worker, and the
connector needs one URL and no sign-in. None of the 26 cells that fall short needs new engine work. They fall short
for four reasons. First, the surfaces tell different stories: six of them still say the proof step is coming, and the
text an AI client reads first pitches composition jargon, not the describe, build, check, prove loop. Second, the
first screen shows the engine (a model-level canvas) before the answer. Third, the north star is not true yet and
exists twice: the ontology's 9 patterns point at no net, and the 13 runnable parts are not ontology terms. Fourth,
pflow makes no model calls, so the person's own AI is the only teacher, and nothing tells it how to teach: the tour
tool refuses anyone who is not signed in and linked. Three further gaps turned up in this review and are not in the
rubric's table: connector answers carry no engine version and no sealing version (the page's footer does); a refusal
rarely names the next step; and the ontology repo still holds a server-side model path for its Ask box (off in
production). The prime persona, the Describer, is the worst served today and needs only what is already live, so the
work starts there. pflow is in its bootstrapping phase: groundwork that makes one source feed every surface ranks
above new features.

## How to read the items

Items are ranked inside each phase by design value and coherence: how much the item makes pflow what it should be,
and how much it falls out of what exists. A cell is written `persona/surface`, for example `D/Landing`. Persona
letters: **D** Describer, **C** Contract builder, **P** Process owner, **V** Verifier, **L** L2 composer, **A** Cold
agent. Size is for the factory at greenfield pace: **S** about a day, **M** a few days, **L** a week or more, or
several repos. "Imperatives" uses the short names: north star (a catalog of runnable objects), auto-formalizer pitch,
consistent not right, bring your own AI, generic or nothing, one source many views, web/native parity, cozy design
space, compose don't sprawl, clean public sources. Each item names the mechanism that decides it is done, because a
drift test is worth more than a review.

---

## Phase 1: one true story, and the Describer's first verdict

Seven items. After this phase the Describer's row passes on four of six surfaces and the Cold agent's on five.

### 1.1 One status source, held by a drift test

- **What it is.** One small file (`public/status.json`, served at `/status.json`) states the loop (describe, build, check, prove), which steps
  are live, which tools need sign-in, and one honest line each for the library paths (mining: a Go library today,
  `mine.pflow.xyz` is a roadmap; contracts: from a checkout until 3.1). The MCP `initialize` text, `llms.txt`,
  `mcp.html` (the loop and "On the way"), the Connect window's loop, the README block, `docs/autoformalizer.md`'s
  table, `pflow_skill` and the connector listing's one-liner are generated from it or checked against it
  (`cmd/webserver/status.go` generates, `status_test.go` checks). `initialize`
  opens with the loop and one sentence on where to start; the composition detail moves after it. Prove is marked live.
  A step may be marked live only when its evidence tool is registered and a golden call passes, so the file cannot
  outrun the server. The ontology's and the book's `llms.txt` link to the served file and do not restate it.
- **Cells.** `V/Landing` partial to pass. `A/Landing` partial to pass. `A/Connector` partial to pass (with 1.4 for the
  start sentence). `P/Landing` partial to pass (with 1.5, which shows the mining line to a person who picks workflow).
- **Personas.** Cold agent (A1, A4), Verifier (V2), Process owner (P4), Describer.
- **Imperatives.** Auto-formalizer pitch; consistent not right; one source many views.
- **Sprawl check.** Extends `cmd/webserver/mcp_directory_test.go`, which already holds `listing.json` to the server.
  The listing's gates read their status from this file, so there is still one source. No new tool, no new page.
- **Size.** S.
- **Depends on.** Nothing. The tutorial's start sentence switches on when 1.4 lands, the same way a listing gate opens.

### 1.2 Every catalog entry carries a runnable net

- **What it is.** In the ontology: `ns:exampleNet` (a net CID plus `ns:sealingContractVersion`, which already exists
  with two `ns:SealingContract` instances) on the 9 `NetPattern`s; the 13 parts of `pflow_bundle_parts` become terms
  with their ports, parameters and conservation law; `ns:Lesson`, `ns:inLevel` and `ns:inPath` for the path A
  lessons; the three small teaching nets minted (vending machine, coffee recipe, two philosophers). A release check
  fails when a catalog term has no net, or when a net does not seal to its recorded CID under its recorded version.
  Released as ontology 0.7.0.
  The pflow-xyz half is built: `public/catalog/` holds the 13 parts and the three teaching nets as files, each with
  its CID in `catalog.json` (`cmd/webserver/catalog.go`, `make catalog`, `catalog_test.go`), served at `/catalog/`,
  and a catalog CID reads like a stored net. A part's net is the part alone at its defaults, flattened as
  `pflow_bundle_net` flattens it and named by its title. The ontology half reads that directory from pflow-xyz
  `origin/main` (its extractors refuse a working checkout), so it starts once this is on main.
- **Cells.** `D/Ontology` fail to partial. `P/Ontology` partial to pass (with 1.3). Base for 1.4, 2.2 and 2.6.
- **Personas.** Describer (D3), Process owner (P3), Verifier, Cold agent.
- **Imperatives.** North star; one source many views; clean public sources (CC0, pinned by CID).
- **Sprawl check.** This is ONBOARDING-DESIGN M1 (datum 6831) and the personas page's change 1. It adds predicates
  to the existing vocabulary and uses the existing extractor and release checks. It folds 6831 in; it does not
  duplicate it.
- **Size.** M.
- **Depends on.** Taste call 3 (where a part's definition is canonical). The full versioned schema (2.7) is not
  needed first: the pin uses the sealing term the ontology already has.

### 1.3 One catalog behind `pflow_bundle_parts`, found by everyday name

- **What it is.** Each part the tool returns is joined to its ontology term through a vendored, hash-locked copy of
  the release (the same pattern as `scripts/docs-sync.sh`). The net still comes from go-pflow's `composite` package,
  where all 13 parts are built; the names, everyday labels, law and chapter come from the ontology. A test fails when
  a part has no term, or when its default instance does not seal to the term's CID, so the connector and the
  ontology cannot disagree. The tool gains one optional argument, `find` (plain words such as "approval desk" or
  "retry with backoff"), matched against the terms' labels. Each answer carries the term IRI, the net CID, the
  conservation law and the book chapter (`ns:coveredInChapter` already has 70 triples). This is the connector
  listing's library gate: a concept query that returns a model with a CID, on `pflow.xyz/mcp`.
  Built: `internal/ontology` (the copy and `find`), `scripts/ontology-sync.py` and `ontology.lock`,
  `cmd/webserver/mcp_parts.go`, `mcp_parts_test.go`. `find` matches by word and says which words matched. The
  library gate is open; the theorem or paper behind each part, which its old sentence also promised, is a gate of its
  own (`theorems`, closed). Its term links resolve once ontology 0.7.0 is served.
- **Cells.** `P/Ontology` partial to pass (with 1.2). Supports `D/Editor` (D3) and `P/Editor` (P3).
- **Personas.** Process owner (P3), Describer (D3), Cold agent (A2).
- **Imperatives.** North star; one source many views; compose don't sprawl.
- **Sprawl check.** No new tool (ONBOARDING taste call T4b, fold in). It joins the two catalogs into one. It closes
  datum 6835's library half; the listing's `library` gate opens from 1.1's file when the golden call passes.
- **Size.** M. The offline twin (`pflow-hosted` in pflow-rs) mirrors the same join; see 3.4.
- **Depends on.** 1.2.

### 1.4 Tutorial ops on `pflow_tour`: path A, anonymous and inline

- **What it is.** `pflow_tour` gains the `tutorial` argument specified in ONBOARDING-DESIGN section 6 (`place`,
  `menu`, `lesson`, `predict`). It works with no sign-in and no linked page: the answer comes back as data and the
  person's own AI narrates. Page delivery stays behind `pflow:tabs`, with a test that an anonymous call cannot reach
  the page push. The syllabus is a net generated from the ontology's lessons; the engine proves it 1-safe with every
  lesson live, in CI. Progress is a marking with a CID that the caller carries, so a class can compare one string.
  `predict` is the only call that returns a reveal. Path A ("First verdict") ships first. One `prompts` entry,
  `learn-pflow`, gives clients a "teach me" menu line.
  Built: `internal/tutorial` (the syllabus net from the ontology's lessons, and the server's copy of the placement
  rule), `cmd/webserver/mcp_tutorial.go` and `mcp_tutorial_lessons.go`, `public/catalog/syllabus.jsonld`. Paths B to
  F answered "no lessons here yet" and named path A until 2.5, and F until 3.3.
- **Cells.** `D/Tutorial` fail to pass. `A/Tutorial` fail to pass. `C/Tutorial`, `P/Tutorial` and `V/Tutorial` fail to
  partial (the path A lessons are offered as a skippable challenge; their own paths are 2.5 and 3.1). `A/Editor`
  partial to pass (with 1.5 and 1.7: the agent no longer needs the page, is told the depth, and a page refusal names
  the step).
- **Personas.** Describer (D2, D5) and the teaching variant, Cold agent (A1).
- **Imperatives.** North star ("Claude teaches you through it"); bring your own AI; cozy design space (no score, no
  fail, no account); compose don't sprawl.
- **Sprawl check.** Extends an existing tool; adds no tool, no server and no store. Folds datum 6832 (M2) and the
  agent half of 6833 (M3).
- **Size.** L.
- **Depends on.** 1.2 (lessons and nets). Taste call 2 (the scope split).

### 1.5 Open on the outcome, with placement

- **What it is.** `/` paints at the **outcome** level, not `model` (`emptyLayout()` in `public/petri-shell.js`). The
  pitch sentence and the four-question placement chip from ONBOARDING-DESIGN section 5 sit where a landing would.
  Answers live in the URL fragment: no account, no cookie, no model. The chip sets the depth and offers the first
  card for the person's goal (workflow shows the mining line from 1.1; music showed one honest line until 3.3). Every
  term shown above the current level links to its ontology term and example net. A smoke check fails the build when
  a Petri-net term appears on the first screen at outcome level.
  Built, except the term links (they need the ontology half of 1.2): a first visit to a bare `/` opens on the outcome
  level with the Answer panel as the centre (`firstLayout`, `opensOnOutcome` in `public/petri-shell.js`); a link that
  names a model, a view or a tab opens as before, and a remembered layout is kept. The table is
  `public/placement.json`, read by `public/petri-place.js` (the sum, the `#place=` fragment) and drawn by
  `startBlock` in `public/petri-shell-guide.js`. The first card is a plain sentence from the table, not the example's
  own card, whose words are model words. `public/petri-place_test.ts` holds every text the table can show to plain
  words, and `scripts/shell-smoke.ts` reads the real first screen for a modelling term. The `words` rung per starting
  point and the nudge weights are a first guess, kept as data.
- **Cells.** `D/Landing` partial to pass. `D/Editor` partial to pass (with 1.2 and 1.3 for D3). `P/Landing` partial to
  pass (with 1.1). `L/Landing` fail to partial. `A/Editor` (with 1.4: the fragment is what the agent passes to `place`).
- **Personas.** Describer (D1, D3) and the teaching variant, Process owner (P4).
- **Imperatives.** Auto-formalizer pitch (no "Petri net" in the lead); cozy design space (fewer decisions first);
  web/native parity (see 3.4).
- **Sprawl check.** Uses the depth levels and the Connect window that exist. No landing page comes back. Folds the
  page half of datum 6833 (M3).
- **Size.** M.
- **Depends on.** 1.1 for the status lines; 1.2 for the term links. Taste call 1.

### 1.6 Answers that carry their own provenance

- **What it is.** Every tool result gains one `provenance` object, added centrally in `mcp_registry.go`: the tool,
  its resolved arguments, the engine and its version, the server build, and the sealing contract version wherever a
  CID appears. It is the same record a ViewSpec already carries, so the page's "Copy MCP call" and the connector's
  answer are one shape. Measured today on the live connector: `pflow_verify` returns verdicts with no engine version,
  and `pflow_cid` returns a CID with no sealing version.
  Built in `cmd/webserver/mcp_provenance.go`, added where `tools/call` wraps an answer (`mcp.go`), not in the
  handlers: `call` is the tools/call params (a net named by its CID, an argument over 512 bytes by its size) and
  `engine` is ViewSpec's `registry` and `app` plus `seal_version`. The arguments are the call's own, not resolved
  defaults: a tool that chose a default reports it in its answer. The record is at most 2 KB, and the tools that size
  an answer to fit budget against the limit less that. `parity/native/mcp_goldens.json` did not move: the goldens
  compare what a handler returns, so pflow-rs and pflow-native have nothing to re-vendor, and their own servers do
  not carry the record yet (3.4).
- **Cells.** None flips alone. It closes V4, A2 and D4 on the connector, which the 2026-12-13 matrix passed on the
  strength of the page's footer. It keeps `V/Connector`, `V/Editor` and `D/Connector` honest passes.
- **Personas.** Verifier (V1, V4), Cold agent (A2), Describer (D4: engine sentences are visibly the engine's).
- **Imperatives.** Consistent not right (re-runnable by a stranger); the prime directive (never present an
  assistant's label as an engine output).
- **Sprawl check.** One envelope in the one place every answer already passes through. It reuses ViewSpec's record
  and `pflow_artifact`'s engine/assistant split. No new tool.
- **Size.** S as built (M was the estimate, on the belief that `parity/native/mcp_goldens.json` would move; it did not).
- **Depends on.** Nothing.

### 1.7 Every refusal names the next step

- **What it is.** One table test, in the style of `TestMCPEveryToolIsAnnotated`, drives each tool into each of its
  refusals and fails when the answer lacks a next step. Three cases seen today: `pflow_tour` answers "Insufficient
  scope" and nothing else; an unknown property kind in `pflow_verify` does not list the kinds; a guard or data place
  is refused without naming the path that handles it (pflow-rs token models and conformance).
  Built: `cmd/webserver/mcp_refusal_test.go` (`TestMCPEveryRefusalNamesTheNextStep`) drives every listed tool into
  at least one refusal, not every refusal of every tool: no arguments for a tool that requires some, no sign-in and
  the wrong scope for a tool behind one, and the named cases. A new tool needs a case there or the test fails.
- **Cells.** `A/Editor` partial to pass (with 1.4 and 1.5). Closes C3, the first half of `C/Editor` (the second is 3.1).
- **Personas.** Cold agent (A3), Contract builder (C3).
- **Imperatives.** Cozy design space (no sharp edges; a check explains itself).
- **Sprawl check.** A test and wording in existing handlers. Nothing new.
- **Size.** S.
- **Depends on.** Nothing. The guard refusal's link target changes when 3.1 lands; 1.1's file holds it.

---

## Phase 2: fidelity, and each persona's own depth

Seven items. After this phase every row passes except three of the Contract builder's cells (they wait on packages)
and the L2 composer's row.

### 2.1 A fidelity read-back as a first-class check

- **What it is.** After Build, the person gets a description of the model in plain words, written from the net by
  code (a third rendering beside the notation text in `internal/notation`), plus the vacuity check (every named step
  can actually fire; `pflow_verify`'s `live` kind already decides it) and one scenario replay (`pflow_fire`). The
  copy says "here is what your model says" and never "your model is right". The person compares; the mechanism
  shows. The ontology roadmap's Phase 4 item 4.5 proposes the semantic check as a second model call; that conflicts
  with bring your own AI, so the comparison is the person's (or their own AI's, labelled as its judgment).
  Built: `internal/notation/readback.go` (the words, the vacuity check on the search behind `live`, one run by
  `pflow_fire`'s rule), pinned word for word over the catalog, landing and notation nets in
  `internal/notation/testdata/readback.txt`; `cmd/webserver/mcp_readback.go` puts it on `pflow_info` (`read_back`,
  and `scenario` for a run of the caller's own, which says where and why it stops), on every `pflow_edit` answer that
  has the room, and on `POST /api/notation` for a page (2.4). A step the finished search never reached "can never
  happen"; one an unfinished search did not see is "unknown". The offline twin does not have it yet (3.4).
- **Cells.** `P/Editor` (P2, with 2.4). It removes the Describer's last "Loses" line (not knowing whether the model
  says what they meant) without changing a cell.
- **Personas.** Describer (D4), Process owner (P2), Verifier.
- **Imperatives.** Auto-formalizer pitch (the fidelity half); consistent not right; generic or nothing (it works for
  any net).
- **Sprawl check.** No new tool: an option on `pflow_info` and a field in `pflow_edit`'s answer. Vacuity and replay
  are existing calls. It realises ontology roadmap 4.3 and 4.4 and amends 4.5.
- **Size.** M.
- **Depends on.** 1.6 (the read-back is an engine output and says so). Taste call 5 (the name).

### 2.2 Every explained term resolves to a net and a chapter, both ways

- **What it is.** The glossary concepts an example can explain (marking, invariant, deadlock, bounded, siphon and
  the rest) get `ns:exampleNet`. Term pages gain "Run it", "Learn this" and "Read the chapter". Tool answers that use
  a term above outcome level attach its IRI and label. Book chapters and the glossary (appendix D) get "Try it"
  links generated from the same triples; the book's `llms.txt` lists them. A link test fails on a term with no page
  or a chapter link that does not resolve.
  Built here: `cmd/webserver/mcp_glossary.go` adds a `glossary` list (label and term IRI, at most six) to an answer
  that uses a glossary concept, in the one place `tools/call` wraps answers, and leaves it out when the answer has no
  room for it. The names come from `internal/ontology`, synced from ontology 0.8.0. "Breakfast order" is the catalog's
  net for fork and join, which go-pflow's workflow lowering ignores. The rest is in the ontology (28 concepts have a
  net; `checks/examples` there holds each to an engine and says why the others have none) and in the book's
  `trylinks.py`. Siphon has no net: it is not a glossary concept yet, and appendix D has to define it first.
- **Cells.** `D/Ontology` partial to pass (with 2.3). `D/Book` partial to pass. `A/Book` partial to pass.
- **Personas.** Describer (D3), Cold agent, Process owner.
- **Imperatives.** North star; one source many views.
- **Sprawl check.** Generated from 1.2's predicates and the existing `ns:coveredInChapter`. No hand-kept link lists.
- **Size.** M (three repos, all generated).
- **Depends on.** 1.2, 1.6.

### 2.3 One "Ask"

- **What it is.** Three things are called Ask. The ontology explorer's Ask plans with a server-side model
  (`ask.go`, `llm.go`); it is off in production. Remove that path and add a test like pflow-xyz's `no_llm_test.go`;
  its box becomes the deterministic everyday-name match the graph already supports (`cq/12`, `search_terms`). The
  editor's offline keyword router takes a name that says what it is. "Ask" then means the person's own AI.
  Built (the editor half): the bar's input, its button, the docked pane, the help and the empty states say "Find a
  check"; `petri-menu_test.ts` refuses "Ask" as a name for it in the page's modules. Kept, because stored links, layouts
  and tests use them: `pv-ask*` classes, `data-ask`, `source: 'ask'`, the `petri-ask*.js` modules, `?route=auto`. The
  ontology half is its own change.
- **Cells.** `D/Ontology` partial to pass (with 2.2: a plain-words way in).
- **Personas.** Describer.
- **Imperatives.** Bring your own AI (no server-side model calls, on every pflow property); cozy design space.
- **Sprawl check.** Removes a mechanism. Adds none.
- **Size.** S.
- **Depends on.** Taste call 4 (the name).

### 2.4 The composition page opens on the parts, at the person's depth

- **What it is.** `compose.html` opens on a plain parts-and-joins view: pick a port and the legal joins light up.
  That view exists as the `pflow_canvas` page; it becomes an entry in the view registry and the default at outcome
  and model level. The ten categorical views keep their place at the math level. Each registry entry declares its
  level. A failed scenario is told in the read-back's plain words, with the replay one click away.
- **Cells.** `P/Editor` partial to pass.
- **Personas.** Process owner (P1, P2).
- **Imperatives.** Cozy design space; compose don't sprawl; web/native parity (the scene manifests already pin the
  views to pflow-native).
- **Sprawl check.** Reuses the canvas view and the registry. No new rules: legality still comes from `bundle.*`.
- **Size.** M.
- **Depends on.** 1.5 (the depth), 2.1 (the words).
  Built: `parts` in the view registry, drawn by `public/compose/parts-canvas.js`, which the `pflow_canvas` page now
  draws with too. Every entry has a `level`; the page reads the depth from `#place=`, its own last choice, then the editor's
  (`public/compose/levels.js`), and Outcome / Model / Math in the header changes it. A link that names a view opens it at any
  level. A failed run shows the server's read-back word for word, with a step-by-step replay beside it.
  `scripts/views-smoke.ts` checks the first screen, a picked port, a failed run and the replay for modelling terms, on a desktop
  and a phone. Not built: a pflow-native golden for the view, which needs the view drawn there first.

### 2.5 Paths C, D and E, and the hosted half of B, as lesson lists

- **What it is.** More lessons in the ontology, and nothing else: C "Systems" (compose, legal joins, the failed
  payment, what-if), D "Prove it" (the verdict taxonomy, replaying a refutation, the same doubles in three
  languages, the Lean file), E "Teach it" (path A plus a class's shared progress string), and B's hosted lessons
  (supply, guard as an arc weight). The syllabus generator and its CI proof cover them unchanged.
  Built: 11 lessons and paths B to E in the ontology (`ns/catalog.ttl`, 0.9.0), their questions in
  `cmd/webserver/mcp_tutorial_paths.go`. The generator is unchanged; each path is a net of its own
  (`public/catalog/syllabus*.jsonld`), and both proofs now loop over all five. Three things path A did not need, each
  data on a lesson: `instances` (the lesson is about a composition, and its net is what the parts flatten to), `second`
  (the answer rests on two calls: a run to compare with, or a refutation replayed by `pflow_fire`), and
  `tutorialPathNotes` (what a path does not have yet). `progress` says which path a call is on, and lessons two paths
  share stay learned when a person moves over. Path B says in every answer that generate and conform wait for 3.1, and
  no lesson counts toward L2 until then. D's `counterexample` and `lean` count toward L3. What the `reproduce` lesson
  says about Go, JavaScript and Rust is `testdata/tab-teach/reproduce.json`, held in all three. The `lean` lesson calls
  a file accepted only when the kernel answered `pass` in that call, or for the catalog's stored copy of the same bytes.
- **Cells.** `P/Tutorial` partial to pass. `V/Tutorial` partial to pass. `C/Tutorial` stays partial until 3.1.
- **Personas.** Process owner, Verifier, Contract builder, the teaching variant.
- **Imperatives.** North star; generic or nothing (lessons are data over one mechanism).
- **Sprawl check.** Data only. Folds the hosted half of datum 6834 and ONBOARDING M7.
- **Size.** M.
- **Depends on.** 1.4.

### 2.6 Contract terms carry a net and a proof

- **What it is.** The ontology's 5 `ns:Contract` terms each get a plain supply net the hosted tools can run, a
  stored `pflow_lean` certificate for its conservation law, and a link to the pflow-rs standard and its conformance
  manifest (already in the graph). The placement chip's contract goal opens on that example at model level: supply
  cannot change, and a Lean file passes, with nothing installed. Copy says the contract conforms to the net and the
  net's properties are proved; a word-list test refuses "correct".
  Built, with one correction to the sentence above: the ontology's 5 `ns:Contract` terms are contracts of game-search
  pieces (what a pruning step may change), and none has a supply, so none got a net. What states a supply law is the
  token standard (`ns:ContractStandard`), and five state one of their own: ERC-20, 721, 1155, 4626 and 5725. Each has a
  plain net in `public/catalog/nets` (a step moves one unit) and a certificate in `public/catalog/certs`, written by
  `make catalog-certs` only when the Lean kernel accepts it (`cmd/webserver/catalog_certs.go`; `lean.yml` asks the
  kernel again). Each entry of `certificates.json` says what its net leaves out. The other standards inherit one of
  these laws or have none. The placement table's `level` lets a starting point name its depth; the contract goal's is
  the model, and its card shows the Lean file. The law allows minting, so the copy says the balances always add up to
  the supply, not that the supply cannot change.
- **Cells.** `C/Landing` partial to pass. `C/Ontology` partial to pass.
- **Personas.** Contract builder (C1, C4).
- **Imperatives.** North star; consistent not right; auto-formalizer pitch.
- **Sprawl check.** Uses 1.2's predicate and the examples file. It does not extend the editor's format with guards;
  the refusal from 1.7 stays the join.
- **Size.** M.
- **Depends on.** 1.2, 1.5.

### 2.7 A versioned schema, a compatibility promise, and go-pflow tagged

- **What it is.** ONBOARDING-DESIGN M0: an immutable `https://pflow.xyz/schema/v1` that names its sealing version, a
  one-page `COMPATIBILITY.md`, go-pflow `main` (38 commits past `v0.36.0`) tagged as the next minor, and one answer
  for pflow-rs's three version numbers (git `v0.12.0`, Cargo `0.3.0`, crates.io `0.3.0`).
  Built: `internal/schemaversion`, `cmd/webserver/schema_version.go`, `docs/COMPATIBILITY.md`. v1 is a draft and
  `/schema/v1` answers 404 until `make schema-version FREEZE=1`: a served version cannot change, so the context is
  settled first. `token` is an ordered list, and `places`, `transitions`, `arcs`, `source` and `target` mean what they
  mean under sealing (`cmd/webserver/schema_terms_test.go`). Also open: the
  nginx line for `/schema/v1`, the go-pflow tag `v0.37.0` and the pflow-rs 0.12.1 release.
- **Cells.** None flips. It is the groundwork 3.1 stands on, and it makes V4's version a property of the document.
- **Personas.** Verifier (V4), Contract builder.
- **Imperatives.** Consistent not right; one source many views.
- **Sprawl check.** Datum 6830 as written. Nothing added.
- **Size.** M.
- **Depends on.** Taste call 6 (the numbering).

---

## Phase 3: build from a registry, and the L2 way in

Five items. After this phase all 36 cells pass.

### 3.1 The contract path from a registry, proved in CI

- **What it is.** `pflow-solidity`, `pflow-cel` and the crates they need go to crates.io under the agreed numbering
  (neither is there today, checked 2026-12-14). Path B's local lessons (`generate`, `conform`) check a digest per
  pinned package version. One end-to-end tutorial runs in CI from a clean machine and a fresh install; until it is
  green, 1.1's file says "from a checkout". Book chapter 14's generated Go, which the chapter says does not build,
  is fixed or cut.
- **Cells.** `C/Tutorial` partial to pass. `C/Editor` partial to pass (the refusal's named path now installs).
  `C/Book` partial to pass.
- **Personas.** Contract builder (C2).
- **Imperatives.** Consistent not right; generic or nothing (conformance v6 judges any net's backends).
- **Sprawl check.** Datum 6834 and conformance v6 (6818) as built. No hosted codegen tool is added.
- **Size.** L.
- **Depends on.** 2.5, 2.7. Taste calls 6 and 8.

### 3.2 An L2 program is a net by CID, and verdicts speak the L2's words

- **What it is.** The lowering from a BeatScript program to a pflow net lives in the shared L2 core (datum 6618 and
  6620), not in pflow. It returns a net CID and a vocabulary map from net elements to the program's own terms, in
  the shape `pflow_bundle_net`'s `members` already has. Any pflow verdict or read-back given that map is worded in
  those terms; below the math level no L1 word appears, held by a word-list test. `/?cid=` on a lowered net opens
  with the L2's labels and a link back to the program.
  Built: the lowering is BeatScript's own (`beatscript net`), and the opened net came with 3.3. The words are one table,
  `public/plain-answers.json`: a sentence for every kind of question and every status, filled from the net's labels, or
  from its ids read as words, by `public/petri-plain.js` on the site and `internal/plain` in the hosted tools, and held
  together by `testdata/plain-cases.json`. The outcome level opens on the plain answer with the engine's own closed
  under it ("What the engine said"); the model and math levels have the plain answer above what they showed before, so
  the engine's terms are still there, one level down, where a person asks for them. `pflow_verify`,
  `pflow_reachability` and `pflow_invariants` answer with an added `in_plain_words`, and take a `vocabulary` in the shape
  of `members`, which wins over the labels; `pflow_info`'s read-back takes it too. A kind the table does not know keeps
  the engine's line. Not built: the offline twin and the native app (3.4), and any language but English.
- **Cells.** `L/Connector` partial to pass. `L/Editor` partial to pass.
- **Personas.** L2 composer (L1, L2, L3). Process owner (a part named in their own words uses the same map).
- **Imperatives.** pflow as the L1 for L2 languages; nothing from L1 leaks up; generic or nothing (the map works
  for any net and any L2).
- **Sprawl check.** One generic mechanism (a vocabulary map on 2.1's renderer) and no L2-specific pflow tool. Note
  that datum 6707 (`net@1`), which the rubric cites for this, is the other direction: a pflow net played as a
  BeatScript part.
- **Size.** L. I did not check how much of the lowering exists in the BeatScript repos; datum lists it as proposed.
- **Depends on.** 2.1. Taste call 7.

### 3.3 Lowering terms, path F and the first-screen line

- **What it is.** The pflow ontology gains the lowering vocabulary (an L2 language, `lowersTo`, port types from
  datum 6621), linked to the BeatScript ontology's terms. Path F ("Your track is a net") becomes a lesson list. The
  placement chip's music goal changes from an honest "not yet" to that path.
  Built: two terms in the ontology (`ns:L2Language`, `ns:lowersTo`, release 0.10.0) with `closeMatch` links from
  `term/beatscript`, `term/program-cid` and `term/net-cid` to BeatScript's own; no port types, since no lesson and no
  served data uses one. Path F, "Your track, taken apart", is five lessons on one program, `lost-outro`, by the net
  `beatscript net` makes of it (`scripts/lower-program.mjs`, `public/catalog/programs.json`): where the song is, what
  comes in, whether it ends, what is written and never heard, and which parts take turns. The music goal opens on that
  track, and what opens reads in the program's words, because the net's labels are: a trace shows what plays at each
  step, and a verdict names a situation by its labels (`petri-results.js`, for any net that labels its places). Not a
  lesson: "one song, two spellings, one CID". Both spellings give the same net file, so pflow would be asked one
  question twice; that answer is BeatScript's.
- **Cells.** `L/Ontology` partial to pass. `L/Tutorial` fail to pass. `L/Landing` partial to pass.
- **Personas.** L2 composer.
- **Imperatives.** North star; one source many views; pflow as the L1.
- **Sprawl check.** Terms and lessons only. Chapter 21 of the book is already the reading for it.
- **Size.** M.
- **Depends on.** 3.2, 1.4.

### 3.4 The tutorial and the read-back in the offline twin and the native app

- **What it is.** `pflow-hosted` (pflow-rs) mirrors the hosted tools for the offline `npx` server and for
  pflow-native. It gains the tutorial ops, the read-back, the provenance envelope and the generated catalog, held
  to the Go server by the existing `mcp_goldens.json` parity. pflow-native opens on the outcome level with the same
  placement data.
- **Cells.** None flips. It keeps the Connector column true for the offline twin and keeps web and native equal.
- **Personas.** All; first the teaching variant (a classroom with no network).
- **Imperatives.** Web/native parity; generic or nothing; consistent not right.
- **Sprawl check.** A mirror under an existing parity gate. No second design.
- **Size.** M.
- **Depends on.** 1.3, 1.4, 1.6, 2.1.

### 3.5 The matrix from mechanisms

- **What it is.** Each rubric check that a mechanism can decide becomes a named test (the drift test for A4 and V2,
  the first-screen word list for D1, the refusal table for A3, a recorded cold-agent run for A1, the link test for
  D3). The matrix in `personas.md` is generated from their results; the checks only a person can judge stay marked
  as judgment. The tutorial's event log (op, lesson, outcome, progress CID; no text, no identity) is mined against
  the syllabus net with go-pflow, and the rubric's minutes become measurements. Each site says plainly what is kept.
- **Cells.** None flips. It stops passes from decaying without anyone noticing.
- **Personas.** All.
- **Imperatives.** The prime directive (a mechanism decides, not a reading); products as instruments; one source
  many views.
- **Sprawl check.** Collects tests that items 1.1 to 2.2 already add. The mining is go-pflow's own.
- **Size.** M.
- **Depends on.** Phases 1 and 2.

Not on this roadmap, on purpose: building `mine.pflow.xyz` (it has its own roadmap; the rubric only asks that its
status be honest, which 1.1 does), publishing every pflow-rs crate, a 1.0, and the connector directory's manual
steps (screenshots, portal fields), which stay Matt's.

---

## Projected matrix

Today (from `personas.md` section 4): 10 pass, 18 partial, 8 fail.

**After Phase 1: 20 pass, 15 partial, 1 fail.**

| Persona | Landing | Connector setup | Editor / IDE | MCP tutorial | Ontology | Book |
|---|---|---|---|---|---|---|
| Describer | **pass** | pass | **pass** | **pass** | partial | partial |
| Contract builder | partial | pass | partial | partial | partial | partial |
| Process owner | **pass** | pass | partial | partial | **pass** | pass |
| Verifier | **pass** | pass | pass | partial | pass | pass |
| L2 composer | partial | partial | partial | fail | partial | pass |
| Cold agent | **pass** | **pass** | **pass** | **pass** | pass | partial |

**After Phase 2: 28 pass, 7 partial, 1 fail.**

| Persona | Landing | Connector setup | Editor / IDE | MCP tutorial | Ontology | Book |
|---|---|---|---|---|---|---|
| Describer | pass | pass | pass | pass | **pass** | **pass** |
| Contract builder | **pass** | pass | partial | partial | **pass** | partial |
| Process owner | pass | pass | **pass** | **pass** | pass | pass |
| Verifier | pass | pass | pass | **pass** | pass | pass |
| L2 composer | partial | partial | partial | fail | partial | pass |
| Cold agent | pass | pass | pass | pass | pass | **pass** |

**After Phase 3: 36 pass.** The seven partials and the one fail move with 3.1 (`C/Editor`, `C/Tutorial`, `C/Book`),
3.2 (`L/Connector`, `L/Editor`) and 3.3 (`L/Landing`, `L/Tutorial`, `L/Ontology`).

Bold marks a cell that changed to pass in that phase. These are projections from a reading, made the same way the
rubric's matrix was. Item 3.5 replaces them with test results.

---

## Taste calls for Matt

Each has a suggested default. "Approve all" takes the defaults.
Decided 2026-12-14: all nine take the default.

| # | Question | Suggested default |
|---|---|---|
| 1 | Does `/` open on the outcome level with the placement chip, with no landing page? The product imperative still says the landing opens on a chat. | Yes. Amend the imperative to "the IDE opens on placement and the outcome view". |
| 2 | May `pflow_tour` answer an anonymous caller in tutorial mode, with page delivery alone behind `pflow:tabs`? And one `prompts` entry, `learn-pflow`? | Yes to both. Fewer tools than a new `pflow_learn`. |
| 3 | Where is a catalog part canonical? All 13 parts are Go code in go-pflow's `composite` package, and they take parameters. | The ontology holds the entry (names, everyday labels, ports, law, the CID of the default instance). The nets stay go-pflow code. The ontology's extractor binds the two and a release check fails on drift. The other option is ontology data that generates the Go and Rust tables. |
| 4 | With the ontology's model-backed Ask removed, what is the editor's offline input called? | "Find a check". "Ask" is kept for the person's own AI. |
| 5 | Is the fidelity aid a "read-back" that never gives a pass or fail? The imperative says "fidelity verdict". | Yes: "read-back", with the copy "here is what your model says". Amend the imperative's wording. |
| 6 | Which pflow-rs version number wins, and which package is published first? | Follow the git tags (Cargo to `0.12`). go-pflow `v0.37.0` first, then the Rust crates in 3.1. |
| 7 | Does pflow name BeatScript on its first screen before a lowering exists? And where does the lowering live? | One honest line under the music goal only. The lowering lives in the L2 core, with no L2-specific pflow tool. |
| 8 | Book chapter 14's generated Go does not build. Fix it or cut it? | Cut the listing to what builds and cite conformance v6. |
| 9 | Does the status file say the proof step is "live"? | Yes, with its limits in the same sentence: small nets are enumerated and proved; a net too large to enumerate answers "unknown". |

---

## Method and limits

Read: the rubric and `ONBOARDING-DESIGN.md` in full; `docs/autoformalizer.md`; the roadmap headings and the connector
listing in pflow-xyz; grep of `public/` and `cmd/webserver/` for status words, the `initialize` text, the default
level, answer provenance and refusals; the ontology's `ROADMAP.md` (framing, Phases 3 and 4) and `ns/core.ttl`; the
book's `REFOCUS-2026-12.md` and chapter list; pflow-rs and go-pflow READMEs, tags and changelog; the product
imperatives. Live checks on 2026-12-14: the deployed revision; the ontology release and two SPARQL counts; crates.io,
npm and the Go proxy; three connector calls (`pflow_verify` with one unknown kind, `pflow_cid`, an anonymous
`pflow_tour`).

Honest gaps. val's palette has no `pflow` server, so `val_list_tools("pflow")` failed; I read the 48 tools from the
claude.ai pflow connector and from the source. The `petri-pilot` MCP did not connect (HTTP 405). I did not run the
editor in a browser, on a phone or in the native app, and I did not read the BeatScript repos, so 3.2's size is a
guess. Sizes assume the factory at greenfield pace and Matt's answers to the taste calls. The projected cells are my
judgment until 3.5 turns the checks into tests.
