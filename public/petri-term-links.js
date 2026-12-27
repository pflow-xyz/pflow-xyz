// petri-term-links.js — a modelling term in a result links to the page that explains it, with a model that shows it
// (docs/roadmap-rubric.md item 2.2). Which word is about which term, and each term's page, come from petri-terms.js, which
// `make terms` writes from the server's own glossary: there is no second table here.
//
// Only words the engine wrote are looked at: a verdict's property kind, a field of a report, the title a command gave its
// artifact. A name a person gave (a place called "deadlock") never becomes a link. The first use of a term in a result is
// the link, and a result has a few at most.
//
// The outcome level is free of modelling terms, so a link there is plain text: an <a> with no href, which the keyboard
// passes over and a screen reader reads as text. setTermLinks turns them on and off when the level changes.
import { FIELD_TERMS, KIND_TERMS, TERMS } from './petri-terms.js';

/** The most terms one result links. */
export const MOST_TERMS = 4;

const esc = (s) => String(s ?? '')
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
const lookup = (table, key) => (typeof key === 'string' && Object.hasOwn(table, key) ? table[key] : null);

/** The term a verdict's property kind is about ("deadlock-free" is about "deadlock"), or null. */
export const kindTerm = (kind) => lookup(KIND_TERMS, kind);

/** The term a field of a command's report is about, or null. analysis.reachability answers with pflow_reachability's fields. */
export function fieldTerm(command, field) {
    const tool = /^analysis\.(\w+)$/.exec(command ?? '');
    return tool ? lookup(lookup(FIELD_TERMS, `pflow_${tool[1]}`) ?? {}, field) : null;
}

/** Whether the page is at a depth that shows modelling terms (the shell's model and math levels, and any page with no shell). */
export function atModelDepth(doc = globalThis.document) {
    return doc?.getElementById?.('editor-wrapper')?.dataset?.level !== 'outcome';
}

/**
 * The links of ONE result: `link(term, text)` is the text as HTML, linked when it is the first use of a term it knows and
 * there is room for one more. Share one linker among a result's artifacts.
 * @param {{most?: number, on?: boolean}} [o]  on: false draws them as plain text until setTermLinks turns them on
 * @returns {(term: string|null, text: string) => string}
 */
export function termLinker({ most = MOST_TERMS, on = atModelDepth() } = {}) {
    const used = new Set();
    return (term, text) => {
        const t = lookup(TERMS, term);
        if (!t || used.has(term) || used.size >= most) return esc(text);
        used.add(term);
        const about = `${t.label}: what it means, and a model that shows it (opens in a new tab)`;
        return `<a class="pv-term" data-term="${esc(t.iri)}"${on ? ` href="${esc(t.iri)}"` : ''} target="_blank" rel="noopener" title="${esc(about)}">${esc(text)}</a>`;
    };
}

/**
 * An artifact's title as HTML. The commands that analyse a net title what they store with the term ("Reachability graph")
 * or with the property it refutes ("Counterexample 0: deadlock-free").
 * @param {any} art
 * @param {(term: string|null, text: string) => string} link
 */
export function titleHtml(art, link) {
    const title = String(art?.title ?? '');
    if (!/^analysis\./.test(art?.source?.command ?? '')) return esc(title);
    const refuted = /^(Counterexample \d+: )([\w-]+)$/.exec(title);
    if (refuted) return esc(refuted[1]) + link(kindTerm(refuted[2]), refuted[2]);
    for (const [term, { label }] of Object.entries(TERMS)) {
        if (title === label || title.startsWith(`${label} `)) return link(term, label) + esc(title.slice(label.length));
    }
    return esc(title);
}

/** Turn every term link under `root` on, or into plain text. */
export function setTermLinks(root, on) {
    for (const a of root.querySelectorAll('a.pv-term')) {
        if (on) a.setAttribute('href', a.dataset.term);
        else a.removeAttribute('href');
    }
}
