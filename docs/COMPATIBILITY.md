# Compatibility

What stays the same when pflow changes: five promises, and the test that fails if one is broken.

Two numbers matter. The **schema version** names a frozen copy of the JSON-LD context, `https://pflow.xyz/schema/v1`.
The **sealing version** names the rule that turns a net into its content ID (CID); it is 2 now
([model-identity.md](model-identity.md)). A schema version states its sealing version in the file (`sealVersion`).

**Status: v1 is frozen, since 2026-12-27.** It is served at `https://pflow.xyz/schema/v1`, its bytes never change, and
its sealing version is 2. Today `https://pflow.xyz/schema`, the address nets name, is the same context.

## The promises

1. **A net that is valid under v1 stays valid, and keeps its CID under v1.** The
   [JSON Schema for a net](net-schema.md) may accept more later, never less.
   - The CIDs: [`parity/golden.json`](../parity/golden.json), sealed in Go
     ([`parity_test.go`](../internal/seal/parity_test.go)) and in the browser's code
     ([`parity_check.mjs`](../parity/parity_check.mjs)); the catalog's, in
     [`catalog_test.go`](../cmd/webserver/catalog_test.go).
   - Validity: [`corpus_test.go`](../internal/netschema/corpus_test.go) (every net in this repository) and
     [`cases.json`](../internal/netschema/testdata/cases.json).

2. **A change to sealing makes a new schema version.** It never changes what an existing one means.
   - [`schemaversion_test.go`](../internal/schemaversion/schemaversion_test.go) fails when the sealing version or
     `/schema` moves and the newest schema version does not match.

3. **An old version is served forever, and can still be read.** Its bytes never change, and the code keeps a sealer for
   the older rule, so an old CID can be checked again.
   - The bytes: `TestVersionsKeepTheirBytes` and `TestRefreshNeverRewritesAFrozenVersion`, in the same file. How they
     are served: [`schema_version_test.go`](../cmd/webserver/schema_version_test.go).
   - Sealing version 1: `SealJSONLDV1`, held by [`seal_test.go`](../internal/seal/seal_test.go).

4. **The goldens are these promises in executable form.** A golden is a recorded answer that a test compares with today's.
   When a simulation, a parsed net or a CID moves, the build fails. Changing one is a decision, stated in the commit.
   - Simulation: [`parity/ssa`](../parity/ssa/README.md), [`parity/sde`](../parity/sde/README.md),
     [`parity/ode`](../parity/ode/expected.json).
   - Parsing: [`parity/editor-shape`](../parity/editor-shape). CIDs: under promise 1.
   - [go-pflow](https://github.com/pflow-xyz/go-pflow) and [pflow-rs](https://github.com/pflow-xyz/pflow-rs) hold copies
     of the shared ones and run them in their own tests.

5. **A package before 1.0 may break in a minor version, and its release notes say so.** That covers go-pflow and
   pflow-rs: a patch version does not break, a minor may. The promises about nets and CIDs hold across all of them.
   - go-pflow: [CHANGELOG](https://github.com/pflow-xyz/go-pflow/blob/main/CHANGELOG.md). pflow-rs: the message on each
     [version tag](https://github.com/pflow-xyz/pflow-rs/tags). This one is kept by review: no test reads release notes.

## What is not promised

- That an answer is *right*: the promise is that the same input gives the same answer.
- The wording of messages, page layout, drawings, or the text an MCP tool returns beside its data.
- That every old ID can be made again. 18 of the nets stored on pflow.xyz, the newest from August 2026, got theirs under
  an older rule this code no longer carries. They open at their address, unchanged, but sealing one today gives another ID
  ([model-identity.md](model-identity.md), "Caveat on legacy keys").

## The address in a net

A net names `https://pflow.xyz/schema` as its `@context`, never the numbered address, which is for reading and citing.
Sealing refuses a net that names `/schema/v1`: sealing uses a context of its own under the unnumbered address, and the
same net under two addresses could get two CIDs.

## Freezing a version

`make schema-version` rebuilds the draft from `public/schema`. `make schema-version FREEZE=1` rebuilds it and freezes it:
the server then serves it with immutable cache headers, and nothing rewrites it. A later change to the context or to
sealing starts the next version.
