// The IDE shell's core (petri-shell.js, petri-shell-views.js): the registry, what an event opens, the layout, the
// command filter and the flag; plus a static check that the shell's modules stay clean for a strict CSP.
import { assert, assertEquals, assertFalse } from "https://deno.land/std@0.224.0/assert/mod.ts";
import {
    LEVELS, MAX_NET_BYTES, MAX_NOTE, parseTarget, Shell as ShellJs, ViewRegistry, closePanel, emptyLayout as emptyLayoutJs, filterCommands, linkCommands, matchScore, movePanel, openPanel,
    planOpen as planOpenJs, resizeDock, sanitizeLayout, shellEnabled,
} from "./petri-shell.js";
import { BUILTIN_VIEWS, registerBuiltins } from "./petri-shell-views.js";

const noop = () => {};
const planOpen: any = planOpenJs;
const emptyLayout: any = emptyLayoutJs;
const Shell: any = ShellJs;
const fresh = () => registerBuiltins(new ViewRegistry());
const net = { "@type": "PetriNet", places: { p: { initial: [1] } }, transitions: { t: {} }, arcs: [] };

Deno.test("registry: validates declarations", () => {
    const r = new ViewRegistry();
    for (const bad of [null, { type: "Bad", kind: "panel", dock: "left", render: noop }, { type: "x", kind: "tab", render: noop },
        { type: "x", kind: "panel", dock: "top", render: noop }, { type: "x", kind: "modal" }]) {
        let threw = false;
        try { r.register(bad as any); } catch { threw = true; }
        assert(threw, JSON.stringify(bad));
    }
    r.register({ type: "ok", kind: "modal", render: noop });
    assert(r.has("ok"));
});

Deno.test("registry: every built-in view is a valid entry, and the tab-push view names are all there", () => {
    const r = fresh();
    assertEquals(BUILTIN_VIEWS.length, r.types().length);
    for (const name of ["canvas", "plot", "reachability", "invariants", "categorical", "notation"]) assert(r.has(name), name);
    assertEquals(r.get("categorical")!.kind, "modal");
    assertEquals(r.get("plot")!.dock, "bottom");
    assertEquals(r.get("notation")!.dock, "center");
});

Deno.test("registry: a later registration replaces (the notation panel overrides the stand-in)", () => {
    const r = fresh();
    r.register({ type: "notation", kind: "panel", dock: "center", title: "pflow notation", render: noop });
    assertEquals(r.get("notation")!.title, "pflow notation");
});

Deno.test("planOpen: refuses what is malformed, bounds what is big", () => {
    const r = fresh();
    assertFalse(planOpen(r, null).ok);
    assertFalse(planOpen(r, { view: "Plot" }).ok);
    assertFalse(planOpen(r, { view: "plot", params: [] }).ok);
    // a stored net travels as its bytes plus the cid naming them (finding 1: this used to be refused)
    assert(planOpen(r, { view: "plot", net, cid: "zbafytestcid" }).ok);
    assertFalse(planOpen(r, { view: "plot", net, cid: 5 }).ok);
    assertFalse(planOpen(r, { view: "plot", net: { big: "x".repeat(MAX_NET_BYTES) } }).ok);
    const ok = planOpen(r, { view: "plot", note: "n".repeat(MAX_NOTE + 50) });
    assert(ok.ok);
    assertEquals(ok.plan.payload.note.length, MAX_NOTE);
});

Deno.test("planOpen: an unregistered view degrades to the result modal, with its note", () => {
    const r = fresh();
    const p = planOpen(r, { view: "flamegraph", note: "hot path: txn3", params: { depth: 4 } });
    assert(p.ok);
    assertEquals(p.plan.type, "result");
    assertEquals(p.plan.kind, "modal");
    assert(p.plan.fallback);
    assertEquals(p.plan.payload.title, "flamegraph");
    assertEquals(p.plan.payload.text, "hot path: txn3");
});

Deno.test("planOpen: auto means the event asked for a result", () => {
    const r = fresh();
    assertFalse(planOpen(r, { view: "plot" }).plan.payload.auto);
    assert(planOpen(r, { view: "plot", request_id: "r1" }).plan.payload.auto);
    assert(planOpen(r, { view: "plot", params: { t_end: 5 } }).plan.payload.auto);
    assert(planOpen(r, { view: "plot", net }).plan.payload.auto);
});

