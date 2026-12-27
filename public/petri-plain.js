// petri-plain.js — an engine's answer in plain words (docs/roadmap-rubric.md item 3.2).
//
// The sentences are data: plain-answers.json has one for every property kind the verifier takes and every status it
// answers with. This module fills them from a verdict and from the model's own words; internal/plain does the same for
// the hosted tools, and testdata/plain-cases.json holds the two to each other. A sentence belongs in the table, never here.
//
// Where the words come from: a place's or a step's own label, else its id read as words ("fork_1" is "fork 1"). A
// vocabulary ({places: {id: term | [term]}, transitions: {...}}, the shape pflow_bundle_net's `members` has) wins over both.
//
// What it will not do: say more than the verdict. A refutation found by a search that stopped is still a refutation, an
// `unknown` always says that there is no answer, and a kind or a shape that is not in the table gives null, so the
// caller shows the engine's own line. It only reads: artifacts, their digests and view links do not change.

import { atModelDepth } from './petri-term-links.js';

const isObj = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
const own = (o, k) => (isObj(o) && Object.hasOwn(o, k) ? o[k] : undefined);

/** The most steps, things or totals one sentence lists before it says how many more there are. */
export const MOST_STEPS = 12;
const MOST_THINGS = 8;
const MOST_TOTALS = 3;

let tablePromise = null;
/** The table, fetched once. Rejects when it cannot be read (the caller shows the engine's answer alone). */
export function loadPlain(fetcher = (u) => fetch(u).then((r) => (r.ok ? r.json() : Promise.reject(new Error(`plain-answers.json: ${r.status}`))))) {
    tablePromise ||= fetcher(new URL('./plain-answers.json', import.meta.url)).catch((e) => { tablePromise = null; throw e; });
    return tablePromise;
}

const fill = (text, slots) => text.replace(/\{(\w+)\}/g, (all, k) => (k in slots ? String(slots[k]) : all));
const num = (n) => (Number.isInteger(n) ? String(n).replace(/\B(?=(\d{3})+$)/g, ',') : String(n));

/** An id read as words: "in_section_outro" is "in section outro", "WaitingCustomers" is "Waiting Customers". */
export const idWords = (id) => String(id).replace(/_+/g, ' ').replace(/([a-z0-9])([A-Z])/g, '$1 $2').trim() || String(id);

// ---- the model's own words ----

// A vocabulary entry as {term, full}: "group/term" is said as its term, and as "group term" where two things share a term.
function vocabTerm(entry) {
    const list = (Array.isArray(entry) ? entry : [entry]).filter((x) => typeof x === 'string' && x.trim());
    if (!list.length) return null;
    const say = (s) => (/\s/.test(s) ? s : idWords(s));
    const parts = list.map((s) => { const t = s.trim(); const i = t.indexOf('/'); return i > 0 && i < t.length - 1 ? [t.slice(0, i), t.slice(i + 1).trim()] : ['', t]; });
    return { term: parts.map(([, t]) => say(t)), full: parts.map(([g, t]) => (g ? `${say(g)} ${say(t)}` : say(t))) };
}

function namer(els, vocab, and) {
    const base = new Map();
    const count = new Map();
    const tally = (s) => count.set(s, (count.get(s) || 0) + 1);
    for (const id of Object.keys(els)) {
        const v = vocabTerm(own(vocab, id));
        const label = typeof els[id]?.label === 'string' ? els[id].label.trim() : '';
        const name = v ? v.term.join(and) : label || idWords(id);
        base.set(id, { name, full: v ? v.full.join(and) : name });
        tally(name);
    }
    const second = new Map();
    for (const b of base.values()) { if (count.get(b.name) > 1) b.name = b.full; second.set(b.name, (second.get(b.name) || 0) + 1); }
    const out = new Map();
    for (const [id, b] of base) out.set(id, second.get(b.name) > 1 ? `${b.name} (${id})` : b.name);
    return out;
}

/**
 * The words for a net's parts.
 * @param {any} table  plain-answers.json
 * @param {any} net    the pflow JSON-LD net the answer is about
 * @param {any} [vocabulary]
 */
