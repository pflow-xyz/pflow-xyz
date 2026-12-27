// petri-place.js — placement: four questions in, a starting point out (docs/ONBOARDING-DESIGN.md section 5,
// docs/roadmap-rubric.md item 1.5). No DOM, no storage, no model: the table is data (public/placement.json), a
// starting point is a sum over its weights, and a person's answers live in the link and nowhere else:
//
//   /#place=goal:workflow,depth:built,code:go,ai:claude
//
// The fragment is shareable and resettable, and nothing about the person reaches the server (a fragment is never
// sent). It sits beside #view= (petri-viewspec.js parseLocation reads the hash the same way), so a link can carry
// both. Any question can be skipped; a skip takes the question's default.
//
// What uses it: the first screen and the Connect window (petri-shell-guide.js), and the shell's boot, which opens at
// the depth the link names (petri-shell-ui.js). The MCP tutorial's `place` step (roadmap item 1.4) reads the same table.

/** Words that belong to the model depth and below. None may show on the first screen at the outcome depth. */
export const MODEL_TERMS = Object.freeze(['petri', 'place', 'places', 'transition', 'transitions', 'token', 'tokens', 'arc', 'arcs',
    'marking', 'markings', 'firing', 'fire', 'fires', 'invariant', 'invariants', 'reachability', 'reachable', 'net', 'nets', 'siphon', 'inhibitor',
    'siphons', 'inhibitors', 'traps', 'firings', 'fired', 'deadlock', 'deadlocks', 'exhaustive', 'structural', 'state', 'live', 'liveness',
    'bounded', 'unbounded', 'unreachable']);

/** The words an engine's verdict is given in. A lesson may teach them ("Proved, refuted, unknown"), so they are not model terms; an answer in plain words (petri-plain.js) uses none of them either. */
export const VERDICT_TERMS = Object.freeze(['proved', 'refuted', 'counterexample', 'counterexamples', 'states', 'verdict', 'verdicts']);

/** The model-depth words (or the words of `terms`) in a text, lower case, in the order found (empty when the text is plain). */
export function modelTerms(text, terms = MODEL_TERMS) {
    const found = [];
    for (const w of String(text).toLowerCase().match(/[a-z]+/g) || []) if (terms.includes(w) && !found.includes(w)) found.push(w);
    return found;
}

const isObj = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
const ID = /^[a-z][a-z0-9-]{0,23}$/;

/** A table that can be used, or a thrown TypeError that says what is wrong with it. */
export function checkTable(table) {
    if (!isObj(table) || table.version !== 1 || !Array.isArray(table.questions)) throw new TypeError('placement: not a version 1 table');
    for (const q of table.questions) {
        if (!ID.test(q?.id) || !Array.isArray(q.answers) || !q.answers.some((a) => a.id === q.default)) throw new TypeError(`placement: question ${q?.id} needs answers and a default among them`);
        for (const a of q.answers) {
            if (!ID.test(a?.id)) throw new TypeError(`placement: ${q.id} has an answer with a bad id`);
            for (const p of Object.keys(a.weights || {})) if (!isObj(table.personas?.[p])) throw new TypeError(`placement: ${q.id}:${a.id} weighs ${p}, which is not in the table`);
        }
    }
    if (!isObj(table.personas?.[table.tie])) throw new TypeError('placement: the tie goes to a starting point that is not in the table');
    for (const [id, p] of Object.entries(table.personas)) {
        if (typeof table.paths?.[p.path] !== 'string' || typeof table.levels?.[p.entry] !== 'string') throw new TypeError(`placement: ${id} names a path or a level that is not in the table`);
        if (p.level && !table.questions.some((q) => q.id === 'depth' && q.answers.some((a) => a.level === p.level))) throw new TypeError(`placement: ${id} opens at ${p.level}, which no answer about depth gives`);
    }
    return table;
}

