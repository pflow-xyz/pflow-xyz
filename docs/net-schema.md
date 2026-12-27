# The net JSON Schema

`https://pflow.xyz/schema/net.json` is a JSON Schema (draft 2020-12) for a pflow net
document: the JSON-LD whose `@context` is `https://pflow.xyz/schema`, with places and
transitions as objects keyed by id and arcs as a list. It says which keys a net has and
what each holds, so a net can be checked with any JSON Schema validator, and a writer (a
person, a program, a constrained model) can be held to the format before an engine reads
it.

- File: `internal/netschema/net.schema.json`, served by `cmd/webserver/net_schema.go` as
  `application/schema+json`, with CORS, at the URL that is its `$id`.
- `/schema` is unchanged: the JSON-LD context is still served byte for byte from
  `public/schema`. It gains a `Link: <https://pflow.xyz/schema/net.json>; rel="describedby"`
  header in both its forms, and the HTML reference page links the schema.
- Licence: the schema document and its test vectors are dedicated to the public domain
  under CC0 1.0 (`LICENSE-CONTENT`, and the schema's own `$comment`). The code that serves
  and tests it is MIT.

## Why it exists

pflow.xyz served no JSON Schema for a net. `/schema` is a JSON-LD context: it names the
terms, not the shape, and the MCP tools typed `net` as a bare object. A writer that wanted
a schema had to derive one from the context plus an engine's parser (the local writer
bench did exactly that). This file is the one statement of the shape, held to what the
editor and the engines actually read and write.

## What each choice follows