export function wordsOf(table, net, vocabulary = undefined) {
    const W = table.words;
    const places = isObj(net?.places) ? net.places : {};
    const steps = isObj(net?.transitions) ? net.transitions : {};
    const placeNames = namer(places, own(vocabulary, 'places'), W.and);
    const stepNames = namer(steps, own(vocabulary, 'transitions'), W.and);
    const tokens = (Array.isArray(net?.token) ? net.token : []).map(String);
    const colors = tokens.map((t) => t.split('/').pop());
    const nums = (v) => [].concat(v ?? 0).map((x) => Number(x) || 0);
    const sum = (v) => nums(v).reduce((a, b) => a + b, 0);
    // "CoffeeBeans.brown" is the brown of CoffeeBeans; the hosted engine writes the colour as the net does,
    // "CoffeeBeans.https://pflow.xyz/tokens/brown"
    const split = (id) => {
        if (placeNames.has(id)) return [id, null];
        for (const [i, t] of tokens.entries()) if (String(id).endsWith(`.${t}`) && placeNames.has(id.slice(0, -t.length - 1))) return [id.slice(0, -t.length - 1), colors[i]];
        const i = String(id).lastIndexOf('.');
        return i > 0 && placeNames.has(id.slice(0, i)) ? [id.slice(0, i), id.slice(i + 1)] : null;
    };
    // An on/off model never holds two of anything at the start and moves things one at a time, so "exactly 1 here" and
    // "this is so" are the same claim, and a place is said by its name alone. In any other model the amount is said.
    const onOff = Object.values(places).every((p) => nums(p?.initial).length === 1 && sum(p?.initial) <= 1)
        && (Array.isArray(net?.arcs) ? net.arcs : []).every((a) => a?.weight == null || nums(a.weight).every((w) => w <= 1));
    const quote = (s) => (/[,;:+=]/.test(s) ? `"${s}"` : s);
    const place = (id) => { const s = split(id); return !s ? String(id) : s[1] ? `${placeNames.get(s[0])} (${s[1]})` : placeNames.get(id); };
    const amount = (id, v, bare) => (bare && sum(v) === 1 && nums(v).length === 1 ? quote(place(id)) : fill(W.amount, { name: quote(place(id)), n: nums(v).map(num).join('/') }));
    return {
        knowsPlace: (id) => split(id) !== null,
        knowsStep: (id) => stepNames.has(id),
        place: (id) => quote(place(id)),
        step: (id) => stepNames.get(id) ?? idWords(id),
        stepQuoted: (id) => quote(stepNames.get(id) ?? idWords(id)),
        /** A target or a marking as words; a marking leaves out what holds nothing. */
        situation(target) {
            const ids = Object.keys(isObj(target) ? target : {}).sort();
            return ids.map((id) => amount(id, target[id], onOff && ids.length === 1)).join(W.and);
        },
        held(marking) {
            const ids = Object.keys(isObj(marking) ? marking : {}).sort().filter((id) => sum(marking[id]) !== 0);
            return ids.map((id) => amount(id, marking[id], onOff));
        },
        above: (marking, bound) => Object.keys(isObj(marking) ? marking : {}).sort().filter((id) => nums(marking[id]).some((n) => n > bound)),
        /** Whether a marking is the one the net starts in. */
        isStart(marking) {
            const ids = Object.keys(isObj(marking) ? marking : {});
            return ids.length > 0 && ids.every((id) => {
                const s = split(id);
                if (!s) return false;
                const start = nums(places[s[0]]?.initial);
                if (s[1] !== null) { const i = colors.indexOf(s[1]); return i >= 0 && (start[i] ?? 0) === sum(marking[id]); }
                const at = nums(marking[id]);
                return Array.from({ length: Math.max(at.length, start.length) }).every((_, i) => (at[i] ?? 0) === (start[i] ?? 0));
            });
        },
        /** "alice + bob == total" with the model's words in it. */
        rule(expr) {
            const found = String(expr).match(/"[^"]*"|[A-Za-z_][A-Za-z0-9_.:~]*|\d+|==|!=|<=|>=|\S/gu) || [];
            return found.map((t) => {
                const id = t.length > 1 && t.startsWith('"') ? t.slice(1, -1) : t;
                if (split(id)) return quote(place(id));
                if (/^\d+$/.test(t)) return num(Number(t));
                return own(W.ops, t) ?? t;
            }).join(' ');
        },
        /** {a: 1, b: 2} = 5 as words. */
        total(coefficients, value) {
            const ids = Object.keys(coefficients).filter((id) => coefficients[id] !== 0).sort();
            let sumText = '';
            ids.forEach((id, i) => {
                const c = coefficients[id];
                const one = Math.abs(c) === 1 ? quote(place(id)) : fill(W.times, { n: num(Math.abs(c)), name: quote(place(id)) });
                sumText += i ? ` ${c < 0 ? '-' : '+'} ${one}` : c < 0 ? `- ${one}` : one;
            });
            return fill(W.total, { sum: sumText, n: num(value) });
        },
    };
}

