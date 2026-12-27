# Views on the composition page

Every view `compose.html` shows is an entry in the view registry,
`views-meta.js`. (`registry.js` is another thing: pflow-native's command
registry, which decides the rules.) The tabs, the number keys, the key help, the
`#view=` links and the index at `#view=index` are generated from that list. No
other file names a view.

## Adding a view

1. Store the view: a module under `views/`, or any other file (under `views/stored/`
   or on `cdn.stackdump.com/ipfs/`).
2. Add one line to `ENTRIES` in `views-meta.js`, at the end. An entry's position is
   its tab number and its number key, so adding in the middle moves the keys of
   the ones after it. Its `id` is the view's link: do not rename one without keeping
   the old name in `aliases`.
3. Run `make test-js`, and `scripts/views-smoke.ts` against a running server.

Nothing else changes, and that is checked: the smoke test adds a module and a stored
file by rewriting `views-meta.js` alone, in flight, and drives them in Chrome.

## An entry

| Field | | |
|---|---|---|
| `id` | required | Lower-case letters, digits, hyphens. The link's `view=`. `index` is taken. |
| `short`, `title` | required | The tab's label; the tab's tooltip and the view's heading. |
| `kind` | default `module` | How it is shown: `module`, `image`, `video`, `html`, `text`, `json`, `file`. |
| `level` | required | The shallowest level of detail the view is offered at: `outcome`, `model` or `math` (Levels, below). |
| `src` | default `views/<id>.js` | Relative to `compose/`. A module must be under `views/`: it runs in the page, so it comes from this repository. A stored file may also be a `https://cdn.stackdump.com/ipfs/…` URL. |
| `aliases` | default `[]` | Other names a link may use (`#view=wiring` opens `operad`). The page writes the id back. |
| `examples` | default both | A stored file about one example. It says so when the other is selected, and the index links only to the ones listed. |
| `parity` | default `false` | The view is under the scene-manifest contract with pflow-native's egui renderer (`parity_test.ts` then expects goldens for it). |
| `alt` | | A stored image or video's text alternative. |
| `source`, `consumes`, `convention` | stored files only | As in a module, below. On a stored file `source` is required too: who or what made it. |

```js
{ id: 'pushout-sketch', short: 'Sketch', title: 'A pushout, by hand', kind: 'image',
  level: 'math', src: 'views/stored/pushout-sketch.svg', alt: 'Two places glued into one', examples: ['orders'],
  source: 'drawn by hand, 2026-10-30', consumes: [],
  convention: { summary: 'What the file shows.', honesty: ['Drawn by hand: judgment, not the registry\'s output.'], bib: ['baez-master'] } },
```

An html file runs in an iframe sandboxed with `allow-scripts` only, so it cannot
reach the page. A `text` or `json` file on the CDN must be served with CORS.

**Which file types reach a visitor.** On pflow.xyz, nginx passes a static file to the
app only if its extension is on the list in `/etc/nginx/sites-available/pflow.xyz`;
anything else is a 404 there, though it works against `make run`. Checked 2026-10-31:
`html css js mjs json svg png ico xml webmanifest txt webm mp4 wasm chyp py md ttl jpg jpeg
gif webp avif pdf`. Store any other
type on `cdn.stackdump.com/ipfs/`, or add its extension to that list.
`scripts/views-smoke.ts` against the live URL reports the 404.

## A module

```js
export default {
  id: 'cospan',               // as in the entry (a test holds these three equal)
  title: 'Open Petri nets as cospans',
  short: 'Cospans',
  consumes: ['bundle.flatten', 'bundle.state', 'plan.state'],
  convention: { summary, honesty, bib, cites },
  render(ctx) { /* draw into ctx.root; ctx.js has the rest */ },
};
```

`consumes` lists what the view reads while it draws: the commands it issues on any
engine, what it takes from `ctx.orders`, `ctx.plan` and `ctx.connect4` (named by the
command that filled it), and the `assets/` files it loads. Facts every view shares,
which `model.js` reads once (`bundle.ontology` and the like), are not listed.
`views_registry_test.ts` measures this over the parity contract's states on both
examples and fails if the list is not exactly what was read. It says nothing about
what a click does: an edit goes through `ctx.actions`.

