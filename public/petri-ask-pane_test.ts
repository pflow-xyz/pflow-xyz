import { assert, assertEquals, assertFalse, assertRejects } from "https://deno.land/std@0.224.0/assert/mod.ts";
import {
    announcement, availableGoals, cardForm, cardModel, changeControl, digestsOf, editSettings, emptyCanvas, goalCard, isStaleResult,
    patchForChange, patchFromEdit, routeCards, sameEvidence, toolsInfo, withChange, gateOf,
} from "./petri-ask-pane.js";
import { netKey } from "./petri-results-pane.js";
import { askState } from "./petri-ask.js";
import { ChatSession, netRevision } from "./petri-chat.js";
import { modelKey } from "./petri-engine-guard.js";
import { Registry, createHeadlessHost } from "./petri-commands.js";
import { readValues } from "./petri-schema-form.js";
import { applyGate, summarize } from "./petri-problems.js";
import { loadEngine } from "./petri-wasm.js";

const gz = await Deno.readFile(new URL("./vendor/pflow-native-wasm/pflow_native_wasm_bg.wasm.gz", import.meta.url));
await loadEngine({ bytes: new Uint8Array(await new Response(new Blob([gz as BufferSource]).stream().pipeThrough(new DecompressionStream("gzip"))).arrayBuffer()) });

const catalog = JSON.parse(await Deno.readTextFile(new URL("./goals.json", import.meta.url)));
const goalManifest = JSON.parse(await Deno.readTextFile(new URL("./llm-goal-tools.json", import.meta.url)));
const fullManifest = JSON.parse(await Deno.readTextFile(new URL("./llm-tools.json", import.meta.url)));

/** An SIR net with a sink (recovered) and a rate on each transition: nothing gating, so the recommender says ODE for a net this small. Word ids, so the router can name them. */
function sir() {
    return {
        places: {
            susceptible: { initial: [9], capacity: [0], x: 0, y: 0 }, infected: { initial: [1], capacity: [0], x: 100, y: 0 }, recovered: { initial: [0], capacity: [0], x: 200, y: 0 },
        },
        transitions: { infect: { x: 50, y: 0, rate: 0.1 }, recover: { x: 150, y: 0, rate: 0.05 } },
        arcs: [
            { source: "susceptible", target: "infect", weight: [1] }, { source: "infected", target: "infect", weight: [1] }, { source: "infect", target: "infected", weight: [2] },
            { source: "infected", target: "recover", weight: [1] }, { source: "recover", target: "recovered", weight: [1] },
        ],
    };
}

function session(net: any = sir(), o: any = {}) {
    const live: any = new Registry(createHeadlessHost(net));
    const post = async () => { throw new Error("no model in these tests"); };
    const chat: any = new ChatSession({ live, manifest: goalManifest, allManifest: fullManifest, goals: catalog, post, mode: "analyse", ...o });
    return { chat, live };
}
const runGoal = async (chat: any, goal_id: string, inputs: any, userText = "") => {
    const entry = await chat.runCall({ name: "run_goal", args: { goal_id, inputs: JSON.stringify(inputs) } }, 0, { userText });
    if (!entry.ok) throw new Error(entry.error);
    return entry.result;
};

// ---- what a message does ----

const agent = askState({ enabled: true, chat: true, signed_in: true, remaining_today: 5, toolsets: ["goals"] });
const signedOut = askState({ enabled: true, chat: true, signed_in: false });

Deno.test("emptyCanvas: no places and no transitions", () => {
    assert(emptyCanvas({ places: {}, transitions: {}, arcs: [] }));
    assert(emptyCanvas(undefined));
    assertFalse(emptyCanvas({ places: { A: {} }, transitions: {} }));
    assertFalse(emptyCanvas({ places: {}, transitions: { t: {} } }));
});