const listed = (T, items, most, sep) => (items.length > most ? `${items.slice(0, most).join(sep)}${sep}${fill(T.how.more, { n: num(items.length - most) })}` : items.join(sep));

// ---- one verdict ----

const ALREADY = '(already satisfied at the initial marking)';

// The ids a line of the engine's names after `head`, when the net has every one of them; else null, and none is guessed.
function idsAfter(text, head, sep, known, tail = '') {
    if (typeof text !== 'string' || !text.startsWith(head) || !text.endsWith(tail)) return null;
    const ids = text.slice(head.length, text.length - tail.length).split(sep).filter(Boolean);
    return ids.length && ids.every(known) ? ids : null;
}

// The steps that lead to what was found, or how the engine says there are none.
function howOf(T, words, v, intro) {
    const ce = isObj(v.counterexample) ? v.counterexample : null;
    let trace = Array.isArray(ce?.trace) ? ce.trace : [];
    let start = !trace.length && words.isStart(ce?.marking);
    if (v.status === 'proved') {
        const head = 'firing sequence: ';
        const already = v.evidence === head + ALREADY; // a search that stopped can say so of a later situation: look at the start itself
        start = already && words.isStart(v.property.target);
        trace = already ? [] : idsAfter(v.evidence, head, ' → ', words.knowsStep) || [];
    }
    if (trace.length) return { intro, steps: trace.slice(0, MOST_STEPS).map(words.step), more: Math.max(0, trace.length - MOST_STEPS) };
    return { intro: start ? T.how.start : T.how.unsaid, steps: [], more: 0 };
}

function countWhy(T, key, n) {
    if (!(n > 0)) return T.why[`${key}.uncounted`];
    return fill(key === 'all' && n === 1 ? T.why['all.one'] : T.why[key], { states: num(n) });
}

const answerOf = (T, goal, kind, status) => {
    const lead = own(own(own(T.questions, goal), kind), status);
    return lead ? T.lead[lead] : '';
};

/**
 * One verdict in plain words, or null when the table does not know its kind, its status or its shape.
 * @param {any} T  plain-answers.json
 * @param {any} v  {property, status, method, detail, evidence, counterexample}
 * @param {{words: any, states?: number, goal?: string|null}} o  states: how many situations the search saw; goal: the
 *   question (goals.json id) the result answers, which gives it a Yes, a No or a Can't tell
 * @returns {{kind: string, status: string, lead: string, say: string, why: string, how: {intro: string, steps: string[], more: number}|null, left: string}|null}
 */
