// The parts-and-joins canvas: parts as cards, their ports as buttons, the joins as
// wires. Pick a port and the legal joins light up; pick a lit one and they are joined.
//
// ONE SOURCE, TWO PLACES. compose/views/parts.js draws it as a view of compose.html,
// and the server writes this file into the MCP App page (cmd/webserver/mcp_canvas.go,
// mcpapp/canvas.html), which must be one self-contained document. So this file
// imports nothing, asks the network for nothing, and names nothing outside itself:
// what differs between the two places comes in as `host`.
//
// It decides nothing. Which joins are legal, what an edit makes and what a run does are
// the host's to ask (compose.html: bundle.* through model.js and state.js; the MCP App:
// the pflow_bundle_* tools). Everything from a composition reaches the DOM as text, never
// as markup: a composition can be written by anyone.
//
// host:
//   model()                 {subnets, links, issues, catalog, instances, scenarios}, as it is now
//   say(text, tone)         the status line; tone '', 'warn' or 'bad'
//   redraw()                draw again (it calls draw(), at once or later)
//   candidates(ref)         the legal joins from a port: [{ref, link: {kind, from, to}}]
//   join(link, current)     make a join; unjoin(index); toggle(id, current) a part of the catalog
//   run(scenario)           {completed, stopped_at, stopped_step, steps, expect}
//   drawn(button, ref)      optional: a port was drawn
//   marked(subnet, port)    optional: is this port part of what is being shown?
//   more(result)            optional: what to add under a run's result
// Those that ask may answer later (a promise). `current()` is false once the person has moved on.

/** The canvas's own words. A host may give others (views/parts.js does, at the outcome level). */
export const CANVAS_WORDS = {
  parts: 'Parts', links: 'Links', scenarios: 'Run a scenario',
  idle: 'Pick a port to see where it can go.',
  noLinks: 'No links yet. Pick a port to see where it can go.',
  noPorts: 'This part declares no ports yet.',
  ref: (r) => `${r.subnet}.${r.port}`,
  link: (l) => `${CANVAS_WORDS.ref(l.from)} to ${CANVAS_WORDS.ref(l.to)}`,
  kind: (kind) => kind,
  port: (port) => port.id,
  direction: (port) => port.kind || '',
  part: (part) => `${part.id} (${part.pattern})`,
  partHint: (part) => part.reason || part.why || part.pattern,
  about: (subnet) => subnet.net_type || '',
  portName: (port, subnet, target, kind) => `${port.id}, ${target} port of ${subnet.id}${kind ? `, can take a ${kind} link` : ''}`,
  asking: (ref) => `Asking which links ${ref} can take…`,
  can: (ref, n) => `${ref} can take ${n} link${n === 1 ? '' : 's'}. Pick one of the lit ports.`,
  cannot: (ref) => `${ref} has no legal link in this composition.`,
  joining: (link) => `Linking ${link}…`,
  changing: 'Changing the parts…',
  title: (text) => text,
  running: (title) => `Running: ${title}…`,
  ran: 'It ran to the end.',
  stopped: (r) => `It stopped at step ${r.stopped_at + 1}, ${r.stopped_step}${r.why ? `: ${r.why}` : '.'}`,
  expect: (e) => `${e.pass ? 'Holds' : 'Does not hold'}: ${e.says} (${e.place} is ${e.actual}, expected ${e.op} ${e.n})`,
  note: (note) => note,
  held: 'Everything it expected held.',
  early: 'It stopped early.',
  missed: (n) => `${n} expectation${n === 1 ? '' : 's'} did not hold.`,
};

/** Did a run end somewhere other than where its scenario said it would? */
export const runFailed = (r) => !r.completed || (r.expect || []).some((e) => !e.pass);