Deno.test("routeCards: the words name a place: the card proposes it as an assumption and fills the form with it; what is missing is the form", () => {
    const model = createHeadlessHost(sir()).getModel();
    const cards = routeCards(catalog, model, "which knob matters for recovered people?");
    const knob = cards.find((c) => c.goal.id === "knob")!;
    assertEquals(knob.inputs, { observable: "recovered" });
    assertEquals(knob.assumed.map((a: any) => a.text), ["the outcome to watch = recovered (taken from your words)"]);
    assert(knob.ready, "the observable is optional, so nothing is missing");
    // the inferred value is in the form as its default, so the select shows it and the person can change it
    assertEquals(knob.form.fields.map((f: any) => [f.name, f.default]), [["observable", "recovered"]]);

    const one = goalCard(catalog.goals.find((g: any) => g.id === "one_more"), model, "");
    assertFalse(one.ready, "one_more needs a place");
    assertEquals(one.missing.map((i: any) => i.name), ["place"]);
    assertEquals(one.form.fields.map((f: any) => f.name), ["place"]);

    // a goal with defaults only needs no form
    const risk = goalCard(catalog.goals.find((g: any) => g.id === "risk"), model);
    assert(risk.ready);
    assertEquals(risk.form.fields, []);
    // best_setting: the transition is required, the max rate has a default and is left out of the form
    const best = goalCard(catalog.goals.find((g: any) => g.id === "best_setting"), model);
    assertEquals(best.form.fields.map((f: any) => f.name), ["transition"]);
});

Deno.test("cardForm: a goal with no form keeps its reason", () => {
    const unavailable = catalog.goals.find((g: any) => g.available === false);
    const c = goalCard(unavailable, createHeadlessHost(sir()).getModel());
    assert(c.form.noForm, "data_match has no form and says why");
    assertEquals(cardForm({ form: { fields: [], noForm: "x" }, missing: [], inputs: {} }).noForm, "x");
});

Deno.test("availableGoals: the cards the empty state offers are the goals that can run here; best_play only for a net that is a game", async () => {
    const ids = availableGoals(catalog).map((g: any) => g.id);
    assert(ids.includes("risk") && ids.includes("stuck"));
    assertFalse(ids.includes("data_match"));
    const sirModel = createHeadlessHost(sir()).getModel();
    assertFalse(availableGoals(catalog, sirModel).some((g: any) => g.id === "best_play"), "not a game: no best play");
    assert(availableGoals(catalog, sirModel).some((g: any) => g.id === "risk"));
    const ttt = JSON.parse(await Deno.readTextFile(new URL("../parity/native/fixtures/game-tic-tac-toe.jsonld", import.meta.url)).catch(() => "null"));
    if (ttt) assert(availableGoals(catalog, createHeadlessHost(ttt).getModel()).some((g: any) => g.id === "best_play"), "a game: best play");
    // the router leaves it out too ("which move is best" on an SIR net)
    assertFalse(routeCards(catalog, sirModel, "which move wins with best play?").some((c) => c.goal.id === "best_play"));
});

// ---- a result as a card ----

Deno.test("cardModel: who said what; 'I answered' and Not that only for a goal the model chose; the engine override and the stray number are chips", async () => {
    const { chat } = session();
    const result = await runGoal(chat, "knob", { observable: "recovered" });
    const asModel = { ...result, pickedBy: "assistant", answer: { by: "assistant", text: "The infection rate matters most.", stray: ["42"] } };
    const m = cardModel(asModel, { catalog, latest: true });
    assertEquals(m.answered, "I answered: “Which setting matters most?”".replace("Which setting matters most?", result.goal.question));
    assert(m.notThat);
    assertEquals(m.answer, { by: "assistant", text: "The infection rate matters most." });
    assert(m.chips.some((c: any) => c.kind === "stray" && c.text === "a number in this reply is not in the results" && c.title.includes("42")));
    // ChatSession's own warning about the same numbers is not a second chip
    const withWarning = cardModel({ ...asModel, warnings: ["The assistant's text has a number that is in none of the results: 42.", "another"] }, { catalog });
    assertEquals(withWarning.chips.map((c: any) => [c.kind, c.text]), [["warn", "another"], ["stray", "a number in this reply is not in the results"]]);
    assertEquals(m.followUps.map((f: any) => f.id), result.followUps.slice(0, 3));
    assert(m.followUps.every((f: any) => f.question.length > 3));
    assertEquals(m.engine?.name, result.record.engine?.name);
    assert(m.caveat.length > 0 && m.answerShape.length > 0, "the caveat and the shape come from the catalogue, not the model");

    // the person ran this card themselves: it is titled by its question and nobody "answered"
    const mine = cardModel({ ...result, pickedBy: "you" }, { catalog, latest: true });
    assertEquals([mine.answered, mine.notThat, mine.answer], ["", false, null]);
    // not the latest turn's: Not that is gone
    assertFalse(cardModel(asModel, { catalog, latest: false }).notThat);
    // no answer, no stray
    assertEquals(cardModel({ ...result, answer: null }, { catalog }).chips.filter((c: any) => c.kind === "stray"), []);

    // an engine override is a chip with the engine's own warning
    const overridden = { ...result, record: { ...result.record, engine: { ...result.record.engine, overridden: true, warning: "ODE on a net with capacity on I; the engine recommends SSA" } }, warnings: ["ODE on a net with capacity on I; the engine recommends SSA"] };
    const o = cardModel(overridden, { catalog });
    assertEquals(o.chips.map((c: any) => c.kind), ["override", "warn"]);
    assert(o.chips[0].title.includes("recommends SSA"));
});