export function plainVerdict(T, v, { words, states = 0, goal = null }) {
    const p = v?.property;
    const status = v?.status;
    if (!isObj(p) || typeof p.kind !== 'string') return null;
    const bound = Number(p.bound) || 0;
    const kind = p.kind === 'bounded' && bound > 0 ? 'bounded.limit' : p.kind;
    const say = own(T.kinds, kind);
    if (kind === 'totals' || !say || typeof own(say, status) !== 'string') return null;
    const slots = { bound: num(bound) };
    let variant = '';
    let intro = T.how.steps;
    let left = '';
    const marking = v.counterexample?.marking;
    // a question with nothing to ask about: the engine says so with no method, and that can be said; anything else is not known here
    const nothingAsked = () => (status === 'unknown' && !v.method ? { kind, status, lead: goal && own(T.questions, goal) ? T.lead.unknown : '', say: T.why.unusable, why: '', how: null, left: '' } : null);
    const names = (slot, ids, name) => {
        if (ids?.length) slots[slot] = listed(T, ids.map(name), MOST_THINGS, T.words.list);
        else variant = 'unnamed';
    };
    switch (kind) {
    case 'reachable': case 'unreachable':
        if (!isObj(p.target) || !Object.keys(p.target).length) return nothingAsked();
        slots.situation = words.situation(p.target);
        break;
    case 'invariant':
        if (typeof p.expr !== 'string' || !p.expr.trim()) return nothingAsked();
        slots.rule = words.rule(p.expr);
        if (status === 'refuted' && v.method === 'structural') variant = 'never';
        break;
    case 'mutual-exclusion':
        if (!Array.isArray(p.places) || !p.places.length) return nothingAsked();
        slots.bound = num(bound || 1);
        slots.things = listed(T, p.places.map(words.place), MOST_THINGS, T.words.list);
        break;
    case 'conserves':
        if (status === 'proved' && v.detail === 'net has no places') variant = 'empty';
        break;
    default:
    }
    if (status === 'refuted') {
        if (kind === 'bounded') { names('things', idsAfter(v.detail, 'place(s) ', ', ', words.knowsPlace, ' grow without bound'), words.place); intro = T.how.grow; }
        if (kind === 'bounded.limit') names('things', words.above(marking, bound), words.place);
        if (kind === 'live') names('steps', idsAfter(v.detail, 'transition(s) can never fire: ', ', ', words.knowsStep), words.stepQuoted);
        if (kind === 'l4-live') names('steps', idsAfter(v.detail, 'not L4-live: ', ', ', words.knowsStep), words.stepQuoted);
        if (kind === 'terminating') intro = T.how.loop;
        if (kind === 'deadlock-free') {
            const held = words.held(marking);
            if (held.length) left = fill(T.how.left, { left: listed(T, held, MOST_THINGS, T.words.list) });
        }
    }
    const out = { kind, status, lead: '', say: fill(own(say, variant ? `${status}.${variant}` : status) ?? say[status], slots), why: '', how: null, left };
    if (status === 'unknown') {
        out.lead = goal && own(T.questions, goal) ? T.lead.unknown : '';
        out.why = v.method ? countWhy(T, 'stopped', states) : T.why.unusable; // no method: the engine never searched
        return out;
    }
    out.lead = answerOf(T, goal, kind, status);
    const found = kind === 'reachable' ? status === 'proved' : status === 'refuted' && kind !== 'reachable';
    if (variant === 'empty') return out;
    if (v.method === 'structural') out.why = T.why.structure;
    else if (!found || kind === 'live') out.why = v.method === 'exhaustive' ? countWhy(T, 'all', states) : '';
    if (found && kind !== 'live' && variant !== 'never') out.how = howOf(T, words, v, intro);
    return out;
}

// ---- totals that never change, and the situations a model can get into ----

/**
 * What analysis.invariants (or pflow_invariants) found.
 * @param {Array<{coefficients: Object, value: number}>} laws
 */
export function plainTotals(T, laws, { words, goal = null, truncated = false }) {
    const out = { kind: 'totals', status: 'proved', lead: '', say: '', why: '', how: null, left: '' };
    if (!laws.length) {
        if (truncated) return { ...out, status: 'unknown', lead: goal && own(T.questions, goal) ? T.lead.unknown : '', say: T.kinds.totals.unknown, why: T.why['stopped.uncounted'] };
        return { ...out, status: 'none', say: T.kinds.totals.none };
    }
    out.lead = answerOf(T, goal, 'totals', 'proved');
    out.say = fill(T.kinds.totals[laws.length > 1 ? 'proved.many' : 'proved'], { totals: listed(T, laws.map((l) => words.total(l.coefficients, l.value)), MOST_TOTALS, T.words.totals) });
    out.why = truncated ? `${T.why.structure} ${T.why.partlist}` : T.why.structure;
    return out;
}