/** The canvas's styles, under one class, on the host's own colours. */
export const CANVAS_CSS = `
.pc * { box-sizing: border-box; }
.pc { color: var(--fg); display: flex; flex-direction: column; gap: 12px; }
.pc h1, .pc h2, .pc h3, .pc p, .pc ul { margin: 0; }
.pc h1 { font-size: var(--font-heading-md-size, 16px); font-weight: var(--font-weight-semibold, 600); }
.pc h2 { font-size: var(--font-heading-xs-size, 12px); font-weight: var(--font-weight-semibold, 600); color: var(--fg3); }
.pc ul { padding: 0; list-style: none; }
.pc button {
  font: inherit; color: inherit; cursor: pointer; min-height: 44px; min-width: 44px; padding: 4px 10px;
  background: transparent; border: 1px solid var(--edge); border-radius: var(--r-md);
}
.pc button:hover:not(:disabled) { background: var(--bg2); }
.pc button:focus-visible { outline: 2px solid var(--ring); outline-offset: 1px; }
.pc button:disabled { cursor: default; opacity: .5; }
.pc button[aria-pressed="true"] { background: var(--info-bg); border-color: var(--info); }
.pc .bar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.pc .bar h1 { margin-right: auto; }
.pc .status { min-height: 1.4em; color: var(--fg2); }
.pc .status[data-tone="bad"] { color: var(--bad); }
.pc .status[data-tone="warn"] { color: var(--warn); }
.pc .row { display: flex; flex-wrap: wrap; gap: 6px; }
.pc section { display: flex; flex-direction: column; gap: 6px; }
.pc [hidden] { display: none !important; }
.pc .canvas { display: flex; flex-direction: column; gap: 12px; }
.pc .board { position: relative; }
.pc .parts { display: grid; gap: 28px; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); align-items: start; }
.pc .wires { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; overflow: visible; z-index: 2; }
.pc .wires path { fill: none; stroke: var(--info); stroke-width: 1.5; opacity: .8; }
.pc .wires path[data-kind="data"] { stroke-dasharray: 6 4; }
.pc .wires path[data-kind="guard"] { stroke: var(--warn); stroke-dasharray: 2 4; stroke-linecap: round; }
.pc .wires path[data-kind="token"] { stroke: var(--ok); stroke-width: 2.5; }
.pc .part { background: var(--bg3); border: 1px solid var(--edge2); border-radius: var(--r-lg); padding: 8px; display: flex; flex-direction: column; gap: 6px; min-width: 0; }
.pc .part h3 { font-size: var(--font-text-sm-size, 14px); font-weight: var(--font-weight-semibold, 600); overflow-wrap: anywhere; }
.pc .part .sub { color: var(--fg3); font-size: var(--font-text-xs-size, 12px); }
.pc .ports { display: flex; flex-direction: column; gap: 4px; }
.pc .port { width: 100%; text-align: left; display: flex; align-items: center; gap: 6px; background: var(--bg2); border-color: var(--edge2); position: relative; z-index: 3; }
.pc .port .name { overflow-wrap: anywhere; min-width: 0; flex: 1; }
.pc .port .meta { color: var(--fg3); font-size: var(--font-text-xs-size, 12px); white-space: nowrap; }
.pc .port .shape { flex: none; width: 10px; height: 10px; border: 1.5px solid var(--fg2); }
.pc .port .shape[data-target="place"] { border-radius: 50%; }
.pc .port[data-lit] { border-color: var(--info); border-width: 2px; background: var(--info-bg); }
.pc .port[data-lit] .meta { color: var(--fg); font-weight: var(--font-weight-semibold, 600); }
.pc .port[data-marked] { border-color: var(--warn); border-width: 2px; }
.pc .board[data-linking] .port:not([data-lit]):not([aria-pressed="true"]) { opacity: .45; }
.pc .joins li { display: flex; align-items: center; gap: 8px; }
.pc .joins .what { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.pc .joins .kind { color: var(--fg3); }
.pc .empty { color: var(--fg3); }
.pc .result { background: var(--bg3); border: 1px solid var(--edge2); border-radius: var(--r-md); padding: 8px; display: flex; flex-direction: column; gap: 4px; overflow-wrap: anywhere; }
.pc .result .pass { color: var(--ok); }
.pc .result .fail { color: var(--bad); }
.pc .result .note { color: var(--fg2); }
.pc .issues { background: var(--bad-bg); border-radius: var(--r-md); padding: 8px; }
`;

