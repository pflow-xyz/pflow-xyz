// petri-results.js — render artifacts (petri-commands.js) by kind.
//
// Every data-producing command stores an artifact in pflow-native's shape,
// {id, title, source, data: {kind, ...}}; this module turns one into markup.
// It returns strings (SVG and HTML), never touches the DOM, and is shared by
// the Analysis dialog, the Results list and, later, the chat's tool panel, so
// a result looks the same wherever it was asked for.
//
// Kinds rendered here: timeseries (lines, markers, or a phase plot of two of
// its series, with ±sd bands as dashed bounds), report, table, matrix, sets,
// trace, graph, bars (a tornado when bars carry lo/hi), heatmap and scatter
// (Pareto points highlighted). A kind without a
// renderer yet falls back to its JSON, so a new producer is never invisible.
//
// Interactive pieces carry data attributes the caller wires to registry
// commands, so a click does what an agent's call would:
//   data-show-set="<index>"   artifact.show_set {id, index}  (highlight on the net)
//   data-goto-step="<index>"  sim.goto {id, step}            (load a trace step)
//   data-goto-node="<id>"     sim.goto {id, node}            (load a graph state)
// wireArtifact(container, art, execute) does that wiring.
import { fieldTerm, kindTerm, termLinker } from './petri-term-links.js';

const escHtml = (s) => String(s)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');

const fmt = (v) => (typeof v === 'number' ? String(+v.toPrecision(6)) : v === null || v === undefined ? '' : String(v));

/** The MCP tools/call params that re-run an artifact's command. */
export function mcpCall(art) {
    return { name: art.source.command, arguments: art.source.args || {} };
}

/** A plain HTML table. */
export function tableHtml(columns, rows, { numeric = true } = {}) {
    return `<table class="pv-analysis-table"><thead><tr>${columns.map((h) => `<th>${escHtml(h)}</th>`).join('')}</tr></thead><tbody>${
        rows.map((r) => `<tr>${r.map((c, i) => `<td${numeric && i ? ' class="pv-num"' : ''}>${escHtml(fmt(c))}</td>`).join('')}</tr>`).join('')
    }</tbody></table>`;
}

/**
 * Plot a timeseries artifact with the solver's SVGPlotter.
 *
 * @param {Object} solver  the petri-solver.js module (for SVGPlotter)
 * @param {Object} art     a timeseries artifact
 * @param {Object} [o]
 * @param {'lines'|'markers'|'phase'} [o.mode]
 * @param {string} [o.x]   phase mode: the series on the x axis
 * @param {string} [o.y]   phase mode: the series on the y axis
 * @param {string} [o.yLabel]
 * @returns {{svg: string, plotData: Object}}
 */
export function plotTimeSeries(solver, art, o = {}) {
    const d = art.data;
    const mode = o.mode || 'lines';
    const P = solver.SVGPlotter;
    if (mode === 'phase') {
        const byName = (n) => d.series.find((s) => s.name === n && !s.group);
        const sx = byName(o.x), sy = byName(o.y);
        if (!sx || !sy) throw new Error(`phase plot needs series ${o.x} and ${o.y}`);
        const plotter = new P(o.width || 860, o.height || 460, { hoverMode: 'point', clampYZero: false });
        plotter.setTitle(o.title || `Phase: ${o.y} vs ${o.x}`).setXLabel(o.x).setYLabel(o.y);
        plotter.addSeries(sx.values, sy.values, 'trajectory');
        const last = sx.values.length - 1;
        plotter.addSeries([sx.values[0]], [sy.values[0]], 'start', null, { markers: true });
        plotter.addSeries([sx.values[last]], [sy.values[last]], 'end', null, { markers: true });
        return { svg: plotter.render(), plotData: plotter.lastPlotData };
    }
    const plotter = new P(o.width || 860, o.height || 420);
    plotter.setTitle(o.title || art.title).setXLabel(d.x_label).setYLabel(o.yLabel || 'Token count');
    // Groups (a swept rate, a scenario) are labelled "name (group)" when there
    // is more than one name, so overlays stay readable.
    const names = new Set(d.series.map((s) => s.name));
    d.series.forEach((s) => {
        const name = s.label || s.name; // a place's label when labelSeries gave one, else its id
        const label = s.group ? (names.size > 1 ? `${name} (${s.group})` : s.group) : name;
        plotter.addSeries(d.x, s.values, label, null, mode === 'markers' ? { markers: true } : {});
        if (Array.isArray(s.band)) {
            // mean ± 1 sd, drawn as dashed bounds in the series' colour; unlabeled, so the legend lists the series once, not three times
            const color = plotter.series[plotter.series.length - 1].color;
            plotter.addSeries(d.x, s.values.map((v, i) => v + s.band[i]), '', color, { dash: '3,3' });
            plotter.addSeries(d.x, s.values.map((v, i) => Math.max(0, v - s.band[i])), '', color, { dash: '3,3' });
        }
    });
    return { svg: plotter.render(), plotData: plotter.lastPlotData };
}