Deno.test("cardModel: the assumptions are the result's, tagged by whose they are, each with the control that changes it", async () => {
    const { chat } = session();
    const result = await runGoal(chat, "knob", {}, "which knob matters for recovered people?");
    const m = cardModel({ ...result, pickedBy: "assistant" }, { catalog });
    const inferred = m.assumed.find((a: any) => a.how === "inferred")!;
    assertEquals([inferred.by, inferred.text], ["engine", "I took the outcome to watch to be recovered."]);
    assertEquals(inferred.change, { kind: "select", input: "observable", options: ["susceptible", "infected", "recovered"], value: "recovered", optional: false });

    // the model's pick on "you decide" is the assistant's, and not the person's to change here
    const decided = cardModel({ ...result, assumed: [{ key: "decided", how: "decided", question: "Which place?", value: "I", text: "You left “Which place?” to me; I took I." }] }, { catalog }).assumed[0];
    assertEquals([decided.by, decided.change], ["assistant", null]);
});

Deno.test("changeControl: a select for a place or a transition, a number box for a number, none for a marking, an edit or a plan's own value", () => {
    assertEquals(changeControl({ how: "inferred", value: "R", change: { input: "observable", kind: "place", options: ["S", "R"] } }), { kind: "select", input: "observable", options: ["S", "R"], value: "R", optional: false });
    assertEquals(changeControl({ how: "unnamed", change: { input: "observable", kind: "place", options: ["S", "R"] } })?.optional, true);
    assertEquals(changeControl({ how: "default", value: 2, change: { input: "max_rate", kind: "number", options: null, default: 2, arg: "to" } }), { kind: "number", input: "max_rate", value: 2 });
    assertEquals(changeControl({ how: "default", change: { input: "max_rate", kind: "number", default: 3 } })?.value, 3);
    assertEquals(changeControl({ how: "inferred", change: { input: "to", kind: "marking" } }), null);
    assertEquals(changeControl({ how: "plan", text: "t_end = 50 from sim.recommend" }), null);
    assertEquals(changeControl({ how: "decided", text: "x" }), null);
    assertEquals(changeControl(undefined), null);
});

Deno.test("isStaleResult: the revision against the net now; a pending result against the sandbox; no key says nothing", () => {
    const r = { record: { net: { revision: "10:abc" } } };
    assertFalse(isStaleResult(r, { liveKey: "10:abc", sandboxKey: "zz" }));
    assert(isStaleResult(r, { liveKey: "11:abd", sandboxKey: "10:abc" }));
    // made on a pending change: the sandbox is the net it ran on
    assertFalse(isStaleResult({ ...r, onPending: true }, { liveKey: "other", sandboxKey: "10:abc" }));
    assert(isStaleResult({ ...r, onPending: true }, { liveKey: "10:abc", sandboxKey: "other" }));
    // the palette's results carry no key (revision 0): never stale
    assertFalse(isStaleResult({ record: { net: { revision: 0 } } }, { liveKey: "10:abc" }));
    assertFalse(isStaleResult({ record: {} }, { liveKey: "10:abc" }));
    assertFalse(isStaleResult(r, {}));
});

