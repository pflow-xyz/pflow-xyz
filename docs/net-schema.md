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
| place, transition, arc keys | closed (`additionalProperties: false`) | the editor's key sets (`PLACE_KEYS`, `TRANSITION_KEYS`, `ARC_KEYS`), plus `guard` on a transition |
| node ids | any non-blank string except `__proto__`, `constructor`, `prototype` | the editor's validator |
| `token` | an ordered list of colour IRIs, possibly empty | every engine and the editor write a list; see the context fix below |
| `initial` | list of numbers ≥ 0 | discrete firing reads whole numbers; the ODE engines read fractional amounts and `pflow_export` writes them (`parity/native/fixtures/tie.jsonld`) |
| `capacity` | list of integers ≥ 0 or `null`; 0 and `null` mean unbounded | the editor writes `[null]` for an unbounded place, go-pflow reads 0 as unlimited |
| `weight` | list of integers ≥ 0; a 0 component means the colour is not involved | the editor and `petri-sim.js` |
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
- `public/petri-validate_schema_test.ts` also keeps the vocabularies equal: the schema's
  keys for a net, a place, a transition and an arc are exactly the validator's key sets,
  plus `guard`, named with its reason. A key added to one and not the other fails.
- `cmd/webserver/net_schema_test.go`: the route, the media type, CORS, the `$id`, the CC0
  notice, `/schema` unchanged byte for byte, and the `Link` header.
- go-pflow and pflow-rs vendor the schema and the vectors, sha256-pinned, and hold their
  readers and writers to them (each repo's own PR says how).

Changing the schema: change it here, run `make test`, then re-vendor in go-pflow and
pflow-rs. The URL is stable, so a change must keep every net that validated valid, unless
it fixes a mistake, which the change then names.

## Disagreements found, and how to resolve them

1. **Fractional markings.** The ODE engines read them and `pflow_export` writes them; the
   editor's validator calls a non-integer `initial` an error. The schema accepts them.
   Proposed: the validator makes it a warning ("discrete engines need whole numbers").
2. **Bare scalar vectors** (`"initial": 990`, `"weight": 2`). go-pflow, pflow-rs and the
   editor all read a bare number as a one-colour vector; no writer writes one. The schema
   refuses them, and go-pflow's one example that used them (`examples/basic/sir_model.json`)
   is converted in go-pflow's PR. Readers keep accepting them.
3. **An all-zero weight.** The JS engines read `[0]` as "this colour is not involved";
   go-pflow and pflow-rs read it as weight 1 (pflow-native FEATURES.md §D 8). The schema
   cannot pick a meaning and accepts it; the validator already warns. Proposed: the Go and
   Rust readers follow the JS reading, one change in each, with a parity vector.
4. **`guard`.** shape_cid (pflow-rs `pflow-canon`, `internal/shape`) reads a transition's
   guard as part of the net's shape, but go-pflow's and pflow-rs's Shape A readers drop
   it, so a guarded net fires as if unguarded (pflow-wasm refuses guards only in the
   metamodel shape, where it sees them). The editor's strict mode does not know the key.
   The schema accepts it, because an engine's spec defines it. Proposed: add `guard` to
   the editor's `TRANSITION_KEYS`, and have the Shape A readers refuse a non-empty guard
   rather than drop it, as pflow-wasm does for the metamodel shape.
5. **`offset`.** The editor's validator accepts any number; pflow-rs reads only an integer.
   The schema says integer, as every writer writes.
6. **go-pflow's round trip is lossy.** `parser.FromJSON` ignores `rate`, `offset`,
   `description`, `@context`, `@type` and the other top-level keys, so `ToJSON(FromJSON(net))`
   drops them; and an empty `token` list comes back absent, which means one black token
   instead of plain tokens. The output still validates. Proposed: keep `rate` at least.
7. **A `@type` the editor refuses.** go-pflow's sudoku generator wrote `ColoredPetriNet`;
   go-pflow's PR writes `PetriNet` (the colours are the token list).
8. **The published context and the sealing context differ** (next section).

## Proposed context fix (not applied)

`/schema` declares `token` as `{"@id": "…#token", "@type": "@id"}` with no `@container`.
Every writer writes a list, and the order matters: component *i* of every vector counts
colour *i*. A JSON-LD processor reading a net with the published context treats the list
as a set, so `["red", "blue"]` and `["blue", "red"]` expand to the same graph. The sealing
contexts (`internal/seal/seal.go`, `public/seal-cid.mjs`) already declare
`"@container": "@list"`, so CIDs are not affected: only a third party expanding a net with
the published context gets the wrong reading.

The fix, one term in `public/schema`:

```json
"token": {
  "@id": "https://pflow.xyz/schema#token",
  "@container": "@list",
  "@type": "@id"
}
```

It changes the served bytes, so anything that vendors `/schema` by hash (the writer bench
does) re-vendors once. It moves no CID, because the sealers carry their own context.

A second, smaller mismatch: `/schema` declares `places` as `@container: @list` of strings
(the term `InvariantClaim` uses), while in a net `places` is an object keyed by id. The
sealing context declares it without a container. Expanding a net with the published
context reads the place ids as `@vocab` terms inside a one-item list. A scoped context on
`InvariantClaim` would let the net's `places` drop the container; that is a larger change
to the context and is left for a decision.

## MCP tools

The `net` argument of the pflow MCP tools was typed as a bare object. Typing it as the
full schema would put about 3,000 tokens into every tool's definition (a model reads the
whole tool list), and a `$ref` to the URL is not resolved by every client. The cheap step,
a separate PR, gives `net` the three collections' types and the schema's URL in its
description, derived from this file so they cannot drift.
