// Parts and joins: the composition as cards with ports on them. Pick a port and the
// legal joins light up; pick a lit one and the two are joined. The view the page opens
// on, and the only one it shows, at the outcome and model levels.
//
// The canvas is parts-canvas.js, the module the MCP App page draws too; this file is
// its host. Legality is the registry's, through the store (state.js linkCandidates and
// actions) and model.js, as in every view; a run is the registry's; what a failed run
// says is the server's read-back (readback.js), shown as it came.
//
// At the outcome level the canvas speaks plainly: no modelling term, and no text the
// registry wrote for people who know the terms (its reasons, its notes). The checks that
// hold this are in scripts/views-smoke.ts and parts_test.ts.

import { CATALOG, SCENARIOS, RULE_CITES, FLATTEN_CITES, defaultLinks, exportBundle, linkKey, liveScenario } from '../model.js';
import { linkCandidates } from '../state.js';
import { partsCanvas, runFailed, CANVAS_CSS, CANVAS_WORDS } from '../parts-canvas.js';
import { plainName } from '../a11y-text.js';
import { announce, requestFocus } from '../a11y-bus.js';

// --- the words ------------------------------------------------------------------------------------

const spoken = (id) => String(id).replace(/[/:_]+/g, ' ');
const refName = (r) => `${r.subnet} ${spoken(r.port)}`;
// The library calls a one-case process a saga; its own caveat glosses it: one saga is one case.
const everyday = (text) => String(text).replace(/\bsaga\b/g, 'case');
const JOIN = { event: 'happen together', token: 'share one count', data: 'one only reads', guard: 'one waits' };

/** The page's own words: it asks the registry in the page, so nothing is ever "being asked". */
const PAGE = { ...CANVAS_WORDS, asking: () => '', joining: () => '', running: () => '', changing: '', ref: (r) => `${r.subnet}:${r.port}` };
PAGE.link = (l) => `${PAGE.ref(l.from)} to ${PAGE.ref(l.to)}`;

export const PLAIN = {
  ...PAGE,
  links: 'Joins',
  scenarios: 'See what happens when…',
  idle: 'Pick a port to see where it can be joined.',
  noLinks: 'Nothing is joined yet. Pick a port to see where it can go.',
  noPorts: 'This part has no ports.',
  ref: refName,
  link: (l) => `${refName(l.from)} and ${refName(l.to)}`,
  kind: (kind) => JOIN[kind] || kind,
  port: (port) => spoken(port.id),
  direction: (port) => (port.target === 'transition' ? 'step' : 'count'),
  part: (part) => part.id,
  partHint: (part) => (part.available ? `Add or remove ${part.id}` : `${part.id} is not available`),
  about: () => '',
  portName: (port, subnet, target, kind) => `${subnet.id} ${spoken(port.id)}, a ${target === 'transition' ? 'step' : 'count'}${kind ? `, can be joined here: ${kind}` : ''}`,
  can: (ref, n) => `${ref} can be joined in ${n} way${n === 1 ? '' : 's'}. Pick one of the lit ports.`,
  cannot: (ref) => `${ref} has nothing here it can be joined to.`,
  stopped: (r) => `It stopped at step ${r.stopped_at + 1}: “${spoken(r.stopped_step)}” could not happen.`,
  title: everyday,
  expect: (e) => `${e.pass ? 'As expected' : 'Not as expected'}: ${everyday(e.says)}.`,
  note: () => '',
  held: 'It went as expected.',
  early: 'It stopped early.',
  missed: (n) => `${n === 1 ? 'One thing' : `${n} things`} did not go as expected.`,
};

/** What snap.js says while a join is dragged or walked to by keyboard, in the same words. */
const PLAIN_SNAP = {
  label: refName,
  kind: PLAIN.kind,
  ok: (candidate) => `these can be joined (${PLAIN.kind(candidate.link.kind)})`,
  refused: () => 'these two cannot be joined',
};

/** What just changed, for the status line and (at the outcome level) the live region. */
export function changeText(event, w = PLAIN) {
  switch (event?.type) {
    case 'link-added': return `Joined ${w.link(event.link)}: ${w.kind(event.link.kind)}.`;
    case 'link-removed': return event.link ? `Took apart ${w.link(event.link)}.` : 'Took one join apart.';
    case 'links-reset': return 'The first joins are back.';
    case 'links-cleared': return 'Nothing is joined now.';
    case 'instance-added': return `Added ${event.id}.`;
    case 'instance-removed': return `Removed ${event.id}, and the joins that ended there.`;
    case 'refused': return w === PLAIN ? 'That change is not possible here, so nothing changed.' : event.error.message;
    default: return undefined;
  }
}

// --- the host -------------------------------------------------------------------------------------

let ctx = null;               // the ctx of the last drawing: a gesture outlives a redraw
let plain = false;
let status = { text: '', tone: '' };
let line = null;              // the status line's node
let composition = '';         // which one the canvas's gesture and last run are about
let replay = null;            // {result, at}: the run being stepped through
let watching = null;