Deno.test("isStaleResult: a real result is fresh on the net it ran on and stale after an edit", async () => {
    const { chat, live } = session();
    const result = await runGoal(chat, "average", {});
    const key = () => netKey(live.host.getModel());
    assertFalse(isStaleResult(result, { liveKey: key() }), "the key the pane computes is the key the result carries");
    const edited = structuredClone(live.host.getModel());
    edited.transitions.infect.rate = 0.5;
    live.host.commit(edited, "edit");
    assert(isStaleResult(result, { liveKey: key() }));
});

Deno.test("isStaleResult: moving a node, or the layout a described net gets on Apply, does not make a result stale; a rate, a token, a capacity or an arc does", async () => {
    const { chat, live } = session();
    const result = await runGoal(chat, "average", {});
    const change = (edit: (m: any) => void) => {
        const m = structuredClone(live.host.getModel());
        edit(m);
        live.host.commit(m, "edit");
        return isStaleResult(result, { liveKey: netKey(live.host.getModel()) });
    };
    assertFalse(change((m) => { m.places.susceptible.x += 30; m.places.susceptible.y -= 12; m.transitions.infect.x += 5; }), "a drag");
    assertFalse(change((m) => { for (const p of Object.values(m.places) as any[]) { p.x = p.x * 2 + 1; p.offset = 3; } for (const t of Object.values(m.transitions) as any[]) t.y = 400; }), "a layout");
    assert(change((m) => { m.places.infected.initial = [5]; }), "a marking is an edit");
    live.host.commit(structuredClone(chat.model()), "back"); // (the net the result ran on again: not stale)
    assertFalse(isStaleResult(result, { liveKey: netKey(live.host.getModel()) }));
    assert(change((m) => { m.places.infected.capacity = [4]; }), "a capacity is an edit");
    live.host.commit(structuredClone(chat.model()), "back");
    assert(change((m) => { m.arcs.pop(); }), "an arc is an edit");
});

Deno.test("netRevision: the same key for a net and the same net laid out elsewhere; a different one for any change an engine can see; modelKey (the guard's cache) still sees the layout", () => {
    const net = sir();
    const moved = structuredClone(net) as any;
    for (const p of Object.values(moved.places) as any[]) { p.x += 17; p.y += 3; }
    moved.transitions.infect.x = 999;
    assertEquals(netRevision(moved), netRevision(net));
    assert(netRevision(net).includes(":"));
    for (const edit of [(m: any) => { m.transitions.recover.rate = 0.07; }, (m: any) => { m.places.recovered.initial = [1]; }, (m: any) => { m.arcs[0].weight = [2]; }, (m: any) => { delete m.transitions.recover; }]) {
        const m = structuredClone(net) as any;
        edit(m);
        assert(netRevision(m) !== netRevision(net));
    }
    assert(modelKey(moved) !== modelKey(net), "the guard's cache key is not layout-free: it was not changed");
    assertEquals(typeof netRevision({}), "string", "a net with nothing in it does not throw");
});

// ---- Change ----

Deno.test("patchForChange: the plan's own references say which call argument takes the input; a rerun with the patch gives the person's value", async () => {
    const { chat } = session();
    const goal = catalog.goals.find((g: any) => g.id === "knob");
    const result = await runGoal(chat, "knob", { observable: "infected" });
    const patch = patchForChange(result, goal, { input: "observable", kind: "place" }, "recovered")!;
    assertEquals(patch.length, result.record.calls.length);
    const at = result.record.calls.findIndex((c: any) => c.command.startsWith("analysis.diagnose"));
    assertEquals(patch[at], { observable: "recovered" });
    assertEquals(patch.filter((p: any, i: number) => i !== at), patch.map(() => undefined).slice(1), "sim.recommend takes nothing from the input");

    const again = await chat.rerunResult(result, { args: patch });
    assertEquals(again.record.calls[at].args.observable, "recovered");
    assertEquals(result.record.calls[at].args.observable, "infected", "the first result is not touched");
    // the same patch works on a rerun's result, whose steps no longer carry the plan's indices
    const third = patchForChange(again, goal, { input: "observable", kind: "place" }, "susceptible")!;
    assertEquals(third[at], { observable: "susceptible" });
    assertEquals((await chat.rerunResult(again, { args: third })).record.calls[at].args.observable, "susceptible");
});