Deno.test("Shell: a panel opens in its declared dock, a singleton is reused, a modal replaces a modal", () => {
    const s = new Shell({ registry: fresh() });
    const seen: any[] = [];
    s.subscribe((e: any) => seen.push(e));
    const a = s.open({ view: "plot" });
    assert(a.ok);
    assertEquals(a.dock, "bottom");
    assertEquals(s.layout.docks.bottom.map((p: any) => p.id), ["plot"]);
    s.open({ view: "plot", params: { t_end: 3 } });
    assertEquals(s.layout.docks.bottom.length, 1);
    assertFalse(s.open({ view: "categorical", cid: "zb2rhabcdefgh" }).ok);   // a math view at the model level
    s.setLevel("math");
    s.open({ view: "invariants" });
    assertEquals(s.layout.active.bottom, "invariants");
    assert(s.open({ view: "categorical", cid: "zb2rhabcdefgh" }).ok);
    s.open({ view: "settings" });
    assertEquals(s.modal!.id, "settings");
    assert(seen.some((e) => e.kind === "close" && e.modal && e.replaced));
});

Deno.test("Shell: canvas is pinned: it reveals, never lands in a dock", () => {
    const s = new Shell({ registry: fresh() });
    s.open({ view: "notation" });
    assertEquals(s.layout.active.center, "notation");
    const r = s.open({ view: "canvas", net });
    assert(r.ok);
    assertEquals(s.layout.active.center, null);
    assertEquals(s.layout.docks.center.map((p: any) => p.id), ["notation"]);
    assertEquals(s.layout.phone, "canvas");
});

Deno.test("Shell: stop closes what a push opened, and keeps what the person opened", () => {
    const s = new Shell({ registry: fresh() });
    s.open({ view: "outline" });                         // by hand
    s.open({ view: "plot", request_id: "r1" });          // pushed
    s.open({ view: "settings" });                        // a modal by hand
    assert(s.stop() >= 1);
    assertEquals(s.modal, null);
    assertFalse(s.layout.docks.bottom.some((p: any) => p.id === "plot"));
    assert(s.layout.docks.left.some((p: any) => p.id === "outline"));
});

Deno.test("Shell: a pushed net is never in the persisted layout or the state() report", () => {
    const s = new Shell({ registry: fresh() });
    const secret = { "@type": "PetriNet", places: { SECRET_PLACE_NAME: {} }, transitions: {}, arcs: [] };
    s.open({ view: "plot", net: secret, note: "SECRET_NOTE" });
    assertFalse(s.persist().includes("SECRET"));
    assertFalse(JSON.stringify(s.state()).includes("SECRET"));
    assertEquals(s.state().panels[0].id, "plot");
});

Deno.test("layout: sanitize drops unknown types, docks, duplicates and absurd sizes; clamps", () => {
    const r = fresh();
    const L = sanitizeLayout({
        v: 1,
        docks: { left: [{ id: "outline", type: "outline" }, { id: "outline", type: "outline" }, { id: "evil", type: "nope" }, { id: "m", type: "settings" }, "x"], top: [{ id: "plot", type: "plot" }], bottom: [{ id: "plot", type: "plot" }] },
        active: { left: "ghost", bottom: "plot" }, sizes: { left: 99999, right: -5, bottom: "wide" }, phone: "nonsense",
    }, r);
    assertEquals(L.docks.left.map((p: any) => p.id), ["outline"]);   // a modal type is not a panel
    assertEquals(L.docks.bottom.map((p: any) => p.id), ["plot"]);
    assertEquals(L.active.left, "outline");
    assertEquals(L.sizes.left, 560);
    assertEquals(L.sizes.right, 220);
    assertEquals(L.sizes.bottom, 280);
    assertEquals(L.phone, "canvas");
    assertEquals(sanitizeLayout("garbage", r), emptyLayout());
    assertEquals(sanitizeLayout({ v: 2 }, r), emptyLayout());
});

