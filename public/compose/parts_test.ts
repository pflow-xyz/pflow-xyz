// parts_test.ts — the parts view (views/parts.js) over the shared canvas (parts-canvas.js):
//  - one canvas: the module imports nothing and names no host, so the server can write it into the MCP App page;
//  - at the outcome level nothing it draws, names or announces uses a modelling term, and nothing it can say
//    judges the person's model;
//  - it draws the registry's composition: every part, port and link, no more.
import { assert, assertEquals } from "https://deno.land/std@0.224.0/assert/mod.ts";
import { renderManifest, setup, STATES } from "../../parity/composition-views/render.js";
import { modelTerms } from "../petri-place.js";
import { state } from "./state.js";
import { CANVAS_WORDS, runFailed } from "./parts-canvas.js";
import { changeText, PLAIN } from "./views/parts.js";
import { liveScenario, SCENARIOS } from "./model.js";

// deno-lint-ignore-file no-explicit-any
/** Terms of the composition page itself that the shell's list has no reason to hold. */
const PAGE_TERMS = /\b(registry|bundle|wasm|cospan|operad|functor|categor\w*|schema|saga|subnet|event link|token link|data link|guard|fused|flatten\w*|composite|verdict|legal|(Resource|Game|Computation|Workflow)Net)\b/i;
const JUDGING = /\b(correct|incorrect|right|wrong|valid|bug|mistake)\b/i;

const attrs = (n: any): string[] => ["aria-label", "title", "alt"].map((k) => n.getAttribute?.(k)).filter(Boolean);
function said(n: any): string {
  if (n.tagName === "style") return "";
  if (n.nodeType === 3) return n.textContent;
  return [...attrs(n), ...(n.childNodes || []).map(said)].join(" ");
}
const plainly = (text: string, where: string) => {
  assertEquals(modelTerms(text), [], `${where}: ${text}`);
  assert(!PAGE_TERMS.test(text), `${where}: "${PAGE_TERMS.exec(text)?.[0]}" in ${text}`);
  assert(!JUDGING.test(text), `${where}: "${JUDGING.exec(text)?.[0]}" in ${text}`);
};

async function at<T>(level: string, f: () => Promise<T>): Promise<T> {
  const was = state.level;
  state.level = level;
  try { return await f(); } finally { state.level = was; }
}

Deno.test("the canvas stands alone: no imports, no network, no host, no markup", () => {
  const src = Deno.readTextFileSync(new URL("./parts-canvas.js", import.meta.url));
  for (const no of [/^\s*import\b/m, /\bimport\s*\(/, /\bfetch\s*\(/, /https?:\/\/(?!www\.w3\.org\/2000\/svg)/, /innerHTML/, /localStorage/, /\bbundle\.\w+\s*\(/, /<\/script/i]) assert(!no.test(src), String(no));
});

Deno.test("at the outcome level every word drawn or read out is plain, in every state", async () => {
  await setup();
  for (const stateId of Object.keys(STATES)) {
    const { root } = await at("outcome", () => renderManifest("parts", "orders", stateId));
    const text = said(root);
    assert(text.length > 500, "it drew");
    plainly(text, stateId);
  }
});

Deno.test("at the outcome level every sentence a gesture or a run can say is plain", async () => {
  await setup();
  const link = { kind: "event", from: { subnet: "orders", port: "dequeue" }, to: { subnet: "payment", port: "do:reserve" } };
  for (const kind of ["event", "token", "data", "guard"]) for (const type of ["link-added", "link-removed"]) plainly(changeText({ type, link: { ...link, kind } })!, type);
  for (const type of ["links-reset", "links-cleared", "instance-added", "instance-removed", "refused"]) plainly(changeText({ type, id: "payment2", error: { message: "[E_X] the token schema" } })!, type);
  for (const text of [PLAIN.can("orders dequeue", 1), PLAIN.can("orders dequeue", 3), PLAIN.cannot("orders dequeue"), PLAIN.ran, PLAIN.held, PLAIN.early, PLAIN.missed(1), PLAIN.missed(2), PLAIN.noLinks, PLAIN.noPorts]) plainly(text, "a sentence");
  for (const s of SCENARIOS) {
    const r = liveScenario(s.id);
    plainly(PLAIN.title(s.title), s.id);
    for (const e of r.expect) plainly(PLAIN.expect(e), s.id);
    if (!r.completed) plainly(PLAIN.stopped(r), s.id);
    assertEquals((PLAIN as any).note(s.note), "", "the library's notes are written for people who know the terms");
  }
});

Deno.test("the plain words replace every one of the canvas's, so none can leak through", () => {
  for (const k of Object.keys(CANVAS_WORDS)) assert(k in PLAIN, k);
  for (const k of ["link", "ref", "kind", "port", "direction", "part", "partHint", "about", "portName", "title", "stopped", "expect", "note", "cannot"]) assert((PLAIN as any)[k] !== (CANVAS_WORDS as any)[k], `${k} is the canvas's own`);
});

Deno.test("a run has failed when it stopped, or when something its scenario expected did not hold", async () => {
  await setup();
  assertEquals(Object.fromEntries(SCENARIOS.map((s: any) => [s.id, runFailed(liveScenario(s.id))])), { commit: false, refund: true, "charge-fails": true, "second-order": true });
});

Deno.test("it draws the parts, ports and links the registry holds", async () => {
  for (const [stateId, links] of [["default", 3], ["no-links", 0], ["release-undo", 4], ["payment2-pushout", 4]] as const) {
    const { manifest, conflicts } = await renderManifest("parts", "orders", stateId);
    assertEquals(conflicts, []);
    const ids = (kind: string) => manifest.elements.filter((e: any) => e.kind === kind).map((e: any) => e.id);
    assertEquals(ids("subnet").sort(), state.orders.subnets.map((s: any) => s.id).sort(), stateId);
    assertEquals(ids("port").length, state.orders.subnets.reduce((n: number, s: any) => n + s.ports.length, 0), stateId);
    assertEquals(ids("link").length, links, stateId);
  }
});
