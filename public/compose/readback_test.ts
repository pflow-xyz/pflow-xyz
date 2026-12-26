// readback_test.ts — asking the server for a run's words (readback.js): what is sent, and that what comes
// back is shown as it came. The words themselves are internal/notation's, tested there; the round trip
// against a real server is in scripts/views-smoke.ts.
import { assertEquals, assertRejects, assertThrows } from "https://deno.land/std@0.224.0/assert/mod.ts";
import { plainName } from "./a11y-text.js";
import { flatSteps, readBack } from "./readback.js";

// deno-lint-ignore-file no-explicit-any
Deno.test("names: the parts' own, in words", () => {
  assertEquals(plainName("orders/enqueue"), "orders enqueue");
  assertEquals(plainName("fused~orders/dequeue+payment/do_reserve+workers/acquire"), "orders dequeue, payment do reserve and workers acquire");
  assertEquals(plainName("fused:payment/commit+workers/release"), "payment commit and workers release");
  assertEquals(plainName("payment/account:customer"), "payment account customer");
});

Deno.test("a script's steps are found in the flat net, or refused", () => {
  const t = { "fused~a/x+b/y": ["a/x", "b/y"], "a/z": ["a/z"] };
  assertEquals(flatSteps(["b/y", "a/z", "a/x"], t), ["fused~a/x+b/y", "a/z", "fused~a/x+b/y"]);
  assertThrows(() => flatSteps(["c/q"], t), Error, "c/q");
});

const NET = { places: { "a/p": { "@type": "Place" }, [`a/${"long".repeat(20)}`]: {} }, transitions: { "fused~a/x+b/y": {} } };
function server(back: any, { net = { net: NET, members: { transitions: { "fused~a/x+b/y": ["a/x", "b/y"] } } } as any, isError = false, status = 200 } = {}) {
  const sent: any[] = [];
  const doFetch = (url: string, init: any) => {
    const body = JSON.parse(init.body);
    sent.push([url, body]);
    const answer = url === "/mcp" ? { result: { isError, content: [{ type: "text", text: isError ? "refused: why" : JSON.stringify(net) }] } } : back;
    return Promise.resolve(new Response(JSON.stringify(answer), { status: url === "/mcp" ? 200 : status }));
  };
  return { sent, doFetch: doFetch as unknown as typeof fetch };
}

Deno.test("the composition is flattened, labelled, and its run read back; the words are not touched", async () => {
  const text = 'Here is what your model "m" says.\n\nThe steps:\n- one.\n\nEvery step can happen in some run.\nThe run you gave stops at step 2: "a x and b y" cannot happen then.';
  const s = server({ read_back: { text, note: "a note" } });
  const got = await readBack({ "@type": "PetriNetBundle" } as any, ["a/x", "b/y"], s.doFetch);
  assertEquals(got, { run: text.split("\n").slice(-2), all: text, note: "a note" });
  assertEquals(s.sent[0][1].params, { name: "pflow_bundle_net", arguments: { bundle: { "@type": "PetriNetBundle" } } });
  const [url, body] = s.sent[1];
  assertEquals([url, body.read_back, body.scenario], ["/api/notation", true, ["fused~a/x+b/y", "fused~a/x+b/y"]]);
  assertEquals(body.net.places["a/p"].label, "a p");
  assertEquals(body.net.places[`a/${"long".repeat(20)}`].label, undefined, "a name too long to read stays the id");
});

Deno.test("no words is an error that says why, never a made-up sentence", async () => {
  await assertRejects(() => readBack({}, ["a/x"], server({}, { isError: true }).doFetch), Error, "refused: why");
  await assertRejects(() => readBack({}, ["a/x"], server({ error: "too large" }, { status: 413 }).doFetch), Error, "too large");
  await assertRejects(() => readBack({}, ["a/x"], server({}).doFetch), Error, "no words");
});
