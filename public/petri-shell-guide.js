// petri-shell-guide.js — the two windows that take the place of the old landing page (docs/ide-shell.md section 9):
//
//   examples   the example models, as cards that open a net (with the one recorded question about it) in the IDE
//   connect    how to connect your own Claude (or any MCP client) and drive this page, plus the book, blog, ontology, GitHub
//
// Both are modals of the shell's registry (petri-shell.js ViewRegistry), so the palette ("Open Examples"), the center bar's
// buttons and an MCP `show` of the same name reach them. Neither calls a model: pflow.xyz makes no server-side model calls;
// people bring their own AI and connect it over MCP. No inline handler or style attribute (docs/ide-shell.md section 6).
//
// The cards are the ones scripts/gen-example-cards.mjs writes into index.html's #pf-examples <template> from
// public/examples.json: plain links (/?cid=…#view=…), so they work with the page's scripts off and a card's recorded view
// opens through the same link-open path as a shared link.

import { h } from './petri-shell-views.js';
import { checkTable, chipText, formatPlace, parsePlace, place, withPlace } from './petri-place.js';

/** The one sentence the first screen opens on. The words are public/status.json's `pitch` (cmd/webserver/status_test.go). */
export const PITCH = "Describe a system in plain words and get back a model you can read, an engine's answer on whether it holds, and a Lean proof of what holds.";

let tableP = null;
/** The placement table (public/placement.json), fetched once. Rejects when it is missing or not usable. */
export function placementTable(fetchFn = globalThis.fetch) {
    return (tableP ||= fetchFn('/placement.json').then((r) => { if (!r.ok) throw new Error(`placement.json: ${r.status}`); return r.json(); }).then(checkTable)
        .catch((e) => { tableP = null; throw e; }));
}
let statusP = null;
const statusFile = () => (statusP ||= fetch('/status.json').then((r) => (r.ok ? r.json() : null)).catch(() => null));

/** Where a person goes to read more. Order is the order shown. */
export const LINKS = Object.freeze([
    { href: 'https://book.pflow.xyz', title: 'The book', text: 'A worked introduction to Petri nets: the formalism, the solvers, and the models taken apart step by step.' },
    { href: 'https://blog.stackdump.com', title: 'The blog', text: 'Technical notes on Petri nets and the systems built on them.' },
    { href: 'https://ontology.pflow.xyz', title: 'The ontology', text: 'The terms, patterns and definitions behind the models, as open data (CC0) you can browse and query.' },
    { href: 'https://github.com/pflow-xyz/pflow-xyz', title: 'GitHub', text: 'The editor, the engines and the checks you can re-run yourself. MIT.' },
    { href: '/compose.html', title: 'Compose', text: 'Snap parts together into one system and see it in ten categorical views.' },
]);

/** The loop pflow runs, in the order a person meets it. The words are public/status.json's, held there by cmd/webserver/status_test.go: change that file first. */
export const LOOP = Object.freeze([
    { step: 'Describe', text: 'Tell your assistant what the system does, in plain words: an order queue, two philosophers sharing forks, a bridge that moves a token between chains.' },
    { step: 'Build', text: 'Your assistant writes the model with the pflow tools, or joins ready-made parts. The model is short enough to read line by line, which is how you check that it says what you meant.' },
    { step: 'Check', text: 'An engine, not an estimate, answers: can it get stuck, what does it always conserve, what changes when one rate moves. When a property fails you get a firing sequence anyone can replay.' },
    { step: 'Prove', text: 'The properties that hold come back as a Lean file that Lean itself checks: what the model conserves is proved for a net of any size, "never stuck" is proved for nets small enough to enumerate, and a net too large to enumerate answers "unknown", never a pass.' },
]);

/** The connector steps. `copy` is the text a Copy button puts on the clipboard. */
export const CONNECT_STEPS = Object.freeze([
    { title: 'Claude (web, desktop, mobile)', text: 'Customize, then Connectors, add a custom connector, and paste the URL. No sign-in is needed to start.', copy: 'https://pflow.xyz/mcp' },
    { title: 'Claude Code', text: 'One command:', copy: 'claude mcp add --transport http pflow https://pflow.xyz/mcp' },
    { title: 'On your own machine, offline', text: 'The same engine as an MCP server, with no account and no network:', copy: 'npx @pflow-xyz/pflow-mcp' },
]);

