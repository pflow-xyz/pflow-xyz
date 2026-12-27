// The landing page's example cards (docs/design/agent-first-analysis.md 16.3, steps H3 and H4): public/examples.json
// holds a recorded view per card, and this replays every one of them. An engine change that alters what a card opens
// to fails here, and is reviewed, instead of showing a visitor a different answer under the same words.
import { assert, assertEquals, assertNotEquals, assertStringIncludes } from "https://deno.land/std@0.224.0/assert/mod.ts";
import { DEFAULT_ROUNDING, decodeView, replayAllowed, replayViewSpec, sandboxRegistry, validateViewSpec } from "./petri-viewspec.js";
import { defaultVersions } from "./petri-provenance.js";
import { loadEngine } from "./petri-wasm.js";
import { renderArtifact, stepWords } from "./petri-results.js";
import { modelTerms } from "./petri-place.js";
import { BEGIN, END, canvasHref, patch, payloadsFor, renderBlock, viewHref } from "../scripts/gen-example-cards.mjs";
import { PLAN, record } from "../scripts/record-example-views.mjs";

const gz = await Deno.readFile(new URL("./vendor/pflow-native-wasm/pflow_native_wasm_bg.wasm.gz", import.meta.url));
await loadEngine({ bytes: new Uint8Array(await new Response(new Blob([gz as BufferSource]).stream().pipeThrough(new DecompressionStream("gzip"))).arrayBuffer()), storage: null });

const file = JSON.parse(await Deno.readTextFile(new URL("./examples.json", import.meta.url)));
const examples: any[] = file.examples;
const html = await Deno.readTextFile(new URL("./index.html", import.meta.url));
const IDS = ["coffee-shop", "tic-tac-toe", "enzyme-kinetics", "predator-prey", "producer-consumer", "usdc-bridge", "token-supply", "two-philosophers", "lost-outro"];

const sha256 = async (bytes: Uint8Array) => [...new Uint8Array(await crypto.subtle.digest("SHA-256", bytes as BufferSource))].map((b) => b.toString(16).padStart(2, "0")).join("");
const bytesOf = (e: any) => Deno.readFile(new URL(`../${e.file}`, import.meta.url));