The rule: the schema states what the **writers** write (the editor, go-pflow's
`parser.ToJSON`, pflow-rs's `shape_a`, the MCP tools), and accepts nothing a reader would
have to repair. Readers are more lenient than the schema; the cases where that matters are
listed under disagreements below.

| Part | Schema | Follows |
|---|---|---|
| `places`, `transitions`, `arcs` | required | every writer writes all three; the editor reads a missing one as empty and warns |
| `@context` | `https://pflow.xyz/schema`, or an inline context object or list | JSON-LD; go-pflow's sudoku examples carry an inline context |
| `@type` | `PetriNet` or a go-pflow net type (`WorkflowNet`, `ResourceNet`, `GameNet`, `ComputationNet`, `ClassificationNet`) | `NET_TYPES` in `public/petri-validate.js` |
| top-level keys | open (`additionalProperties: true`) | the editor keeps unknown top-level keys and hashes them into the CID through `@vocab`; published nets carry some (`puzzle`) |
| place, transition, arc keys | closed (`additionalProperties: false`) | the editor's key sets (`PLACE_KEYS`, `TRANSITION_KEYS`, `ARC_KEYS`) |
| node ids | any non-blank string except `__proto__`, `constructor`, `prototype` | the editor's validator |
| `token` | an ordered list of colour IRIs, possibly empty | every engine and the editor write a list, and the context declares one |
| `initial` | list of numbers ≥ 0 | discrete firing reads whole numbers; the ODE engines read fractional amounts and `pflow_export` writes them (`parity/native/fixtures/tie.jsonld`) |
| `capacity` | list of integers ≥ 0 or `null`; 0 and `null` mean unbounded | the editor writes `[null]` for an unbounded place, go-pflow reads 0 as unlimited |
| `weight` | list of integers ≥ 0; in a coloured net a 0 component means that colour is not involved, in a one-colour net `[0]` reads as 1 | every engine (decision 1 below) |
| `inhibitTransition` | boolean; on place→transition an inhibitor, on transition→place a read (test) arc | the shared firing rule (`parity/sim`): output-side inhibitors are test arcs |
| `rate` | number ≥ 0, default 1 | the ODE/SSA/SDE engines |
| `x`, `y` | any number | the editor's validator (go-pflow writes floats) |
| `offset` | integer | pflow-rs reads it only as an integer; every writer writes one |
| `label` | 1 to 100 characters, one line, not blank | the editor's label rule (`labelProblem`) |
| `goals`, `views` | closed objects as `validateNet` checks them | `net.set_goals`, sim's views |

## What a JSON Schema cannot say

These hold in every valid net, but no draft 2020-12 keyword can check them, so the
schema's description names them and the editor's Check net and the engines enforce them:

- an arc's `source` and `target` name declared nodes;
- an arc joins a place and a transition (the editor only warns about a place-to-place
  arc, since stored nets carry some and go-pflow parses them; no engine fires along one);
- no id is both a place and a transition;
- no `initial` component exceeds a positive `capacity` component.

A writer that generates against the schema with a grammar can still enforce the first and
second by building the arc schema from the declared ids (an enum per end), as the writer
bench does.

## How it is held

- `internal/netschema/corpus_test.go`: every net-shaped object in every JSON and JSON-LD
  file of this repository (examples, the catalog, the parity fixtures, the MCP goldens'
  nets; about 250) validates with a real draft 2020-12 validator
  (`github.com/santhosh-tekuri/jsonschema/v6`, Apache-2.0). Three edge fixtures that are
  malformed on purpose are listed with their reasons, and the test fails if one of them
  starts validating.
- `internal/netschema/testdata/cases.json`: shared vectors, each with the schema's verdict
  and the editor validator's (`validateNet(doc, {strict: true})`). Go replays the schema's
  (`cases_test.go`); deno replays the editor's (`public/petri-validate_schema_test.ts`).
  Where the two differ the vector carries a `why`, and Go fails a disagreement without one.
  `"reader": false` marks a net the schema accepts and the Go and Rust readers refuse.
- The same file's `fires` are the shared firing vectors: a sequence of transitions with the
  marking after each, or null where the transition is not enabled. `public/petri-sim.js`,
  go-pflow and pflow-rs each replay them.
- `public/petri-validate_schema_test.ts` also keeps the vocabularies equal: the schema's
  keys for a net, a place, a transition and an arc are exactly the validator's key sets.
  A key added to one and not the other fails.
- `cmd/webserver/net_schema_test.go`: the route, the media type, CORS, the `$id`, the CC0
  notice, `/schema` unchanged byte for byte, and the `Link` header.
- go-pflow and pflow-rs vendor the schema and the vectors, sha256-pinned, and hold their
  readers and writers to them (each repo's own PR says how).

Changing the schema: change it here, run `make test`, then re-vendor in go-pflow and
pflow-rs. The URL is stable, so a change must keep every net that validated valid, unless
it fixes a mistake, which the change then names.

## Decided (2026-12-26, by Matt)

1. **A weight of 0.** In a one-colour net a weight of 0, bare or `[0]`, reads as **1** in
   every engine: the reading of go-pflow's and pflow-rs's firing rule, where 0 is an unset
   weight. The schema still accepts 0, and Check net warns. In a coloured net nothing
   changes, because all three languages already agreed: a 0 component means that colour is
   not involved, so `[0, 2]` requires and moves nothing of the first colour, and an all-zero
   vector involves no colour. Reading each component of `[0, 2]` as 1 would have changed
   every coloured net and parted JS from Go and Rust.
   - Changed: `public/petri-sim.js` (`getArcWeight`) and `public/petri-solver.js`
     (`getWeightSum`), which read `[0]` as "nothing required"; and go-pflow's
     `Arc.GetWeightSum` and pflow-rs's `Arc::weight_sum`, which did too, so that go-pflow's
     reachability graph and the ODE solvers parted from the firing rule.
   - A stored `[0]` is not rewritten, so no stored net's CID moves. The landing example
     `examples/landing/producer-consumer.jsonld` carried one (`produced → produce`), a drawing
     artefact that under this rule would have left `produce` never enabled (`produced` starts
     empty). The arc was deleted, so that example has a new CID; the net stored under the old
     CID keeps the arc.
   - The server's net tools follow since go.mod took go-pflow v0.37.0.
     `cmd/webserver/mcp_editor_agreement_test.go` asks them the firing vectors the editor
     replays, and `parity/sim` plays random nets with 0 weights on both sides.
     `pflow_rewrite` writes the 1 out before it calls go-pflow, whose v0.37.0 `rewrite`
     package still takes a 0 as written.
   - Not yet: `pflow_sde`, `pflow_what_if`, `pflow_optimize` and the two game tools
     (`executableDoc`) and the vendored pflow-native wasm, which runs the editor's Simulate
     and Structure dialogs, still drop an all-zero arc before the engines see it. They are
     one change, made in pflow-native first, because `parity/native` holds the server to it.
2. **`guard`.** go-pflow's and pflow-rs's Shape A readers refuse a net whose transition has a
   non-empty `guard`, naming the transition, instead of dropping it and firing the net as if
   unguarded. An empty or absent guard loads. The server's net tools answer with that
   refusal and name the path that evaluates guards; `pflow_cid`, `pflow_export`,
   `pflow_links` and `pflow_save` still take the net, so a stored one opens. `guard` is one
   of the editor's `TRANSITION_KEYS`, so strict mode knows it; Check net warns that the
   editor does not evaluate one.
3. **Fractional markings.** Check net reports a non-integer `initial` as a warning
   ("discrete engines need whole numbers"), not an error: the ODE engines read them and
   `pflow_export` writes them.
4. **`token` in the published context** is an ordered list. `/schema` declared it
   `"@type": "@id"` with no `@container`, so a JSON-LD processor read the list as a set and
   `["red", "blue"]` expanded to the same graph as `["blue", "red"]`, though component *i* of
   every vector counts colour *i*. It is now

   ```json
   "token": {
     "@id": "https://pflow.xyz/schema#token",
     "@container": "@list",
     "@type": "@id"
   }
   ```

   The sealing contexts (`internal/seal/seal.go`, `public/seal-cid.mjs`) already said so, and
   carry their own copy, so no CID moves. The served bytes change, so anything that vendors
   `/schema` by hash re-vendors once.

## Disagreements still open

1. **Bare scalar vectors** (`"initial": 990`, `"weight": 2`). go-pflow, pflow-rs and the
   editor all read a bare number as a one-colour vector; no writer writes one. The schema
   refuses them, and go-pflow's one example that used them (`examples/basic/sir_model.json`)
   is converted. Readers keep accepting them.
2. **`offset`.** The editor's validator accepts any number; pflow-rs reads only an integer.
   The schema says integer, as every writer writes.
3. **go-pflow's round trip is lossy.** `parser.FromJSON` ignores `rate`, `offset`,
   `description`, `@context`, `@type` and the other top-level keys, so `ToJSON(FromJSON(net))`
   drops them; and an empty `token` list comes back absent, which means one black token
   instead of plain tokens. The output still validates. Proposed: keep `rate` at least.

Settled 2026-12-26: `/schema` gives every key the meaning sealing gives it. It had declared
`places` as an ordered list of strings, the reading `InvariantClaim` needs (that type now
carries it in a context of its own), and left `transitions`, `arcs`, `source`, `target` and
every key it did not list to schema.org. Its `@vocab` is now pflow's, so a net's `goals` and
`views`, a node's id and a composition's terms are pflow names. The price is that a net's
`name` and `author` are no longer schema.org terms. One difference is kept: `/schema` reads a
token colour as an address, and sealing reads it as text. `cmd/webserver/schema_terms_test.go`
reads a net and a composition with both contexts and compares the graphs. No CID moved.

## MCP tools

The `net` argument of the pflow MCP tools was typed as a bare object. Typing it as the
full schema would put about 3,000 tokens into every tool's definition (a model reads the
whole tool list), and a `$ref` to the URL is not resolved by every client. The cheap step,
a separate PR, gives `net` the three collections' types and the schema's URL in its
description, derived from this file so they cannot drift.