A view added without `parity: true` has no goldens to meet, but is still measured.

## Levels

The page has the editor shell's three levels of detail (`levels.js`; `levels_test.ts` holds it to
`petri-shell.js`). It opens at the first of these that says something: the depth in the link's
`#place=` (`petri-place.js`), the level last chosen on this page, the level the editor was left at,
else `outcome`. `?cid=` opens at `model` at least. The choice made here is kept under its own
key (`pflow_compose_level`): written into the editor's layout, it would stop `/` opening on its first screen.

| Level | Opens on | Shows |
|---|---|---|
| `outcome` | `parts` | the parts, in plain words; no tabs, no side column |
| `model` | `parts` | the same parts with their declared names, and the side column (rules, content, inspector) |
| `math` | the first view of that level | every view, the tabs, the view keys, the example switch |

A link that names a view opens it whatever the level: the page goes as deep as the view needs, and
does not remember that. The Connect-4 example is at the math level.

## The parts view

`parts` (`views/parts.js`) is the canvas of the MCP App page `pflow_canvas`: both draw with
`parts-canvas.js`, which imports nothing, so the server writes it into that page
(`cmd/webserver/mcp_canvas.go`). Each host supplies the model, the legal joins and the words. Here they are
`state.js` and `model.js` (`bundle.*`); there, the `pflow_bundle_*` tools.

- **Words.** At `outcome` its own table (`PLAIN`) replaces every word of the canvas, and the registry's
  reasons and notes are not shown. `parts_test.ts` refuses a modelling term in anything it draws, names
  or announces; `scripts/views-smoke.ts` reads the real page.
- **A run that failed** (it stopped, or an expectation did not hold) is told by the server's read-back,
  word for word (`readback.js`: `pflow_bundle_net`, then `POST /api/notation` with the run). The
  replay beside it comes from the run the page's engine did. With no server the page says the words could not be fetched.
- **No goldens.** pflow-native has no renderer for this view, so there is no scene golden to compare with and the
  entry does not claim `parity`. It still emits a manifest (subnets, ports, links), and `parts_test.ts` holds
  that to the open composition. A golden needs the view drawn in pflow-native first.

## What a view says about the model comes from the model

A view's prose about the convention (`convention.summary`, `convention.honesty`, and the
page will not show a module without them: see below) stays in the module, because it is
true of the drawing whatever is open. Prose about the open model is the model's content
(pflow-native `docs/composition-documents.md` §3), so another model draws its own, or none:

```js
ctx.content.text('spiders-pool-leak')   // '' when the open model has no such entry, or it is dormant
ctx.content.entry('flat-conservation-not-liveness')   // {id, kind, title, text, about, views, cites, check}
```

`ctx.content` reads `content.get` when a view first asks, so a view that reads it lists
`content.get` in `consumes`. Add the entry in pflow-native's library and read it by id;
`parity/composition-views/content_test.ts` fails on an id the library does not have. The
page shows a view's `convention-example` for the model in its text, and everything else for the
view in the Model content panel under it: what the model lacks, then findings, caveats,
judgments and notes (`content-panel.js`). `content.js` holds the honesty rules: a judgment reads
"Judgment:" wherever it is shown, a check's claim is labelled as not yet a result, and only
`content.check`'s answer marks one.

