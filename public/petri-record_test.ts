import { assert, assertEquals, assertThrows } from "https://deno.land/std@0.224.0/assert/mod.ts";
import { FieldError, forkWarnings, jcs, licenseName, normalizeRecord, saveBody, signingPayload } from "./petri-record.js";

// The shared conformance file: internal/record (Go), go-pflow's lineage package
// and pflow-rs's pflow-lineage crate pass the same vectors.
const file = JSON.parse(await Deno.readTextFile(new URL("../internal/record/testdata/record-vectors.json", import.meta.url)));

for (const v of file.vectors) {
    Deno.test(`record vector: ${v.name}`, () => {
        if (v.error) {
            const e = assertThrows(() => normalizeRecord(v.input), FieldError);
            assertEquals((e as FieldError).field, v.error);
            return;
        }
        const got = normalizeRecord(v.input);
        assertEquals(got, v.normalized);
        assertEquals(signingPayload(got), v.signingPayload);
        assertEquals(normalizeRecord(got), got, "normalising is idempotent");
    });
}

Deno.test("jcs: UTF-16 key order, no HTML escaping, control characters", () => {
    assertEquals(jcs({ "ﬁ": 1, "\u{1F600}": 2 }), '{"😀":2,"ﬁ":1}');
    assertEquals(jcs("<a&b>"), '"<a&b>"');
    assertEquals(jcs("tab\tctl\u0001é"), '"tab\\tctl\\u0001é"');
    assertEquals(jcs([true, null, 1.5]), "[true,null,1.5]");
});

Deno.test("saveBody: a save of a net opened from a stored model forks it", () => {
    const net = { "@context": "https://pflow.xyz/schema", "@type": "PetriNet" };
    const src = "zb2rhe5P4gXftAwvA4eXQ5HJwsER2owDyS9sKaQRRVQPn93bA";
    const b = saveBody(net, { sourceCid: src });
    assertEquals(b["@type"], "ModelRecord");
    assertEquals(b.model, net);
    assertEquals(b.license, "CC0-1.0");
    assertEquals(b.madeWith, "hand");
    assertEquals(b.derivedFrom, [{ cid: src, kind: "fork" }]);
    assert(!("derivedFrom" in saveBody(net, {})), "a new net grows from nothing");
});

Deno.test("licences: names, warnings, and the word unlicensed is never a licence", () => {
    assertEquals(licenseName("CC0-1.0"), "CC0 1.0");
    assertEquals(licenseName("unlicensed"), "no licence recorded");
    assertEquals(forkWarnings("CC0-1.0"), []);
    assert(forkWarnings("CC-BY-4.0")[0].includes("credit"));
    assert(forkWarnings("all-rights-reserved")[0].includes("permission"));
});
