// A modelling term in a result links to its page (docs/roadmap-rubric.md item 2.2). The table is the server's
// (cmd/webserver/mcp_glossary_page_test.go writes petri-terms.js and fails when it is stale); this holds what the page
// does with it: which words link, how often, how, and at which level.
import { assert, assertEquals, assertStringIncludes } from "https://deno.land/std@0.224.0/assert/mod.ts";
import { MOST_TERMS, atModelDepth, fieldTerm, kindTerm, setTermLinks, termLinker, titleHtml } from "./petri-term-links.js";
import { TERMS } from "./petri-terms.js";
import { renderArtifact } from "./petri-results.js";

const linked = (html: string) => [...html.matchAll(/<a class="pv-term"[^>]* href="https:\/\/ontology\.pflow\.xyz\/term\/([a-z0-9-]+)"[^>]*>([^<]*)<\/a>/g)].map((m) => [m[1], m[2]]);
const verdict = (kind: string, detail = "1 deadlock state(s) reachable") => ({ status: "refuted", method: "exhaustive", detail, property: { kind } });
const report = (command: string, data: any) => ({ id: "a1", title: "T", source: { command, args: {} }, data: { kind: "report", ...data } });
const draw = (art: any, o: any = {}) => renderArtifact({} as any, art, o).html;

Deno.test("a verdict links its property kind to the term's page, once, in a new tab that cannot reach this one", () => {
    const html = draw(report("analysis.verify", { verdicts: [verdict("deadlock-free"), verdict("deadlock-free"), verdict("terminating")] }));
    assertEquals(linked(html), [["deadlock", "deadlock-free"]], "the first use, and no link for a kind with no term");
    const a = /<a class="pv-term"[^>]*>/.exec(html)![0];
    assertStringIncludes(a, 'target="_blank" rel="noopener"');
    assertStringIncludes(a, "opens in a new tab");
    // the sentence itself is as it was
    assertStringIncludes(html.replace(/<\/?a[^>]*>/g, ""), "deadlock-free: refuted · exhaustive · 1 deadlock state(s) reachable");
});

Deno.test("a report links the fields the server's glossary names, for the command that answers with them, and only those", () => {
    assertEquals(linked(draw(report("analysis.reachability", { states: 6, edges: 6, bounded: true, deadlocks: ["s5"] }))),
        [["reachability-graph", "states"], ["bounded", "bounded"], ["deadlock", "deadlocks"]]);
    assertEquals(linked(draw(report("analysis.invariants", { p_invariants: [], conservative: null }))), [["p-invariant", "p_invariants"]], "a field with no value states nothing");
    assertEquals(linked(draw(report("analysis.check", { states: 6 }))), []);
    assertEquals([fieldTerm("sim.ode", "states"), fieldTerm("analysis.reachability", "toString"), fieldTerm(undefined, "states"), kindTerm("constructor")], [null, null, null, null]);
});

Deno.test("a title links the term it names; one that says something else is text", () => {
    const t = (title: string, command = "analysis.x") => titleHtml({ title, source: { command } }, termLinker());
    assertEquals(linked(t("Counterexample 0: deadlock-free")), [["deadlock", "deadlock-free"]]);
    assertEquals(linked(t("Reachability graph")), [["reachability-graph", "Reachability graph"]]);
    assertEquals(linked(t("P-invariant basis")), [["p-invariant", "P-invariant"]]);
    assertEquals(t("Placement"), "Placement", "a word that only starts like a term");
    assertEquals(t("Place <b>", "sim.scenario"), "Place &lt;b&gt;", "a name a person can give is never a term");
});

Deno.test("one result shares one linker: each term once, and a few at most", () => {
    const link = termLinker();
    const title = titleHtml({ title: "Counterexample 0: deadlock-free", source: { command: "analysis.verify" } }, link);
    const html = draw(report("analysis.verify", { verdicts: [verdict("deadlock-free"), verdict("live")] }), { link });
    assertEquals(linked(title + html), [["deadlock", "deadlock-free"], ["liveness", "live"]]);
    const many = termLinker();
    assertEquals(linked(Object.keys(TERMS).map((s) => many(s, s)).join("")).length, MOST_TERMS);
});

Deno.test("a person's names and hostile text are escaped and never linked", () => {
    const evil = '<img src=x onerror="alert(1)">';
    const html = draw(report("analysis.verify", { deadlock: evil, [evil]: 1, verdicts: [verdict(evil, evil), { ...verdict("invariant"), property: { kind: "invariant", expr: "deadlock" } }], names: ["deadlock"] }));
    assertEquals(linked(html), []);
    assert(!html.includes("<img"), html);
    assertEquals(termLinker()("deadlock", evil).includes("<img"), false);
});

Deno.test("at the outcome level a term is plain text: no href, so no link and no tab stop; the other levels have it", () => {
    const off = termLinker({ on: false })("deadlock", "deadlock-free");
    assertEquals(linked(off), []);
    assert(!/ href=/.test(off));
    const at = (level?: string): any => ({ getElementById: () => (level === undefined ? null : { dataset: { level } }) });
    assertEquals(["outcome", "model", "math", undefined].map((l) => atModelDepth(at(l))), [false, true, true, true]);
    const a: any = { dataset: { term: TERMS.deadlock.iri }, attrs: {} as any, setAttribute(k: string, v: string) { a.attrs[k] = v; }, removeAttribute(k: string) { delete a.attrs[k]; } };
    const root: any = { querySelectorAll: () => [a] };
    setTermLinks(root, true);
    assertEquals(a.attrs, { href: "https://ontology.pflow.xyz/term/deadlock" });
    setTermLinks(root, false);
    assertEquals(a.attrs, {});
});

Deno.test("the link reads in light and dark: 4.5:1 on the pane's surfaces, and its focus ring is the same ink", async () => {
    const css = await Deno.readTextFile(new URL("./petri-view.css", import.meta.url));
    const token = (name: string) => new RegExp(`--${name}:\\s*(#[0-9a-f]{6})`).exec(css)![1];
    const lum = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)).reduce((s, c, i) => s + c * [0.2126, 0.7152, 0.0722][i], 0);
    const ratio = (a: string, b: string) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
    for (const [ink, ground] of [["pv-accent", "pv-surface"], ["pv-d-accent", "pv-d-surface"]]) assert(ratio(token(ink), token(ground)) >= 4.5, `${ink} on ${ground}: ${ratio(token(ink), token(ground)).toFixed(2)}`);
    assert(/\.pv-term\[href\]:focus-visible\s*\{[^}]*outline:\s*2px solid var\(--pv-accent\)/.test(css));
});