/** The card grid from the page's #pf-examples template, or null when the page has none (a copy of the shell on another page). */
export function exampleCards(doc = document) {
    const tpl = doc.getElementById('pf-examples');
    if (!tpl?.content) return null;
    const grid = tpl.content.cloneNode(true);
    // The modal covers the page: a plain navigation is the right thing for a card (the new net replaces this one).
    return grid;
}

/** One example as the first screen offers it: the picture, the name and the table's own plain sentence. */
function firstCard(id, offer, place, doc = document) {
    const card = doc.getElementById('pf-examples')?.content?.querySelector(`.model-card[data-example="${id}"]`);
    const link = card?.querySelector('a.model-card-main');
    if (!link) return null;
    const img = card.querySelector('img');
    const proof = card.querySelector('.model-card-proof');
    // The answers go along in the link, so the example opens at the depth this starting point does.
    const main = h('a', { class: 'pf-first-card', href: `${link.getAttribute('href')}${place ? `&place=${place}` : ''}` },
        img ? h('img', { alt: '', src: img.getAttribute('src'), loading: 'lazy' }) : null,
        h('span', { class: 'pf-first-body' }, h('b', { text: card.dataset.title || id }), h('span', { text: offer || '' })));
    if (!proof) return [main];
    // What was proved, and by what: the card's own words, written from the certificate.
    return [main, h('p', { class: 'pf-note pf-first-proof' }, h('a', { href: proof.getAttribute('href'), text: proof.textContent }), ` ${proof.dataset.note}`)];
}

/**
 * The block that sits where a landing page would (docs/roadmap-rubric.md item 1.5): the pitch, the placement chip with
 * its four questions, and the first thing to open for the person's goal. The answers live in the link (#place=...):
 * nothing is stored and nothing is sent. Choosing a depth sets the shell's level.
 * @param {{shell: any, open: (evt: object) => any, loc?: Location, hist?: History}} o
 */
export function startBlock({ shell, open, loc = globalThis.location, hist = globalThis.history }) {
    const chipLine = h('p', { class: 'pf-chip-line' });
    const chipWhy = h('p', { class: 'pf-chip-why' });
    const questions = h('div', { class: 'pf-place-qs' });
    const details = h('details', { class: 'pf-place' }, h('summary', { text: 'Four quick questions (skip any)' }), questions);
    const first = h('div', { class: 'pf-first' });
    const root = h('section', { class: 'pf-start', 'aria-label': 'Start here' },
        h('h2', { class: 'pf-pitch', text: PITCH }),
        h('p', { class: 'pf-note', text: 'pflow.xyz asks no AI of its own. You bring yours, and it works the engines here; everything is open and can be re-run.' }),
        h('div', { class: 'pf-chip', role: 'status' }, chipLine, chipWhy), details, first,
        h('p', { class: 'pf-start-more' },
            h('button', { class: 'pf-btn', type: 'button', text: 'All examples', on: { click: () => open({ view: 'examples' }) } }),
            h('button', { class: 'pf-btn', type: 'button', text: 'Connect your assistant', on: { click: () => open({ view: 'connect' }) } })));

    placementTable().then(async (table) => {
        const draw = async () => {
            const given = parsePlace(loc.hash, table);
            const pl = place(table, given);
            const chip = chipText(pl, shell.level);
            chipLine.textContent = chip.line;
            chipWhy.textContent = chip.because;
            const items = [];
            if (pl.example) items.push(...(firstCard(pl.example, table.personas[pl.persona].offer, formatPlace(given, table)) || []));
            if (pl.note) items.push(h('p', { class: 'pf-note', text: pl.note }));
            if (pl.status) {
                const path = (await statusFile())?.paths?.find((x) => x.id === pl.status);
                if (path?.text) items.push(h('p', { class: 'pf-note', text: path.text }));
            }
            first.replaceChildren(...items);
        };
        const answer = (qid, aid) => {
            const given = parsePlace(loc.hash, table);
            const before = place(table, given).level;
            if (aid) given[qid] = aid; else delete given[qid];
            const hash = withPlace(loc.hash, given, table);
            try { hist.replaceState(hist.state, '', `${loc.pathname}${loc.search}${hash}`); } catch { /* a sandboxed page: the answers last until reload */ }
            const { level } = place(table, given);
            if (qid === 'depth' || level !== before) shell.setLevel(level);
            draw();
        };
        const given = parsePlace(loc.hash, table);
        questions.replaceChildren(...table.questions.map((q) => {
            const sel = h('select', { class: 'pf-select', id: `pf-place-${q.id}`, 'data-question': q.id },
                h('option', { value: '', text: 'Skip' }),
                ...q.answers.map((a) => h('option', { value: a.id, text: a.text, selected: given[q.id] === a.id })));
            sel.addEventListener('change', () => answer(q.id, sel.value));
            return h('label', { class: 'pf-place-q', for: `pf-place-${q.id}` }, h('span', { text: q.text }), sel);
        }));
        details.open = Object.keys(given).length === 0;
        // The chip's Depth follows the level wherever it is changed (the level switch, pflow_level, a tour).
        const off = shell.subscribe?.((e) => { if (e.kind !== 'level') return; if (!root.isConnected) { off?.(); return; } draw(); });
        await draw();
    }).catch(() => {
        chipLine.textContent = 'Start with an example, or connect your assistant.';
    });
    return root;
}