Deno.test("examples.json: the cards, each with what a card needs", () => {
    assertEquals(examples.map((e) => e.id), IDS);
    assertEquals(new Set(examples.map((e) => e.cid)).size, IDS.length);
    for (const e of examples) {
        for (const k of ["id", "title", "cid", "file", "sha256", "blurb", "opensTo", "goal", "payload"]) assert(typeof e[k] === "string" && e[k], `${e.id}.${k}`);
        assert(/^(examples\/landing|public\/catalog\/nets)\//.test(e.file) && e.file.endsWith(".jsonld"), e.file);
        assert(/^[0-9a-f]{64}$/.test(e.sha256), `${e.id}: sha256`);
        assert(e.cid.startsWith("z4EBG9j"), `${e.id}: the card's CID as served`);
        assert(!/^opens to/i.test(e.opensTo), "the card adds the label");
        assert(!e.opensTo.includes("\n"), "one line");
        assertEquals(e.spec["@type"], "ViewSpec");
        assertEquals(e.spec.net, e.cid, `${e.id}: the spec names the card's net`);
        assertEquals(e.spec.view, e.goal);
        assertEquals(e.spec.note, null, "no model wrote these: there is no assistant's note to label");
        assertEquals(e.spec.expect.rounding, DEFAULT_ROUNDING);
        assert(e.spec.expect.artifacts.length >= 1, `${e.id}: a view with no digest could not be checked`);
    }
});

Deno.test("examples.json: each net file is the one that was recorded against (sha256 of its bytes), and carries the card's CID", async () => {
    for (const e of examples) {
        const bytes = await bytesOf(e);
        assertEquals(await sha256(bytes), e.sha256, `${e.id}: ${e.file} changed; re-record with scripts/record-example-views.mjs and review every view`);
        const net = JSON.parse(new TextDecoder().decode(bytes));
        // Not asserted here: that the CID recomputes. The file is the net as served, not as sealed (the server adds
        // `author`); internal/seal/landing_test.go seals each one as it was stored and gets this CID.
        // A catalog net has no @id: its CID is the catalog's, and it recomputes (cmd/webserver/catalog_test.go).
        const catalog = JSON.parse(await Deno.readTextFile(new URL("./catalog/catalog.json", import.meta.url)));
        assertEquals(net["@id"] ?? catalog.teaching.find((t: any) => `public/${t.net.file}` === e.file)?.net.cid, e.cid, `${e.id}: the file's CID`);
    }
});

Deno.test("examples.json: every spec validates, and every call in it is one a link may run", async () => {
    for (const e of examples) {
        const net = JSON.parse(new TextDecoder().decode(await bytesOf(e)));
        const reg = sandboxRegistry(net);
        const v = validateViewSpec(e.spec, reg, { model: net });
        assertEquals([v.ok, v.errors, v.refused, v.unknown], [true, [], [], []], e.id);
        for (const c of e.spec.calls) assert(replayAllowed(c.command, c.args), `${e.id}: ${c.command} is not replay-allowed`);
    }
});

Deno.test("examples.json: every curated view replays to the digests it was recorded with", async () => {
    for (const e of examples) {
        const net = JSON.parse(new TextDecoder().decode(await bytesOf(e)));
        const run: any = await replayViewSpec(e.spec, sandboxRegistry(net), { versions: defaultVersions() });
        assertEquals(run.errors, [], e.id);
        assertEquals(run.steps.filter((s: any) => s.error || s.skipped || s.refused).length, 0, `${e.id}: a call did not run`);
        assertEquals(run.drift.differed.map((d: any) => ({ i: d.index, want: d.expected, got: d.actual })), [], `${e.id}: the view now differs from the recording; if the change is wanted, re-record and review what the card says it opens to`);
        assertEquals(run.drift.unchecked, [], e.id);
        assertEquals(run.drift.matched.length, e.spec.expect.artifacts.length, e.id);
        assertEquals([run.ok, run.mutated, run.partial], [true, false, false], e.id);
    }
});

Deno.test("examples.json: an example shows the moves behind its verdict, in order and in plain words, and the net can make them", async () => {
    const shown: string[] = [];
    for (const e of examples) {
        const net = JSON.parse(new TextDecoder().decode(await bytesOf(e)));
        const run: any = await replayViewSpec(e.spec, sandboxRegistry(net));
        const verdicts = run.steps.flatMap((s: any) => s.result?.verdicts ?? []);
        const refuted = verdicts.filter((v: any) => v.status === "refuted");
        const traces = run.artifactData.map((a: any) => a.data).filter((d: any) => d.kind === "trace" && d.steps.length > 1);
        // a plan may also ask how to get somewhere, and the answer is a walk to it
        const walks = run.steps.filter((s: any) => s.result?.method === "trace").length;
        assertEquals(traces.length, refuted.length + walks, `${e.id}: a refuted property comes with its moves`);
        for (const d of refuted.length ? traces : []) {
            shown.push(e.id);
            const moves: string[] = d.steps.slice(1).map((s: any) => s.transition);
            const html = renderArtifact({} as any, { id: "a1", data: d }, { net }).html;
            const words = [...html.matchAll(/data-goto-step="\d+"[\s\S]*?<(?:em|strong)[^>]*>([^<]*)</g)].map((m) => m[1]);
            assertEquals(words, ["start", ...moves.map((m) => stepWords(m, net))], `${e.id}: the result lists the moves in order`);
            for (const w of words.slice(1)) assertStringIncludes(e.opensTo, w, `${e.id}: the card uses the same words`);
            assertEquals(modelTerms(`${e.title} ${e.blurb} ${e.opensTo} ${words.join(" ")}`), [], `${e.id}: plain words`);
            // the net makes these moves from its own start, each to the state the result says, and then nothing can move
            const reg = sandboxRegistry(net);
            for (const [i, m] of moves.entries()) {
                await reg.execute("sim.fire", { id: m });
                assertEquals((await reg.execute("sim.marking", {})).marking, d.steps[i + 1].marking, `${e.id}: after ${m}`);
            }
            assertEquals((await reg.execute("sim.enabled", {})).enabled, [], `${e.id}: stuck`);
        }
    }
    assertEquals(shown, ["two-philosophers"]);
});

// Every word the opened track shows for a step or a situation is a label the program's own tool wrote (docs/personas.md L1.cid).
Deno.test("examples.json: the track opens in its program's words, says the outro is never reached, and links the program", async () => {
    const e = examples.find((x) => x.id === "lost-outro");
    const net = JSON.parse(new TextDecoder().decode(await bytesOf(e)));
    const run: any = await replayViewSpec(e.spec, sandboxRegistry(net));
    const drawn = run.artifactData.map((a: any) => renderArtifact({} as any, { id: "a1", source: { command: "analysis.verify" }, data: a.data }, { net }).html);
    const verdict = drawn.find((h: string) => h.includes("pv-verdicts"));
    assertStringIncludes(verdict, "&quot;section outro&quot; = 1: proved · exhaustive");
    const walk = drawn.find((h: string) => h.includes("pv-result-trace"));
    const lines = [...walk.matchAll(/<(?:em|strong)[^>]*>([^<]*)<\/[\s\S]*?<span class="pv-result-dim"[^>]*>([^<]*)</g)].map((m: string[]) => [m[1], m[2]]);
    assertEquals(lines[0], ["start", "before the first bar"]);
    assertEquals(lines[1], ["bar 0: intro starts (and 1 more)", "deck A kick plays · intro, from bar 0"]);
    assertEquals(lines.length, 7);
    const labels = new Set([...Object.values(net.places), ...Object.values(net.transitions)].map((n: any) => n.label.replaceAll(">", "&gt;")));
    for (const [step, at] of lines.slice(1)) for (const w of [step, ...at.split(" · ")]) assert(labels.has(w), `${w} is not a label of the net`);
    assertEquals(modelTerms(`${e.title} ${e.blurb} ${e.opensTo} ${lines.flat().join(" ")}`), [], "plain words");
    const { programs } = JSON.parse(await Deno.readTextFile(new URL("./catalog/programs.json", import.meta.url)));
    const p = programs.find((x: any) => x.cid === e.cid);
    assertEquals(e.program, { language: "BeatScript", source: p.source });
    assert(p.source.startsWith(`https://github.com/stackdump/beatscript/blob/${p.commit}/`), "its source file, at the commit that made the net");
    assertStringIncludes(html, `href="${p.source}" target="_blank" rel="noopener">The program in BeatScript</a>`);
    assertEquals(examples.filter((x) => x.program).map((x) => x.id), ["lost-outro"]);
});

Deno.test("examples.json: the check has teeth: one flipped digest is caught, naming the result", async () => {
    const e = structuredClone(examples[0]);
    const d = e.spec.expect.artifacts[0];
    e.spec.expect.artifacts[0] = d.replace(/.$/, d.endsWith("0") ? "1" : "0");
    const net = JSON.parse(new TextDecoder().decode(await bytesOf(e)));
    const run: any = await replayViewSpec(e.spec, sandboxRegistry(net));
    assertEquals(run.drift.differed.length, 1);
    assertEquals(run.drift.differed[0].index, 0);
});

Deno.test("examples.json: a fresh recording gives the same file: the Opens-to lines still follow from what the engine shows", async () => {
    const fresh = await record();
    assertEquals(fresh, file, "public/examples.json is stale: run node scripts/record-example-views.mjs, review the diff (every opensTo line is an editorial claim), and commit it with public/index.html (node scripts/gen-example-cards.mjs)");
    assertEquals(PLAN.map((p: any) => p.id), IDS);
});

Deno.test("index.html: the cards are the examples, in order, written by scripts/gen-example-cards.mjs", async () => {
    const ids = [...html.matchAll(/<div class="model-card" data-example="([^"]+)"/g)].map((m) => m[1]);
    assertEquals(ids, examples.map((e) => e.id), "the cards on the page and the examples in examples.json have drifted apart");
    const payloads = payloadsFor(examples);
    assertEquals(html, patch(html, renderBlock(examples, payloads)), "public/index.html is not what scripts/gen-example-cards.mjs writes: run node scripts/gen-example-cards.mjs");
    assert(html.includes(BEGIN) && html.includes(END));
});

Deno.test("index.html: a card opens its view; 'Open the canvas' opens the net alone; both are plain links", async () => {
    const block = html.slice(html.indexOf(BEGIN), html.indexOf(END));
    for (const e of examples) {
        const card = block.slice(block.indexOf(`data-example="${e.id}"`)).split("</div>\n            <div class=\"model-card\"")[0];
        const main = /<a class="model-card-main" href="([^"]+)"/.exec(card)![1].replaceAll("&amp;", "&");
        const canvas = /<a class="model-card-canvas" href="([^"]+)">Open the canvas<\/a>/.exec(card)![1].replaceAll("&amp;", "&");
        // the old href, unchanged: what the card did before it opened a view
        assertEquals(canvas, canvasHref(e));
        assertEquals(canvas, `/?cid=${e.cid}&title=${encodeURIComponent(e.title).replace(/%20/g, "+")}`);
        assert(main.startsWith(`${canvas}#view=`), `${e.id}: the view link is the canvas link plus #view=`);
        const payload = main.slice(main.indexOf("#view=") + 6);
        assertEquals(main, viewHref(e, payload));
        // the payload is the recorded spec, byte for byte once decoded
        const d: any = await decodeView(payload, { net: e.cid });
        assertEquals(d.ok, true);
        assertEquals(d.spec, e.spec);
        assertStringIncludes(card, `Opens to: ${e.opensTo.replaceAll("&", "&amp;")}`);
        assertStringIncludes(card, `<img alt="${e.title}" src="/img/${e.cid}.svg"`);
        assertStringIncludes(card, e.blurb, "the card keeps its text");
        assert(!/onclick|javascript:/i.test(card), "plain links: they work with scripts off");
    }
});

