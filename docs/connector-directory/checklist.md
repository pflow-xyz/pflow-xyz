# Directory submission checklist

Status at 2026-11-01: **not submitted, and not ready to be.** Of the two target categories' gates
the library is open and the canvas is building. Matt submits from the developer portal himself; nothing in this repo touches claude.ai.

The review pass of 2026-12-17 (annotations, neutral instructions, the tool-set recommendation, the
reviewer test account, and the blockers that remain) is [`../directory-submission.md`](../directory-submission.md).

The portal's fields are in [`listing.json`](listing.json). Its copy claims only what ships today.
`cmd/webserver/mcp_directory_test.go` holds it to the portal's limits, to the segmentation below and
to the server, so a claim that outruns a closed gate fails `make test`.

## The segmentation (Matt, 2026-11-01)

| Listing | Category | What it is | Gate |
|---------|----------|------------|------|
| pflow (`pflow.xyz/mcp`) | **Designs & media** | The canvas: the snap-together composition interface, inline in Claude as an MCP App | 1, building |
| pflow (`pflow.xyz/mcp`) | **Reference docs** | The library: ready-made parts, found by everyday name | 2, open |
| mine (`mine.pflow.xyz`) | Automation & workflows, Logs & errors | Process mining, a separate listing | that repo's roadmap, M5 |

The snap-together interface is the core offering, not a later phase. Public copy leads with outcomes
and keeps Petri nets as the engine. Process mining stays out of the main listing.

## The pitch (Matt, 2026-12-03): an autoformalizer

pflow is an autoformalizer: **describe a system, the pflow tools build the model, the engine checks it, and a Lean
proof comes back that Lean itself checks.** The copy everywhere (`public/index.html`, `public/mcp.html`, the shell's
Connect window, `llms.txt`, `listing.json`) is this loop: *describe, build, check, prove*. It supersedes the
catalog-of-objects lead (2026-11-23): the catalog becomes the **library of formalized, proved models**, which is
exactly gate 2 below. The rules of the copy:

- Outcome first; the engine's name stays out of the listing and the docs page's opening (a test holds it).
- Say what the proof is about: the model, not the system. Whether the model matches what the person meant is for
  them to judge, and the model is short enough to read. pflow promises consistent, re-runnable results, not right ones.
- **The proof step is live** (`pflow_lean`, since 2026-12-06). What is live is stated once, in
  [`public/status.json`](../../public/status.json); `cmd/webserver/status_test.go` holds every page, the listing and
  the server's `initialize` text to it, and a gate's status is read from that file. The closed gates' claim
  markers (`verified`, `theorem`) stay out of the live copy until gate 3 opens.
- No server-side model calls: people bring their own AI (the connector is how it reaches the engine).
- The multi-backend code generation (Solidity, Solana, CosmWasm, CEL, at conformance v6) is the showcase of the same
  idea, "one model, many implementations, all checked against it". It lives in [`docs/autoformalizer.md`](../autoformalizer.md)
  and `llms.txt`, not in the listing or `mcp.html`, whose tests keep conformance wording out.

## Gate 1: the canvas (Designs & media)

Status: **building**. `pflow_canvas` opens `cmd/webserver/mcpapp/canvas.html` as an MCP App.
`scripts/canvas-smoke.ts` plays the host in Chrome, under the sandbox and CSP the spec gives as the
default, against the real `/mcp`. It has not been seen in Claude, and that is what decides this gate.

The page is one self-contained file with no engine in it. Every rule comes from calling the
`pflow_bundle_*` tools back through the host, so it needs no WebAssembly (not in the default CSP) and
declares no CSP exceptions. It is a new, smaller canvas: `/compose.html`'s ten views stay a web page.

- [x] `/mcp` serves an MCP App: the `resources` capability and the UI extension in `initialize`,
      `resources/list` and `resources/read`, `ui://pflow/canvas` with MIME
      `text/html;profile=mcp-app`, and `_meta.ui.resourceUri` on the tool.