Deno.test("layout: open, move, close, resize", () => {
    let L: any = emptyLayout();
    L = openPanel(L, { id: "plot", type: "plot", dock: "bottom" });
    L = openPanel(L, { id: "outline", type: "outline", dock: "left" });
    L = movePanel(L, "plot", "right");
    assertEquals(L.docks.right.map((p: any) => p.id), ["plot"]);
    assertEquals(L.docks.bottom.length, 0);
    assertEquals(L.active.bottom, null);
    assertEquals(L.phone, "plot");
    L = closePanel(L, "plot");
    assertEquals(L.phone, "canvas");
    assertEquals(resizeDock(L, "left", 5).sizes.left, 160);
    assertEquals(resizeDock(L, "nope", 5), L);
});

Deno.test("palette: filter ranks prefix, then substring, then subsequence", () => {
    assertEquals(matchScore("", "Anything"), 0);
    assert(matchScore("sim", "Simulation") > matchScore("sim", "Open Simulation"));
    assert(matchScore("sim", "Open Simulation") > matchScore("osn", "Open Simulation"));
    assertEquals(matchScore("zzz", "Open Plot"), -1);
    const s = new Shell({ registry: fresh() });
    s.open({ view: "plot" });
    const cmds = s.commands();
    assert(cmds.some((c: any) => c.id === "view.open.invariants"));
    assert(cmds.some((c: any) => c.id === "view.move.plot.right"));
    assert(cmds.some((c: any) => c.id === "view.reset"));
    assertEquals(filterCommands(cmds, "invari")[0].id, "view.open.invariants");
});

Deno.test("flag: on by default; ?shell=0 opts out and remembers, ?shell=1 opts back in", () => {
    const mem = new Map<string, string>();
    const store = { getItem: (k: string) => mem.get(k) ?? null, setItem: (k: string, v: string) => void mem.set(k, v), removeItem: (k: string) => void mem.delete(k) };
    assert(shellEnabled("", store), "a first visit opens the IDE");
    assertFalse(shellEnabled("?shell=0", store));
    assertFalse(shellEnabled("", store), "the opt-out is remembered");
    assert(shellEnabled("?shell=1", store));
    assert(shellEnabled("", store), "and so is the opt back in");
    assert(shellEnabled("", null));               // no storage: the default, this visit
    assertFalse(shellEnabled("?shell=0", null));  // no storage: the query alone decides
    assert(shellEnabled("?shell=1", null));
    mem.set("pflow_shell", "1");                   // a browser that opted in under the old flag stays in
    assert(shellEnabled("", store));
});