const examples = {
    type: 'examples', kind: 'modal', level: 'outcome', title: 'Examples',
    summary: () => 'example models that open in the editor, each with one recorded question',
    render(host) {
        const cards = exampleCards();
        host.replaceChildren(
            h('p', { class: 'pf-note', text: 'Each one is a saved net with a content-addressed ID. A card opens the net together with one recorded question about it, computed in your browser; "Open the canvas" opens the net alone.' }),
            cards || h('p', { class: 'pf-empty', text: 'No examples on this page.' }));
    },
};

function copyButton(text) {
    const b = h('button', { class: 'pf-btn', type: 'button', text: 'Copy' });
    b.addEventListener('click', async () => {
        try { await navigator.clipboard.writeText(text); b.textContent = 'Copied'; } catch { b.textContent = 'Select and copy'; }
        setTimeout(() => { b.textContent = 'Copy'; }, 1500);
    });
    return b;
}

const connect = {
    type: 'connect', kind: 'modal', level: 'outcome', title: 'Connect your Claude',
    summary: () => 'how to connect your own AI to pflow.xyz over MCP, and where to read more',
    render(host, _payload, ctx) {
        const steps = CONNECT_STEPS.map((s) => h('section', { class: 'pf-group' },
            h('h3', { class: 'pf-h', text: s.title }),
            h('p', { text: s.text }),
            h('div', { class: 'pf-copyrow' }, h('code', { class: 'pf-code', text: s.copy }), copyButton(s.copy))));
        void ctx;
        host.replaceChildren(
            h('p', { text: 'Describe a system, get back a proof that has been checked. pflow.xyz makes no model calls of its own: you bring your own AI, and it works the engines here over MCP.' }),
            h('ol', { class: 'pf-list' }, LOOP.map((l) => h('li', {}, h('b', { text: `${l.step}. ` }), l.text))),
            h('p', { class: 'pf-note', text: 'A proof is about the model, so it is only as good as the match between the model and your system. Everything here is open source and re-runnable.' }),
            h('h3', { class: 'pf-h', text: 'Connect' }), ...steps,
            h('h3', { class: 'pf-h', text: 'Drive this page' }),
            h('p', { text: 'With the connector added, sign in, open File > Link to Claude in this page, then ask Claude to show you something: "list my pflow tabs, put a coffee-shop net on this one, switch to the math level and walk me through its invariants." It can open panels, point at places and transitions, and narrate a tour; you stay in control of the level of detail.' }),
            h('p', {}, h('a', { class: 'pf-btn', href: '/mcp.html', text: 'Full connector instructions and tool list' })),
            h('h3', { class: 'pf-h', text: 'Read more' }),
            h('ul', { class: 'pf-list' }, LINKS.map((l) => h('li', {}, h('a', { href: l.href, text: l.title }), ` — ${l.text}`))));
    },
};

export const GUIDE_VIEWS = [examples, connect];

export function registerGuide(registry) {
    for (const v of GUIDE_VIEWS) registry.register(v);
    return registry;
}
