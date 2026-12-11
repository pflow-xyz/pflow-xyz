# The pflow model record: lineage, licence, verdict and marks (spec v1)

Status: the shared contract for pflow-xyz, go-pflow and pflow-rs (2026-12-10). The vectors in
`internal/record/testdata/record-vectors.json` are the conformance test every implementation passes.

| Implementation | Where | Vectors |
|---|---|---|
| Go, this server | `internal/record` | `internal/record/record_test.go` |
| JS, the editor | `public/petri-record.js` | `public/petri-record_test.ts` (`make test-js`) |
| Go library | go-pflow `lineage/` | `lineage/testdata/record-vectors.json` |
| Rust library | pflow-rs `crates/pflow-lineage` | `tests/fixtures/record-vectors.json` |

The vectors file is CC0 and is copied byte for byte into each repository. Change it here first,
then copy it.

## Why a record beside the net, not fields inside it

A net's CID is the hash of its sealed JSON-LD (sealing contract v2). Anything inside the net
document is part of that CID. Lineage, licence, verdicts and marks must **not** move the CID:

- a signature over the CID cannot sit inside what the CID hashes;
- a verdict or a mark changes over time, and judging a model must not make a new model;
- BeatScript keeps its lineage (`#! root:`, `#! from:`, `#! verdict:` header lines) out of the
  program CID for the same reason.

So the record is its own small JSON-LD object that names the model by CID (`modelCID`), and may
carry the net itself (`model`) when the two travel as one file. The net document, its CID, its
`shape_cid` and the sealing contract are unchanged. The net's existing sealed `parents` list stays
as it is; a record's `derivedFrom` adds the edge kinds and is what the lineage view reads first.

## Shape

```json
{
  "@context": "https://pflow.xyz/schema",
  "@type": "ModelRecord",
  "modelCID": "z…",
  "model": { "@type": "PetriNet", "...": "optional: the net itself" },
  "derivedFrom": [ { "cid": "z…", "kind": "fork", "note": "optional free text" } ],
  "madeWith": "hand",
  "license": "CC0-1.0",
  "visibility": "public",
  "author": "optional signer identity: did:key:z…, 0x…, or github:<id>",
  "verdict": "star",
  "judgedBy": "optional: who gave the verdict",
  "marks": [ { "target": "p1", "targetKind": "place", "note": "capacity looks too low" } ],
  "signature": {
    "@type": "Signature", "sigType": "eip191", "publicKey": "0x…", "sig": "0x…",
    "signedFields": ["modelCID", "derivedFrom", "madeWith", "license", "visibility", "author"]
  }
}
```

| field | required | values | default | meaning |
|---|---|---|---|---|
| `@context` | written | `https://pflow.xyz/schema` | added | |
| `@type` | written | `ModelRecord` (anything else is refused) | added | |
| `modelCID` | yes | a CID: `^z[1-9A-HJ-NP-Za-km-z]{20,100}$` | | the model this record is about |
| `model` | no | a pflow net (JSON object) | | the net itself; when present, `modelCID` must be its CID (checked where a sealer is at hand) |
| `derivedFrom` | no | list of `{cid, kind, note?}` | none | the parents, each with the kind of edge |
| `derivedFrom[].kind` | yes | `fork` · `cross` · `graft` · `refine`; read aliases `merge`→`cross`, `compose`→`graft` | | see "Edge kinds" |
| `madeWith` | no | free text, at most 200 characters | none | how it was made: `hand`, `mcp`, or a tool's name. Never a private host or person |
| `license` | no | `CC0-1.0` · `CC-BY-4.0` · `all-rights-reserved` (exact ids) | `CC0-1.0` | what others may do with it |
| `visibility` | no | `public` · `private` | `public` | whether it may leave the machine it was made on |
| `author` | no | free text (a signer identity) | none | a claim, not proof, unless signed |
| `verdict` | no | `keep` · `drop` · `star` | none (not judged) | a curator's judgement |
| `judgedBy` | no | free text | none | who gave the verdict |
| `marks` | no | list of `{target, targetKind, note}` | none | the human reading of the model, pinned to a place or transition |
| `marks[].targetKind` | yes | `place` · `transition` | | |
| `marks[].target` | yes | the place or transition id (non-empty) | | |
| `marks[].note` | yes | text, non-empty, at most 2000 characters | | |
| `signature` | no | the schema's existing `Signature` (`sigType`, `publicKey`, `sig`, `signedFields`) | none | a key vouches for the signed fields |