/**
 * A timeseries artifact with each series named by its place's label (the legend reads "Empty Cups", not "p3"). The
 * artifact is not changed: a copy is returned, with `label` beside `name` (the id, which everything else keys on). Two
 * places with one label are told apart by their ids.
 * @param {Object} art
 * @param {Object} net  the pflow JSON-LD net the series came from
 */
export function labelSeries(art, net) {
    const d = art?.data;
    if (!d || d.kind !== 'timeseries' || !Array.isArray(d.series)) return art;
    const places = net && typeof net.places === 'object' ? net.places : {};
    const labelOf = (id) => (typeof places[id]?.label === 'string' && places[id].label.trim() ? places[id].label.trim() : null);
    const count = new Map();
    for (const s of d.series) { const l = labelOf(s.name); if (l) count.set(l, (count.get(l) || 0) + 1); }
    const series = d.series.map((s) => {
        const l = labelOf(s.name);
        if (!l || l === s.name) return s;
        return { ...s, label: count.get(l) > 1 ? `${l} (${s.name})` : l };
    });
    return { ...art, data: { ...d, series } };
}

/**
 * A place's capacity as one number, for the caveat: 0 or none is unbounded; a colored place's is the sum of the colors
 * it caps (the coffee shop's Empty Cups is [0, 0, 10]: ten cups, the one color it holds).
 */
function capacityOf(place) {
    const c = place?.capacity;
    const list = Array.isArray(c) ? c : c == null ? [] : [c];
    return list.reduce((a, b) => a + (Number(b) > 0 ? Number(b) : 0), 0);
}

/**
 * What a reader of an ODE plot must be told about capacities: the mass-action ODE does not enforce them, so a place can
 * run past its own. Empty when the net has no capacity. Names the places whose curve does pass it.
 * @param {Object} net
 * @param {Object} art   the sim.ode timeseries artifact
 * @returns {string}
 */
export function odeCapacityCaveat(net, art) {
    const places = net && typeof net.places === 'object' ? net.places : {};
    const capped = Object.entries(places).map(([id, p]) => [id, p, capacityOf(p)]).filter(([, , cap]) => cap > 0);
    if (!capped.length) return '';
    const series = Array.isArray(art?.data?.series) ? art.data.series : [];
    const over = [];
    for (const [id, p, cap] of capped) {
        const s = series.find((x) => x.name === id && !x.group);
        const peak = s ? Math.max(...s.values.filter(Number.isFinite)) : -Infinity;
        if (peak > cap + 1e-9) over.push(`${p.label || id} (capacity ${cap}) reaches ${fmt(peak)}`);
    }
    const head = 'The ODE does not enforce capacities: it is the mass-action approximation, so a place can run past its own.';
    return over.length
        ? `${head} Here ${over.join('; ')}. The SSA engine (engine ssa) respects them.`
        : `${head} None does in this run; the SSA engine (engine ssa) respects them in every run.`;
}