- [x] The page loads under the default sandbox and CSP, in Chrome. `TestCanvasPageIsSelfContained`
      refuses any other origin, WebAssembly or markup injection.
- [x] A composition reaches the canvas from a conversation: `pflow_canvas` takes it in the call, and
      edits go back to Claude through `ui/update-model-context`.
- [ ] **Seen rendering in real Claude, added as a custom connector.** This needs the branch deployed.
      Claude Code is text-only and cannot show it. Known risks, all from open or closed public reports,
      none confirmed: [frames that never mount](https://github.com/anthropics/claude-ai-mcp/issues/165),
      including a question whether rendering is gated to directory connectors (if so, this box cannot be
      ticked before listing; ask mcp-apps@anthropic.com). `tools/list` is reported cached per connector,
      so remove and re-add the connector after a change. Claude has been reported negotiating protocol
      `2026-07-28`, which `/mcp` answers with `2025-06-18`; look there if it connects and does not draw.
- [ ] Inline height in Claude. The host caps inline height and clips the rest, and the default
      composition is tall (payment alone has 12 ports). The full screen button is at the top so it stays
      reachable. Check it, and if clipping hurts, start inline with a shorter summary.
- [ ] Host-specific bridge behaviour the smoke only imitates: style variables, fonts, safe areas, and
      whether Claude offers `updateModelContext` and full screen.
- [ ] The person's own parts by reference. A composition with inline subnets and declared ports draws
      and links today. A place port on a part loaded by reference is still refused (plan:
      [compose-user-nets](../plans/compose-user-nets.md)), and a part with no declared ports can take no
      links, so the canvas says so.
- [ ] 3 to 5 PNG screenshots: at least 1000px wide, cropped to the app with no prompt in the image,
      each with its prompt given separately. No video or GIF. They must come from Claude, not the smoke.
- [ ] To open it, once the first box is ticked: set the gate's `status` to `open` in `public/status.json`, work
      `copy_when_open` into the description, and take the canvas line out of `#on-the-way` in
      `public/mcp.html`.

## Gate 2: the library (Reference docs)

Status: **open** (roadmap item 1.3). The gate is what 1.3 defines: a concept query on `https://pflow.xyz/mcp` that
returns a model with a CID. `pflow_bundle_parts` answers it with `find`, and
`TestStatusOpenGatesHaveEvidence` runs the golden call: "approval desk" returns the approval part, its net seals to the
CID given, `pflow_get` reads that CID back, and `pflow_verify` proves what it conserves.

- [x] The query is a tool on `https://pflow.xyz/mcp`, with no new tool. The names, laws and chapters come from a
      hash-locked copy of the ontology's release (`internal/ontology`, `ontology.lock`).
- [x] A part that comes back goes straight into `pflow_bundle_*`, with its ports.
- [x] The copy claims what a check decides. It does not say "verified": what a part conserves is checked, and nothing
      else about it is.
- [ ] See it work in Claude, as for gate 1, before submitting.

## Gate 3: the theorem or paper behind each part

Split from gate 2, which used to promise it. Status: **closed**: the ontology's theorem layer is still marked
proposed, and no part links to a theorem or a paper. Until it opens, `verified`, `theorem` and `arxiv` stay out of the
listing and the docs page (`claim_markers`).

## Gate 4: the tutorial

Status: **open** (roadmap item 1.4). `pflow_tour` with its `tutorial` argument answers a caller with no account and no
linked page; `TestStatusOpenGatesHaveEvidence` makes the first guess and reads the engine's answer back. The copy says
what is there: small systems, one question each, a guess and then the engine's answer. It names no lesson count and no
other path, because only path A has lessons.

- [ ] See Claude run a lesson from the connector, start to finish, before submitting.

## The proof step (not a gate; live)

- [x] `pflow_lean` is on `https://pflow.xyz/mcp`, with its row in `public/mcp.html`. The Prove step is marked live in
      [`public/status.json`](../../public/status.json), and `cmd/webserver/status_test.go` fails when `index.html`,
      `mcp.html`, `petri-shell-guide.js` (`LOOP`), `llms.txt`, the README or `listing.json` says otherwise, or when
      `pflow_lean` stops answering its golden call.
- [ ] A worked example on the page: one model, its properties, the Lean file and `checked: pass`, pinned by CID.
      Leave it out until the tool returns one; do not show a hand-written file as the tool's output.
- [x] Say which properties give a real proof and which give "unknown" (a search that stopped is never a pass): the
      status file's sentence for the step, used word for word on every surface.

## Before submitting, whichever gate opens first

- [ ] Confirm the category labels in the portal. The public docs say "one to five categories" and do
      not name them, so "Designs & media" and "Reference docs" are unchecked against the picker.
- [ ] Decide the slug. `pflow` is in `listing.json`, and a slug is permanent once published.
- [ ] Icon. The largest square icon in `public/` is 192x192 grey-and-alpha
      (`android-chrome-192x192.png`); the docs give no size, so check it in the portal.
- [ ] Reviewer test account. The portal requires credentials and instructions. Only `pflow_save` needs
      sign-in (GitHub or Google); no account has been set up for this.
- [ ] Run every tool in Claude as a custom connector and in MCP Inspector. **Test & launch** asks you
      to confirm this. Not yet done from Claude; the example prompts' tool chains were run against the
      live server over HTTP.
- [ ] Support contact. `listing.json` gives the GitHub issues page; give an email if the portal wants one.
- [ ] Portal answers: company name and primary contact, and the seven compliance acknowledgments.
- [ ] Copy that still pitches the engine, outside this pass: `/compose.html`'s head and `llms.txt`'s
      composition line both say "three Petri nets".

## Already met

- Remote HTTPS, Streamable HTTP, stateless: `https://pflow.xyz/mcp`.
- 46 tools as of 2026-12-03 (37 base tools, with pflow_lean added, plus the nine tab-push tools, which are on by default), each
  with a `title` and read-only and destructive hints; longest name 24 characters (`pflow_bundle_check_proof`),
  checked by `TestDirectoryToolRules`. Since 2026-12-17 (49 tools): `pflow_save` and `pflow_show` are
  destructive, the other eight tab tools write but do not destroy, and `TestDirectoryAnnotationsAreHonest`
  holds the split to a reviewed list (`../directory-submission.md`).
- Sign-in on demand: OAuth 2.0 with dynamic client registration, which accepts any https redirect, so
  `https://claude.ai/api/mcp/auth_callback` registers. Both discovery documents answer 200 live. A real
  sign-in from Claude is part of the tool run above.
- Limits inside Claude's: the 60s call timeout (240s allowed) and the 60KB result guard (about 150,000
  characters allowed on claude.ai, 25,000 tokens in Claude Code).
- Public docs, terms and privacy: `/mcp.html`, `/terms.html`, `/privacy.html`.

## Sources

Read 2026-11-01:
[submit a connector](https://claude.com/docs/connectors/building/submission),
[pre-submission checklist](https://claude.com/docs/connectors/building/review-criteria),
[build a server](https://claude.com/docs/connectors/building/index),
[MCP Apps](https://claude.com/docs/connectors/building/mcp-apps/getting-started),
[MCP Apps quickstart](https://claude.com/docs/connectors/building/mcp-apps/quickstart),
[MCP Apps troubleshooting](https://claude.com/docs/connectors/building/mcp-apps/troubleshooting),
[MCP Apps design guidelines](https://claude.com/docs/connectors/building/mcp-apps/design-guidelines),
[MCP Apps spec](https://github.com/modelcontextprotocol/ext-apps/blob/main/specification/2026-01-26/apps.mdx),
[directory policy](https://support.claude.com/en/articles/13145358-anthropic-software-directory-policy).