Deno.test("patchForChange: a number goes in as a number, scaled where the plan scales it; the nested scenario list is not reachable (null)", async () => {
    const { chat } = session();
    const goal = catalog.goals.find((g: any) => g.id === "best_setting");
    const result = await runGoal(chat, "best_setting", { transition: "infect", max_rate: 2 });
    const patch = patchForChange(result, goal, { input: "max_rate", kind: "number" }, "3");
    if (result.record.calls.some((c: any) => c.command === "opt.rate_scan")) {
        const at = result.record.calls.findIndex((c: any) => c.command === "opt.rate_scan");
        assertEquals(patch![at], { to: 3 }, "'3' is read as the number 3");
    } else {
        // on the SSA branch the max rate is inside each scenario's rates: no top-level argument takes it
        assertEquals(patch, null);
    }
    // a transition input reaches opt.rate_scan's transition (ODE branch) and nothing at the top level of sim.compare
    await assertRejects(async () => patchForChange(result, goal, { input: "max_rate", kind: "number" }, "lots"), Error, "not a number");
    // a model the plan has no reference for
    assertEquals(patchForChange(result, goal, { input: "nonesuch", kind: "place" }, "R"), null);
    assertEquals(patchForChange({ record: { calls: [] } }, goal, { input: "x" }, 1), null);
});

Deno.test("patchForChange: a blank value (the optional input's '(the command picks)' option) takes the argument out; it is never an empty string for the command to refuse", async () => {
    const { chat } = session();
    const goal = catalog.goals.find((g: any) => g.id === "knob");
    const result = await runGoal(chat, "knob", { observable: "infected" });
    const patch = patchForChange(result, goal, { input: "observable", kind: "place" }, "")!;
    const at = result.record.calls.findIndex((c: any) => c.command.startsWith("analysis.diagnose"));
    assert("observable" in patch[at]! && patch[at]!.observable === undefined, JSON.stringify(patch));
    // ... a rerun with it runs, with the key gone from the call; the empty string itself is what the command refuses
    const ran = await chat.rerunResult(result, { args: patch });
    assertFalse("observable" in ran.record.calls[at].args);
    await assertRejects(() => chat.rerunResult(result, { args: patch.map((p: any) => (p ? { observable: "" } : p)) }), Error, "is not a place or transition");
    // a blank number is not "not a number": it is no number
    assertEquals((patchForChange({ record: { calls: [{ command: "sim.x", args: { a: 1 } }] } }, { plan: [{ command: "sim.x", args: { a: "$input.m" } }] }, { input: "m", kind: "number" }, "")![0] as any)?.a, undefined);
    // withChange says so, and the inputs lose the key
    const again = withChange({ inputs: { observable: "infected" }, assumed: [{ key: "observable", how: "unnamed", label: "outcome", text: "x" }] }, { key: "observable", how: "unnamed", label: "outcome", change: { input: "observable" } }, "");
    assertFalse("observable" in again.inputs);
    assertEquals(again.assumed[0].text, "outcome: left to the command (changed by you)");
});

Deno.test("patchForChange: a scaled reference ($input.max_rate*0.5) multiplies", () => {
    const goal = { plan: [{ command: "sim.x", args: { a: "$input.m*0.5", b: "$input.m", c: "$input.other", d: 5 } }] };
    const result = { record: { calls: [{ command: "sim.x", args: { a: 1, b: 2, c: "Z", d: 5 } }] } };
    assertEquals(patchForChange(result, goal, { input: "m", kind: "number" }, 10), [{ a: 5, b: 10 }]);
});

Deno.test("withChange: the new result's row and inputs say the person's value; the 'Settings edited' note is dropped from the card (the record keeps it)", async () => {
    const { chat } = session();
    const goal = catalog.goals.find((g: any) => g.id === "knob");
    const result = await runGoal(chat, "knob", {}, "which knob matters for recovered people?");
    const row = result.assumed.find((a: any) => a.how === "inferred");
    const patch = patchForChange(result, goal, row.change, "susceptible")!;
    const again = withChange(await chat.rerunResult(result, { args: patch }), row, "susceptible");
    assertEquals(again.inputs.observable, "susceptible");
    const mine = again.assumed.find((a: any) => a.how === "edited");
    assertEquals(mine.text, "the outcome to watch = susceptible (changed by you)");
    assertFalse(again.assumed.some((a: any) => a.key === "settings"), "no second line saying the same");
    assert(again.record.assumed.some((a: any) => a.key === "settings" && /observable recovered → susceptible/.test(a.text)), "the record still says the settings were edited");
    assertEquals(cardModel(again, { catalog }).assumed.find((a: any) => a.how === "edited").change?.kind, "select", "and it can be changed again");
});