/** A report artifact (analysis.validate's shape, or any object) as HTML. */
export function reportHtml(art, link = termLinker(), net = null) {
    const d = art.data;
    if (Array.isArray(d.errors) && Array.isArray(d.warnings)) {
        const rows = (issues) => issues.map((i) => [i.path || '(net)', i.message]);
        const verdict = d.ok
            ? `No errors${d.cid ? `; it seals as <code>${escHtml(d.cid)}</code>` : ''}.`
            : `${d.errors.length} error${d.errors.length === 1 ? '' : 's'}.`;
        return `<p>${verdict}</p>`
            + (d.errors.length ? `<h3>Errors (${d.errors.length})</h3>${tableHtml(['Where', 'What'], rows(d.errors), { numeric: false })}` : '')
            + (d.warnings.length ? `<h3>Warnings (${d.warnings.length})</h3>${tableHtml(['Where', 'What'], rows(d.warnings), { numeric: false })}` : '');
    }
    return genericReportHtml(d, art.source?.command, link, net);
}

// A report from any producer: its headline fields first (summary, verdict,
// answer), then every scalar as a row, and lists and objects as compact JSON.
function genericReportHtml(d, command, link, net) {
    const head = ['summary', 'verdict', 'answer', 'reads'].filter((k) => typeof d[k] === 'string');
    const rows = [];
    for (const [k, v] of Object.entries(d)) {
        if (k === 'kind' || head.includes(k)) continue;
        rows.push([k, v]);
    }
    return head.map((k) => `<p><strong>${escHtml(k)}:</strong> ${escHtml(d[k])}</p>`).join('')
        + `<table class="pv-analysis-table pv-field-table"><thead><tr><th>Field</th><th>Value</th></tr></thead><tbody>${
            rows.map(([k, v]) => `<tr><td>${link(v === null || v === undefined ? null : fieldTerm(command, k), k)}</td><td>${fieldValueHtml(v, link, net)}</td></tr>`).join('')}</tbody></table>`;
}

/** A whole number in a sentence with its thousands grouped: "among all 2706 states" reads "among all 2,706 states". */
const groupNumbers = (text) => String(text).replace(/(?<![\w.])\d{4,}(?![\w.])/g, (n) => Number(n).toLocaleString('en-US'));

/** A place's own label in a net, or null when it has none. */
const placeLabel = (net, id) => {
    const places = net && typeof net.places === 'object' && net.places ? net.places : {};
    const label = Object.hasOwn(places, id) ? places[id]?.label : null;
    return typeof label === 'string' && label.trim() ? label.trim() : null;
};

/** The situation a verdict is about, by the labels of its places ('"section outro" = 1'); null unless each has one. */
function targetText(target, net) {
    const parts = Object.entries(target && typeof target === 'object' ? target : {}).map(([id, n]) => [placeLabel(net, id), [].concat(n).join('/')]);
    return parts.length && parts.every(([label]) => label) ? parts.map(([label, n]) => `"${label}" = ${n}`).join(' and ') : null;
}

/** A verify verdict ({status, method, detail, property}) as one line: "deadlock-free: proved · exhaustive · no deadlock among all 2,706 reachable states". */
export function verdictText(v, net) {
    const p = v?.property;
    const target = targetText(p?.target, net); // in the net's own words, when it has them for every place named
    const prop = p && typeof p === 'object' ? [p.kind, ...Object.entries(p).filter(([k]) => k !== 'kind').map(([k, x]) => k === 'target' && target ? target : `${k} ${typeof x === 'object' ? JSON.stringify(x) : x}`)].filter(Boolean).join(' ') : '';
    const body = [v?.status, v?.method, v?.detail && groupNumbers(v.detail)].filter(Boolean).join(' · ');
    return prop ? `${prop}: ${body}` : body;
}