/** The answers a fragment carries: {goal: 'workflow', ...}. Unknown questions and answers are dropped, never trusted. */
export function parsePlace(hash, table) {
    let h;
    try { h = new URLSearchParams(String(hash ?? '').replace(/^#/, '')); } catch { return {}; }
    const raw = h.get('place');
    const out = {};
    if (!raw) return out;
    for (const pair of raw.split(',').slice(0, 16)) {
        const i = pair.indexOf(':');
        if (i < 1) continue;
        const q = pair.slice(0, i);
        const a = pair.slice(i + 1);
        if (!ID.test(q) || !ID.test(a)) continue;
        if (table && !table.questions.find((x) => x.id === q)?.answers.some((x) => x.id === a)) continue;
        out[q] = a;
    }
    return out;
}

/** `goal:workflow,depth:built` for the answers given, in the table's question order. A skipped question is left out. */
export function formatPlace(answers, table) {
    return table.questions.filter((q) => q.answers.some((a) => a.id === answers?.[q.id])).map((q) => `${q.id}:${answers[q.id]}`).join(',');
}

/** The hash with these answers in it and everything else in it kept (a #view= stays). '' when nothing is left. */
export function withPlace(hash, answers, table) {
    const parts = String(hash ?? '').replace(/^#/, '').split('&').filter((p) => p && !p.startsWith('place='));
    const place = formatPlace(answers, table);
    if (place) parts.push(`place=${place}`);
    return parts.length ? `#${parts.join('&')}` : '';
}

/** The shell level a fragment asks for: the depth it names, else the level its starting point opens at, else null. */
export function placedLevel(hash, table) {
    const given = parsePlace(hash, table);
    if (given.depth) return table.questions.find((q) => q.id === 'depth').answers.find((x) => x.id === given.depth).level ?? null;
    return table.personas[place(table, given).persona].level ?? null;
}

/**
 * The starting point for some answers. Every field is read from the table; this function adds only the sum.
 * @returns {{answers: object, given: string[], persona: string, name: string, level: string, start: string[],
 *   path: string, pathTitle: string, words: string, toolchain: string|null, example: string|null, status: string|null,
 *   note: string|null, reasons: string[]}}
 */
export function place(table, given = {}) {
    checkTable(table);
    const answers = {};
    const picked = {};
    const score = {};
    const reasons = [];
    const said = [];
    for (const q of table.questions) {
        const hit = q.answers.find((a) => a.id === given?.[q.id]);
        const a = hit || q.answers.find((x) => x.id === q.default);
        if (hit) said.push(q.id);
        answers[q.id] = a.id;
        picked[q.id] = a;
        for (const [p, w] of Object.entries(a.weights || {})) score[p] = (score[p] || 0) + w;
        if (hit && a.because) reasons.push(a.because); // a reason is something the person said, never a default
    }
    // The highest sum wins; a tie, or no weight at all, goes to the table's tie.
    let persona = table.tie;
    let best = 0;
    let tied = false;
    for (const id of Object.keys(table.personas)) {
        const s = score[id] || 0;
        if (s > best) { best = s; persona = id; tied = false; } else if (s === best && s > 0) tied = true;
    }
    if (tied) persona = table.tie;
    const p = table.personas[persona];
    // Explore needs nothing. Converse needs an assistant: without one the start is Explore alone.
    const start = [table.levels.L0];
    if (picked.ai?.assistant && table.levels.L1) start.push(table.levels.L1);
    return {
        answers, given: said, persona, name: p.name,
        // the depth the person asked for, then the one the starting point opens at, then the question's default
        level: (said.includes('depth') ? null : p.level) ?? picked.depth?.level ?? 'outcome',
        start, path: p.path, pathTitle: table.paths[p.path], words: p.words,
        toolchain: picked.code?.toolchain ?? null,
        example: p.example ?? null, status: p.status ?? null, note: p.note ?? null,
        reasons,
    };
}

/**
 * The chip's two lines, as the design writes them. `level` is the depth the page is at now (the shell's level), which
 * the person or an agent may have changed since the placement chose one; the chip says what is true now.
 */
export function chipText(pl, level = pl.level) {
    return {
        line: `Start here: ${pl.start.join(', then ')}   ·   Path: ${pl.pathTitle}   ·   Words: ${pl.words}   ·   Depth: ${level}`,
        because: pl.reasons.length ? `Because: ${pl.reasons.join('; ')}.` : 'Because: nothing is answered yet, so this is where everyone starts.',
    };
}