/**
 * What a search of the situations found.
 * @param {{states: number, complete: boolean, endless: boolean, stops: number, never: string[]}} r
 */
export function plainSituations(T, r, { words }) {
    const S = T.situations;
    const one = r.states === 1;
    const say = [r.endless ? S.endless : fill(!r.complete ? S.stopped : one ? S['all.one'] : S.all, { states: num(r.states) })];
    if (r.complete && !r.endless) {
        if (!r.stops) say.push(one ? S['goes_on.one'] : S.goes_on);
        else say.push(one ? S['stops.one'] : fill(S.stops, { n: num(r.stops) }));
        if (r.never.length) say.push(fill(S.never, { steps: listed(T, r.never.map(words.stepQuoted), MOST_THINGS, T.words.list) }));
    }
    return { kind: 'situations', status: r.complete && !r.endless ? 'proved' : 'unknown', lead: '', say: say.join(' '), why: '', how: null, left: '' };
}

/** An answer as one string, the way the hosted tools give it. */
export function plainText(T, a) {
    const W = T.words;
    const steps = a.how?.steps.map((step, i) => fill(W.step, { i: i + 1, step })) ?? [];
    if (a.how?.more) steps.push(fill(T.how.more, { n: num(a.how.more) }));
    return [a.lead, a.say, a.why, a.how ? a.how.intro + (steps.length ? ` ${steps.join(W.steps)}.` : '') : '', a.left].filter(Boolean).join(' ');
}

// ---- results only the page draws: a run over time, a best move ----

const rough = (T, v, range = 0) => { if (v !== 0 && Math.abs(v) < range * 1e-3) return T.run.nearly; const r = Number(v.toPrecision(3)); return Math.abs(r) >= 1000 ? num(Math.round(r)) : String(r); };

function plainRun(T, art, words) {
    const { x, series } = art.data;
    const R = T.run;
    if (!Array.isArray(x) || x.length < 2 || !Array.isArray(series) || !series.length || series.some((s) => s.group || !Array.isArray(s.values) || !words.knowsPlace(s.name))) return null;
    const rows = series.map((s) => {
        const from = s.values[0], to = s.values[s.values.length - 1];
        const at = s.values.reduce((best, v, i) => (v > s.values[best] ? i : best), 0);
        const peak = s.values[at];
        const range = Math.max(...s.values) - Math.min(...s.values);
        const key = range < 1e-9 ? 'same' : peak > Math.max(from, to) + range * 0.05 ? 'peak' : 'change';
        return { range, text: fill(R[key], { name: words.place(s.name), from: rough(T, from, range), to: rough(T, to, range), peak: rough(T, peak), when: rough(T, x[at]) }) };
    });
    const top = rows.map((r, i) => ({ ...r, i })).sort((a, b) => b.range - a.range || a.i - b.i).slice(0, 4);
    const runs = Number(art.source?.args?.runs) || 1;
    const why = art.source?.command === 'sim.ode' ? R.smooth : art.source?.command === 'sim.ssa' ? fill(runs > 1 ? R.random : R['random.one'], { runs: num(runs) }) : '';
    return { kind: 'run', status: 'ran', lead: '', say: fill(R.changes, { t: rough(T, x[x.length - 1]), changes: top.map((r) => r.text).join(T.words.totals) }), why, how: null, left: '' };
}

