# CLAUDE.md - pflow-xyz

This file provides guidance for Claude Code when working with this repository.

## Project Overview

pflow-xyz is a web-based visual editor and simulator for Petri nets. It provides an interactive interface for building, editing, and simulating Petri nets using JSON-LD format with IPFS content addressing (CIDv1).

**Key features:**
- Browser-based drag-and-drop Petri net editor
- Discrete-event and continuous-time (ODE) simulation
- JSON-LD persistence with IPFS CIDv1 content-addressed storage
- GitHub OAuth authentication
- Go backend with SVG rendering and API

## Build Commands

```bash
make build      # Build webserver binary to bin/webserver
make run        # Build and run on port 8080
make run-dev    # Development mode on port 3000
make test       # Run all Go tests
make clean      # Clean build artifacts
make deps       # Install dependencies
```

Direct Go commands:
```bash
go build ./...              # Build all packages
go test ./...               # Run all tests
./bin/webserver -port 8080  # Run server with custom port
```

## Composition views

`public/compose.html`'s views are listed in the view registry,
`public/compose/views-meta.js`: adding one is an entry there and a stored file, with
no edit to the page. Registry format, link scheme (`#view=&ex=` plus `inst`, `links`,
`plan` when not the default), levels and keys: `public/compose/VIEWS.md`. Each entry has a
`level`: the page opens on the `parts` view at outcome and model level, on the ten categorical
views at math (`public/compose/levels.js`). Browser checks,
not in `make test`: `scripts/views-smoke.ts`, `scripts/a11y-smoke.ts`.

## Build systems

pflow-xyz builds two ways. **Go tooling and Bazel coexist** — `go.mod` stays the
source of truth for dependencies; Bazel reads it via Gazelle. `make build` is
the ship path (pflow.dev deploys with it); Bazel is the hermetic verification
build and the way other repos can pin this repo's JS.

```bash
make build / make test          # Go + deno + parity, as before
make bazel-build                # bazel build //...   (runs nogo: vet + x/tools)
make bazel-test                 # bazel test //...
make bazel-gazelle              # regenerate BUILD.bazel after adding Go files
bazel test --config=remote //... # use the shared bazel.stackdump.com cache
```

Pins mirror the ecosystem line — `rules_go 0.61.1 / gazelle 0.51.3 / Go SDK
1.26.0` — so action keys match graph-wide and the shared remote cache is reusable
across go-pflow, bitwrap-io and sim-pflow-xyz.

**Decisions baked in:**

- **`//public` is exported.** `@pflow_xyz//public:browser_modules` is the
  filegroup consumers vendor. A Bazel-ported consumer can take a `bazel_dep` on
  this module and diff its vendored copy against a *pinned upstream version*
  rather than a bare sha256 — the provenance `pflow-js.lock` alone cannot give.
  The copies still exist regardless: bitwrap-io and modeldao-org need files on
  disk for `//go:embed`, stackedup-gg serves them from disk at runtime, and
  pflow.dev ships `make build`.
- **`internal/static/public/**` is produced in-graph.** The Makefile does
  `cp -r public internal/static/` and the tree is gitignored, so Gazelle would
  otherwise glob whatever the last `make build` left behind — making the Bazel
  build depend on having run make, and letting the embedded assets go stale
  silently. `//internal/static:gen_public` copies from `//public` instead, with
  `# gazelle:exclude public`. Verified by deleting the on-disk tree and
  rebuilding.
- **One file list, two consumers.** `public/files.bzl` holds `PUBLIC_FILES`,
  read by both `//public` and `//internal/static`. Regenerate it when adding or
  removing anything under `public/`.
- **Pure Go, no cgo.** go-ethereum's `crypto/secp256k1` does a relative cgo
  `#include` of libsecp256k1's C sources, which does not resolve in Bazel's
  sandbox. Without cgo, go-ethereum selects `signature_nocgo.go` and decred's
  pure-Go secp256k1 (already an indirect dep). The only consumer is
  `internal/ethsig`; the backends are interchangeable there. Note this is one
  way the hermetic build differs from what `make build` ships.
- **gnark-crypto asm is patched hermetically**, reusing go-pflow's
  `bazel/patches/gnark-crypto-asm-hermetic.patch` — both repos pin v0.19.2. It
  arrives indirectly via go-ethereum's KZG path.
- **The parity tests run under Bazel** and use `//public` directly, so the
  differential drives the same files the browser loads rather than a copy. They
  shell out to **host** `node` (they `exec.LookPath` and skip if absent), so
  that one edge is not hermetic.

## Project Structure

```
cmd/webserver/main.go    # Server entry point, HTTP handlers, OAuth flow
internal/
  auth/                  # GitHub OAuth token verification
  canonical/             # JSON-LD canonicalization (URDNA2015)
  seal/                  # CID computation (IPFS CIDv1 with SHA2-256)
  model/                 # model identity: which CID names a model (net, composition, plan); resolve + flatten (docs/model-identity.md)
  store/                 # Filesystem-based object storage
  svg/                   # SVG generation with layout algorithms
  static/                # Embedded static files
public/
  petri-view.js          # Main web component (~7000 lines)
  petri-solver.js        # ODE solver module (Tsit5)
  index.html             # Demo page
examples/                # Example Petri nets in JSON-LD
```

## Key Files