// The same line with its property kind, which it starts with, linked to the term it is about.
function verdictHtml(v, link, net) {
    const line = verdictText(v, net);
    const kind = v.property?.kind;
    return typeof kind === 'string' && kind && line.startsWith(kind) ? link(kindTerm(kind), kind) + escHtml(line.slice(kind.length)) : escHtml(line);
}

/** A verify verdict, by its shape: what pflow-native's analysis.verify returns in `verdicts`. */
export const isVerdict = (v) => !!v && typeof v === 'object' && typeof v.status === 'string' && ('property' in v || 'method' in v);

// One report value as HTML. A missing value says so (a blank cell reads as a rendering bug), booleans print as
// true/false, a list of strings is a list rather than raw JSON, verdicts read as sentences, anything else nested is
// compact JSON.
function fieldValueHtml(v, link, net) {
    if (v === null || v === undefined || v === '') return '<span class="pv-result-dim">unknown</span>';
    if (typeof v === 'boolean') return v ? 'true' : 'false';
    if (Array.isArray(v)) {
        if (!v.length) return '<span class="pv-result-dim">none</span>';
        if (v.every(isVerdict)) {
            return `<ul class="pv-result-list pv-verdicts">${v.map((x) => `<li data-status="${escHtml(x.status)}">${verdictHtml(x, link, net)}${
                x.evidence ? ` <span class="pv-result-dim">(${escHtml(groupNumbers(x.evidence))})</span>` : ''}${
                Array.isArray(x.trace) && x.trace.length ? ` <span class="pv-result-dim">trace: ${escHtml(x.trace.join(' → '))}</span>` : ''}</li>`).join('')}</ul>`;
        }
        if (v.every((x) => x === null || typeof x !== 'object')) return `<ul class="pv-result-list">${v.map((x) => `<li>${escHtml(fmt(x))}</li>`).join('')}</ul>`;
        return `<code>${escHtml(JSON.stringify(v))}</code>`;
    }
    if (typeof v === 'object') return `<code>${escHtml(JSON.stringify(v))}</code>`;
    return escHtml(fmt(v));
}

function matrixHtml(d) {
    const rows = d.rows.map((r, i) => [r, ...d.values[i]]);
    return tableHtml(['', ...d.cols], rows);
}

function setsHtml(d) {
    if (!d.sets.length) return '<p>No sets.</p>';
    return `<ol class="pv-result-sets">${d.sets.map((set, i) => `
        <li><button type="button" class="pv-btn" data-show-set="${i}" title="Highlight on the net">Show</button>
            <strong>${escHtml(set.label || set.nodes.join(', '))}</strong>
            ${set.weights ? ` <span class="pv-result-dim">${escHtml(Object.entries(set.weights).map(([n, w]) => `${w}·${n}`).join(' + '))}</span>` : ''}
            ${set.note ? `<div class="pv-result-dim">${escHtml(set.note)}</div>` : ''}</li>`).join('')}</ol>`;
}

const markingText = (m) => Object.entries(m || {}).map(([p, v]) => `${p}=${[].concat(v).join('/')}`).join(' ');

// The same in words, for a net that labels every place: what holds something, by its label, and how many when it is not
// one. Null for any other net, or when nothing holds anything.
function markingWords(m, net) {
    const held = [];
    for (const [id, v] of Object.entries(m || {})) {
        const label = placeLabel(net, id);
        if (!label) return null;
        const counts = [].concat(v);
        if (counts.some((n) => n !== 0)) held.push(counts.length === 1 && counts[0] === 1 ? label : `${label}: ${counts.join('/')}`);
    }
    return held.length ? held.join(' · ') : null;
}

