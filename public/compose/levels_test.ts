// levels_test.ts — how deep the page opens (levels.js), and that its rules are the editor shell's:
// the same three levels, the same storage key and reading of a remembered layout, the same #place= depth.
import { assert, assertEquals } from "https://deno.land/std@0.224.0/assert/mod.ts";
import { isDeepEnough, LEVEL_KEY, LEVELS, neededLevel, openingLevel, openingView, SHELL_KEY, shellLevel, viewsAt, withoutDepth } from "./levels.js";
import { VIEW_IDS, VIEWS } from "./views-meta.js";
import * as shell from "../petri-shell.js";
import { placedLevel, parsePlace } from "../petri-place.js";

// deno-lint-ignore-file no-explicit-any
const G = globalThis as any;
const TABLE = JSON.parse(Deno.readTextFileSync(new URL("../placement.json", import.meta.url)));
G.location ??= { hash: "" };
G.history ??= {};
G.history.replaceState = G.history.pushState = (_a: unknown, _b: unknown, h: string) => { G.location.hash = h; };
const { actions, openAt, readHash, state, writeHash } = await import("./state.js");

Deno.test("the levels and the key are the shell's", () => {
  assertEquals(LEVELS, [...shell.LEVELS]);
  assertEquals(SHELL_KEY, shell.LAYOUT_KEY);
  assert(String(LEVEL_KEY) !== SHELL_KEY, "a choice made here must not count as an editor layout: / would stop opening on its first screen");
});

Deno.test("a remembered layout is read as the shell reads it", () => {
  for (const raw of [{ v: 1, level: "outcome" }, { v: 1, level: "math" }, { v: 1 }, { v: 1, level: "expert" }]) {
    assertEquals(shellLevel(JSON.stringify(raw)), shell.sanitizeLayout(raw, new shell.ViewRegistry()).level, JSON.stringify(raw));
  }
  for (const none of [null, "", "{", "3", '"x"', JSON.stringify({ level: "math" })]) assertEquals(shellLevel(none as string | null), null, String(none));
});

Deno.test("the link's depth, then the choice made here, then the editor's, then outcome", () => {
  const layout = JSON.stringify({ v: 1, level: "math" });
  assertEquals(openingLevel(), "outcome");
  assertEquals(openingLevel({ shell: layout }), "math");
  assertEquals(openingLevel({ shell: layout, chosen: "model" }), "model");
  assertEquals(openingLevel({ shell: layout, chosen: "model", placed: "outcome" }), "outcome");
  assertEquals(openingLevel({ chosen: "nonsense" }), "outcome");
  // a link that names a stored model has something to show about it, as in the editor
  assertEquals(openingLevel({ search: "?cid=z1" }), "model");
  assertEquals(openingLevel({ search: "?cid=z1", chosen: "math" }), "math");
  assertEquals(shell.opensOnOutcome({ search: "?cid=z1" }), false);
});

Deno.test("each depth a placement can name is a level, and choosing one here drops only the depth", () => {
  for (const a of TABLE.questions.find((q: any) => q.id === "depth").answers) assert(LEVELS.includes(placedLevel(`#place=depth:${a.id}`, TABLE)!), a.id);
  assertEquals(withoutDepth("goal:prove,depth:math,code:go"), "goal:prove,code:go");
  assertEquals(withoutDepth("depth:math"), "");
});

Deno.test("every view declares its level; the page opens on the parts, and on the first view at math", () => {
  for (const v of VIEWS) assert(LEVELS.includes(v.level), v.id);
  assertEquals(openingView("outcome"), "parts");
  assertEquals(openingView("model"), "parts");
  assertEquals(openingView("math"), "cospan");
  assertEquals(viewsAt("outcome").map((v: any) => v.id), ["parts"]);
  assertEquals(viewsAt("model").map((v: any) => v.id), ["parts"]);
  assertEquals(viewsAt("math").length, VIEWS.length);
});

Deno.test("a link that names a view opens it at any level, on either example", () => {
  for (const base of LEVELS) {
    for (const id of [...VIEW_IDS, "index"]) {
      for (const ex of ["orders", "connect4"]) {
        G.location.hash = `#view=${id}&ex=${ex}`;
        openAt(base); readHash();
        assertEquals([state.view, state.example], [id, ex], `${base}: #view=${id}&ex=${ex}`);
        assert(isDeepEnough(state.level, neededLevel(id, ex)) && isDeepEnough(state.level, base), `${base}: ${id} at ${state.level}`);
      }
    }
  }
});

Deno.test("without a view, the level says which; an example alone asks for the level it needs", () => {
  const open = (base: string, hash: string) => { G.location.hash = hash; state.example = "orders"; openAt(base); readHash(); return [state.level, state.view, state.example]; };
  assertEquals(open("outcome", ""), ["outcome", "parts", "orders"]);
  assertEquals(open("model", ""), ["model", "parts", "orders"]);
  assertEquals(open("math", ""), ["math", "cospan", "orders"]);
  assertEquals(open("outcome", "#ex=connect4"), ["math", "cospan", "connect4"]);
  assertEquals(open("outcome", "#view=nope"), ["outcome", "parts", "orders"]);
});

Deno.test("choosing a level keeps the view where it can, and the link stops naming another depth", () => {
  state.example = "orders";
  G.location.hash = "#place=goal:prove,depth:plain"; openAt("outcome"); readHash();
  actions.setLevel("math"); writeHash();
  assertEquals([state.level, state.view], ["math", "parts"], "going deeper does not change what is looked at");
  assertEquals(parsePlace(G.location.hash, TABLE), { goal: "prove" });
  actions.setView("operad");
  actions.setLevel("outcome"); writeHash();
  assertEquals([state.level, state.view, state.example], ["outcome", "parts", "orders"]);
  actions.setView("operad");
  assertEquals(state.level, "math", "a view reached another way brings its level");
  state.view = "cospan"; state.level = "math"; G.location.hash = "";
});
