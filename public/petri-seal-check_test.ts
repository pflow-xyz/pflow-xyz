// The sealing contract version a footer may state: only one the page has proved, by sealing that very net again.
import { assert, assertEquals, assertStringIncludes } from "https://deno.land/std@0.224.0/assert/mod.ts";
import { sealedInWorker, sealedVersion } from "./petri-seal-check.js";
import { SEAL_VERSION, computeCid } from "./seal-cid.mjs";
import { footerHtml, provenance, recordFromSpec, versionHtml } from "./petri-provenance.js";
import { specFromRecord } from "./petri-viewspec.js";

const read = (p: string) => Deno.readTextFile(new URL(`../${p}`, import.meta.url));
const examples: any[] = JSON.parse(await read("public/examples.json")).examples;
const byId = (id: string) => examples.find((e) => e.id === id);

Deno.test("sealedVersion: a net that seals to its CID gives the version; one that does not gives nothing", async () => {
    for (const id of ["two-philosophers", "token-supply", "producer-consumer", "predator-prey"]) {
        assertEquals(await sealedVersion(await read(byId(id).file), byId(id).cid), SEAL_VERSION, id);
    }
    // stored before the @id was left out of the seal (internal/seal/landing_test.go): the page cannot prove these, so it claims nothing
    for (const id of ["coffee-shop", "usdc-bridge"]) assertEquals(await sealedVersion(await read(byId(id).file), byId(id).cid), null, id);
    const net = JSON.parse(await read(byId("two-philosophers").file));
    net.places.fork_1.initial = [2];
    assertEquals(await sealedVersion(JSON.stringify(net), byId("two-philosophers").cid), null, "another net under that CID");
});

Deno.test("sealedVersion: the author the store adds is left out, and one that was sealed in counts too", async () => {
    const net = JSON.parse(await read(byId("two-philosophers").file));
    const author = { "@type": "Person", name: "x" };
    assertEquals(await sealedVersion(JSON.stringify({ ...net, "@id": "z", author }), byId("two-philosophers").cid), SEAL_VERSION);
    assertEquals(await sealedVersion(JSON.stringify({ ...net, author }), await computeCid({ ...net, author })), SEAL_VERSION);
});

Deno.test("sealedVersion: a CID that only version 1 gives is not called version 2", async () => {
    const text = await read("parity/fixtures/null-before-value.jsonld");
    const doc = JSON.parse(text);
    assertEquals(await sealedVersion(text, await computeCid(doc, { version: 1 })), null);
    assertEquals(await sealedVersion(text, await computeCid(doc)), SEAL_VERSION);
});

Deno.test("sealedInWorker: the worker's answer, or nothing when it is slow, fails, or cannot start; the worker is ended", async () => {
    const fake = (act: (w: any) => void) => {
        const w: any = { ended: 0, terminate() { w.ended++; }, postMessage(m: any) { w.sent = m; act(w); } };
        return w;
    };
    const good = fake((w) => queueMicrotask(() => w.onmessage({ data: { version: 2 } })));
    assertEquals([await sealedInWorker("{}", "z1", { makeWorker: () => good }), good.ended, good.sent], [2, 1, { text: "{}", cid: "z1" }]);
    const slow = fake(() => {});
    assertEquals([await sealedInWorker("{}", "z1", { ms: 20, makeWorker: () => slow }), slow.ended], [null, 1]);
    const broken = fake((w) => queueMicrotask(() => w.onerror({})));
    assertEquals([await sealedInWorker("{}", "z1", { makeWorker: () => broken }), broken.ended], [null, 1]);
    assertEquals(await sealedInWorker("{}", "z1", { makeWorker: () => { throw new Error("no workers"); } }), null);
});

Deno.test("the footer states the version beside the CID when the record has it, and never guesses from a link", () => {
    for (const e of examples) {
        const record = recordFromSpec(e.spec);
        const html = footerHtml(record, { open: true });
        assertStringIncludes(html, `net ${e.cid.slice(0, 5)}`, "the footer names the net by its CID");
        assert(!/seal/i.test(html), `${e.id}: a link does not say how its net was sealed`);
        record.net.sealVersion = SEAL_VERSION;
        assert(new RegExp(`net z4EBG…\\w\\w, <span title="[^"]+">sealed under contract version ${SEAL_VERSION}</span> \\(revision 0\\) · engine`).test(footerHtml(record)), versionHtml(record));
    }
    assertEquals(provenance({ net: { cid: "z1", sealVersion: 2 } }).net, { cid: "z1", sealVersion: 2, revision: 0 });
    assertEquals(provenance({ net: { sealVersion: 2 } }).net, { revision: 0 }, "no CID, nothing sealed");
    assertEquals(provenance({ net: { cid: "z1", sealVersion: "<b>2" as any } }).net, { cid: "z1", revision: 0 });
});

Deno.test("a link does not change: the version a record carries is not in the view spec made from it", () => {
    const e = byId("two-philosophers");
    const record = recordFromSpec(e.spec);
    const plain = specFromRecord(record);
    record.net.sealVersion = SEAL_VERSION;
    assertEquals(specFromRecord(record), plain);
    assert(!JSON.stringify(plain).includes("seal"));
});