/**
 * A step of a trace in words: the transition's label when the net gives one, else its id read as words ("a_takes_left" is
 * "a takes left"). Two transitions with one label are told apart by their ids.
 * @param {string} id
 * @param {any} [net]  the pflow JSON-LD net the trace came from
 */
export function stepWords(id, net) {
    const ts = net && typeof net.transitions === 'object' && net.transitions ? net.transitions : {};
    const labelOf = (t) => (Object.hasOwn(ts, t) && typeof ts[t]?.label === 'string' ? ts[t].label.trim() : '');
    const label = labelOf(id);
    if (!label) return String(id).replace(/_+/g, ' ').trim() || String(id);
    return Object.keys(ts).some((t) => t !== id && labelOf(t) === label) ? `${label} (${id})` : label;
}

// The steps in order. The words are the net's own; the id, which the canvas shows, is the title of each.
function traceHtml(d, net) {
    return `<ol class="pv-result-trace" start="0">${d.steps.map((st, i) => `
        <li><button type="button" class="pv-btn" data-goto-step="${i}" title="Load this marking onto the net">Go</button>
            ${i === 0 && !st.transition ? '<em>start</em>' : `<strong title="${escHtml(st.transition)}">${escHtml(stepWords(st.transition, net))}</strong>`}
            <span class="pv-result-dim" title="${escHtml(markingText(st.marking))}">${escHtml(markingWords(st.marking, net) ?? markingText(st.marking))}</span></li>`).join('')}</ol>`;
}

// A layered drawing of a reachability graph (nodes carry data.depth). Past
// MAX_GRAPH states it lists the notable states instead.
const MAX_GRAPH = 400;
const SAMPLE_STATES = 60;

function graphHtml(d) {
    let nodes = d.nodes || [];
    let edgesAll = d.edges || [];
    let sampleNote = '';
    if (nodes.length > MAX_GRAPH) {
        // Too many to draw all of them: the first states by distance from the start (breadth-first), with the edges
        // among them, and a line saying so. The full list stays in the artifact (CSV/JSON).
        const byDepth = nodes.map((n, i) => ({ n, i })).sort((a, b) =>
            ((a.n.data && a.n.data.depth) || 0) - ((b.n.data && b.n.data.depth) || 0) || a.i - b.i);
        const keep = new Set(byDepth.slice(0, SAMPLE_STATES).map((x) => x.n.id));
        sampleNote = `<p class="pv-result-dim">Drawing the ${SAMPLE_STATES} states nearest the start of ${nodes.length}; the rest are in the JSON.</p>`;
        nodes = nodes.filter((n) => keep.has(n.id));
        edgesAll = edgesAll.filter((e) => keep.has(e.source) && keep.has(e.target));
    }
    const notable = nodes.filter((n) => n.data && (n.data.initial || n.data.deadlock || n.data.terminal));
    const list = `<p class="pv-result-dim">${(d.nodes || []).length} states, ${(d.edges || []).length} edges.</p>${sampleNote}`
        + (notable.length ? `<ul class="pv-result-states">${notable.slice(0, 50).map((n) => `
            <li><button type="button" class="pv-btn" data-goto-node="${escHtml(n.id)}">Go</button>
                ${escHtml(n.id)} ${n.data.initial ? '<em>initial</em>' : ''} ${n.data.deadlock ? '<strong>deadlock</strong>' : n.data.terminal ? '<em>terminal</em>' : ''}
                <span class="pv-result-dim">${escHtml(n.label)}</span></li>`).join('')}</ul>` : '');
    if (nodes.length === 0) return list;
    const layers = new Map();
    for (const n of nodes) {
        const depth = n.data && Number.isFinite(n.data.depth) ? n.data.depth : 0;
        if (!layers.has(depth)) layers.set(depth, []);
        layers.get(depth).push(n);
    }
    const dx = 120, dy = 70, r = 14;
    const width = Math.max(...[...layers.values()].map((l) => l.length)) * dx + dx;
    const height = (Math.max(...layers.keys()) + 1) * dy + dy;
    const pos = new Map();
    for (const [depth, layer] of layers) {
        layer.forEach((n, i) => pos.set(n.id, { x: (i + 1) * dx - dx / 2 + (width - layer.length * dx) / 2, y: depth * dy + dy / 2 + 10 }));
    }
    const edges = edgesAll.filter((e) => pos.has(e.source) && pos.has(e.target)).map((e) => {
        const a = pos.get(e.source), b = pos.get(e.target);
        return `<line x1="${a.x}" y1="${a.y}" x2="${b.x}" y2="${b.y}" class="pv-graph-edge"><title>${escHtml(e.label)}</title></line>`;
    }).join('');
    const circles = nodes.map((n) => {
        const p = pos.get(n.id);
        const cls = n.data?.deadlock ? 'pv-graph-node pv-graph-dead' : n.data?.initial ? 'pv-graph-node pv-graph-initial' : 'pv-graph-node';
        return `<g data-goto-node="${escHtml(n.id)}" class="pv-graph-hit"><circle cx="${p.x}" cy="${p.y}" r="${r}" class="${cls}"><title>${escHtml(`${n.id}: ${n.label}`)}</title></circle>`
            + `<text x="${p.x}" y="${p.y + r + 12}" text-anchor="middle" class="pv-graph-label">${escHtml(n.label.length > 18 ? n.label.slice(0, 17) + '…' : n.label)}</text></g>`;
    }).join('');
    return `<svg class="pv-result-graph" viewBox="0 0 ${width} ${height}" width="${Math.min(width, 860)}" role="img" aria-label="reachability graph">${edges}${circles}</svg>` + list;
}