export function partsCanvas(host, words = CANVAS_WORDS) {
  const SVG = 'http://www.w3.org/2000/svg';
  const s = { from: null, lit: null, result: null, generation: 0, words };
  let box = null;           // the nodes of the last mount
  let ports = new Map();    // port key -> its button, in the last drawing

  const keyOf = (ref) => JSON.stringify([ref.subnet, ref.port]);
  const same = (a, b) => !!a && !!b && keyOf(a) === keyOf(b);

  function el(tag, props = {}, ...kids) {
    const node = document.createElement(tag);
    for (const [key, value] of Object.entries(props)) {
      if (value === undefined || value === null || value === false) continue;
      if (key === 'onclick') node.onclick = value;
      else if (key === 'class') node.className = value;
      else if (key === 'dataset') Object.assign(node.dataset, value);
      else node.setAttribute(key, value === true ? '' : String(value));
    }
    node.append(...kids.filter((k) => k !== null && k !== undefined));
    return node;
  }

  /** Put the canvas's empty sections in `root`; draw() fills them. */
  function mount(root) {
    const section = (id, items, cls) => {
      const h = el('h2', { id: `${id}-h` });
      return { h, items, node: el('section', { id, class: cls, 'aria-labelledby': `${id}-h`, hidden: true }, h, items) };
    };
    const wires = document.createElementNS(SVG, 'svg');
    wires.setAttribute('id', 'wires');
    wires.setAttribute('class', 'wires');
    wires.setAttribute('aria-hidden', 'true');
    const cards = el('div', { id: 'parts', class: 'parts' });
    box = {
      palette: section('palette', el('div', { id: 'palette-items', class: 'row' })),
      issues: el('div', { id: 'issues', class: 'issues', hidden: true }),
      board: el('div', { id: 'board', class: 'board' }, wires, cards), wires, cards,
      links: section('links', el('ul', { id: 'links-items' }), 'joins'),
      scenarios: section('scenarios', el('div', { id: 'scenario-items', class: 'row' })),
      result: el('div', { id: 'result', class: 'result', hidden: true }),
    };
    root.append(box.palette.node, box.issues, box.board, box.links.node, box.scenarios.node, box.result);
  }

  const show = (node, on) => { if (on) node.removeAttribute('hidden'); else node.setAttribute('hidden', ''); };

  function draw() {
    const m = host.model(), w = s.words;
    box.palette.h.textContent = w.parts;
    box.links.h.textContent = w.links;
    box.scenarios.h.textContent = w.scenarios;

    show(box.palette.node, !!m.catalog);
    box.palette.items.replaceChildren(...(m.catalog || []).map((part) => el('button', {
      type: 'button', class: 'part-switch', 'aria-pressed': String(m.instances.includes(part.id)), disabled: !part.available,
      title: w.partHint(part), dataset: { key: `part:${part.id}`, part: part.id }, onclick: () => toggle(part.id),
    }, w.part(part))));

    const issues = m.issues || [];
    show(box.issues, issues.length > 0);
    box.issues.replaceChildren(...issues.map((i) => el('p', {}, typeof i === 'string' ? i : i.message || JSON.stringify(i))));

    drawParts(m, w);

    const links = m.links || [];
    show(box.links.node, true);
    box.links.items.replaceChildren(...(links.length ? links.map((link, i) => el('li', {},
      el('span', { class: 'what' }, w.link(link), ' ', el('span', { class: 'kind' }, `(${w.kind(link.kind)})`)),
      el('button', { type: 'button', 'aria-label': `Remove the link ${w.link(link)}`, dataset: { key: `remove:${keyOf(link.from)}:${keyOf(link.to)}`, removeLink: String(i) }, onclick: () => host.unjoin(i) }, 'Remove')))
      : [el('li', { class: 'empty' }, w.noLinks)]));

    const scenarios = m.scenarios || [];
    show(box.scenarios.node, scenarios.length > 0);
    box.scenarios.items.replaceChildren(...scenarios.map((x) => el('button', {
      type: 'button', dataset: { key: `scenario:${x.id}`, scenario: x.id }, onclick: () => run(x),
    }, w.title(x.title || x.id))));

    drawResult(w);
    wire();
  }

  function drawParts(m, w) {
    const lit = new Map((s.lit || []).map((c) => [keyOf(c.ref), c]));
    if (s.from) box.board.dataset.linking = ''; else delete box.board.dataset.linking;
    ports = new Map();
    box.cards.replaceChildren(...(m.subnets || []).map((subnet) => {
      const buttons = (subnet.ports || []).map((port) => {
        const ref = { subnet: subnet.id, port: port.id };
        const key = keyOf(ref);
        const kind = lit.get(key)?.link.kind;
        const target = port.target === 'transition' || port.transition ? 'transition' : 'place';
        const b = el('button', {
          type: 'button', class: 'port', 'aria-pressed': String(same(s.from, ref)),
          'aria-label': w.portName(port, subnet, target, kind ? w.kind(kind) : ''),
          dataset: { key: `port:${key}`, ref: key, ...(kind ? { lit: kind } : {}), ...(host.marked?.(subnet, port) ? { marked: '' } : {}) },
          onclick: () => pick(ref),
        }, el('span', { class: 'shape', dataset: { target } }), el('span', { class: 'name' }, w.port(port)), el('span', { class: 'meta' }, kind ? w.kind(kind) : w.direction(port)));
        ports.set(key, b);
        host.drawn?.(b, ref);
        return b;
      });
      const about = w.about(subnet);
      return el('article', { class: 'part', dataset: { subnet: subnet.id } },
        el('h3', {}, subnet.id),
        about ? el('p', { class: 'sub' }, about) : null,
        buttons.length ? el('div', { class: 'ports' }, ...buttons) : el('p', { class: 'empty' }, w.noPorts));
    }));
  }

  function drawResult(w) {
    const r = s.result;
    show(box.result, !!r);
    if (!r) { box.result.replaceChildren(); return; }
    const note = r.note ? w.note(r.note) : '';
    box.result.replaceChildren(
      el('h3', {}, w.title(r.title)),
      el('p', {}, r.completed ? w.ran : w.stopped(r)),
      ...(r.expect || []).map((e) => el('p', { class: e.pass ? 'pass' : 'fail' }, w.expect(e))),
      ...(note ? [el('p', { class: 'note' }, note)] : []),
      ...(host.more?.(r) || []));
  }

  /** The wires, from where the ports are now: call it again when the board changes size. */
  function wire() {
    if (!box) return;
    const origin = box.board.getBoundingClientRect();
    const paths = [];
    for (const link of host.model().links || []) {
      const a = ports.get(keyOf(link.from));
      const b = ports.get(keyOf(link.to));
      if (!a || !b) continue;
      const ra = a.getBoundingClientRect();
      const rb = b.getBoundingClientRect();
      const y1 = ra.top + ra.height / 2 - origin.top;
      const y2 = rb.top + rb.height / 2 - origin.top;
      let x1, x2, c1, c2;
      if (rb.left >= ra.right) { x1 = ra.right; x2 = rb.left; const d = Math.max(14, (x2 - x1) / 2); c1 = x1 + d; c2 = x2 - d; }
      else if (ra.left >= rb.right) { x1 = ra.left; x2 = rb.right; const d = Math.max(14, (x1 - x2) / 2); c1 = x1 - d; c2 = x2 + d; }
      else { x1 = ra.right; x2 = rb.right; c1 = x1 + 10; c2 = x2 + 10; } // stacked: bow out through the margin
      x1 -= origin.left; x2 -= origin.left; c1 -= origin.left; c2 -= origin.left;
      const path = document.createElementNS(SVG, 'path');
      path.setAttribute('d', `M${x1} ${y1} C${c1} ${y1} ${c2} ${y2} ${x2} ${y2}`);
      path.dataset.kind = link.kind;
      paths.push(path);
    }
    box.wires.replaceChildren(...paths);
  }

  // ---- what the person does --------------------------------------------------------------------

  /** Let go of the port that was picked. Whatever was asked for it is out of date. */
  function letGo() { s.generation++; s.from = null; s.lit = null; }

  /** Forget the gesture and the last run: the composition has changed. */
  function forget() { letGo(); s.result = null; }

  /** Escape: true when there was a picked port to let go of. */
  function cancel() {
    if (!s.from) return false;
    letGo();
    host.say(s.words.idle);
    host.redraw();
    return true;
  }

  /** Ask the host for something and use the answer, unless the person has moved on. */
  async function ask(question, use = () => {}) {
    const generation = ++s.generation;
    const current = () => generation === s.generation;
    try {
      const answer = await question(current);
      if (current()) use(answer);
    } catch (error) {
      if (!current()) return;
      letGo();
      host.redraw();
      host.say(error.message, 'bad');
    }
  }

  function pick(ref) {
    const w = s.words;
    const target = s.from && (s.lit || []).find((c) => same(c.ref, ref));
    if (target) {
      host.say(w.joining(w.link(target.link)));
      return ask((current) => host.join(target.link, current));
    }
    if (same(s.from, ref)) return cancel();
    s.from = ref;
    s.lit = null;
    host.say(w.asking(w.ref(ref)));
    const asked = ask(() => host.candidates(ref), (found) => {
      s.lit = found;
      host.say(found.length ? w.can(w.ref(ref), found.length) : w.cannot(w.ref(ref)));
      host.redraw();
    });
    host.redraw();
    return asked;
  }

  function toggle(id) {
    host.say(s.words.changing);
    return ask((current) => host.toggle(id, current));
  }

  function run(scenario) {
    const w = s.words, title = scenario.title || scenario.id;
    s.from = null;
    s.lit = null;
    host.say(w.running(title));
    const asked = ask(() => host.run(scenario), (answer) => {
      s.result = { ...answer, title: answer.title || title, note: scenario.note, why: (answer.steps || [])[answer.stopped_at]?.why };
      const missed = (answer.expect || []).filter((e) => !e.pass).length;
      host.say(missed ? w.missed(missed) : answer.completed ? w.held : w.early, runFailed(answer) ? 'warn' : '');
      host.redraw();
    });
    host.redraw();
    return asked;
  }

  return { state: s, mount, draw, wire, forget, cancel, pick, run };
}