const compositionOf = (c) => JSON.stringify([c.orders.instances, c.orders.links.map(linkKey)]);

function say(text, tone = '') {
  status = { text, tone };
  paintStatus();
  announce(text);
}
function paintStatus() {
  if (!line) return;
  line.textContent = status.text;
  if (status.tone) line.dataset.tone = status.tone; else delete line.dataset.tone;
}

const canvas = partsCanvas({
  model: () => {
    const { subnets, links, instances } = ctx.orders;
    return {
      subnets: subnets.map((s) => ({ id: s.id, net_type: s.netKind, ports: s.ports })),
      links, instances, catalog: CATALOG,
      // A run is about parts by name: without one of them there is nothing to run.
      scenarios: SCENARIOS.filter((x) => x.script.every((m) => instances.includes(m.slice(0, m.indexOf('/'))))),
    };
  },
  say,
  redraw: () => ctx.rerender(),
  candidates: (ref) => linkCandidates(ref).filter((c) => c.ok),
  join: (link) => { ctx.actions.addLink(link); },
  unjoin: (index) => ctx.actions.removeLink(index),
  toggle: (id) => { ctx.actions.toggleExtra(id); },
  run: ({ id }) => { replay = null; return { ...liveScenario(id) }; },
  // A tap picks; the page's drag starts here too, except by touch, where a finger on a port scrolls the page.
  drawn: (button, ref) => ctx.snap.port(button, ref, { touchDrag: false }),
  marked: (subnet, port) => !!port.transition && replayed().includes(`${subnet.id}/${port.transition}`),
  more: (result) => [...told(result), ...replayPart(result)],
}, PAGE);

// --- a failed run, in the server's words ------------------------------------------------------------

function told(result) {
  if (!runFailed(result)) return [];
  if (!result.told) {
    result.told = { state: 'asking' };
    const shown = () => canvas.state.result === result && ctx.shown();
    // Loaded when a run first fails: nothing on the first screen needs it.
    import('../readback.js').then(({ readBack }) => readBack(exportBundle(), result.steps.map((s) => s.member))).then(
      (words) => { result.told = { state: 'told', ...words }; if (shown()) announce(words.run.join(' ')); },
      (e) => { result.told = { state: 'silent', why: e.message }; },
    ).then(() => { if (shown()) ctx.rerender(); });
  }
  const { el } = ctx;
  const t = result.told;
  if (t.state === 'asking') return [el('p', { class: 'note', id: 'told' }, 'Putting what happened into words…')];
  if (t.state === 'silent') return [el('p', { class: 'note', id: 'told' }, `The words for this run could not be fetched${plain ? '' : ` (${t.why})`}. What is above and the replay below came from the engine in this page.`)];
  return [
    el('div', { id: 'told', class: 'told' }, t.run.map((text) => el('p', {}, text))),
    el('details', {}, el('summary', {}, 'Everything it says about these parts'), el('pre', {}, t.all)),
    el('p', { class: 'note' }, t.note),
  ];
}

// --- the replay ---------------------------------------------------------------------------------------

const stepWords = (step) => plainName(step.flat || step.member);

/** The members of the step the replay is at: their ports are marked on the cards. */
function replayed() {
  const step = replay && replay.result === canvas.state.result ? replay.result.steps[replay.at] : null;
  return step ? String(step.flat || step.member).replace(/^(fused|wire):/, '').split('+') : [];
}

/** What a step changed, from the counts the run went through. */
function changes(result, at) {
  const before = result.markings?.[at], after = result.markings?.[at + 1];
  if (!before || !after) return [];
  return Object.keys(after).filter((k) => after[k] !== before[k]).map((k) => `${plainName(k)} ${before[k]} → ${after[k]}`);
}

function stepText(result, at) {
  const step = result.steps[at];
  const head = `Step ${at + 1} of ${result.steps.length}: ${stepWords(step)}`;
  return step.enabled === false ? `${head} could not happen, so the run stopped here.` : `${head}.`;
}

function goTo(result, at) {
  if (!replayed().length) requestFocus('replay-next'); // the button that was pressed is about to go
  replay = { result, at };
  announce(`${stepText(result, at)} ${changes(result, at).join(', ')}`);
  ctx.rerender();
}