// ---- Rerun ----

Deno.test("sameEvidence: a seeded rerun has the same artifacts by digest; another seed does not", async () => {
    const { chat } = session();
    const result = await runGoal(chat, "risk", {});
    const again = await chat.rerunResult(result);
    assert(result.artifacts.length > 0);
    assertEquals((await digestsOf(result)).length, result.artifacts.length);
    assert(await sameEvidence(result, again), "same calls, same seed: the same bytes");
    const ssa = result.record.calls.findIndex((c: any) => c.command === "sim.ssa");
    const other = await chat.rerunResult(result, { args: { [ssa]: { seed: 99 } } });
    assertFalse(await sameEvidence(result, other));
    assertFalse(await sameEvidence(result, { artifacts: [] }));
});

// ---- Edit settings ----

Deno.test("editSettings: a form per call that has arguments, prefilled from the call; patchFromEdit is what changed", async () => {
    const { chat, live } = session();
    const result = await runGoal(chat, "risk", {});
    const forms = editSettings(result.record, (id: string) => live.describe(id));
    const ssa = forms.find((f) => f.command === "sim.ssa")!;
    assert(ssa, "sim.ssa has arguments");
    assertFalse(forms.some((f) => f.command === "sim.recommend"), "a call with nothing to set has no form");
    const runs = ssa.model.fields.find((f: any) => f.name === "runs");
    assertEquals(runs.default, 20, "prefilled with what it ran with");

    // the form read back unchanged: nothing to patch
    const raw: any = {};
    for (const f of ssa.model.fields) if (f.default !== undefined) raw[f.name] = typeof f.default === "string" ? f.default : JSON.stringify(f.default);
    const values = readValues(ssa.model, raw);
    assertEquals(values.errors, []);
    assertEquals(patchFromEdit(ssa.recorded, ssa.model, values.args), null);
    // runs 20 -> 40, seed blanked
    raw.runs = "40";
    raw.seed = "";
    const edited = readValues(ssa.model, raw);
    assertEquals(patchFromEdit(ssa.recorded, ssa.model, edited.args), { runs: 40, seed: undefined });
    const at = result.record.calls.findIndex((c: any) => c.command === "sim.ssa");
    const again = await chat.rerunResult(result, { args: { [at]: { runs: 40, seed: undefined } } });
    assertEquals(again.record.calls[at].args.runs, 40);
    assertFalse("seed" in again.record.calls[at].args);

    // a command the registry does not know says so
    const odd = editSettings({ calls: [{ command: "nonesuch.cmd", args: { a: 1 } }] }, (id: string) => live.describe(id));
    assertEquals(odd[0].model.noForm, "this command is not known here");
});

// ---- Describe's notes, assumptions and rates ----

Deno.test("gateOf: the view's own gate first, in any of its shapes; else the check on the sandbox; the person still decides", async () => {
    const chat: any = { model: () => ({ marker: 1 }), sandbox: { id: "sandbox" } };
    const bad = summarize({ report: { errors: [{ path: "arcs[0]", message: "points nowhere" }], warnings: [] } });
    const P: any = { checkModel: async (_m: any, o: any) => { assertEquals(o.registry, chat.sandbox); return bad; }, applyGate };
    // no hook: petri-problems.js checks the sandbox
    const plain = await gateOf({}, chat, P);
    assertEquals([plain.warn, plain.summary.errors], [true, 1]);
    assert(plain.message.includes("1 error"));
    // a hook answering a summary
    assertEquals((await gateOf({ _problemsGate: async (m: any) => { assertEquals(m, { marker: 1 }); return bad; } }, chat, P)).warn, true);
    // a hook answering the gate alone
    const only = await gateOf({ _problemsGate: () => ({ warn: false, message: "" }) }, chat, { ...P, checkModel: async () => { throw new Error("not asked"); } });
    assertEquals([only.warn, only.summary], [false, null]);
    // a hook answering both
    const both = await gateOf({ _problemsGate: () => ({ summary: bad, gate: { warn: true, message: "look first" } }) }, chat, P);
    assertEquals([both.warn, both.message, both.summary.errors], [true, "look first", 1]);
    // a hook that throws falls back to the check
    assertEquals((await gateOf({ _problemsGate: () => { throw new Error("boom"); } }, chat, P)).warn, true);
    // a clean net does not warn
    const clean = await gateOf({}, chat, { ...P, checkModel: async () => summarize({ report: { errors: [], warnings: [] } }) });
    assertEquals([clean.warn, clean.message], [false, ""]);
});