// A ranked bar chart; a tornado when bars carry hi (diagnose's influence).
//
// A tornado bar's `value` is the outcome's BASELINE (the same on every row),
// `lo`/`hi` the outcome with the knob down/up (a "+1 token" knob has only
// `hi`). So the axis is centred on the baseline, each bar spans lo..hi around
// it, and the label is that knob's own influence (hi − lo, or hi − baseline),
// printed in a column right of the plot so it can never sit on a bar. A knob
// with no effect (a sink) has an influence of exactly 0 and an empty bar.
// Plain bars (no hi) are drawn from 0 to their value, labelled with it.
export function barsModel(d) {
    const bars = d.bars || [];
    const tornado = bars.some((b) => b.hi !== undefined && b.hi !== null);
    return bars.map((b) => {
        if (!tornado) {
            const v = b.value;
            return { name: b.name, from: Math.min(0, v), to: Math.max(0, v), label: fmt(v), title: `${b.name}: ${fmt(v)}` };
        }
        const base = b.value;
        const hi = b.hi ?? base, lo = b.lo ?? base;
        const influence = hi - lo;
        return {
            name: b.name, from: Math.min(lo, hi, base) - base, to: Math.max(lo, hi, base) - base,
            // an influence of 0 stays 0 (not "+0")
            label: Math.abs(influence) < 1e-12 ? '0' : `${influence > 0 ? '+' : ''}${fmt(influence)}`,
            title: `${b.name}: influence ${fmt(influence)} (baseline ${fmt(base)}${b.lo != null ? `, ${fmt(lo)} … ${fmt(hi)}` : `, with it ${fmt(hi)}`})`,
        };
    });
}