**Not moved yet, at the 2026-10-31 count.** Prose a view computes from the model stays (the
Flat view's "Why the worker does not return" is read off the run). 87 hover and caption
fragments still repeat part of a longer entry: lens 31, operad 14, lens-orders 11, spiders 9,
boundaries 5, cospan 4, flat 4, laws 4, incidence 2, string 2, process 1. Each
is one fact of a hover's `facts` list against one paragraph of an entry, so moving it means
splitting the entry in pflow-native, not a find and replace. The egui views in pflow-native read
their own prose too (its §3.6).

## What the page will not show

The honesty rules are enforced at load (`entryProblems`, `viewProblems`, `loader.js`).
A view that breaks one is listed and its tab is struck through, and the stage says
what is missing instead of drawing it:

- no `convention.summary`: it does not say what it shows;
- no `convention.honesty`: it does not mark what in it is judgment (a layout choice, a
  reading of a source, an analogy) as opposed to the registry's answer;
- no provenance: none of `convention.bib`, `convention.cites` or `source`;
- no `consumes`.

A stored file additionally says, on the stage every time it is drawn, that it is a
stored file and not drawn by the registry, that it does not change with the links,
instances or plan on the page, and where it came from. The index shows each view's
reads, sources and judgment in the view's own words.

## Planned: a statechart view (roadmap only, not built)

**Status: proposed, 2026-11-02. No code, no entry in `views-meta.js`.** Nothing on this page
draws a statechart today. go-pflow can draw one that was authored as a chart
(`visualization.RenderStateMachineSVG` on a `statemachine.Chart`), but nothing derives one
from an arbitrary net, and no view or MCP tool shows it.

The view would give a reader who will not read places and transitions a chart of the model:

- **States** from the reachability graph, or, for a net compiled by go-pflow's
  [`statemachine`](https://github.com/pflow-xyz/go-pflow/tree/main/statemachine) package,
  from the chart's regions and their states. A net with one token per region is a
  statechart; for any other net the graph is the honest source.
- **Transitions** labelled in the reader's words: a transition's label or a per-model
  phrase ("worker A takes lock 1"), not an id. Where the model gives no phrase, the view
  says so and falls back to the id; it does not invent one.
- **The deadlock witness** highlighted as a path: the firing sequence `pflow_reachability`
  returns (for the two-worker, two-lock net, `aTake1, bTake2`) drawn from the initial state
  to the dead one, in the order it fires, with the dead state marked.
- It is **computed, never drawn by hand**, so it would carry the `consumes` and `convention`
  fields every view needs, and mark the wording of states and arrows as judgment, not the
  registry's output.

Inspired by pstack's
[`/statechart` skill](https://github.com/cursor/plugins/tree/main/pstack/skills/statechart),
which draws TLC's state graph as a Mermaid chart a reader can judge, with a small view
module mapping model states to words. Our version would read the net's own reachability
graph instead of a TLA+ spec.

## Links

```
compose.html#view=<id>&ex=<orders|connect4>
             [&inst=orders,workers,payment,payment2]
             [&links=event~orders:dequeue~workers:acquire,token~a:x~b:y]
             [&plan=<base64url of the plan JSON>]
             [&level=… &lens=… &run=… &idle=… &law=… &rw=… &rule=…]
```

| Parameter | Means | Written |
|---|---|---|
| `view` | A view's id or alias, or `index`. Unknown: the view does not change and the real one is written back. | Always |
| `ex` | The example. | Always |
| `inst` | The instances in the composition. | When they are not the default ones |
| `links` | The links as `kind~subnet:port~subnet:port`, comma-separated. Empty means no links, which is not the same as absent. | When they are not the default ones |
| `plan` | The search plan's JSON. | When it is not the default one |
| others | A view's own (`string.js`, `lens-orders.js`, `process.js`, `laws.js`). The page keeps them. | By the view |

So the plain link to a view on an example stays short, and a link made after an
edit reproduces the edit. `links.js` reads and writes the format and decides nothing:
`state.js` gives what a link asks for to the registry (`bundle.open`, `plan.open`).
What the registry refuses is said in the bar above the stage and through the live
region, the default composition or plan is drawn instead, and the address is written
back to say what is drawn.

Choosing a view or an example and each edit is a history entry, so back and forward
walk them, reopening the composition each named. A view's own toggle is not one: it
replaces the entry. A `?cid=` on the page is kept in every link.

`docs/design/models-first.md` plans `/m/<name>#v=<id>` for slice 2, not built. Its
redirect would map these links, and these parameters would need to travel with it.

## Keys

At the math level only: `1`–`9`, `0`: the first ten views, by position. `[` `]`: the previous or next view,
wrapping, whichever it is, so no view is out of reach however many there are. `V`: the
index. `E`: the other example. A view past the tenth has no number key and no
`aria-keyshortcuts`, and the key help says so.