// ---- the Tools section ----

Deno.test("toolsInfo: the goal toolset's count and the note that points at Tools; the old surface's; signed out; explain", () => {
    const goals = toolsInfo({ toolset: "goals", tools: goalManifest.tools, manifest: goalManifest, runs: 0, state: "agent", shortcut: "⌘K" });
    assertEquals(goals.count, `${goalManifest.tools.length} available, none run yet`);
    assert(goals.note.includes(`The other ${goalManifest.command_index.length} commands`) && goals.note.includes("Tools (⌘K)"), goals.note);
    assert(goals.showRuns);
    assertEquals(toolsInfo({ toolset: "goals", tools: goalManifest.tools, manifest: goalManifest, runs: 3, state: "agent" }).count, `${goalManifest.tools.length} available, 3 run`);

    const all = toolsInfo({ toolset: "all", tools: fullManifest.tools, manifest: fullManifest, runs: 0, state: "agent" });
    assertEquals([all.count, all.note], [`${fullManifest.tools.length} available, none run yet`, ""]);

    const out = toolsInfo({ toolset: "all", tools: fullManifest.tools, manifest: fullManifest, runs: 0, state: "signed-out" });
    assertEquals([out.count, out.note, out.showRuns], [`${fullManifest.tools.length} after sign-in`, "Sign in and the assistant can use these on your net.", false]);
    // a signed-out visitor who ran a card has runs to show
    assert(toolsInfo({ toolset: "goals", tools: goalManifest.tools, manifest: goalManifest, runs: 1, state: "signed-out" }).showRuns);

    const explain = toolsInfo({ toolset: "all", tools: fullManifest.tools.slice(0, 100), manifest: fullManifest, runs: 0, state: "agent", mode: "explain" });
    assert(explain.note.startsWith("Explain mode does not edit"), explain.note);
});

Deno.test("announcement", async () => {
    const { chat } = session();
    const result = await runGoal(chat, "risk", {});
    const a = announcement({ ...result, warnings: ["ran ODE although sim.recommend says SSA"] });
    assert(a.startsWith(`Result: ${result.goal.question}.`) && a.includes("Engine: SSA.") && a.includes("Warning: ran ODE"), a);
    assertEquals(announcement({ title: "Run ODE" }), "Result: Run ODE.");
});

Deno.test("a result's Go acts on the live net with the result's own artifact, whatever the live registry holds under that id", async () => {
    const { evidenceRegistry } = await import("./petri-results-pane.js");
    const live: any = new Registry(createHeadlessHost(sir()));
    const art = { id: "a1", title: "Counterexample", data: { kind: "trace", steps: [{ marking: { susceptible: [9], infected: [1], recovered: [0] } }, { transition: "recover", marking: { susceptible: [9], infected: [0], recovered: [1] } }] } };
    const go = () => evidenceRegistry(live, art).execute("sim.goto", { id: "a1", step: 1 });
    assertEquals((await go()).fired, "recover");
    assertEquals([live.host.getModel().places.infected.initial, live.host.getModel().places.recovered.initial], [[0], [1]]);
    assertEquals(live.artifacts(), [], "nothing is added to the live registry");
    await live.execute("analysis.incidence", {}); // the live registry's own a1 is a matrix
    assertEquals(live.artifact("a1").data.kind, "matrix");
    assertEquals((await go()).fired, "recover");
});