Deno.test("strict CSP: the shell's modules use no inline handler, inline style, eval or document.write", async () => {
    for (const f of ["petri-shell.js", "petri-shell-views.js", "petri-shell-ui.js", "petri-shell-boot.js", "petri-shell-notation.js", "petri-shell-guide.js"]) {
        const src = await Deno.readTextFile(new URL(`./${f}`, import.meta.url));
        const code = src.replace(/\/\*[\s\S]*?\*\//g, "").split("\n").filter((l) => !l.trim().startsWith("//")).join("\n");
        for (const [re, why] of [
            [/\son[a-z]+\s*=\s*["'`\\]/i, "an inline event handler attribute"],
            [/\bstyle\s*=\s*["'`\\]/i, "an inline style attribute"],
            [/setAttribute\(\s*['"]style['"]/, "setAttribute('style')"],
            [/\beval\s*\(|new\s+Function\s*\(|\bdocument\.write\s*\(/, "eval / new Function / document.write"],
            [/javascript:/i, "a javascript: URL"],
        ] as [RegExp, string][]) assertFalse(re.test(code), `${f}: ${why}`);
    }
    const css = await Deno.readTextFile(new URL("./petri-shell.css", import.meta.url));
    assertFalse(/#[0-9a-fA-F]{3,8}\b/.test(css.replace(/\/\*[\s\S]*?\*\//g, "")), "petri-shell.css: colours come from tokens");
});

Deno.test("levels: a view above the level is refused with what it needs; stepping down allows it; stepping up closes it", () => {
    const s = new Shell({ registry: fresh() });
    const seen: any[] = [];
    s.subscribe((e: any) => seen.push(e));
    assertEquals(s.level, "model");
    const r = s.open({ view: "invariants" });
    assertFalse(r.ok);
    assertEquals(r.needs, "math");
    assert(seen.some((e) => e.kind === "refused" && e.needs === "math" && e.evt.view === "invariants"));
    assert(s.setLevel("math"));
    assert(s.open({ view: "invariants" }).ok);
    s.open({ view: "plot" });
    assert(s.setLevel("outcome"));
    assertFalse(s.layout.docks.bottom.some((p: any) => p.id === "invariants"), "a math panel closes at the outcome level");
    assert(s.layout.docks.bottom.some((p: any) => p.id === "plot"), "an outcome view stays");
    assertFalse(s.open({ view: "outline" }).ok);
    assertFalse(s.setLevel("nonsense"));
    assertEquals(s.state().level, "outcome");
});

Deno.test("levels: the persisted layout keeps the level and drops panels above it", () => {
    const r = fresh();
    const L = sanitizeLayout({ v: 1, level: "outcome", docks: { bottom: [{ id: "plot", type: "plot" }, { id: "invariants", type: "invariants" }] } }, r);
    assertEquals(L.level, "outcome");
    assertEquals(L.docks.bottom.map((p: any) => p.id), ["plot"]);
    assertEquals(sanitizeLayout({ v: 1, level: "galaxy" }, r).level, "model");
    assertEquals([...LEVELS], ["outcome", "model", "math"]);
});

Deno.test("targets: node, line, range, panel, view; anything else is null", () => {
    assertEquals(parseTarget("node:place0"), { kind: "node", id: "place0" });
    assertEquals(parseTarget("line:12"), { kind: "line", line: 12 });
    assertEquals(parseTarget("range:3-9"), { kind: "range", from: 3, to: 9 });
    assertEquals(parseTarget("range:9-3"), null);
    assertEquals(parseTarget("line:0"), null);
    assertEquals(parseTarget("panel:plot"), { kind: "panel", id: "plot" });
    assertEquals(parseTarget("view:reachability"), { kind: "view", type: "reachability" });
    for (const bad of ["", "node:", "x:1", 5, null, "view:Bad Name", "line:1;drop"]) assertEquals(parseTarget(bad as any), null, String(bad));
});

Deno.test("dispatch: one entry for every verb, bad events answer instead of throwing", () => {
    const s = new Shell({ registry: fresh() });
    assert(s.dispatch({ view: "outline" }).ok);                       // type defaults to show
    assert(s.dispatch({ type: "show", view: "plot" }).ok);
    assertEquals(s.dispatch({ type: "level", level: "math" }).level, "math");
    assertFalse(s.dispatch({ type: "level", level: "deep" }).ok);
    // a target the page cannot show refuses the call, with the reason, and the highlight stays as it was
    const bad = s.dispatch({ type: "highlight", targets: ["node:p", "bogus", "line:2"] });
    assertEquals([bad.ok, /not a target/.test(bad.error)], [false, true]);
    assertEquals(s.dispatch({ type: "highlight", targets: ["node:p", "line:2"] }).count, 2);
    assertEquals(s.highlights, ["node:p", "line:2"]);
    assertEquals(s.dispatch({ type: "highlight", targets: [] }).count, 0);
    const a = s.dispatch({ type: "annotate", target: "node:p", text: "this place holds the tokens" });
    assert(a.ok);
    assertEquals(s.annotations.length, 1);
    assertEquals(s.highlights, ["node:p"]);
    s.dispatch({ type: "annotate", id: a.id, text: "" });
    assertEquals(s.annotations.length, 0);
    assert(s.dispatch({ type: "focus", target: "panel:plot" }).ok);
    assertFalse(s.dispatch({ type: "focus", target: "panel:ghost" }).ok);
    assert(s.dispatch({ type: "focus", target: "view:reachability" }).ok);
    assertFalse(s.dispatch({ type: "focus", target: "nonsense" }).ok);
    assertFalse(s.dispatch({ type: "explode" }).ok);
    assertFalse(s.dispatch(null as any).ok);
    assertFalse(s.dispatch({ type: "annotate" }).ok);
});

Deno.test("tour: steps run in order, say is narration, controls move, a tour in a tour is refused", () => {
    const s = new Shell({ registry: fresh() });
    assertFalse(s.dispatch({ type: "tour", steps: [] }).ok);
    assertFalse(s.dispatch({ type: "tour", steps: [{ type: "tour", steps: [] }] }).ok);
    assertFalse(s.dispatch({ type: "tour", steps: Array.from({ length: 31 }, () => ({ say: "x" })) }).ok);
    const r = s.dispatch({
        type: "tour", title: "What is a place?",
        steps: [{ say: "Start with the model.", type: "level", level: "model" }, { say: "This is the stock.", type: "highlight", targets: ["node:p"] }, { say: "Now the detail.", type: "level", level: "math" }, { say: "Place invariants.", view: "invariants" }],
    });
    assert(r.ok);
    assertEquals(s.state().tour, { title: "What is a place?", step: 1, of: 4 });
    assertEquals(s.tour!.say, "Start with the model.");
    assert(s.tourNext());
    assertEquals(s.highlights, ["node:p"]);
    assert(s.tourNext());
    assertEquals(s.level, "math");
    assert(s.tourNext());
    assert(s.layout.docks.bottom.some((p: any) => p.id === "invariants"));
    assertFalse(s.tourNext());                       // past the end
    assert(s.tourBack());
    assertEquals(s.dispatch({ type: "tour_control", action: "end" }).ok, true);
    assertEquals(s.tour, null);
    assertEquals(s.state().tour, null);
});

Deno.test("guide: Examples and Connect are modal views in the registry, in the palette, and refused for nothing at any level", async () => {
    const { registerGuide, LINKS, CONNECT_STEPS } = await import("./petri-shell-guide.js");
    const reg = registerGuide(new ViewRegistry());
    for (const t of ["examples", "connect"]) {
        assertEquals(reg.get(t).kind, "modal");
        assertEquals(reg.get(t).level, "outcome", "reachable at every level");
    }
    const shell = new Shell({ registry: reg });
    const ids = shell.commands().map((c: { id: string }) => c.id);
    assert(ids.includes("view.open.examples") && ids.includes("view.open.connect"));
    assertEquals(LINKS.map((l: { title: string }) => l.title).slice(0, 4), ["The book", "The blog", "The ontology", "GitHub"]);
    assert(CONNECT_STEPS.some((s: { copy: string }) => s.copy === "https://pflow.xyz/mcp"));
});

Deno.test("guide: the loop is describe, build, check, prove, in status.json's words", async () => {
    const { LOOP } = await import("./petri-shell-guide.js");
    assertEquals(LOOP.map((l: { step: string }) => l.step), ["Describe", "Build", "Check", "Prove"]);
    // public/status.json is the one status source (cmd/webserver/status_test.go holds every surface to it):
    // the Connect window says each step in its words, and marks none as coming while the file calls it live.
    const status = JSON.parse(await Deno.readTextFile(new URL("./status.json", import.meta.url)));
    assertEquals(LOOP.map((l: { text: string }) => l.text), status.loop.map((s: { text: string }) => s.text));
    assert(status.loop.every((s: { status: string }) => s.status === "live"));
    for (const l of LOOP) assertFalse(/petri/i.test(l.text), "outcome-first copy keeps the engine's name out of the loop");
    const html = await Deno.readTextFile(new URL("./index.html", import.meta.url));
    assert(/<title>[^<]*proof[^<]*<\/title>/i.test(html), "the page title leads with the proof");
    assertFalse(/sim\.pflow\.xyz/.test(html));
});

Deno.test("first visit: a bare / opens on the outcome level with the Answer panel as the centre", async () => {
    const { firstLayout, opensOnOutcome } = await import("./petri-shell.js");
    const L = firstLayout();
    assertEquals([L.level, L.active.center, L.docks.center], ["outcome", "answer", [{ id: "answer", type: "answer" }]]);
    // the layout survives the same gate a stored one passes, so a reload paints the same screen
    const { registerBuiltins } = await import("./petri-shell-views.js");
    const back = sanitizeLayout(JSON.parse(JSON.stringify(L)), registerBuiltins(new ViewRegistry()));
    assertEquals([back.level, back.active.center], ["outcome", "answer"]);
    assertEquals(emptyLayout().level, "model"); // the blank base is unchanged: a stored layout with no level is still a model one

    assert(opensOnOutcome({ search: "", hash: "", stored: null }));
    assert(opensOnOutcome({ search: "?shell=1", hash: "#place=goal:teach", stored: null }));
    // someone who opens a model, a view or a linked tab asked to see one; someone with a remembered layout keeps it
    for (const search of ["?cid=z4EB", "?data=abc", "?v=z4EB", "?tab=1", "?route=build"]) assert(!opensOnOutcome({ search, hash: "", stored: null }), search);
    assert(!opensOnOutcome({ search: "", hash: "#view=abc", stored: null }));
    assert(!opensOnOutcome({ search: "", hash: "", stored: { v: 1 } }));
});

// ---- the tab-push findings of 2026-12-19 ----

/** A shell that knows the canvas holds places p, q and transition t, and whether a notation of n lines is open. */
function worldShell(lines: number | null = null) {
    const s = new Shell({ registry: fresh() });
    s.world = { hasNode: (id: string) => ["p", "q", "t"].includes(id), lineCount: () => lines };
    return s;
}

Deno.test("finding 4: bad focus targets are refused with a reason, and nothing opens", () => {
    const s = worldShell(12);
    const no = (target: string, why: RegExp) => {
        const r = s.dispatch({ type: "focus", target });
        assertEquals(r.ok, false, target);
        assert(why.test(r.error), `${target}: ${r.error}`);
    };
    no("node:NoSuchPlace", /no place or transition NoSuchPlace/);
    no("line:999", /past the end of the notation \(12 lines\)/);
    no("range:3-40", /past the end/);
    no("view:nope", /no view type nope/);
    no("panel:nope", /no open panel nope \(open: canvas/);
    assertEquals(s.modal, null, "view:nope used to open a full-screen 'nope {}' result modal");
    assertEquals(s.highlights, []);
    // without a notation panel a line cannot be shown, and says where it would be
    const bare = worldShell(null);
    assert(/open it first \(view:notation\)/.test(bare.dispatch({ type: "focus", target: "line:2" }).error));
    // and what is there still works
    assert(s.dispatch({ type: "focus", target: "node:p" }).ok);
    assert(s.dispatch({ type: "focus", target: "line:12" }).ok);
    assert(s.dispatch({ type: "focus", target: "view:outline" }).ok);
    assert(s.dispatch({ type: "focus", target: "panel:outline" }).ok);
    assert(s.dispatch({ type: "focus", target: "panel:canvas" }).ok);
    // highlight and annotate are held to the same check
    assertFalse(s.dispatch({ type: "highlight", targets: ["node:p", "node:ghost"] }).ok);
    assertFalse(s.dispatch({ type: "annotate", text: "here", target: "node:ghost" }).ok);
    assertEquals(s.annotations, []);
});

Deno.test("finding 13: an annotation adds its target to the highlight instead of wiping it; the label goes with its highlight", () => {
    const s = worldShell();
    s.dispatch({ type: "highlight", targets: ["node:p", "node:q"], label: "the stock" });
    assertEquals(s.highlightLabel, "the stock");
    s.dispatch({ type: "annotate", text: "and this fires", target: "node:t" });
    assertEquals(s.highlights, ["node:p", "node:q", "node:t"]);
    s.dispatch({ type: "annotate", text: "again", target: "node:p" });
    assertEquals(s.highlights, ["node:p", "node:q", "node:t"]);
    // replaced without a label, or cleared: the caption goes too (it used to linger as a toast)
    s.dispatch({ type: "highlight", targets: ["node:q"] });
    assertEquals(s.highlightLabel, "");
    s.dispatch({ type: "highlight", targets: ["node:p"], label: "x" });
    s.dispatch({ type: "highlight", targets: [] });
    assertEquals(s.highlightLabel, "");
});

Deno.test("finding 10: a tour is checked step by step when it starts (level vs view), and next reports a step the page refused", () => {
    const s = worldShell(5);
    // at the model level, step 2 shows a math view with no level step before it
    const r = s.dispatch({ type: "tour", steps: [{ type: "highlight", targets: ["node:p"], say: "a" }, { view: "reachability", say: "b" }, { type: "focus", target: "node:ghost", say: "c" }] });
    assertEquals(r.ok, false);
    assert(/step 2: Reachability needs the math level and the tour is at the model level there/.test(r.error), r.error);
    assert(/step 3: no place or transition ghost/.test(r.error), r.error);
    assertEquals(s.tour, null, "a refused tour does not start");
    // with the level step first it is accepted
    assert(s.dispatch({ type: "tour", steps: [{ type: "level", level: "math", say: "a" }, { view: "reachability", say: "b" }] }).ok);
    s.dispatch({ type: "tour_control", action: "end" });
    // a step refused at run time (the person stepped back up a level mid-tour) is reported by next, not passed off as ok
    s.setLevel("math");
    assert(s.dispatch({ type: "tour", steps: [{ say: "intro" }, { view: "invariants", say: "the invariants" }] }).ok);
    s.setLevel("model");
    const next = s.dispatch({ type: "tour_control", action: "next" });
    assertEquals([next.ok, next.step, next.needs], [false, 2, "math"]);
    assert(/step 2 was refused/.test(next.error), next.error);
    // past the end is a refusal with a reason, not a silent false
    const past = s.dispatch({ type: "tour_control", action: "next" });
    assertEquals(past.ok, false);
    assert(/last step/.test(past.error));
    assertEquals(s.dispatch({ type: "tour_control", action: "end" }), { ok: true, ended: true });
    assert(/no tour is open/.test(s.dispatch({ type: "tour_control", action: "next" }).error));
});

Deno.test("finding 11: the note sent with a view is kept for it, and goes when the view closes or is replaced without one", () => {
    const s = worldShell();
    s.dispatch({ view: "plot", note: "Brewing is the bottleneck." });
    assertEquals(s.noteFor("plot"), "Brewing is the bottleneck.");
    s.dispatch({ view: "canvas", note: "The coffee shop." });
    assertEquals(s.noteFor("canvas"), "The coffee shop.");
    s.dispatch({ view: "plot" });
    assertEquals(s.noteFor("plot"), "");
    s.dispatch({ view: "outline", note: "x" });
    s.close("outline");
    assertEquals(s.noteFor("outline"), "");
});

Deno.test("finding 14: the narration strip shows one line, the tour's while a tour runs, never annotations stacked beside it", () => {
    const s = worldShell();
    s.dispatch({ type: "annotate", text: "first" });
    s.dispatch({ type: "annotate", text: "second" });
    assertEquals(s.narration(), { text: "second", more: 1 });
    s.dispatch({ type: "tour", steps: [{ say: "Step one says this." }, { say: "Step two." }] });
    assertEquals(s.narration(), { text: "Step one says this.", more: 0 });
    s.dispatch({ type: "annotate", text: "an aside during the tour" });
    assertEquals(s.narration().text, "Step one says this.");
    s.dispatch({ type: "tour_control", action: "end" });
    assertEquals(s.narration(), { text: "an aside during the tour", more: 2 });
});

Deno.test("finding 15: stepping up a level says which views it closed", () => {
    const s = worldShell();
    s.setLevel("math");
    s.dispatch({ view: "reachability" });
    s.dispatch({ view: "invariants" });
    s.dispatch({ view: "outline" });
    const seen: any[] = [];
    s.subscribe((e: any) => { if (e.kind === "level") seen.push(e.closed); });
    const r = s.dispatch({ type: "level", level: "model" });
    assertEquals(r.closed, "Reachability, Invariants");
    assertEquals(seen, [["Reachability", "Invariants"]]);
    assertEquals(s.dispatch({ type: "level", level: "math" }).closed, undefined); // nothing closed, nothing said
});

Deno.test("finding 15/17: the level switch never shrinks in the center bar; the notice gives way instead (CSS)", async () => {
    const css = (await Deno.readTextFile(new URL("./petri-shell.css", import.meta.url))).replace(/\/\*[\s\S]*?\*\//g, "");
    const rule = (sel: string) => { const m = new RegExp(sel.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") + "\\s*\\{([^}]*)\\}").exec(css); assert(m, sel); return m![1]; };
    assert(/flex:\s*none/.test(rule(".pf-levels")), "a shrinking .pf-levels (overflow hidden) clipped the Math button");
    const notice = rule(".pf-notice");
    for (const want of [/min-width:\s*0/, /text-overflow:\s*ellipsis/, /white-space:\s*nowrap/]) assert(want.test(notice), `.pf-notice ${want}`);
    assert(/min-width:\s*0/.test(rule(".pf-center-tools")));
});

Deno.test("finding 18: the palette offers Link to Claude / Unlink, found by searching link or claude", () => {
    assertEquals(linkCommands({ enabled: false, linked: false }), []);
    const off = linkCommands({ enabled: true, linked: false });
    assertEquals(filterCommands(off, "link").map((c: any) => c.label), ["Link to Claude"]);
    assertEquals(filterCommands(off, "claude").map((c: any) => c.id), ["tab.link"]);
    assertEquals(filterCommands(linkCommands({ enabled: true, linked: true }), "link").map((c: any) => c.label), ["Unlink from Claude"]);
});