**Validation rules** (each refusal names its field, as the vectors' `error` does):

1. `modelCID` present and matches the CID pattern (`modelCID`).
2. Every `derivedFrom[].cid` matches the pattern and is not `modelCID` (`derivedFrom`); at most
   one entry has kind `fork` (`derivedFrom`); kinds outside the enum and its aliases (`kind`).
3. `license` exactly one of the three ids. The word "unlicensed" is never accepted, nor `cc0`,
   `CC0`, `cc-by` (`license`). (A UI may accept a loose spelling and write the id; a reader of a
   record does not.)
4. `visibility`, `verdict`, `marks[].targetKind` within their enums.
5. Unknown keys are kept on read and written back unchanged (forward compatible), except that
   they are never signed unless named in `signedFields`.

6. Empty values: an empty `madeWith`, `author`, `judgedBy` or edge `note` reads as absent, and
   so does an empty `derivedFrom` or `marks` list. An empty `license`, `visibility` or `verdict`
   is refused (to clear a verdict, leave it out). A known field that is `null` is refused, naming
   the field. A mark's `target` and `note` must be non-empty (`target`, `note`). A `derivedFrom`
   entry with no `kind` is refused (`kind`). An empty `signedFields` list is refused (`signature`).
7. Unknown keys are kept at every level (the record, each `derivedFrom` entry, each mark, the
   signature) and written back unchanged.
8. Length limits count Unicode code points.

**Normalising** = apply defaults (`license` `CC0-1.0`, `visibility` `public`), add `@context`
(only when the record has none: its own `@context` is kept) and `@type`, rewrite kind aliases to their canonical names. Nothing else changes; key order in
the output is not significant.

## Edge kinds

| kind | read alias | meaning | ontology |
|---|---|---|---|
| `fork` | | branched from the parent to try something different. A model is a fork of one model | `ns:forkOf` (lineage core) |
| `cross` | `merge` | one of two or more parents merged into this model | `ns:Cross` + `ns:grewFrom` |
| `graft` | `compose` | part of the parent (a subnet, a pattern) was composed into this model | `ns:graftOf` (new; close to bitwrap's `graftOf`) |
| `refine` | | the same model made more precise or corrected: rates, capacities, guards, a fix | `ns:refinementOf` (new; under `prov:wasRevisionOf`) |

## Signing

A signature is a claim: a key vouches for the signed fields of the record, which include the
model's CID. It never proves who wrote the model, and the server makes no authorship guarantee.

The **signing payload** is the RFC 8785 (JCS) canonical JSON of an object holding exactly the
record's fields named in `signature.signedFields` that are present in the normalised record
(absent ones are left out). When `signedFields` is absent the default list applies:
`["modelCID","derivedFrom","madeWith","license","visibility","author"]`. `verdict`, `judgedBy`
and `marks` are not in the default list, so a judgement can change without breaking a signature.
Libraries compute the payload; verifying `eip191` (personal_sign over the payload text) or
`ed25519` is the application's job.

## Licence model

- Code: MIT. Models and all content (example nets, ontology, docs content): CC0 1.0.
- A new model defaults to CC0 1.0. Its maker may choose CC BY 4.0 or All rights reserved.
- Visibility is not a licence. A private model never leaves the machine it was made on.
- pflow.xyz stores only Creative Commons models: CC0 1.0 or CC BY 4.0, public. It refuses a
  private or all-rights-reserved save, and says so.
- A fork inherits its parent's licence and visibility (its maker may change them afterwards). A
  fork of a CC BY model must keep crediting the parent; a fork of an all-rights-reserved model is
  allowed locally but is warned about and cannot be stored on the server.

## JSON-LD embed

A model page's JSON-LD (`CreativeWork`) gains, when the record has them:
`"prov:wasDerivedFrom": [{"@id": "https://pflow.xyz/o/<parent CID>"}, …]` and
`"license": "https://creativecommons.org/publicdomain/zero/1.0/"` (CC BY 4.0:
`https://creativecommons.org/licenses/by/4.0/`; all rights reserved: no `license`).

## On pflow.xyz

| Route | What it does |
|---|---|
| `POST /api/save` | A bare net, as before, or a `ModelRecord` with the net in `model`. The net is sealed and stored on its own; the record is kept beside it (`data/o/records/<cid>.json`). A bare net gets a record with the defaults (CC0 1.0, public). A private or all-rights-reserved record is refused with 422 before anything is stored. An edge to the saved model itself (a fork saved with no change) is dropped. A save never carries a verdict, marks or a signature. |
| `GET /o/<cid>/record` | The model record; 404 when none was recorded (models saved before 2026-12-10). |
| `POST /o/<cid>/record` | The person who saved the model sets `verdict` (empty clears it; `judgedBy` is set to their account), `marks`, `license` (CC0-1.0 or CC-BY-4.0), `madeWith`, `author` or `signature`. A signature is verified before it is kept; a change to a signed field drops a signature that is not sent again. |
| `GET /o/<cid>/lineage` | The lineage page (HTML), or the JSON-LD below when the client does not ask for HTML. |
| `GET /api/lineage/<cid>` | The tree as JSON-LD: `parents` and `children` (each with `kind`, and `via`: `record`, or `parents` for the net's own sealed list), `forks`, `siblings`, `ancestors` (nearest first), `forkCount`, `descendantCount`, the licence, `madeWith`, `verdict`, `marks`, whether it is signed; `prov:wasDerivedFrom` and the ontology's `ns:forkOf`, `ns:graftOf`, `ns:refinementOf`, `ns:grewFrom`, with `@type` `ns:Root` or `ns:Cross` where they apply. |
| MCP `pflow_lineage` | The same JSON-LD. `pflow_save` takes `license`, `derivedFrom` and `madeWith` (default `mcp`). |

The editor saves a `ModelRecord`: CC0 1.0, `madeWith` `hand`, and a `fork` edge from the model it
was opened from (`public/petri-record.js` `saveBody`). The share page's JSON-LD carries
`prov:wasDerivedFrom` and the licence URL (`cmd/webserver/share_page.go`).

The record terms are defined in the served context (`public/schema`). They are not added to the
sealers' contexts (`internal/seal/seal.go`, `public/seal-cid.mjs`): a record is never sealed, and the
sealers' `@vocab` already gives every key the same `https://pflow.xyz/schema#` IRI, so the
lockstep rule for sealed terms does not apply.

## Open questions

- **Inside the net, outside the CID.** BeatScript keeps its lineage header lines inside the
  program text and outside its CID. A pflow net could do the same with a top-level key the sealers
  skip, but that is a new sealing contract version across five sealers (pflow-xyz Go and JS,
  go-pflow, pflow-rs twice) and the vendored `seal-cid.mjs` copies. The record beside the net needs
  none of that, and a `ModelRecord` file can carry the net in `model` when the two travel together.
- **Who judges.** Only the person who saved a model sets its verdict and marks. Shared or
  per-account verdicts (as BeatScript's marks are per account) would need their own store.
- **Models saved before 2026-12-10** have no record and no recorded licence. They are not
  relicensed by this change.