- **cmd/webserver/main.go** - HTTP server, API endpoints, GitHub OAuth
- **public/petri-view.js** - `<petri-view>` web component with all editor logic
- **public/petri-solver.js** - Standalone ODE solver for simulations
- **internal/seal/seal.go** - CID computation from JSON-LD
- **internal/store/store.go** - Filesystem storage for objects
- **public/petri-commands.js** - the command registry: every editor action as a named command with JSON Schema args (pflow-native's ids), a headless host, artifacts. `<petri-view>.execute(id, args)` runs one
- **public/petri-validate.js** - Check net: the strict validator (what `normalizeModel` would repair, with paths) and engine smoke checks; `scripts/check-nets.mjs` runs it on files
- **No model calls (2026-12-06).** pflow.xyz asks no language model, server or page: people bring their own AI and drive the canvas through the pflow MCP connector (`/mcp`, tab push). The Gemini proxy (`/api/llm/*`, `internal/llm`, the prompts, the Describe dialog and the Assistant's model turns) was removed; `cmd/webserver/no_llm_test.go` fails if a model route or a provider's endpoint comes back. `internal/auth/verifier.go` (timeout + verified-token cache) stays: files and `/mcp` sign-in use it
- **public/petri-wasm.js** - runs pflow-native's commands in its wasm build (`public/vendor/pflow-native-wasm/`, compressed-only `.wasm.gz` and `.wasm.br` served by `cmd/webserver/wasm.go` (br to clients that accept it, ETag + `no-cache`); refresh with `scripts/sync-native-wasm.mjs`, lock in `pflow-native-wasm.lock`); `EXPOSED`/`NOT_EXPOSED` in the sync script say which of its 234 commands the page gets and why (88 exposed, among them `game.value` / `game.move`, the exact two-sided game search); the engine's session state (model library, systems, macros, notes, store) is saved in IndexedDB after every call that changes it and restored on load; `parity/native/` holds the native-vs-wasm goldens (`make native-goldens`) and the JS-vs-wasm differential (see its README) In the browser the engine comes from cdn.stackdump.com when `vendor/pflow-native-wasm/cdn.js` pins it, checked against the pinned sha256, with the vendored copy as the fallback (`engineState.source`).
- **public/compose.html** + **public/compose/** - the composition views: one composition (orders ⊗ workers ⊗ payment, three event idioms) and one search plan (the Connect-4 exact plan) drawn as parts and joins (`compose/views/parts.js`, the default below the math level; a failed run is told by the server's read-back, `compose/readback.js`) and in ten categorical and Petri-net conventions, ported from pflow-views-prototype. Every rule is pflow-native's registry in the vendored wasm, on engines of the page's own (`petri-wasm.js` `newEngine`; the open composition and plan are not session state, so the page re-opens them by command): link legality and drag candidates (`bundle.add_link`/`bundle.candidates`), Flatten, scenario runs and the token game (`bundle.flatten`/`bundle.run`), the lens test (`bundle.lens`), plan verdicts (`plan.*`). `compose/model.js` is the only module that asks; nothing re-implements a rule in JS. What a view says about the open model is the model's content (`ctx.content`, `content.get`; `compose/content.js`, `VIEWS.md`), shown in the Model content panel with its checks. Each view collects a scene manifest while it draws (`ctx.emit`), and `parity/composition-views/` compares it with pflow-native's egui renderers' goldens (contract: pflow-native `docs/composition-views-scene.md`). The Laws view draws Chyp's exported results and re-checks them live with chyp-rs, a Rust port of Chyp 3d28483 (Apache-2.0), as same-origin WebAssembly (`vendor/chyp-rs-wasm/`, `chyp-rs-wasm.lock`, `scripts/sync-chyp-wasm.mjs`; `compose/laws-live_test.ts` holds it to Chyp's verdicts); linking and the inspector work by keyboard, touch and screen reader on the same verdicts (`compose/ACCESSIBILITY.md`)
- **public/goals.json** + **petri-goals.js** / **petri-goals-ui.js** - the goal advisor: goals → plans of registry commands; input kinds `place`, `transition`, `number`, `marking` and `json` (typed as text, parsed by `runGoal`); `petri-goals_test.ts` runs every goal on SIR unless it names its own fixture (`best_play`: tic-tac-toe)
- **public/petri-roles.js** + **petri-appview-ui.js** - sim's role derivation (pinned to sim by `parity/roles/`, `scripts/gen-roles-goldens.mjs`) and the App view built on it
- **public/petri-components-ui.js** - the component palette (sim's components via native compose.fuse)
- **public/petri-workbench-ui.js** - the Simulate dialog (SSA/SDE, influence, what-if, heatmap, optimize, crosscheck, equilibrium)
- **public/petri-analysis-ui.js** - the Structure dialog (invariants, siphons, verify, reach, reachability graph, …)
- **public/petri-landing.js** - what is left of the landing chat: the route ids (`auto|build|analyse|explain`, `design` an alias) and `keepPending`/`takePending` (typed words kept across the GitHub round trip). **There is no landing page**: `/` opens straight into the IDE shell (`docs/ide-shell.md` section 9), whose Examples and Connect windows (`public/petri-shell-guide.js`) take its place; the cards are still written by `scripts/gen-example-cards.mjs` into index.html's `#pf-examples` template
- **public/petri-panel-frame.js** - where a docked panel goes on a phone (the Assistant, the App view): from `window.visualViewport`, above the run bar. Browser check `scripts/menu-smoke.ts`; run the smokes before a push with `scripts/smoke-gate.sh`, which reports a smoke's real exit status
- **public/petri-chat.js** / **petri-chat-ui.js** - the Find a check pane: `petri-chat-ui.js`, the docked pane, asks no model (since 2026-12-06): the words typed go to the keyword router as goal cards, a card runs through `ChatSession.runCall('run_goal')` behind the engine guard and lands as a result card, and one line says to connect pflow in your AI client (opens the shell's Connect window or `/mcp.html`). `ChatSession` (`petri-chat.js`) still has its model tool loop (an injected `post`; the page's refuses), exercised only by the tests' scripted models; pruning it is a follow-up. **petri-tools.js** maps registry commands to tool declarations (`public/llm-tools.json`, `public/llm-goal-tools.json`, `decodeGoalCall`). `docs/design/agent-first-analysis.md` is the design
- **public/petri-ask.js** / **petri-ask-pane.js** - the Find a check pane's logic with no DOM: `askState` (always `off` in the page), suggested prompts, the offline router, follow-ups, the R3 numeral check; the card model, Change/Edit patches, staleness. **public/petri-results-pane.js** draws a result card (`showResult(view, result)`; the palette, the Find a check pane and an opened link all end there)
- **public/petri-engine-guard.js** - the engine guard: `ENGINE_NEEDS` (which commands depend on the engine), `checkEngine`/`EngineGuard` (refuse or warn against `sim.recommend`, once per net revision), `overrideAllowed` (the person's words, not the model's, unlock an engine); wired into `runGoal` and `ChatSession.runCall`. `Registry.execute` stays unguarded: a dialog or the palette naming an engine is the person's own choice
- **public/petri-provenance.js** / **petri-viewspec.js** / **petri-link-open.js** - the "How this was computed" footer (Rerun, Edit settings, Copy MCP call, Copy link, Open in Tools) and linkable views: a `ViewSpec` (net CID + resolved calls + engine version + artifact digests) travels as `/?cid=<cid>#view=<deflate-raw base64url>` and replays on a sandbox registry with no model call (`replayAllowed` allowlist, `BOUNDS`, drift shown never hidden). The footer states the sealing contract version beside the net's CID only when **petri-seal-check.js** has sealed that net again, in a Worker, and got the same CID. **petri-term-links.js** links the first use of a modelling term in a result to its ontology page (model and math levels); its table, **petri-terms.js**, is generated from `cmd/webserver/mcp_glossary.go` by `make terms`. **public/examples.json** + `examples/landing/*.jsonld`: the example cards as curated specs, replayed in CI by `public/examples_test.ts`; `scripts/gen-example-cards.mjs` writes the cards in `index.html`
- **public/petri-palette.js** / **petri-palette-ui.js** / **petri-schema-form.js** - Tools (Cmd/Ctrl-K): every registry command and goal with a form made from its JSON Schema, no model, signed in or not; "Classic tools" opens the old dialogs. **public/petri-menu.js** / **petri-menu-ui.js** - the editor bar (Find a check input, File / View / Help, Tools, the problems chip); `?ui=classic` and a standalone `<petri-view>` keep the old hamburger. **public/petri-problems.js** - the automatic problems chip (Check net)
- **public/petri-shell.js** / **petri-shell-views.js** / **petri-shell-ui.js** / **petri-shell.css** / **petri-shell-boot.js** / **petri-shell-notation.js** - the IDE shell, **on by default** (`?shell=0` opts out, remembered; the one flag for the shell, the page side of tab push and the notation panel): a registry of view types (panel or modal, a dock, a level of detail), the layout of the docks, and `window.pflowShell.dispatch(evt)`, the one entry for local actions and MCP pushes (`show`, `level`, `highlight`, `annotate`, `focus`, `tour`). The notation panel renders through `POST /api/notation` (`cmd/webserver/notation.go`, the Go package `internal/notation`). `docs/ide-shell.md` is the design and the contract (section 5: how tab push, notation and the shell are wired); browser check `scripts/shell-smoke.ts` (in `smoke-gate.sh`), which replays `testdata/tab-teach/frames.json`, the frames `cmd/webserver/tabs_teach_test.go` records from real MCP calls
- **public/petri-results.js** - renders artifacts by kind (Analysis dialog, Results dialog)
- **public/plain-answers.json** + **petri-plain.js** / **internal/plain** - an engine's answer in plain words (`docs/roadmap-rubric.md` item 3.2): one table of sentences by kind and status, filled from the net's own labels by two small renderers, JS for the site and Go for the tools' `in_plain_words`, that share `testdata/plain-cases.json` (`PFLOW_UPDATE_PLAIN=1 go test ./internal/plain` rewrites its texts; read the diff). Change a sentence in the table, never in code. At the outcome level a result card shows the plain answer and closes the engine's under "What the engine said" (`petri-results-pane.js`, re-worded on the shell's `pv-level` event); elsewhere the plain answer is on top. No `MODEL_TERMS` word may be in a sentence, `unknown` never reads as an answer, and what the table does not know stays in the engine's words
- **docs/workbench-progress.md** - progress and decisions-to-review log for the ROADMAP's LLM workbench phases
- **cmd/webserver/mcp_canvas.go** + **mcpapp/canvas.html** - the composition canvas as an MCP App: `pflow_canvas`, `ui://pflow/canvas`. The canvas itself is `public/compose/parts-canvas.js`, shared with the composition page's `parts` view and written into the page as it is served: change it there, for both. One self-contained page with no engine and no CSP exceptions; every rule comes from the `pflow_bundle_*` tools, called back through the host. Browser check: `scripts/canvas-smoke.ts` (plays the host; in `scripts/smoke-gate.sh`)
- **docs/connector-directory/** - the Claude directory listing (`listing.json`) and the submission checklist; `cmd/webserver/mcp_directory_test.go` holds the listing to the server, so copy cannot claim a closed gate. Matt submits it himself. **docs/directory-submission.md** is the review pass and kit (annotations, before/after instructions, test account, tool-set recommendation); `cmd/webserver/mcp_directory_rules_test.go` refuses a tool without all four hints, a read/write split that differs from its reviewed list, and any description or initialize text that tells the model what to do. `PFLOW_MCP_HIDE` (`cmd/webserver/mcp_hide.go`; a comma list, or `directory` for the recommended set) leaves tools out of `tools/list` while they still answer `tools/call`; `scripts/mcp-tool-sweep.py [URL] [BEARER]` calls every tool once
- **public/catalog/** - every net pflow offers ready-made, as a file with its content ID: `catalog.json` (the index), `nets/part-*.jsonld` (each of `pflow_bundle_parts`' 13 parts alone at its defaults, flattened as `pflow_bundle_net` flattens it and named by its title; generated, never edited) and `nets/teach-*.jsonld` (teaching nets; these are sources). `cmd/webserver/catalog.go` builds it, `make catalog` rewrites the generated files, and `catalog_test.go` fails when they are stale, when a net does not seal to its CID, when a part has no net or when a teaching net stops teaching its fact. A catalog CID reads like a stored net (`FSStorage.GetObject` falls back to it), with nothing saved. The ontology's extractor reads this directory for `ns:exampleNet` (`docs/roadmap-rubric.md` item 1.2); what an entry means stays in the ontology
- **public/catalog/certs/** and **certificates.json** - the stored Lean certificates of the catalog's supply nets (one for each of ERC-20, 721, 1155, 4626 and 5725): the standard's own constraint, the laws proved about the net, what the net leaves out, and the kernel's answer with the sha256 of the bytes it answered for. `cmd/webserver/catalog_certs.go` holds the table and writes the files; `make catalog-certs` needs `PFLOW_LEAN_DIR` and writes a file only when the Lean kernel accepts it. After changing a supply net or the Lean codegen, run it again: `catalog_certs_test.go` fails when a file or its recorded answer is for other bytes. Contract copy says the contract conforms to the net and the net's properties are proved; `TestContractCopyNeverSaysCorrect` refuses "correct".
- **public/catalog/programs.json** and **programs/** - programs of another language whose nets are in the catalog, so far one BeatScript track (`lost-outro`, whose outro is written and never plays). The net is what `beatscript net --bare` makes of the program: `scripts/lower-program.mjs --beatscript CLI --checkout DIR` writes the net, the program and the index (the beatscript commit, both content IDs, and what the net leaves out), and `--check` compares. Never edit such a net by hand: `catalog_programs_test.go` holds it to its CID and asks the engine for each fact its lessons use.
- **internal/ontology/** + **ontology.lock** - the part of the pflow ontology's release this repo carries: the terms of the 13 parts (everyday names, laws, chapters, net CIDs), the tutorial's lessons and the names of the glossary's concepts, as sorted N-Triples (`catalog.nt`; never edited here: change the ontology, release it, then `scripts/ontology-sync.py sync`; `check` is offline and `TestCopyMatchesTheLock` runs it in `go test`). `cmd/webserver/mcp_parts.go` joins it to go-pflow's parts for `pflow_bundle_parts` and answers its `find` (by word, not by meaning); `mcp_parts_test.go` fails when a part has no term, or its title, laws or default net's CID differ
- **internal/tutorial/** + **cmd/webserver/mcp_tutorial.go**, **mcp_tutorial_lessons.go**, **mcp_tutorial_paths.go** - the tutorial, `pflow_tour`'s `tutorial` argument (ops `place`, `menu`, `lesson`, `predict`; `docs/ONBOARDING-DESIGN.md` section 6): no sign-in, no page, nothing stored; the caller carries `progress`. Six paths (A First verdict, B Contracts, C Systems, D Prove it, E Teach it, F Your track, taken apart), all data over the same four ops: which lessons a path has, and in what order, is the ontology's; the questions are here (path A's in `mcp_tutorial_lessons.go`, the rest in **mcp_tutorial_paths.go**). To add a lesson, write its term in the ontology, sync, and add its questions: `TestTutorialLessonsMatchTheOntology` fails until both sides have it. The order of a path's lessons is a net made from the ontology (`public/catalog/syllabus.jsonld` for A, `syllabus-b.jsonld` to `-f` beside it, `make catalog`), proved 1-safe and never walled by go-pflow (`internal/tutorial/syllabus_test.go`) and by the browser's engine (`public/syllabus_test.ts`, which also holds JavaScript and Rust to go-pflow's run in the `reproduce` lesson). Path B says what it lacks (`tutorialPathNotes`): remove the note when `generate` and `conform` arrive. Path F is about the `lost-outro` program: its plain lines speak of sections, bars and decks, and never of how the track sounds, which its net does not know. `predict` is the only op that returns an answer, and it refuses when the engine no longer gives the answer the lesson was written for. Page delivery alone needs `pflow:tabs` (`requiredScopes` in `mcp_oauth.go` reads the arguments). The tutorial's wording is not the engine's: keep the two apart
- **public/placement.json** + **petri-place.js** - placement (`docs/ONBOARDING-DESIGN.md` section 5, `docs/roadmap-rubric.md` item 1.5): four questions, a weight table and what each starting point offers first, as data; `place(table, answers)` is the sum, and a person's answers live in the link (`/#place=goal:workflow,depth:built`), never in storage or on the server. A first visit to a bare `/` opens on the **outcome** level (`firstLayout` / `opensOnOutcome` in `petri-shell.js`) with the pitch, the placement chip and one example where a landing would be (`startBlock` in `petri-shell-guide.js`); a link that names a model opens the model, and a remembered layout is kept. No text the table can show may use a modelling term (`petri-place_test.ts`; `scripts/shell-smoke.ts` reads the real first screen). A browser check about the editor opens `/#place=depth:built` (`editorHref` in `scripts/cdp.ts`)
- **public/status.json** - the one statement of what is live: the loop (describe, build, check, prove) with each step's status, sentence and evidence tools, what needs a sign-in, the paths that are not hosted (mining, contracts) and the gates (canvas, library, tutorial). `cmd/webserver/status.go` generates the MCP `initialize` text and `pflow_skill`'s loop from it; `cmd/webserver/status_test.go` holds `mcp.html`, `index.html`, the Connect window, `llms.txt`, `llms-full.txt`, the README, `docs/autoformalizer.md` and the connector listing to its words, and refuses a live step whose evidence tool is missing or fails its golden call. Change a status there first (`docs/roadmap-rubric.md` item 1.1)
- **internal/notation/readback.go** + **cmd/webserver/mcp_readback.go** - the read-back ("here is what your model says", roadmap item 2.1): a net in plain words written by code, which steps can ever happen (unknown when the search stopped), and one replayed run. One function behind `pflow_info` (`read_back`, `scenario`), every `pflow_edit` answer and `POST /api/notation`. It never judges the model: `readback_test.go` refuses such words and modelling vocabulary, and `testdata/readback.txt` pins the text for every catalog and example net (`go test ./internal/notation -run TestReadBackGolden -update`, then read the diff). `addReadBack` keeps it inside the answer budget, so it never causes a net to be cut
- **docs/engine-selection.md** - which engine (ODE/SSA/SDE) for which
  question; vendored from go-pflow (`scripts/docs-sync.sh check`/`sync`,
  same hash-lock pattern as the shared browser JS below)

## API Endpoints

- `GET /auth/github` - Initiate GitHub OAuth
- `GET /auth/user` - Get current user info
- `POST /api/save` - Save JSON-LD, returns CID (a bare net, or a `ModelRecord` with the net in `model`; the record is kept beside the net, never in its CID: docs/lineage.md)
- `GET /api/lineage/{cid}`, `GET /o/{cid}/lineage` - A model's lineage tree (JSON-LD; HTML page for browsers)
- `GET|POST /o/{cid}/record` - A model's record: licence, verdict, marks, signature (POST: the saver only)
- `GET /o/{cid}` - Retrieve object by CID
- `DELETE /o/{cid}` - Delete object (author only)
- `GET /img/{cid}.svg` - Generate SVG (optional `?layout=force-atlas-2|circular|hierarchical`)
- `GET /schema` - JSON-LD context (HTML reference page when `Accept: text/html`); served byte for byte from `public/schema`, plus a `Link: rel="describedby"` to the JSON Schema below
- `GET /schema/v1` - a numbered, frozen copy of the JSON-LD context (`internal/schemaversion`, `cmd/webserver/schema_version.go`): `public/schema` plus two lines naming the schema and sealing versions, served immutable. **v1 is frozen: its bytes never change.** To change the context, edit `public/schema` and run `make schema-version`, which starts v2 as a draft (404) until `make schema-version FREEZE=1`, and that cannot be undone once served; never edit `v*.jsonld`. Nets keep naming `/schema`: the sealer refuses a numbered address as `@context`. The five promises and the test behind each: `docs/COMPATIBILITY.md`
- `GET /schema/net.json` - the JSON Schema (draft 2020-12, CC0) of a net document, `application/schema+json` (`cmd/webserver/net_schema.go`, the file is `internal/netschema/net.schema.json`). Held to the corpus (every net in the repo validates, `internal/netschema/corpus_test.go`), to the shared vectors `internal/netschema/testdata/cases.json` (schema verdict in Go, the editor validator's in `public/petri-validate_schema_test.ts`, which also keeps the two vocabularies equal). go-pflow and pflow-rs vendor the file and the vectors. Design and the engine disagreements: `docs/net-schema.md`
- `GET /tokens/{color}` - JSON-LD token type (HTML page when `Accept: text/html`); accepts CSS named colors and bare hex (e.g. `red`, `ff0000`, `red,blue`)
- `GET /share-card/{cid}.svg` - 1200×630 social share card (vector) for the stored net
- `GET /share-card/{cid}.png` - 1200×630 social share card (raster) — used as `og:image` because Twitter/Mastodon/Bluesky drop SVG og:images
- `POST /mcp` - pflow.xyz as an MCP server (stateless JSON-RPC): pflow_check, pflow_cid, pflow_get, pflow_simulate, pflow_reachability, pflow_links, pflow_save (needs a sign-in: with OAuth on, as in production (`cmd/webserver/mcp_oauth.go`, GitHub or Google), it is always listed and an unsigned call answers 401 so the client signs the person in; connecting, listing and every open tool need no token; refresh tokens rotate and last 90 days from the last refresh (a just-rotated one is honoured for 2 minutes, for racing retries), persisted in `data/mcp-oauth/`; a provider sign-in sets the `pflow_mcp_who` cookie so the next authorize from that browser offers a one-tap "Continue as …" (`/auth/mcp/continue`, bound to the authorize nonce) instead of a GitHub round trip; with OAuth off, it is listed only to a connection that sends a bearer token, taken as a GitHub token) on the server's go-pflow engines (`cmd/webserver/mcp.go`), plus the registry tools pflow_edit, pflow_info, pflow_fire, pflow_validate, pflow_verify, pflow_lean (`cmd/webserver/mcp_lean.go` + `internal/leancert`: a deterministic Lean 4 certificate file built from templates (`internal/leancert/templates`) against pflow-lean's Core, which has no Mathlib; `mathlib: true` adds Mathlib restatements, and the file then imports pflow-lean's `verify/` package (Core + Mathlib) instead. The kernel checks each file in the prebuilt copy it needs, `PFLOW_LEAN_DIR` or `PFLOW_LEAN_VERIFY_DIR`; golden files are in `internal/leancert/testdata`, checked in CI), pflow_invariants, pflow_incidence, pflow_ssa, pflow_rate_scan, pflow_export, the workbench tools pflow_sde, pflow_what_if, pflow_optimize (`cmd/webserver/mcp_workbench.go`) and the game tools pflow_game_value, pflow_game_move (`cmd/webserver/mcp_game.go`, a Go port of pflow-native's `game.value` / `game.move` search in `internal/gamesearch`, including the `ode` root estimate (`ode.go`, `pow.go`), the `aspiration` driver and nets with several token colours, held to pflow-native by `parity/native/game_goldens.json`; `make game-goldens`) and the composition tools pflow_bundle_example, pflow_bundle_validate, pflow_bundle_add_link, pflow_bundle_candidates, pflow_bundle_flatten, pflow_bundle_run, pflow_bundle_incidence, and four that go further: pflow_bundle_net (the flat net as an ordinary net the other pflow_* tools read), pflow_bundle_prove / pflow_bundle_check_proof (per-link glue verdicts and a checkable `CompositionProof` record) and pflow_bundle_parts (a 13-part catalog), go-pflow's `composite` package registered in `cmd/webserver/mcp_model_composite.go` (`cmd/webserver/mcp_model*.go`: a PetriNetBundle travels in the call; go-pflow v0.34.0's `metamodel` (`Bundle.Validate`, `FlattenWithMap`) and `saga`; the composition page's `bundle.*` commands without a browser, held to pflow-native by `parity/native/mcp_goldens.json` (`mcp_models_parity_test.go`; the same commands are in `cases.json` for the wasm); they return no composition CID, and they are bounded: names of 128 bytes, counts below 2^53, an answer of about 2 MB, a matrix of 50000 cells; firing follows pflow-rs (a negative arc weight never enables, counts saturate)) (`cmd/webserver/mcp_registry.go`, which also holds every tool's annotations, the 60s call timeout, the 8-call concurrency cap, protocol-version negotiation and the ~60KB result guard; a new tool needs an `mcpAnnotations` entry or `TestMCPEveryToolIsAnnotated` fails; a refusal names its next step, held by `TestMCPEveryRefusalNamesTheNextStep` in `mcp_refusal_test.go`, where a new tool needs at least one refusal case; the next steps more than one tool gives are in `mcp_refusal.go`; every answer carries a `provenance` object (the call, go-pflow's version, the build, the sealing version), added in `mcp_provenance.go` where `tools/call` wraps an answer and bounded at `mcpProvenanceReserve`, so a tool that sizes its answer budgets against `mcpAnswerBytes`; an answer that states something in a modelling term also carries a `glossary` list, each term's label and ontology IRI, added in the same place by `mcp_glossary.go` from the locked copy and left out when there is no room)
- `GET /?cid={cid}` - SPA shell, decorated with Open Graph / Twitter / JSON-LD `<head>` meta tags pointing at the share card (see `cmd/webserver/share_page.go`). A composition or plan CID (`@type` `PetriNetBundle` / `SearchPlan`) answers `302 /compose.html?cid={cid}` instead: the editor reads only nets (`cmd/webserver/composition.go`)
- `POST /api/notation` - the pflow notation (`internal/notation`, docs/pflow-notation.md): `{net}` → `{text, lossy, nodes, diagnostics}`, `{text}` → `{net, cid, nodes, diagnostics}`; `advise: true` adds go-pflow's verifier verdicts on their lines (bounded at 2000 states); `read_back: true` (and `scenario`) adds the plain-words read-back. Stores and logs nothing (`cmd/webserver/notation.go`)
- Tab push (`cmd/webserver/tabs.go`, `tabs_teach.go`, `docs/design/tab-push.md`): on unless `PFLOW_TAB_PUSH=0`. MCP tools `pflow_tabs`, `pflow_show`, `pflow_tab_get`, `pflow_tab_stop` and the teaching verbs `pflow_level`, `pflow_highlight`, `pflow_annotate`, `pflow_focus`, `pflow_tour`, which drive a linked IDE-shell page; a page links only with `?shell=1` and Link to Claude (or `?tab=1`); every one of them needs the OAuth scope `pflow:tabs` (a token with only `pflow:save` gets 403 `insufficient_scope`; `cmd/webserver/tabs_scope_test.go`)
- `GET /compose.html?cid={cid}` - the composition page with a model panel (parts, links, flat net, the CID recomputed in the browser), the same share head block (replacing the page's own static JSON-LD) and the analytics tag like `/compose.html` (`serveComposePage`, `cmd/webserver/composition.go`)

Content negotiation for `/schema` and `/tokens/{color}` is implemented in `cmd/webserver/content_negotiation.go`. Browsers (Accept includes `text/html` ranked above JSON) get a styled dark-theme page; everything else (curl, no Accept, `*/*`) gets JSON-LD.

## Environment Variables

```bash
GITHUB_CLIENT_ID        # GitHub OAuth App client ID
GITHUB_CLIENT_SECRET    # GitHub OAuth App client secret
PFLOW_LEAN_DIR          # a pflow-lean checkout with `lake build PflowLean.Core` done; unset = pflow_lean answers checked: skipped
PFLOW_LEAN_VERIFY_DIR   # pflow-lean's verify/ package, built (`lake exe cache get && lake build`); unset = files that need Mathlib answer checked: skipped
PFLOW_LEAN_LAKE         # the lake binary (default: PATH, then ~/.elan/bin/lake)
PFLOW_LEAN_WORKER_ADDR  # remote checks (docs/lean-service.md): host:port of the worker endpoint, one address only (pflow.dev: its WireGuard 10.77.0.1); set = pflow_lean queues checks for cmd/lean-worker instead of running Lean here
PFLOW_LEAN_WORKER_TOKEN_FILE  # file holding the worker bearer token (32+ chars; or PFLOW_LEAN_WORKER_TOKEN)
```

No model keys: the server makes no model calls. (`GEMINI_API_KEY` and `PFLOW_LLM_*` were removed from the
box's env file on 2026-12-06; the code no longer reads them.)

## Code Conventions

- Go code uses standard library patterns with minimal dependencies
- Frontend is vanilla JavaScript with ES6 modules, no build step
- JSON-LD schema at https://pflow.xyz/schema
- CIDs use base58btc encoding (z prefix)

## Testing

Go tests are alongside source files (`*_test.go`). Key test files:
- `internal/seal/seal_test.go` - CID computation
- `internal/store/store_test.go` - Storage operations
- `internal/svg/svg_test.go` - SVG generation

Frontend testing via `public/test-solver.html` for the ODE solver.

## Publishing to cdn.stackdump.com

`publish/cdn.py` is this repo's implementation of the ecosystem producer
contract (see `~/Workspace/CLAUDE.md`). Use it for demo pages, saved models,
or any artifact directory — it computes the CID, generates `index.md`, stages
atomically, pings the indexer, and mirrors to pflow.dev.

```bash
make publish SRC=path/to/demo.html                     # infers title + schema
make publish SRC=./artifact-dir ARGS='--tag ode --meta solver=tsit5'
make publish SRC=model.jsonld ARGS='--dry-run'         # print CID + index.md, write nothing
python3 publish/cdn.py demo.html --body notes.md --draft
```

Public URL is `https://cdn.stackdump.com/ipfs/<cid>/`; the tool prints it.
`make test-publish` covers the module (temp blobs dir, no real state touched)
and runs as part of `make test`.

**Two conventions it encodes so callers don't have to remember them:**

- **CID** is `bafyrei` + the first 32 hex of `sha256(primary artifact bytes)` —
  the house rule shared with beats-builder. Not a real CIDv1; the CDN
  sanitises rather than validates. Adding sibling assets does **not** change
  the address, only the primary artifact's bytes do.
- **`index.html` is renamed to `demo.html` on staging.** The CDN's file server
  301s `/ipfs/<cid>/index.html` → `./`, which renders the `index.md` landing
  page — so an artifact literally named `index.html` is unreachable and the
  landing page's link to it is a redirect loop. This bit the first publish;
  the rename is now automatic and asserted by a test.

Schema and title are inferred (`InteractiveDemo/v1` for HTML, `PetriNet/v1`
for a JSON-LD net, `Dataset/v1`/`Document/v1` otherwise; title from `<title>`
or the JSON `title`/`name`), and `--title`/`--schema` override. Every
`--meta KEY=VALUE` becomes a searchable facet (`?meta.solver=tsit5`), with
numeric values left unquoted so range queries work. Republishing the same
bytes replaces the directory cleanly and yields the same CID.

## Common Tasks

**Adding a new API endpoint:**
1. Add handler method to `Server` struct in `cmd/webserver/main.go`
2. Register route in `ServeHTTP` method
3. Handle CORS via `handleCORS` helper

**Modifying the editor:**
1. Edit `public/petri-view.js` - the `PetriView` class
2. No build step needed, changes are live on reload
3. Test with `python3 -m http.server 8000 --directory public`

**Working with CIDs:**
- CIDs are computed from canonicalized JSON-LD via `seal.SealJSONLD()`
- Storage paths use sanitized CID strings
- Objects are immutable once stored

**JS/Go CID parity (enforced).** The browser editor and the Go server must
produce byte-identical CIDs. Both compute `CIDv1(dag-json, sha2-256, base58btc)`
over the **`@id`-stripped** URDNA2015 N-Quads (the top-level `@id` is the CID
itself, so it's excluded from its own preimage — this makes CIDs idempotent).
- Go: `internal/seal/seal.go` (strips `@id`, uses `piprate/json-gold`).
- JS: `public/seal-cid.mjs` — the single source of truth, imported by
  `petri-view.js`. Uses a vendored `jsonld` ESM bundle at
  `public/vendor/jsonld.bundle.mjs` (regenerate with
  `esbuild jsonld --bundle --format=esm --platform=browser --banner:js='globalThis.self ??= globalThis;'`).
- **Lineage:** a `parents` field (ordered, `@container:@list`, newest-first array of
  parent CID strings) carries provenance — mirrors beats-bitwrap-io. It is **not**
  the top-level `@id`, so it IS part of the CID, and because it's a list its order
  is significant. Adding a context term means updating BOTH CID contexts
  (`seal.go` + `seal-cid.mjs`) and `public/schema` in lockstep;
  `cmd/webserver/schema_terms_test.go` fails when a net reads differently under the two.
- **Sealing contract version 2** (`SealVersion`/`SEAL_VERSION`): a `null` before a
  value in a `@list` term is sealed as `https://pflow.xyz/schema#null`, so
  `capacity: [null,3]` and `[3]` no longer share a CID; trailing nulls are still
  dropped (`[null]` is the editor's unbounded place, unchanged). No stored CID moved.
  Why, what was scanned and what has not followed yet: `docs/model-identity.md`,
  "Sealing contract versions".
- Contract is locked by `make test-parity`: shared fixtures in `parity/fixtures/`
  + golden CIDs in `parity/golden.json`, checked from Go
  (`internal/seal/parity_test.go`) and JS (`parity/parity_check.mjs`). Any
  divergence fails the build. Regenerate goldens with
  `go run ./cmd/cidprobe parity/fixtures/*.jsonld`.

**Model identity (enforced).** `internal/model` (Go) and `public/model-cid.mjs` (JS) apply
one rule on top of the sealing contract above, and pflow-native's `model_id` (Rust) a third:
a net keeps the CID it has; a composition (`@type: PetriNetBundle`, parts by `cid` or inline
`model`, typed `links`) seals as written; a bare wrapper around one net *is* that net; a plan
names its model by `model_cid`. Arrays outside the `@list` terms hash as sets, so ordered
payloads (a recipe's `params`, a plan's `plan`) are embedded as canonical-JSON text.
`parity/model/` holds the shared vectors (`golden.json`, `canonical.json`, `fixtures/`) and
`flat/` (go-pflow's `Flatten` held to the wasm's `bundle.flatten`); `make test-parity` runs
Go and JS, `make test-js` the deno halves. Full statement and the backport proof:
`docs/model-identity.md`. `seal-cid.mjs` is untouched on purpose (bitwrap-io and modeldao-org
lock its hash); the rule lives in its own module.

**JS/Go behavioral parity (enforced).** Beyond CIDs, the browser's simulation
engines and go-pflow must produce identical *behavior* from identical models —
this is what makes an analysis result from go-pflow trustworthy for a net built
in this editor. Locked by `make test-parity-behavior` (`parity/sim/` and
`parity/ode/`, both need `node`):
- **Discrete firing** (`parity/sim`): 200 seeded random models walked in
  lockstep — fire the lexicographically smallest enabled transition — comparing
  enabled sets and markings at every step between `public/petri-sim.js` and
  go-pflow's reachability engine. The shared rules: weighted inhibitors disable
  at tokens >= weight; output-side inhibitors are test arcs (require tokens >=
  weight, move nothing); capacities are enforced with same-firing consumption
  netted and production aggregated per place; multiple input arcs from one
  place require the sum of their weights. Token colors ARE covered: ~1/3 of
  models use two-color vectors, which go-pflow analyzes via petri.ExpandColors
  (colored-net unfolding) and this side natively. In a colored net a 0 weight
  component means "color not involved"; in a one-color net a weight of 0 or
  `[0]` reads as 1 (docs/net-schema.md; the `fires` vectors in
  `internal/netschema/testdata/cases.json` hold JS, Go and Rust to it). The engines are contracted to agree on LEGAL states —
  initial markings above a declared capacity are malformed (go-pflow
  validation rejects them) and excluded from generation.
- **ODE** (`parity/ode`): fixed fixtures integrated by `public/petri-solver.js`
  and go-pflow's Tsit5 with shared default options; final states agree to
  ~1e-15 (the implementations are step-for-step identical), asserted at 1e-6.
  Token colors are handled here the same way as in the discrete engine — by
  unfolding. `ODEProblem` calls `expandColors` (see below), so mass action runs
  per color: a transition's flux depends only on the colors its input arcs
  name, and consumes only those.
- **Differentiable fitting** (`parity/learn` + `public/petri-learn.js`): a JS
  mirror of go-pflow's `learn` package — forward sensitivities (augmented ODE,
  analytic Jacobian, the one-sided derivative at flux==0, tied parameters via
  `SharedScalar`), MSE/relative loss gradients, Adam / gradient-descent /
  Nelder-Mead / coordinate-descent, `hingeRankLoss`, and a `fitRates`
  convenience. Goldens in `parity/learn/goldens.json` are generated FROM
  go-pflow by `make learn-goldens` (regeneration is deliberate, never a build
  side effect) and replayed by `public/petri-learn_test.ts` in `make test-js`.
  Fixed-step cases and the analytic-objective optimizer runs are asserted
  BIT-FOR-BIT (Adam's integer bias-correction pow is ported as `goPowInt`;
  Go constant-folds `1-beta` exactly, mirrored); adaptive-step cases are
  asserted at 1e-12 relative because Go's step controller calls `math.Pow`
  whose amd64 assembly V8 cannot bit-match (measured agreement ~4e-14).
  **`LearnableProblem.solveAdjoint` / `mseLossAdjoint` / `relativeMseLossAdjoint`**
  mirror `learn/adjoint.go`'s reverse-mode gradient — one backward (costate)
  solve produces the full parameter gradient at a cost independent of
  parameter count, versus forward mode's n·(P+1) augmented states. Goldens
  (`point1Adjoint`/`point2Adjoint`) are asserted under the SAME exact/tolerance
  rule as everything else, but that compares JS-adjoint against Go-adjoint,
  NOT adjoint against forward-mode: the adjoint's forward pass is a plain
  (unaugmented) solve, so on an adaptive case its accepted-step grid genuinely
  differs from the augmented sensitivity ODE's, and even on a fixed-step case
  the gradient is a numerically distinct computation from forward mode's
  (bit-identical loss, not bit-identical grad) — both correct, different
  algorithms. No RMSE adjoint exists on either side: sqrt after the sum does
  not decompose pointwise.
- **Discrete-stochastic SSA** (`parity/ssa` + `public/petri-ssa.js`): a
  Gillespie direct-method simulator held BYTE-EXACT to go-pflow's `stochastic`
  package (portable path) — and, through the same goldens, to pflow-rs and
  pflow-jl. Three things are pinned so no platform can leak in: the PRNG
  (SplitMix64-seeded xoshiro256**, BigInt with explicit 64-bit masks), the
  logarithm (`plog`, a port of pure-Go `math.log`; `Math.log` differs on ~7%
  of inputs, `log(3.0)` is the witness, and must never appear on that path),
  and arithmetic order (propensity sums, cumulative scan, naive population
  variance — all written in the spec's order). The five goldens in
  `parity/ssa/*.json` (chain, sir, dimer, gates, coffeeshop) are Go-generated:
  go-pflow's `cmd/ssa-goldens` writes `stochastic/testdata/portable/*.json` on
  branch `discrete-stochastic`, and the copies here are byte-identical
  (`parity/ssa/README.md` names the generating commit and the sha256 of every
  file; `sha256sum` both sides to verify). `public/petri-ssa_test.ts` replays
  every double with `!==` in `make test-js` and in CI. This repo consumes the
  goldens, it does not produce them — the pinned go-pflow has the stochastic
  package (`examples/showcase/gocheck` calls it), but there is no Go generator
  or Go-side golden test for it here. `compile()` takes `places`/`transitions`
  as arrays; an id-keyed object is accepted only when no key is integer-like (JS enumerates those first, in
  numeric order, so the declaration order Go uses would be lost — it throws
  instead). `petri-ssa.js` is deliberately NOT in `//public:browser_modules`
  (that list pairs positionally with bitwrap-io's vendored list); no consumer
  lock changes.
- Changing firing semantics on either side means changing BOTH engines and
  their tests in lockstep — the differential fails otherwise. go-pflow's side
  of the contract is pinned by Go-native tests in its reachability package.
- **Chemical Langevin SDE** (`public/petri-sde.js`): the third leg of
  Petri.jl's ODEProblem/JumpProblem/SDEProblem trio (go-pflow ROADMAP.md G6),
  a port of go-pflow's `stochastic/sde.go`. Continuous state via
  Euler-Maruyama (20 fixed internal substeps per reported grid point), but
  with the net's own intrinsic firing noise rather than SSA's discrete events
  or the ODE's none at all. Reuses `petri-ssa.js`'s `compile()`,
  `Xoshiro256` and `plog` rather than duplicating them. Refuses a gated model
  (read arc, inhibitor, reachable capacity) exactly as `Forecast`/
  `SimulateSDE` do on the Go side, including matching go-pflow's `Gating()`
  reason/caveat wording field for field (arc counts, `[a b c]`-style place
  lists) — ported from pflow-rs's already-corrected `sde.rs::gating_reasons`.
  Part of the byte-exact cross-language contract SSA has: `parity/sde/`
  (the same five models as `parity/ssa/`) is replayed bit-for-bit by
  `public/petri-sde_test.ts`, closing the pflow-xyz side of a contract
  go-pflow↔pflow-rs already held. Its Gaussian sampler (`GaussianSampler`,
  Marsaglia polar over `plog` + the IEEE-754-exact `Math.sqrt`, deliberately
  not Box-Muller which would need a second ported transcendental) is
  additionally checked bit-for-bit against go-pflow's own
  `stochastic/portable_test.go` `TestPortableNormalVectors` at seed 42 (Go is
  the reference implementation; there is no external SDE spec). The
  remaining tests are consistency checks against this repo's own SSA,
  mirroring go-pflow's `stochastic/sde_test.go`.

**`public/` is the canonical source for shared browser modules.** bitwrap-io,
stackedup-gg and modeldao-org each serve their own copy (each embeds its own
static assets), so the files are duplicated on disk by necessity — but never
divergently. Each consumer carries `scripts/pflow-js.sh` + a `pflow-js.lock`
recording every vendored file's sha256 and the pflow-xyz commit it came from:

| Consumer | Vendored |
|---|---|
| bitwrap-io | `public/`: petri-sim.js, petri-solver.js, petri-colors.js, petri-view.js, seal-cid.mjs, vendor/jsonld.bundle.mjs |
| stackedup-gg | `frontends/zk-poker/`: petri-solver.js, petri-colors.js |
| modeldao-org | `internal/static/public/`: seal-cid.mjs, vendor/jsonld.bundle.mjs |

`make check-pflow-js` (wired into each repo's `make test`, and bitwrap-io's CI)
verifies the copies still match the lock. It is offline by design — the failure
it prevents is someone editing a vendored copy in place, and a network fetch
would only make that check flaky. `make sync-pflow-js` re-copies from a
pflow-xyz checkout (`PFLOW_XYZ=`, default `../pflow-xyz`) and rewrites the lock;
`./scripts/pflow-js.sh status` reports staleness without changing anything.

**Fix shared-module bugs HERE, then sync.** bitwrap-io's petri-sim.js sat 57
lines behind for months, still coercing a `[0,2]` arc weight to `[1,2]` — which
makes "this color is not involved" unexpressible — plus missing the aggregate
consumption and capacity checks. Nothing failed, because nothing compared.

Not covered, deliberately: modeldao-org's `petri-view.js` (a genuine 1404-line
fork, not drift). It needs the shared parts extracted, not a file swap.

**Colored-net unfolding (`public/petri-colors.js`).** A direct port of
go-pflow's `petri/colors.go`; every rule has a counterpart there. `expandColors`
turns a multi-color net into an equivalent single-color one — one place per
color (`pool.red`), one arc per non-zero weight component, transitions shared
so a firing moves every color atomically — so anything that works on a
single-color net works on it unchanged with exact per-color semantics.
- `expandState(net, state)` maps a base-name state vector into the unfolding: a
  base total splits across colors in the proportions the place declares. Chosen
  so `expandState(net, setState(net))` reproduces the declared vectors exactly,
  and so it is idempotent on already-expanded keys.
- **Reporting convention, matching go-pflow's solver:** `ODESolution`'s
  `getFinalState`/`getState`/`getVariable("pool")` report per-place TOTALS under
  the original names, so existing callers (and the editor's plot checkboxes,
  which are keyed by base place id) are unaffected. `getFinalStateByColor`,
  `getStateByColor`, `getVariable("pool.red")` and `getVariableByColor("pool")`
  expose the breakdown. The dynamics are per color either way.
- `petri-sim.js` is natively component-wise and does NOT use this module; it is
  the independent implementation the unfolding is checked against.
- Unit tests: `public/petri-colors_test.ts` (`make test-js`), mirroring
  go-pflow's `petri/colors_test.go`.

## Architecture Notes

- Backend embeds `public/` directory at compile time via `internal/static/`
- GitHub OAuth tokens are passed directly to frontend (no JWT)
- Storage uses filesystem with structure: `data/o/{cid}`, `data/u/{user}/g/{slug}/`
- Frontend `_authToken` is a GitHub access token with `gist` scope

## Deployment (pflow.dev)

All services run on pflow.dev behind nginx. Manage with the `~/services` command:

```bash
~/services list      # Show all services and status
~/services start     # Start all services
~/services stop      # Stop all services  
~/services restart   # Restart all services
```

### Service Ports

| Service | Port | URL |
|---------|------|-----|
| pflow-xyz | 8081 | pflow.xyz |
| blog-stackdump | 8082 | blog.stackdump.com |
| modeldao-org | 8084 | modeldao.org |
| stackdump-com | 8085 | console.stackdump.com |

### This Service

```bash
# Check status
ssh pflow.dev "~/services list"

# View logs
ssh pflow.dev "tmux capture-pane -t servers:pflow-xyz -p | tail -50"

# Restart
ssh pflow.dev "~/services restart"

# Attach to tmux
ssh pflow.dev "tmux attach -t servers"
```

### Push-to-main deploy

pflow.xyz deploys itself: a push to `main` fires `POST /webhook/github`
(`cmd/webserver/deploy.go`), which fetches, verifies, **waits for CI**, builds and
restarts. It does not ship every push: the tip must carry a signature the box can
verify (the owner's SSH key; a GitHub merge-button commit needs GitHub's web-flow
key imported into the box's keyring, which is an owner decision), and GitHub must
report a successful `test` check run for that sha (`.github/workflows/test.yml`
runs `make test`; renaming the job means setting `DEPLOY_CI_CHECK`). A refused
deploy changes nothing, and the webhook still answers 202, so **a green delivery
in GitHub does not mean deployed**. Deploys run one at a time (one queued
follow-up, latest wins; a deploy that is only waiting for CI is superseded by
`skip_ci=1` or a push of another commit). "Rebase and merge" tips are unsigned
and always refused. The check run counted is GitHub Actions' `test` only.

**The first deploy after merging the PR that brought this in is done by the old
binary** (ungated, old error text): import the web-flow key on the box first if
merging with the button, and merge only with the PR's own CI green.

```bash
# What happened? (needs DEPLOY_SECRET)
curl -s -H "X-Deploy-Token: $DEPLOY_SECRET" https://pflow.xyz/admin/deploy-status
# Deployed commit (response header) vs main
curl -si https://pflow.xyz/health | grep -i x-build-revision
gh api repos/pflow-xyz/pflow-xyz/commits/main --jq .sha
# Emergency deploy that skips only the CI gate (the signature is still verified)
curl -N -X POST -H "X-Deploy-Token: $DEPLOY_SECRET" "https://pflow.xyz/admin/deploy?skip_ci=1"
```

Endpoints: `POST /webhook/github`, `POST /admin/deploy` (`?skip_ci=1`),
`GET /admin/deploy-status`, `GET /admin/logs`, all token-checked with
`DEPLOY_SECRET` (the webhook by HMAC; send the token in the `X-Deploy-Token`
header, not `?token=`); the last attempt is also in
`data/deploy-status.json`. **`docs/deploy.md` is the reference**: the pipeline,
the CI gate, how to diagnose a stuck deploy, the 2026-10-28 incident (merge-button
commits refused for six hours), and the web-flow key import the box still needs.

### Environment Variables

Environment variables are configured in `~/services`. This service uses:
- `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` - GitHub OAuth
- `GOOGLE_ANALYTICS_ID` - Analytics (G-E7Q5BVDGYB); the tag is injected into `/` and `/compose.html` only (`cmd/webserver/static_pages.go`), no other page; a value that is not a tag ID (letters, digits, `-`, `_`) turns analytics off with one log line
- `SUPABASE_JWT_SECRET` - Supabase JWT
- `DEPLOY_SECRET` - webhook HMAC secret and admin token
- Deploy CI gate (all optional, defaults in `docs/deploy.md`): `DEPLOY_REQUIRE_CI`
  (`0` turns the gate off for the box), `DEPLOY_CI_CHECK` (default `test`),
  `DEPLOY_CI_POLL` (15s), `DEPLOY_CI_GRACE` (2m), `DEPLOY_CI_TIMEOUT` (15m),
  `DEPLOY_REPO`, `DEPLOY_GITHUB_API`, and `DEPLOY_GITHUB_TOKEN` (recommended: a
  no-scope token; unauthenticated, the gate spends one of GitHub's 60 requests an
  hour per poll)

## Decommissioning

Visual editor at pflow.xyz (pflow.dev :8081).

See [Archiving, backing up and taking down a project](../stackdump-com/CLAUDE.md#archiving-backing-up-and-taking-down-a-project) for the ecosystem-wide procedure and the ordering. This section records only what **this** project holds, which is the part that differs.

**State that is not in git** (every path below is gitignored):

| Host | Path | Size | What it is |
|---|---|---|---|
| pflow.dev | `~/Workspace/pflow-xyz/data/pflow.db` | 47M | saved models |
| pflow.dev | `~/Workspace/pflow-xyz/data/llm/` | ~10K | the removed Gemini proxy's usage log (GitHub id, login, tokens, status; Oct–Nov 2026). No longer written; to be deleted |

**Specific to this project:**

- **Canonical source for the shared browser JS** (`petri-sim.js`, `petri-solver.js`, `petri-colors.js`, `seal-cid.mjs`). bitwrap-io, stackedup-gg and modeldao-org vendor copies pinned by sha256 — retiring this orphans those locks.
- Publishes the `@pflow-xyz/pflow-xyz` npm package. Published versions cannot be unpublished; `npm deprecate` instead.
