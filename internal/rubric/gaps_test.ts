// The rubric checks (docs/personas.md section 2) that are not met today, each held by a test (item 3.5 of
// docs/roadmap-rubric.md). A test here passes while the gap is there and fails when it closes: then write the test that
// holds the new behaviour, name it in internal/rubric/checks.json in place of the gap, and run `make matrix`.
import { assert, assertEquals, assertStringIncludes } from "https://deno.land/std@0.224.0/assert/mod.ts";
import { replayViewSpec, sandboxRegistry } from "../../public/petri-viewspec.js";
import { footerHtml, recordFromSpec } from "../../public/petri-provenance.js";
import { loadEngine } from "../../public/petri-wasm.js";
import { SEAL_VERSION } from "../../public/seal-cid.mjs";
import { modelTerms } from "../../public/petri-place.js";

const read = (p: string) => Deno.readTextFile(new URL(`../../${p}`, import.meta.url));
const gz = await Deno.readFile(new URL("../../public/vendor/pflow-native-wasm/pflow_native_wasm_bg.wasm.gz", import.meta.url));
await loadEngine({ bytes: new Uint8Array(await new Response(new Blob([gz as BufferSource]).stream().pipeThrough(new DecompressionStream("gzip"))).arrayBuffer()), storage: null });
const examples: any[] = JSON.parse(await read("public/examples.json")).examples;

/** Every sequence of two or more transitions of the net anywhere in a result: what a reader could replay by hand. */
function sequences(value: unknown, transitions: Set<string>, found: string[][] = []): string[][] {
    if (Array.isArray(value)) {
        if (value.length > 1 && value.every((v) => typeof v === "string" && transitions.has(v))) found.push(value as string[]);
        else for (const v of value) sequences(v, transitions, found);
    } else if (value && typeof value === "object") for (const v of Object.values(value)) sequences(v, transitions, found);
    return found;
}

Deno.test("gap D1.moves: no example shows the moves behind its verdict", async () => {
    assertEquals(sequences({ a: [{ b: ["t", "u"] }], c: ["t"], d: ["p", "t"] }, new Set(["t", "u"])), [["t", "u"]], "the search itself");
    for (const e of examples) {
        const net = JSON.parse(await read(e.file));
        const run: any = await replayViewSpec(e.spec, sandboxRegistry(net));
        assertEquals(run.errors, [], e.id);
        for (const s of run.steps) {
            assertEquals(s.result?.refuted ?? 0, 0, `${e.id}: an example refutes something now, so it may show the moves: read it, and close D1.moves`);
            assertEquals(sequences(s.result, new Set(Object.keys(net.transitions))), [], `${e.id}: ${s.command} answers with a sequence of moves: read it, and close D1.moves`);
        }
    }
});

Deno.test("gap V4.page: a result's footer does not say the sealing version", () => {
    for (const e of examples) {
        const html = footerHtml(recordFromSpec(e.spec), { open: true });
        assertStringIncludes(html, `net ${e.cid.slice(0, 5)}`, "the footer names the net by its CID");
        assert(SEAL_VERSION >= 2);
        assert(!/seal/i.test(html), `${e.id}: the footer says something about sealing now: read it, and close V4.page`);
    }
});

Deno.test("gap D3.page: no term on the page links to its definition", async () => {
    let terms = 0;
    for await (const f of Deno.readDir(new URL("../../public/", import.meta.url))) {
        if (!f.isFile || !(f.name === "index.html" || /^petri-.*\.js$/.test(f.name))) continue;
        const text = await read(`public/${f.name}`);
        if (/^petri-results/.test(f.name)) terms += modelTerms(text).length;
        assert(!/ontology\.pflow\.xyz\/term\//.test(text), `public/${f.name} links a term now: read it, and close D3.page`);
    }
    assert(terms > 0, "the results name no modelling term any more, so there is nothing to link: close D3.page");
});