Deno.test("index.html: no script rebuilds a card's URL (it would drop the #view=); the cards sit in a template the Examples window clones", () => {
    assert(!html.includes("querySelectorAll('.model-card')"), "the old click handler built /?cid=... from data-cid and dropped the hash");
    assert(/<template id="pf-examples">[\s\S]*examples:cards:begin[\s\S]*examples:cards:end[\s\S]*<\/template>/.test(html), "the cards are in #pf-examples");
});

Deno.test("examples.json: a card shows a proof only when the Lean kernel accepted the file, and says what it covers", async () => {
    const certs = JSON.parse(await Deno.readTextFile(new URL("./catalog/certificates.json", import.meta.url))).certificates;
    const shown = examples.filter((e) => e.certificate);
    assertEquals(shown.map((e) => e.id), ["token-supply"]);
    for (const e of shown) {
        const c = certs.find((x: any) => x.cid === e.cid);
        assertEquals([c.file, c.lean.checked], [e.certificate.file, "pass"]);
        assertEquals(await sha256(await Deno.readFile(new URL(`./${c.file}`, import.meta.url))), c.lean.sha256, "the file is the one the kernel accepted");
        assertStringIncludes(e.certificate.note, "conforms to the model is checked separately");
        assertStringIncludes(html, `href="/${e.certificate.file}"`);
        // the view the card opens proves the certificate's own law
        assertEquals(e.spec.calls[0].args.properties[0].expr, c.laws[0].law);
    }
    for (const e of examples) assert(!/\bcorrect/i.test(e.blurb + e.opensTo + (e.certificate?.note ?? "")), `${e.id} says correct`);
});

Deno.test("generate: patch is idempotent, refuses a page without the markers, and the cards escape what they print", async () => {
    const payloads = payloadsFor(examples);
    const block = renderBlock(examples, payloads);
    assertEquals(patch(patch(html, block), block), patch(html, block));
    let threw = false;
    try { patch("<html></html>", block); } catch (e) { threw = String((e as Error).message).includes("markers"); }
    assert(threw);
    const evil = [{ ...examples[0], title: 'A"B<script>', blurb: "<b>x</b>", opensTo: "1 < 2 & 3" }];
    const out = renderBlock(evil, { [evil[0].id]: "AAAA" });
    assert(!out.includes("<script>") && !out.includes("<b>x</b>"));
    assertStringIncludes(out, "Opens to: 1 &lt; 2 &amp; 3");
    assertNotEquals(out, block);
});
