import { assert, assertEquals } from "https://deno.land/std@0.224.0/assert/mod.ts";
import { barsModel, renderArtifact } from "./petri-results.js";

// analysis.diagnose's bars: `value` is the BASELINE on every row; a "+1 token"
// knob has only `hi`. The label is each knob's own influence, and a sink's is 0.
const diagnose = {
    kind: "bars", value_label: "abandoned at t=10",
    bars: [
        { name: "rate customer_arrives", value: 1.0654, lo: 0.3357, hi: 2.2765 },
        { name: "rate finish_service", value: 1.0654, lo: 1.5987, hi: 0.8247 },
        { name: "+1 baristas_free", value: 1.0654, hi: 0.5811 },
        { name: "+1 served", value: 1.0654, hi: 1.0654 },
    ],
};

Deno.test("bars: a tornado labels each knob with its own influence, not the shared baseline", () => {
    const rows = barsModel(diagnose);
    assertEquals(rows.map((r: any) => r.label), ["+1.9408", "-0.774", "-0.4843", "0"]);
    assert(new Set(rows.map((r: any) => r.label)).size === rows.length, "no two rows share a label");
});

Deno.test("bars: a sink (+1 served) draws an empty bar centred on the baseline, not a bar from 0 to the baseline", () => {
    const rows = barsModel(diagnose);
    const served = rows[3];
    assertEquals([served.from, served.to], [0, 0]);
    // +1 token: from the baseline to the new value
    assertEquals(rows[2].to, 0);
    assert(rows[2].from < 0);
});

Deno.test("bars: value labels sit right of the plot, clear of every bar", () => {
    const { html } = renderArtifact({}, { id: "a1", title: "t", data: diagnose });
    const w = +/viewBox="0 0 (\d+)/.exec(html)![1];
    const plotRight = 200 + 320;
    for (const m of html.matchAll(/<rect x="([\d.]+)" y="\d+" width="([\d.]+)"/g)) assert(+m[1] + +m[2] <= plotRight, "bar inside the plot area");
    for (const m of html.matchAll(/<text x="([\d.]+)"[^>]*class="pv-bars-value"/g)) assert(+m[1] > plotRight && +m[1] <= w, "label past the plot");
});

Deno.test("bars: plain bars (no hi) run from 0 to their value", () => {
    const rows = barsModel({ bars: [{ name: "a", value: 3 }, { name: "b", value: -2 }] });
    assertEquals(rows.map((r: any) => [r.from, r.to, r.label]), [[0, 3, "3"], [-2, 0, "-2"]]);
});

Deno.test("a net that labels its places reads in those labels: what a step leaves, and the situation a verdict is about", async () => {
    const { verdictText } = await import("./petri-results.js");
    const net = { places: { bar2: { label: "call, from bar 2" }, bass: { label: "deck A <bass> plays" }, cups: { label: "Cups" } }, transitions: { go: { label: "bar 2: call starts" } } };
    const art = { id: "a1", data: { kind: "trace", steps: [{ marking: { bar2: [0], bass: [0], cups: [3] } }, { transition: "go", marking: { bar2: [1], bass: [1], cups: [2] } }] } };
    const said = (n: unknown) => [...renderArtifact({} as any, art, { net: n } as any).html.matchAll(/<span class="pv-result-dim" title="([^"]*)">([^<]*)</g)].map((m) => [m[1], m[2]]);
    assertEquals(said(net), [["bar2=0 bass=0 cups=3", "Cups: 3"], ["bar2=1 bass=1 cups=2", "call, from bar 2 · deck A &lt;bass&gt; plays · Cups: 2"]]);
    const half = { ...net, places: { ...net.places, bass: {} } };
    assertEquals(said(half).map((x) => x[1]), ["bar2=0 bass=0 cups=3", "bar2=1 bass=1 cups=2"], "one place with no label: the ids, as before");
    const v = (target: unknown) => ({ status: "proved", method: "exhaustive", property: { kind: "unreachable", target } });
    assertEquals(verdictText(v({ bar2: 1 }), net), 'unreachable "call, from bar 2" = 1: proved · exhaustive');
    assertEquals(verdictText(v({ bass: 1 }), half), 'unreachable target {"bass":1}: proved · exhaustive');
    assertEquals(verdictText(v({ bar2: 1 })), 'unreachable target {"bar2":1}: proved · exhaustive');
    assertEquals(verdictText(v({ toString: 1 }), net), 'unreachable target {"toString":1}: proved · exhaustive');
    const report = { id: "a2", source: { command: "analysis.verify" }, data: { kind: "report", verdicts: [v({ bar2: 1 })] } };
    assert(renderArtifact({} as any, report, { net } as any).html.includes("&quot;call, from bar 2&quot; = 1: proved"), "a report is drawn with the net it is about");
});

