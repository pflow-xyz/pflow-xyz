# Connectors Directory submission kit

Prepared 2026-12-17 against Anthropic's pre-submission checklist
([review criteria](https://claude.com/docs/connectors/building/review-criteria),
[submission](https://claude.com/docs/connectors/building/submission),
[testing](https://claude.com/docs/connectors/building/testing)). Matt submits from the developer portal;
nothing in this repo touches claude.ai. The portal fields live in
[`connector-directory/listing.json`](connector-directory/listing.json), the gates in
[`connector-directory/checklist.md`](connector-directory/checklist.md), and what is live in
[`public/status.json`](../public/status.json). This file is the reviewer-facing summary and the record of the
review pass.

What holds the server to the checklist, in `make test`:

- `cmd/webserver/mcp_directory_rules_test.go`: every tool has a title and all four hints; the read-only and
  destructive sets match a reviewed list; no tool name is over 64 characters; no tool takes an HTTP method or a
  free-form URL, path, query or body; and no tool description, schema description or the server instructions
  use wording that tells the model what to do (patterns taken from the sentences this pass removed), or hidden
  or encoded text.
- `cmd/webserver/mcp_directory_test.go`: the listing fits the portal's limits, its example prompts name real
  tools and appear on `/mcp.html`, and gated features are not claimed early.
- `cmd/webserver/status_test.go`: the listing, `/mcp.html` and the initialize text agree with `status.json`.

## Listing

| Field | Value |
|---|---|
| Connection URL | `https://pflow.xyz/mcp` (remote, HTTPS, stateless Streamable HTTP) |
| Name | pflow |
| Slug | `pflow` (permanent once published: confirm) |
| One-liner (147/200) | Describe a system, get a model you can read, an engine's answer on whether it holds and a Lean proof of what holds, with a stable ID to cite it by. |
| Description (1630/2000) | in `listing.json` |
| Categories | Designs & media, Reference docs (labels unchecked against the portal's picker) |
| Documentation | https://pflow.xyz/mcp.html |
| Privacy policy | https://pflow.xyz/privacy.html |
| Terms | https://pflow.xyz/terms.html |
| Support contact | https://github.com/pflow-xyz/pflow-xyz/issues (the portal may want an email: Matt's call) |
| Reads / writes | Both. Reads and writes: every tool works on the model in the call; pflow_save stores a net publicly, and the pflow:tabs tools change what a pflow.xyz page the person has linked shows. |
| Underlying API | First-party: the tools call pflow.xyz's own engines (go-pflow) and store |
| Health data, sponsored content | No, no |

### Usage examples

1. "Join an order queue, a worker pool and a payment saga with pflow, show me which links the queue's dequeue could take, then run the failed-payment scenario."  
   Tools: `pflow_bundle_example`, `pflow_bundle_candidates`, `pflow_bundle_run`
2. "Model two philosophers sharing two forks with pflow and tell me whether they can deadlock."  
   Tools: `pflow_edit`, `pflow_reachability`
3. "What stays constant in this pflow model? Give me a link to open it."  
   Tools: `pflow_invariants`, `pflow_links`
4. "Here's my pflow model. Simulate it to t=50 and tell me where everything ends up."  
   Tools: `pflow_simulate`

## Authentication

- **Anonymous use.** Every tool except `pflow_save` and the nine linked-page tools works with no account.
  The connector starts without sign-in; portal answer: "Required when the server asks".
- **OAuth 2.0** (`cmd/webserver/mcp_oauth.go`): authorization code with PKCE (S256), dynamic client
  registration (any https redirect, so `https://claude.ai/api/mcp/auth_callback` registers), sign-in with
  GitHub or Google. Protected-resource and authorization-server metadata are served. A sign-in lasts 90 days
  from the last refresh.
- **Scopes:**
  - `pflow:save`: `pflow_save` (stores a net publicly, recorded as the account's).
  - `pflow:tabs`: `pflow_tabs`, `pflow_show`, `pflow_tab_get`, `pflow_tab_stop`, `pflow_level`,
    `pflow_highlight`, `pflow_annotate`, `pflow_focus`, `pflow_tour`. A token with only `pflow:save` gets
    `403 insufficient_scope` (`cmd/webserver/tabs_scope_test.go`).
- An unsigned call to a gated tool answers with an actionable message (sign in, or the anonymous
  alternative), not a bare error; with OAuth on it answers 401 so the client starts sign-in.

## Reviewer test account

Verified review is hands-on; if it needs sign-in, the reviewer emails for access. Credentials never go in the
portal. To set up (Matt):

1. Make a dedicated GitHub account for review (not a personal one), or a Google account.
2. Add pflow.xyz as a custom connector in a Claude account, sign in with the test account when
   `pflow_save` asks, and grant both scopes.
3. **A saved net:** ask Claude to "model two philosophers sharing two forks with pflow and save it". Note the
   CID; `pflow_get` and `pflow_lineage` on it should answer, and `https://pflow.xyz/?cid=<CID>` should open it.
4. **pflow:tabs:** sign in to `https://pflow.xyz/` with the same account (the editor's GitHub sign-in), choose
   **Link to Claude**, and check that `pflow_tabs` lists the page and `pflow_show` puts a net on its canvas.
   The reviewer needs the browser session too, so give them the test account itself, not only a token.
5. Send the reviewer the account's sign-in, the saved CID and these steps by email.

## Tool annotations (this pass)

Every tool carries `title`, `readOnlyHint`, `destructiveHint`, `idempotentHint` and `openWorldHint`.
Read-only: the tool computes from its arguments (and may read the public store). Destructive: it can
overwrite something the person has.

| Tool | Title | Read-only | Destructive | Idempotent | Open world |
|---|---|---|---|---|---|
| `pflow_check` | Check a net | yes | — | yes | — |
| `pflow_cid` | Compute a net's CID | yes | — | yes | — |
| `pflow_get` | Fetch a stored model | yes | — | yes | yes |
| `pflow_simulate` | Simulate a net (ODE) | yes | — | yes | — |
| `pflow_reachability` | Explore reachable markings | yes | — | yes | — |
| `pflow_links` | Links to view a model | yes | — | yes | — |
| `pflow_save` | Save a net | — | yes | yes | yes |
| `pflow_lineage` | A model's lineage | yes | — | yes | yes |
| `pflow_edit` | Build or edit a net | yes | — | yes | — |
| `pflow_info` | Summarise a net | yes | — | yes | — |
| `pflow_fire` | Fire transitions (token game) | yes | — | yes | — |
| `pflow_validate` | Validate a net | yes | — | yes | — |
| `pflow_verify` | Verify properties of a net | yes | — | yes | — |
| `pflow_invariants` | Find invariants | yes | — | yes | — |
| `pflow_incidence` | Incidence matrix | yes | — | yes | — |
| `pflow_ssa` | Simulate a net (stochastic SSA) | yes | — | yes | — |
| `pflow_rate_scan` | Scan one transition's rate | yes | — | yes | — |
| `pflow_export` | Export a net (JSON-LD or SVG) | yes | — | yes | — |
| `pflow_sde` | Simulate a net (chemical Langevin SDE) | yes | — | yes | — |
| `pflow_what_if` | What if a place had more tokens | yes | — | yes | — |
| `pflow_optimize` | Optimize rates (Pareto front) | yes | — | yes | — |
| `pflow_game_value` | Exact value of a two-sided game position | yes | — | yes | — |
| `pflow_game_move` | Best move of a two-sided game position | yes | — | yes | — |
| `pflow_bundle_example` | Parts catalog and example composition | yes | — | yes | — |
| `pflow_bundle_validate` | Validate a composition | yes | — | yes | — |
| `pflow_bundle_add_link` | Add a link to a composition | yes | — | yes | — |
| `pflow_bundle_candidates` | Links a port could take | yes | — | yes | — |
| `pflow_bundle_flatten` | Flatten a composition into one net | yes | — | yes | — |
| `pflow_bundle_run` | Fire a script on a composition | yes | — | yes | — |
| `pflow_bundle_incidence` | Incidence matrix of a composition | yes | — | yes | — |
| `pflow_bundle_net` | A composition as an ordinary net | yes | — | yes | — |
| `pflow_bundle_prove` | Check what a composition's links do | yes | — | yes | — |
| `pflow_bundle_check_proof` | Re-check a composition proof record | yes | — | yes | — |
| `pflow_bundle_parts` | Larger parts catalog; build a composition | yes | — | yes | — |
| `pflow_canvas` | Open the composition canvas | yes | — | yes | — |
| `pflow_skill` | Get a ready-to-save pflow skill | yes | — | yes | — |
| `pflow_lean` | Prove a net's properties in Lean | yes | — | yes | — |
| `pflow_lean_status` | Lean check status | yes | — | yes | — |
| `pflow_rewrite` | Remove read and inhibitor arcs from a net | yes | — | yes | — |
| `pflow_artifact` | Make an interactive page of a net | yes | — | yes | — |
| `pflow_tabs` | List the pflow.xyz pages you have linked | yes | — | yes | — |
| `pflow_show` | Show a net or a view in a linked page | — | yes | — | — |
| `pflow_tab_get` | Read what a linked page shows | yes | — | yes | — |
| `pflow_tab_stop` | Clear views in a linked page | — | — | yes | — |
| `pflow_level` | Set the level of detail a linked page shows | — | — | yes | — |
| `pflow_highlight` | Highlight nodes or notation lines in a linked page | — | — | yes | — |
| `pflow_annotate` | Narrate a line in a linked page | — | — | — | — |
| `pflow_focus` | Bring a node, line or panel into view in a linked page | — | — | yes | — |
| `pflow_tour` | Learn pflow, or tour a linked page | — | — | — | — |

Changes in this pass:

- `pflow_show`: `destructiveHint` false → **true**. Its canvas view replaces the net open in the person's
  linked editor. The page keeps the old one and offers Restore, but an overwrite of someone's work is what the
  hint is for, so Claude asks first.
- `openWorldHint` false → **true** for `pflow_save` (publishes to the public store), `pflow_get` and
  `pflow_lineage` (return what anyone stored). It was hard-coded false for every tool.
- Unchanged but reviewed: `pflow_save` stays destructive (public and permanent). The other eight tab tools
  stay write-but-not-destructive: they change what a linked page shows (level, highlight, narration, focus, a
  tour, closing pushed views) and never touch the net. `pflow_lean` stays read-only: it queues a check and
  caches a deterministic result, and changes nothing of the person's.

## Server instructions and descriptions: before and after

The review rejects descriptions and instructions that tell Claude how to behave: calling tools the user did
not ask for, publishing, saving, "do not", "when the person wants". The initialize text now says what the
tools do and return. The honesty content stays, stated as facts about outputs: unknown is never a pass,
provenance, and a proof being about the model.

**Before** (live at f53cc11):

> pflow.xyz: Describe a system in plain words and get back a model you can read, an engine's answer on whether it holds, and a Lean proof of what holds. The loop, in order: 1. Describe. Ask what the system does and keep the person's own words for its parts. Ask a question only when the process is truly ambiguous. 2. Build. Write the model with pflow_edit, a few edits at a time, or join ready-made parts (pflow_bundle_parts, pflow_bundle_add_link). Read the model back in plain words so the person can check it says what they meant. 3. Check. pflow_verify answers named properties (deadlock-free, conserves, bounded and more) as proved, refuted with a replayable firing sequence, or unknown; pflow_reachability and pflow_invariants give the whole picture. Unknown means the search stopped, never a pass. 4. Prove. pflow_lean takes the same properties as pflow_verify and returns the Lean file, what it certifies and what the Lean kernel said about it. The properties that hold come back as a Lean file that Lean itself checks: what the model conserves is proved for a net of any size, "never stuck" is proved for nets small enough to enumerate, and a net too large to enumerate answers "unknown", never a pass. Say it plainly when you report a result: A proof is about the model, so it is only as good as the match between the model and your system: pflow promises consistent, re-runnable results, not right ones. Every answer carries a provenance record: the call that made it, the engine and its version, the server build and the sealing version of its CIDs. Quote it with a result, so anyone can run the same call on the same build; a sentence of yours about the model is yours, not the engine's. When the person wants a system modelled or checked, start with pflow_edit, then pflow_verify, then pflow_lean for what holds, and show the result with pflow_artifact. When the person wants to learn, build a small example with pflow_edit (two philosophers, a vending machine), ask them to predict each verdict before you run pflow_verify, and show it with pflow_artifact. Every tool works without an account except pflow_save and the tools that drive a linked pflow.xyz page. pflow_save stores the model publicly. Ready-made parts: pflow_bundle_example gives a catalog of parts and a composition of them (a PetriNetBundle: subnets, the ports on their boundaries and the typed links between them); pflow_bundle_validate, _candidates and _add_link check and extend it, _flatten makes one net of it, _run fires a script on that net and _incidence gives its matrix (that net is not a pflow.xyz net: pflow_simulate and the other net tools cannot read it; pflow_bundle_net writes the flat net as one they can). pflow_bundle_prove judges what each link does to the parts it joins and pflow_bundle_check_proof re-checks its record; pflow_bundle_parts is a 13-part catalog. pflow_canvas opens a composition for the person to join parts by hand. A single model is a Petri net in the pflow.xyz JSON-LD format: check, simulate and explore one on the server's go-pflow engines, and pflow_links opens it in the editor. pflow_cid gives a model's stable content ID and pflow_get the stored model. When the person wants to see, play or share a model, call pflow_artifact and publish the HTML it returns as a page (an Artifact) as it is: it draws the net, plays the token game, shows the verdicts and invariants the engines computed and links the editor. Do not hand-roll such a page, whose verdicts would be your own rather than the engine's. For a stored net pass its cid rather than the net. engine "wasm" lets the person re-analyze an edited marking in the page and stays about the size of the default; avoid "wasm-inline", which most chat clients truncate. When the person wants to keep pflow's workflow across sessions, offer pflow_skill and save what it returns as a skill; never save it without asking.

**After:**

> pflow.xyz: Describe a system in plain words and get back a model you can read, an engine's answer on whether it holds, and a Lean proof of what holds. The tools follow four steps: 1. Describe. The tools take the system in the person's own words: place and transition ids and labels are free text, so a model keeps the names its parts were given. 2. Build. pflow_edit builds and changes a model from a short list of edits and returns the changed net, storing nothing; pflow_bundle_parts and pflow_bundle_add_link join ready-made parts. A model is short enough to read back line by line. 3. Check. pflow_verify answers named properties (deadlock-free, conserves, bounded and more) as proved, refuted with a replayable firing sequence, or unknown; pflow_reachability and pflow_invariants give the whole picture. Unknown means the search stopped at its state budget: it is never a pass. 4. Prove. pflow_lean takes the same properties as pflow_verify and returns the Lean file, what it certifies and what the Lean kernel said about it. The properties that hold come back as a Lean file that Lean itself checks: what the model conserves is proved for a net of any size, "never stuck" is proved for nets small enough to enumerate, and a net too large to enumerate answers "unknown", never a pass. What a result means: A proof is about the model, so it is only as good as the match between the model and your system: pflow promises consistent, re-runnable results, not right ones. Every answer carries a provenance record: the call that made it, the engine and its version, the server build and the sealing version of its CIDs. The same call on the same build gives the same answer, and anything else said about the model is not the engine's output. To check a system, the tools chain as pflow_edit (build), pflow_verify (check), pflow_lean (prove what holds) and pflow_artifact (a page that shows the result). For learning, small worked examples (two philosophers, a vending machine) built with pflow_edit show each verdict pflow_verify gives, with its evidence. Every tool works without an account except pflow_save and the tools that drive a linked pflow.xyz page. pflow_save (OAuth scope pflow:save) stores the model publicly; the linked-page tools need the scope pflow:tabs. Compositions: pflow_bundle_example returns a catalog of parts and a composition of them (a PetriNetBundle: subnets, the ports on their boundaries and the typed links between them); pflow_bundle_validate, _candidates and _add_link check and extend it, _flatten makes one net of it, _run fires a script on that net and _incidence gives its matrix. That flat net is not a pflow.xyz net, so pflow_simulate and the other net tools cannot read it; pflow_bundle_net writes it as one they can. pflow_bundle_prove judges what each link does to the parts it joins and pflow_bundle_check_proof re-checks its record; pflow_bundle_parts is a 13-part catalog; pflow_canvas opens a composition on a canvas where parts are joined by hand. Single models: a model is a Petri net in the pflow.xyz JSON-LD format, checked, simulated and explored on the server's go-pflow engines; pflow_links gives links that open it in the editor, pflow_cid its stable content ID and pflow_get a stored model by that ID. pflow_artifact returns one net as a self-contained HTML page that draws it, plays the token game and shows the verdicts and invariants the engines computed, and links the editor; the page is complete as returned, and a rewritten copy no longer shows the engines' output. It takes a stored net by cid as well as inline. Its engine "wasm" (the default) lets the page re-analyze an edited marking and is about the size of "baked"; "wasm-inline" is about 450 KB, more than many chat clients accept in one tool result. pflow_skill returns a SKILL.md that describes a pflow workflow with this server's tool list, and where a client installs it; it writes nothing itself.

Tool descriptions rewritten (only the steering phrases changed):

- `pflow_artifact`: "publish the returned html as a page (an Artifact) as it is, without rewriting it", "Read
  views.lead before telling the person…", "Always pass title…", "so prefer \"wasm\"" → statements that the
  page is complete as returned, what `title` sets and what it defaults to, and the size of `wasm-inline`. Its
  `title` argument's description no longer says "the name to publish it under". Its result's `publish` field
  ("publish it as an HTML page (an Artifact) exactly as given") became `page` ("an HTML fragment, complete as
  returned"), and `title_hint` no longer says "Publish it under…".
- `pflow_skill`: "Offer it when the person wants…; never save it without asking" → "Returns the file's text and
  where a client installs it; it writes nothing anywhere itself."
- `pflow_level`: "so when teaching, set the level first" removed. `pflow_highlight`: "to point at what you are
  talking about" removed. `pflow_tour`: "or you do with action…", "Put the net on the canvas with pflow_show
  first" → what `action` does and that a step carries no net. Its `say` field: "what to tell the person" → "the
  line shown at this step".
- `pflow_check` ("open the net in the editor"), `pflow_sde` ("use pflow_ssa"), `pflow_bundle_flatten` and
  `pflow_bundle_incidence` ("Give every arc an explicit weight") → the same facts without the imperative.

Kept on purpose: refusal and error messages that name the next step ("pflow_save stores one, and pflow_cid
gives a net's CID without storing it"). The checklist asks for actionable errors, and these are results, not
descriptions.

## pflow_skill: decision needed

`pflow_skill` returns a SKILL.md: by design, a procedure for an assistant ("Finish by calling pflow_artifact…
Publish the page as given…", "never say the model is right"). Its description is now neutral, but its output
is behavioural instructions, which the review can read as a server that "directs Claude to pull behavioral
instructions from external sources". Options:

1. **Recommended: leave it out of the directory's tool list and offer the file as a download.**
   `PFLOW_MCP_HIDE=directory` (below) already drops it from `tools/list` while it still answers a client that
   calls it by name. A follow-up adds `GET /skill/SKILL.md` (the same renderer, linked from `/mcp.html`'s set-up
   section), so a person installs it deliberately and the connector serves no instructions.
2. Keep it listed. The description is now factual and the result carries `"note": "Save skill_md only if the
   person agrees."`. Risk: an automated scan flags it and the whole submission waits on it.
3. Remove it. Nothing else in the product needs it, but `status_test.go` uses it as one of the status surfaces,
   so this costs a test rework for no gain over option 1.

Not done here: no behaviour change without Matt's call.

## Tool count: a core set for the directory

49 tools: 40 base tools (`pflow_save` among them, listed to a connection that can sign in) and 9
linked-page tools. The checklist sets no
limit, but a long list costs every conversation context and makes review slower. `PFLOW_MCP_HIDE` (new,
`cmd/webserver/mcp_hide.go`, off by default) takes tools out of `tools/list` without removing them:
`PFLOW_MCP_HIDE=directory` applies the recommendation below, and a comma list hides named tools. A hidden tool
still answers `tools/call`, the same way `pflow_save` already does for a connection that cannot list it, so the
canvas page and existing clients keep working.

**Keep (33):**

- Build and read: `pflow_edit`, `pflow_info`, `pflow_check`, `pflow_validate`, `pflow_cid`, `pflow_get`,
  `pflow_links`, `pflow_export`, `pflow_lineage`, `pflow_save`
- Check: `pflow_verify`, `pflow_reachability`, `pflow_invariants`, `pflow_fire`
- Prove: `pflow_lean`, `pflow_lean_status`
- Simulate: `pflow_simulate`, `pflow_ssa`, `pflow_what_if`
- Show: `pflow_artifact`
- Compose: `pflow_bundle_parts`, `pflow_bundle_net`, `pflow_bundle_prove`, `pflow_canvas` and the five tools
  the canvas calls back through the host (`pflow_bundle_example`, `_validate`, `_add_link`, `_candidates`,
  `_run`)
- Linked page: `pflow_tabs`, `pflow_show`, `pflow_tab_get`, `pflow_tab_stop`

**Hide (15), with reasons:**

| Tool | Why |
|---|---|
| `pflow_skill` | returns instructions for an assistant (see above) |
| `pflow_game_value, pflow_game_move` | two-sided game search: niche |
| `pflow_sde` | a third simulator beside pflow_simulate and pflow_ssa |
| `pflow_optimize` | Monte Carlo rate search: advanced |
| `pflow_rate_scan` | one-rate sweep: pflow_simulate covers the common case |
| `pflow_rewrite` | arc rewriting for backends that read only ordinary arcs: advanced |
| `pflow_incidence` | the matrix behind pflow_invariants |
| `pflow_bundle_flatten` | pflow_bundle_net gives the same flat net in the format the other tools read |
| `pflow_bundle_incidence` | the matrix behind pflow_bundle_prove |
| `pflow_bundle_check_proof` | re-checks a pflow_bundle_prove record: for auditors |
| `pflow_level, pflow_highlight, pflow_annotate, pflow_focus` | teaching verbs for a linked page: nothing to do without one (`pflow_tour` stays: its tutorial needs no page) |

Alternatives Matt may prefer: hide the canvas and its five callback tools too until gate 1 (seen rendering in
Claude) is ticked, which gives 27. Or turn off all nine linked-page tools with `PFLOW_TAB_PUSH=0`. Note that this
also turns off the page side of tab push, not only the listing. `pflow_canvas`'s MCP App could later mark its
callback tools app-only (`_meta.ui.visibility`) once Claude honours it, which would drop five more from the
model's list.

## Functional check (local build of this branch)

Every tool was called over `/mcp` with valid arguments on a local `make build`
(`scripts/mcp-tool-sweep.py`, which takes any `/mcp` URL, production included). All 49 tools answered. The sign-in-gated ones
(`pflow_save`, the nine tab tools) answered unsigned with an actionable message, not a bare error. Their
signed-in paths are covered by `tabs_test.go`, `tabs_scope_test.go` and the save tests, and still need one run from
Claude (below). The largest results: `pflow_artifact` 63 KB (its page is exempt from the 60 KB result guard and
bounded at 1 MB instead), `pflow_bundle_prove` 38 KB, `pflow_bundle_example` 28 KB. Every other tool returned under
28 KB, and the slowest was the game search at 1.7 s. Invalid input gets a named field and what it should be
(`net.places: an object keyed by place id`, `unknown tool "nope"; tools/list gives the tools this server has`).

## Larger models

The hosted tools stop at a state budget. People with larger nets can run the same engine locally. That is
stated where it is factual, in the listing description, `/mcp.html#larger-models` and the results themselves,
and never in a tool description or the instructions. A search that stopped at its budget now carries
`state_budget_note` in `pflow_reachability`, `pflow_verify` and `pflow_lean` results
(`cmd/webserver/mcp_budget_note.go`).

What was checked (2026-12-17) before writing it:

- **The 20,000 ceiling is pflow.xyz's** (`maxMCPStates`), not the engine's.
- **@pflow-xyz/engine** (npm, built from pflow-rs's `crates/pflow-artifact-engine`; updated 2026-12-21: 0.2.0
  has been on npm since 2026-12-20, and pflow.xyz pins it since f46f428, in
  `cmd/webserver/artifact/engine-cdn.lock.json`): `analyze({net, max_states})` takes any `max_states`
  (default 2000). A place holds at most 1,000 tokens, and the caller cannot change that. It has `analyze`,
  `fire` and, new in 0.2.0, `rewrite` and `checkRewrite`: no `verify`, no Lean. 0.1.0 reports
  `bounded: true` for a cut-short search; 0.2.0 reports `"unknown"`.
- **pflow-rs CLI:** `pflow verify --max-states N`, default 20,000, no ceiling, with the same 1,000-tokens-a-place
  limit. Build from source: no install line or crates.io release was confirmed.
- **Lean:** the 64-marking / states²×places ≤ 50,000 limit on enumeration certificates is
  `internal/leancert`'s choice, timed against the kernel's `decide` (64 × 12 places took 7.5 s, and 125 × 15
  took 54 s, against a 50 s check budget). It is not a kernel limit. No released tool writes larger enumeration
  certificates: pflow-lean's chunked certificates (tic-tac-toe, 7,144 markings, about 200 s and 2.2 GB) are test
  code that needs `import Lean`, which the worker's lint refuses, and `pflow2lean.py` takes elementary nets only.
  P-invariant certificates (conserves, bounded, invariant, mutual-exclusion) need no enumeration at any size.

## Privacy policy and docs page

`/privacy.html` already covered collection, use, storage, third parties, retention and contact. Fixed in this
pass, because they were untrue or missing:

- "Only `pflow_save` stores anything" was wrong. `pflow_lean` sends the model to a Lean worker machine and keeps the
  check result. A linked page's report is held in memory while it is linked, and a `pflow_show` net passes
  through. Both are now described, with how long each lasts. The connector sees only tool-call arguments,
  never the conversation.
- "Every tool except saving works without signing in" now also names the linked-page tools.
- Third parties: added the Lean worker, and cdn.jsdelivr.net for `pflow_artifact` pages.

`/mcp.html` gained the OAuth scopes and the Larger models section. It already had set-up, every tool, limits,
troubleshooting and support.

## Remaining blockers before submitting

1. **Deploy this branch**, then remove and re-add the connector (Claude caches `tools/list`), and decide on
   `PFLOW_MCP_HIDE` for production.
2. **Run every tool from Claude as a custom connector** (Test & launch asks you to confirm this), signed in with
   the test account, including the gated paths the local check could only reach unsigned. Also run MCP Inspector:
   `npx @modelcontextprotocol/inspector --cli https://pflow.xyz/mcp --transport http --method tools/list`.
3. **pflow_skill:** choose an option above.
4. **Test account** (above) and an email for the reviewer.
5. **Support contact:** the GitHub issues URL, or an email address if the portal requires one.
6. **Portal items** still open in `connector-directory/checklist.md`: category labels, the permanent slug, an
   icon larger than 192×192, company name and contact, and the seven policy acknowledgments.
7. **Gate 1 (canvas):** the listing is categorised under Designs & media for the canvas, which is still
   "building". It has not been seen rendering in Claude, and carousel screenshots must come from Claude. Either
   tick that gate first or submit under other categories.
8. Logs: the privacy page says request logs are kept "only as long as needed". If you have a real number,
   state it.