function barsHtml(d) {
    const bars = d.bars || [];
    if (!bars.length) return '<p>No bars.</p>';
    const rowsM = barsModel(d);
    const ext = Math.max(1e-12, ...rowsM.flatMap((r) => [Math.abs(r.from), Math.abs(r.to)]));
    const labelW = 200, plotW = 320, valW = 72, rowH = 22, W = labelW + plotW + valW;
    const mid = rowsM.some((r) => r.from < 0) ? labelW + plotW / 2 : labelW + 8, half = rowsM.some((r) => r.from < 0) ? plotW / 2 - 10 : plotW - 18;
    const x = (v) => mid + (v / ext) * half;
    const rows = rowsM.map((r, i) => {
        const y = i * rowH + 6;
        const x0 = x(r.from), x1 = x(r.to);
        return `<text x="${labelW - 6}" y="${y + 12}" text-anchor="end" class="pv-bars-label">${escHtml(r.name)}</text>`
            + `<rect x="${x0.toFixed(1)}" y="${y}" width="${Math.max(1, x1 - x0).toFixed(1)}" height="${rowH - 8}" class="pv-bars-bar"><title>${escHtml(r.title)}</title></rect>`
            + `<text x="${W - 4}" y="${y + 12}" text-anchor="end" class="pv-bars-value">${escHtml(r.label)}</text>`;
    }).join('');
    const h = rowsM.length * rowH + 24;
    return `<svg class="pv-result-bars" viewBox="0 0 ${W} ${h}" width="${W}" role="img" aria-label="${escHtml(d.value_label || 'bars')}">`
        + `<line x1="${mid}" y1="0" x2="${mid}" y2="${h - 18}" class="pv-bars-axis"/>${rows}`
        + `<text x="${mid}" y="${h - 4}" text-anchor="middle" class="pv-bars-label">${escHtml(d.value_label || '')}</text></svg>`;
}

// A grid of values: a colour per cell (the viz ramp tokens), the value on hover.
function heatmapHtml(d) {
    const z = d.z || [];
    const vals = z.flat().filter((v) => Number.isFinite(v));
    const lo = Math.min(...vals), hi = Math.max(...vals);
    const cell = Math.max(8, Math.min(36, Math.floor(480 / Math.max(d.xs.length, d.ys.length))));
    const left = 60, top = 10;
    const cells = [];
    z.forEach((row, iy) => row.forEach((v, ix) => {
        const t = hi > lo ? (v - lo) / (hi - lo) : 0.5;
        cells.push(`<rect x="${left + ix * cell}" y="${top + (d.ys.length - 1 - iy) * cell}" width="${cell}" height="${cell}" style="fill: var(--pv-accent); fill-opacity: ${(0.08 + 0.92 * t).toFixed(3)}"><title>${escHtml(`${d.x_label}=${fmt(d.xs[ix])}, ${d.y_label}=${fmt(d.ys[iy])}: ${fmt(v)}`)}</title></rect>`);
    }));
    const W = left + d.xs.length * cell + 10, H = top + d.ys.length * cell + 40;
    return `<svg class="pv-result-heatmap" viewBox="0 0 ${W} ${H}" width="${W}" role="img" aria-label="heatmap">${cells.join('')}`
        + `<text x="${left}" y="${H - 20}" class="pv-bars-label">${escHtml(d.x_label)}: ${escHtml(fmt(d.xs[0]))} … ${escHtml(fmt(d.xs[d.xs.length - 1]))}</text>`
        + `<text x="${left}" y="${H - 6}" class="pv-bars-label">${escHtml(d.y_label)}: ${escHtml(fmt(d.ys[0]))} (bottom) … ${escHtml(fmt(d.ys[d.ys.length - 1]))}</text></svg>`
        + `<p class="pv-result-dim">Darker is higher: ${escHtml(fmt(lo))} … ${escHtml(fmt(hi))}.</p>`;
}