Deno.test("finding 17: verdicts in a report read as sentences, not raw JSON, and the field column does not break mid-word", async () => {
    const { verdictText } = await import("./petri-results.js");
    assertEquals(
        verdictText({ status: "proved", method: "exhaustive", detail: "no deadlock among all 2706 reachable states", property: { kind: "deadlock-free" } }),
        "deadlock-free: proved · exhaustive · no deadlock among all 2,706 reachable states",
    );
    assertEquals(verdictText({ status: "refuted", method: "exhaustive", detail: "Done exceeds 3 after 8 firing(s)", property: { kind: "bounded", bound: 3 } }),
        "bounded bound 3: refuted · exhaustive · Done exceeds 3 after 8 firing(s)");
    const art = { data: { kind: "report", summary: "1 proved", verdicts: [
        { status: "proved", method: "exhaustive", detail: "no deadlock among all 2706 reachable states", property: { kind: "deadlock-free" } },
        { status: "refuted", method: "exhaustive", detail: "10 deadlock state(s) reachable", property: { kind: "deadlock-free" }, trace: ["a", "b"], counterexample: { trace: ["a"] } },
    ], state_count: 2706 } };
    const html = renderArtifact({} as any, art).html;
    const read = html.replace(/<a class="pv-term"[^>]*>([^<]*)<\/a>/g, "$1"); // the kind may be a link (petri-term-links_test.ts); the sentence is what is read
    assert(read.includes("deadlock-free: proved · exhaustive · no deadlock among all 2,706 reachable states"), html);
    assert(html.includes("trace: a → b"), html);
    assert(!html.includes('{&quot;status&quot;') && !html.includes('{"status"'), "a verdict came out as raw JSON");
    assert(html.includes('class="pv-analysis-table pv-field-table"'));
    const css = await Deno.readTextFile(new URL("./petri-view.css", import.meta.url));
    assert(/\.pv-field-table td:first-child\s*\{[^}]*white-space:\s*nowrap/.test(css), "field names must not wrap");
    assert(/\.pv-field-table td:last-child\s*\{[^}]*overflow-wrap:\s*anywhere/.test(css), "values wrap instead");
});

Deno.test("a trace reads as the moves in order, in the net's own words: a label when there is one, else the id read as words", async () => {
    const { stepWords } = await import("./petri-results.js");
    const net = { transitions: { a_takes_left: {}, pay: { label: "Pay the bill" }, t1: { label: "Go" }, t2: { label: "Go" }, x: { label: "<b>x</b>" } } };
    assertEquals(["a_takes_left", "pay", "t1", "gone", "__"].map((t) => stepWords(t, net)), ["a takes left", "Pay the bill", "Go (t1)", "gone", "__"]);
    assertEquals(stepWords("a_takes_left"), "a takes left", "a net is not needed");
    assertEquals(stepWords("toString", net), "toString");
    const art = { id: "a1", data: { kind: "trace", steps: [{ marking: { p: 1 } }, { transition: "pay", marking: { p: 0 } }, { transition: "x", marking: { p: 0 } }] } };
    const html = renderArtifact({} as any, art, { net }).html;
    assertEquals([...html.matchAll(/data-goto-step="(\d)"[\s\S]*?<(?:em|strong)[^>]*>([^<]*)</g)].map((m) => [m[1], m[2]]), [["0", "start"], ["1", "Pay the bill"], ["2", "&lt;b&gt;x&lt;/b&gt;"]]);
    assert(html.includes('title="pay"'), "the id the canvas shows is kept");
});

Deno.test("finding 17: the Find a check pane docks beside the shell on a wide screen instead of covering it", async () => {
    const css = await Deno.readTextFile(new URL("./petri-shell.css", import.meta.url));
    const block = /@media \(min-width: 761px\)\s*\{([\s\S]*?)\n\}/.exec(css)?.[1] ?? "";
    assert(/body\.pv-ask-docked \.pf-shell[^{]*\{[^}]*padding-right:\s*var\(--pf-ask-w\)/.test(block), "the shell keeps a column for the pane");
    assert(/body\.pv-ask-docked \.pv-chat \{[^}]*width:\s*var\(--pf-ask-w\)/.test(block), "the pane fills that column");
    const ui = await Deno.readTextFile(new URL("./petri-chat-ui.js", import.meta.url));
    for (const at of ["document.body.appendChild(panel);\n        dockAsk(true);", "document.body.appendChild(this.panel);\n            dockAsk(true);", "this.panel.remove();\n        dockAsk(false);"]) {
        assert(ui.includes(at), `docking is set where the pane is added and removed: ${at}`);
    }
});