function plainMove(T, art, words) {
    const d = art.data;
    const M = T.move;
    if (typeof d.transition !== 'string' || !words.knowsStep(d.transition) || typeof d.value !== 'number') return null;
    const step = words.step(d.transition);
    const base = { kind: 'move', status: d.exact ? 'proved' : 'unknown', lead: '', why: '', how: null, left: '' };
    if (d.exact !== true) return { ...base, say: fill(M.estimate, { step }) };
    const best = fill(M.best, { step });
    const why = d.nodes > 0 ? fill(M.searched, { nodes: num(d.nodes) }) : '';
    if (d.value === 0) return { ...base, say: `${M.even} ${best}`, why };
    const side = Object.entries(isObj(art.source?.args?.sides) ? art.source.args.sides : {}).find(([, s]) => Math.sign(Number(s)) === Math.sign(d.value))?.[0];
    return { ...base, say: side ? `${fill(M.ahead, { side: idWords(side) })} ${best}` : best, why };
}

// ---- a result's artifacts ----

const VALUE = / = (-?\d+)$/;

/**
 * What one artifact says in plain words, as a list of answers. Empty when it says nothing of its own (the steps of a
 * counterexample its verdict already tells); null when the table does not know it.
 * @param {any} T
 * @param {any} art
 * @param {{net?: any, vocabulary?: any, goal?: string|null}} [o]  net: the net the artifact came from
 * @returns {Array<any>|null}
 */
export function plainArtifact(T, art, { net, vocabulary, goal = null } = {}) {
    const d = art?.data;
    if (!isObj(d)) return null;
    const command = art.source?.command ?? '';
    const words = wordsOf(T, net, vocabulary);
    const one = (a) => (a ? [a] : null);
    if (d.kind === 'timeseries') return one(plainRun(T, art, words));
    if (command === 'game.move' && d.kind === 'report') return one(plainMove(T, art, words));
    if (command === 'analysis.verify') {
        if (d.kind === 'trace') return [];
        if (!Array.isArray(d.verdicts)) return null;
        const all = d.verdicts.map((v) => plainVerdict(T, v, { words, states: d.state_count, goal }));
        return all.length && all.every(Boolean) ? all : null;
    }
    if (command === 'analysis.reach') {
        const target = art.source.args?.to;
        const ask = (status, more) => plainVerdict(T, { property: { kind: 'reachable', target }, status, ...more }, { words, states: Number(d.states ?? d.state_count) || 0, goal });
        if (d.kind === 'trace') {
            const trace = (Array.isArray(d.steps) ? d.steps : []).map((s) => s.transition).filter(Boolean);
            const evidence = `firing sequence: ${trace.length ? trace.join(' → ') : ALREADY}`;
            return one(ask('proved', { method: 'exhaustive', evidence }));
        }
        if (d.answer === 'yes') return [];
        if (d.answer === 'no') return one(ask('refuted', { method: d.method === 'invariant' ? 'structural' : 'exhaustive' }));
        if (d.answer === 'unknown') return one(ask('unknown', { method: 'partial' }));
        return null;
    }
    if (command === 'analysis.reachability') {
        if (d.kind !== 'report') return [];
        if (!(d.states > 0) || !Array.isArray(d.deadlocks)) return null;
        return [plainSituations(T, { states: d.states, complete: d.truncated === false && d.bounded === true, endless: d.bounded === false, stops: d.deadlocks.length, never: Array.isArray(d.never_fired) ? d.never_fired : [] }, { words })];
    }
    if (command === 'analysis.invariants') {
        if (d.kind !== 'sets') return [];
        if (art.source.args?.kind === 't' || !Array.isArray(d.sets) || !/^P-/.test(art.title ?? '')) return null;
        const laws = d.sets.map((s) => ({ coefficients: s.weights, value: Number(VALUE.exec(s.label ?? '')?.[1] ?? NaN) }));
        return laws.every((l) => isObj(l.coefficients) && Number.isFinite(l.value)) ? [plainTotals(T, laws, { words, goal })] : null;
    }
    return null;
}

/**
 * A whole result: the answers of its artifacts in the order the question was worked out, only the first with a Yes or a No.
 * @returns {{answers: any[], known: boolean}}  known: whether any of it could be said in plain words
 */
export function plainResult(T, artifacts, o = {}) {
    const answers = [];
    for (const art of artifacts || []) {
        const got = plainArtifact(T, art, o);
        if (got) answers.push(...got);
    }
    answers.forEach((a, i) => { if (i) a.lead = ''; });
    return { answers, known: answers.length > 0 };
}