// Points, with the highlighted ones (the Pareto front) drawn solid.
function scatterHtml(d) {
    const pts = d.points || [];
    if (!pts.length) return '<p>No points.</p>';
    const xs = pts.map((p) => p[0]), ys = pts.map((p) => p[1]);
    const [x0, x1, y0, y1] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)];
    const W = 520, H = 320, m = 40;
    const sx = (v) => m + (x1 > x0 ? (v - x0) / (x1 - x0) : 0.5) * (W - 2 * m);
    const sy = (v) => H - m - (y1 > y0 ? (v - y0) / (y1 - y0) : 0.5) * (H - 2 * m);
    const hl = new Set(d.highlight || []);
    const dots = pts.map((p, i) => `<circle cx="${sx(p[0]).toFixed(1)}" cy="${sy(p[1]).toFixed(1)}" r="${hl.has(i) ? 5 : 3}" class="${hl.has(i) ? 'pv-scatter-front' : 'pv-scatter-pt'}"><title>${escHtml(`#${i}: ${fmt(p[0])}, ${fmt(p[1])}`)}</title></circle>`).join('');
    return `<svg class="pv-result-scatter" viewBox="0 0 ${W} ${H}" width="${W}" role="img" aria-label="scatter">`
        + `<line x1="${m}" y1="${H - m}" x2="${W - m}" y2="${H - m}" class="pv-bars-axis"/><line x1="${m}" y1="${m}" x2="${m}" y2="${H - m}" class="pv-bars-axis"/>${dots}`
        + `<text x="${W / 2}" y="${H - 8}" text-anchor="middle" class="pv-bars-label">${escHtml(d.x_label)}</text>`
        + `<text x="12" y="${H / 2}" text-anchor="middle" class="pv-bars-label" transform="rotate(-90 12 ${H / 2})">${escHtml(d.y_label)}</text></svg>`
        + (hl.size ? `<p class="pv-result-dim">${hl.size} point(s) on the Pareto front, drawn larger.</p>` : '');
}

function jsonHtml(v) {
    return `<pre class="pv-result-json">${escHtml(JSON.stringify(v, null, 2))}</pre>`;
}

/**
 * Any artifact as {svg?, plotData?, html}: the default view of its kind.
 * @param {Object} solver petri-solver.js (needed for timeseries)
 * @param {Object} art
 * @param {any} [o]  sizes for a plot; `net`, the net the artifact came from, gives a trace its transitions' labels; `link`, a
 *   termLinker (petri-term-links.js) shared by the artifacts of one result
 */
export function renderArtifact(solver, art, o = {}) {
    const d = art.data;
    if (d.kind === 'timeseries') {
        const plot = plotTimeSeries(solver, art, o);
        return { ...plot, html: '' };
    }
    if (d.kind === 'report') return { html: reportHtml(art, o.link, o.net) };
    if (d.kind === 'table') return { html: tableHtml(d.columns, d.rows) };
    if (d.kind === 'matrix') return { html: matrixHtml(d) };
    if (d.kind === 'sets') return { html: setsHtml(d) };
    if (d.kind === 'trace') return { html: traceHtml(d, o.net) };
    if (d.kind === 'graph') return { html: graphHtml(d) };
    if (d.kind === 'bars') return { html: barsHtml(d) };
    if (d.kind === 'heatmap') return { html: heatmapHtml(d) };
    if (d.kind === 'scatter') return { html: scatterHtml(d) };
    return { html: jsonHtml(d) };
}

/**
 * Wire an artifact's interactive pieces inside `container` to registry
 * commands. `execute(id, args)` is the registry's (or the element's).
 * `onError(message)` reports a refused command.
 */
export function wireArtifact(container, art, execute, onError = () => {}) {
    const run = (id, args) => execute(id, args).catch((e) => onError(e.message || String(e)));
    container.querySelectorAll('[data-show-set]').forEach((el) => el.addEventListener('click', () =>
        run('artifact.show_set', { id: art.id, index: +el.dataset.showSet })));
    container.querySelectorAll('[data-goto-step]').forEach((el) => el.addEventListener('click', () =>
        run('sim.goto', { id: art.id, step: +el.dataset.gotoStep })));
    container.querySelectorAll('[data-goto-node]').forEach((el) => el.addEventListener('click', () =>
        run('sim.goto', { id: art.id, node: el.dataset.gotoNode })));
}