function replayPart(result) {
  const { el } = ctx;
  if (replay?.result !== result) {
    return [el('div', { class: 'row' }, el('button', { type: 'button', id: 'replay', 'data-key': 'replay', onclick: () => goTo(result, 0) }, 'Replay it step by step'))];
  }
  const { at } = replay, last = result.steps.length - 1;
  // aria-disabled, not disabled: a disabled button drops the focus of the person who just pressed it.
  const move = (key, label, to) => el('button', { type: 'button', 'data-key': `replay-${key}`, 'aria-disabled': to < 0 || to > last ? 'true' : null, onclick: () => { if (to >= 0 && to <= last) goTo(result, to); } }, label);
  const moved = changes(result, at);
  return [el('div', { class: 'replay', id: 'replaying', role: 'group', 'aria-label': 'Replay' },
    el('p', { class: result.steps[at].enabled === false ? 'fail' : null }, stepText(result, at)),
    moved.length ? el('ul', { class: 'moved' }, moved.map((m) => el('li', {}, m))) : null,
    el('div', { class: 'row' }, move('back', 'Back', at - 1), move('next', 'Next', at + 1),
      el('button', { type: 'button', 'data-key': 'replay-close', onclick: () => { replay = null; requestFocus('replay'); ctx.rerender(); } }, 'Close')))];
}

// --- the view -----------------------------------------------------------------------------------------

const DEEPER = {
  outcome: ['model', 'Go deeper: the rules behind each join'],
  model: ['math', 'Go deeper: the same parts in ten mathematical pictures'],
};

export default {
  id: 'parts',
  short: 'Parts',
  title: 'Parts and joins',
  consumes: ['bundle.state'],
  noToolbar: true,
  /** What the page announces for a change, where its own sentence (a11y-text.js) would use modelling terms. */
  says: (event) => (plain ? changeText(event) : undefined),
  convention: {
    summary: 'Each part of the composition is a card, and the ports it declares are the buttons on it: a square is a transition, a circle is a place. A line is a link: solid for an event, heavy for tokens, dashed for data, dotted for a guard. Picking a port asks bundle.candidates which links are legal from it and lights those; the scenarios are bundle.run.',
    honesty: [
      'Which part is drawn where is layout: the order is the order the parts were added in, and carries no meaning.',
      'The ports on a card are the ones the part declares. What is inside the part is not drawn; the math level has the views that draw it.',
      'The outcome level\'s names for the four link kinds ("happen together", "share one count", "one only reads", "one waits") are this page\'s wording, not the registry\'s.',
      'What a failed run says comes from the server\'s read-back (POST /api/notation), about the net go-pflow flattens this composition to.',
    ],
    cites: [RULE_CITES.endpoint, RULE_CITES.legal, ...FLATTEN_CITES],
  },
  render(c) {
    ctx = c;
    plain = c.level === 'outcome';
    canvas.state.words = plain ? PLAIN : PAGE;
    const { el, root } = c;
    root.append(el('style', {}, CANVAS_CSS));
    if (c.example !== 'orders') {
      c.note('The Connect-4 example is a search plan: an ordered list of pieces, with no parts to join. The Operad and Spiders views draw it.', 'na');
      c.emit('na', 'parts');
      return;
    }
    const now = compositionOf(c);
    if (now !== composition) { canvas.forget(); replay = null; composition = now; }
    const changed = c.event && changeText(c.event, canvas.state.words);
    if (changed) status = { text: changed, tone: c.event.type === 'refused' ? 'warn' : '' };
    else if (!status.text || c.event?.type === 'level') status = { text: canvas.state.words.idle, tone: '' };

    line = el('p', { class: 'status', id: 'parts-status' });
    paintStatus();
    const box = el('div', { class: 'canvas' });
    const first = defaultLinks().map(linkKey).sort().join();
    const [deeper, invitation] = DEEPER[c.level] || [];
    root.append(el('div', { class: 'pc' },
      plain ? el('p', { class: 'intro' }, 'Each card is one part of a small shop. The buttons on it are its ports: the spots where it can be joined to another part. Pick a port, and the spots it can be joined to light up.') : null,
      line, box,
      el('div', { class: 'row' },
        c.orders.links.map(linkKey).sort().join() === first ? null : el('button', { type: 'button', id: 'first-joins', 'data-key': 'first-joins', onclick: () => c.actions.resetLinks() }, 'Put the first joins back'),
        deeper ? el('button', { type: 'button', id: 'go-deeper', 'data-key': 'go-deeper', onclick: () => c.actions.setLevel(deeper) }, invitation) : null)));
    if (plain) c.snap.words?.(PLAIN_SNAP);
    canvas.mount(box);
    canvas.draw();
    for (const s of c.orders.subnets) {
      if (!plain) c.hover(box.querySelector(`[data-subnet="${s.id}"]`).firstElementChild, c.info.subnetInfo(s));
      c.emit('subnet', s.id, { pattern: s.pattern });
      for (const p of s.ports) c.emit('port', `${s.id}:${p.id}`, { target: p.target });
    }
    for (const l of c.orders.links) c.emit('link', l.key, { kind: l.kind });
    // The wires are drawn from where the ports are, so they are drawn again when that changes.
    watching?.disconnect();
    if (typeof ResizeObserver !== 'undefined') { watching = new ResizeObserver(() => canvas.wire()); watching.observe(box); }
  },
};

if (typeof window !== 'undefined' && window.addEventListener) window.addEventListener('keydown', (e) => { if (e.key === 'Escape') canvas.cancel(); });