/** A warning a card carries, said without the modelling words; null when the table has no sentence for it (show it as it is). */
export function plainWarning(T, text) {
    return T.warnings.find((w) => String(text).startsWith(w.starts))?.say ?? null;
}

// ---- markup ----

const esc = (s) => String(s ?? '')
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');

function answerHtml(T, a) {
    const steps = a.how?.steps ?? [];
    const how = !a.how ? '' : `<p>${esc(a.how.intro)}</p>${steps.length ? `<ol class="pv-plain-steps">${steps.map((s) => `<li>${esc(s)}</li>`).join('')}</ol>` : ''}${a.how.more ? `<p>${esc(fill(T.how.more, { n: num(a.how.more) }))}</p>` : ''}`;
    return `<div class="pv-plain-answer" data-kind="${esc(a.kind)}" data-status="${esc(a.status)}">
        <p class="pv-plain-say">${a.lead ? `<strong>${esc(a.lead)}</strong> ` : ''}${esc(a.say)}</p>${a.why ? `<p>${esc(a.why)}</p>` : ''}${how}${a.left ? `<p>${esc(a.left)}</p>` : ''}</div>`;
}

/**
 * A result in plain words as HTML, with the line about the model once at its end; '' when none of it is known.
 * @param {any} T
 * @param {any[]} artifacts
 * @param {{net?: any, vocabulary?: any, goal?: string|null, note?: boolean}} [o]
 */
export function plainHtml(T, artifacts, { note = true, ...o } = {}) {
    const { answers, known } = plainResult(T, artifacts, o);
    return known ? `<div class="pv-plain">${answers.map((a) => answerHtml(T, a)).join('')}${note ? `<p class="pv-plain-note">${esc(T.model_note)}</p>` : ''}</div>` : '';
}

/** The engine's own answer, closed until it is asked for. */
export const engineHtml = (inner) => `<details class="pv-engine-said"><summary>What the engine said</summary><div class="pv-engine-body">${inner}</div></details>`;

/**
 * One drawn artifact (petri-results.js renderArtifact) with its plain answer: on top of what is shown today, and at the
 * outcome level with what is shown today closed under it. A plot is the answer's own picture, so it stays open.
 * Unchanged when there is no table or the table does not know the artifact.
 * @param {any} T  plain-answers.json, or null when it could not be read
 * @param {any} art
 * @param {{svg?: string, html: string, plotData?: any}} drawn
 * @param {{net?: any, goal?: string|null, outcome?: boolean, note?: boolean}} [o]  note: false where the line about the model was said already
 */
export function withPlain(T, art, drawn, { outcome = false, ...o } = {}) {
    const said = T ? plainHtml(T, [art], o) : '';
    if (!said) return drawn;
    return { ...drawn, html: said + (outcome && drawn.html ? engineHtml(drawn.html) : drawn.html) };
}

/** withPlain for the windows that draw artifacts one at a time: the table read once, the level read at each call. */
export async function plainDrawer() {
    const T = await loadPlain().catch(() => null);
    return (art, drawn, o = {}) => withPlain(T, art, drawn, { ...o, outcome: !atModelDepth() });
}

/** Say an opened link's strip (petri-link-open.js linkStripHtml) in plain words at the outcome level, and in its own elsewhere. */
export function levelStrip(T, strip, outcome) {
    const say = (el, text) => {
        if (!el) return;
        if (el.dataset.engineText === undefined) el.dataset.engineText = el.textContent;
        el.textContent = outcome && text ? text : el.dataset.engineText;
    };
    for (const chip of strip.querySelectorAll('.pv-link-chip')) say(chip, own(T.strip, chip.dataset.status));
    const kind = strip.querySelector('.pv-link-chip')?.dataset.status;
    say(strip.querySelector('.pv-link-net'), own(T.strip, `about.${kind}`));
    say(strip.querySelector('[data-act="net-alone"]'), T.strip.alone);
}
