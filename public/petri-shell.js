// petri-shell.js — the IDE shell's core: a registry of view types, the layout of the docks, and the one entry point
// every result goes through (docs/ide-shell.md). No DOM, no network, no model: deno tests it directly
// (petri-shell_test.ts), and petri-shell-ui.js draws what it decides.
//
// The idea in four lines. A VIEW TYPE is a name plus a declared kind: a `panel` that lives in a dock (left, center,
// right, bottom) or a `modal` that opens over everything. open(evt) takes a `show` event (the shape the MCP tab-push
// run delivers: docs/design/tab-push.md) or the same object built by a local action, finds the view type, and opens it
// where it declared. A new view is one registry entry; the layout code never learns its name.
//
// Rules this file keeps:
//   * An event naming a type nobody registered still shows: a generic `result` modal with its note and params, so a
//     newer MCP server's view degrades to text instead of failing.
//   * A pushed net is NEVER part of the persisted layout. The layout stores only which panels are open and where; a
//     reload reopens them empty and each one reads the live canvas (a private push is held in memory, nowhere else).
//   * Caps match tab-push: a net of at most 256 KiB, a note of at most 1000 characters.

export const DOCKS = Object.freeze(['left', 'center', 'right', 'bottom']);
export const KINDS = Object.freeze(['panel', 'modal']);
/** The width below which every dock folds into one tab bar (petri-shell.css uses the same number). */
export const PHONE_MAX = 760;
/**
 * How much of the machinery a person sees. `outcome`: a question and its answer in plain words, no Petri-net terms.
 * `model`: the net itself (canvas, notation, outline, simulation). `math`: the structure underneath (invariants,
 * reachability, categorical views). A view declares its level; the shell shows only views at or above... at or below the
 * level it is set to (outcome shows outcome views; math shows all). Stepping DOWN a level means asking for more detail.
 */
export const LEVELS = Object.freeze(['outcome', 'model', 'math']);
export const levelIndex = (l) => LEVELS.indexOf(l);
export const MAX_TARGETS = 50;
export const MAX_STEPS = 30;
export const LAYOUT_KEY = 'pflow_shell_layout';
export const MAX_NET_BYTES = 256 << 10;
export const MAX_NOTE = 1000;

const TYPE_RE = /^[a-z][a-z0-9-]{0,39}$/;
const isObj = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);

// ---------------------------------------------------------------------------
// The registry of view types
// ---------------------------------------------------------------------------

/**
 * A view type's declaration:
 *   type       lower-case name, the same string an MCP `show` event carries as `view`
 *   kind       'panel' | 'modal'
 *   dock       panels only: where it opens by default ('left' | 'center' | 'right' | 'bottom')
 *   title      the tab or dialog heading
 *   singleton  panels only, default true: opening it again reuses the panel (and replaces its payload)
 *   live       default true: with no net in the event the view reads the canvas's current net
 *   render     (host: HTMLElement, payload, ctx) => void | {update?(payload), dispose?()}   (the UI layer calls it)
 *   summary    optional (payload) => string for the shell's state() (what an agent may read back)
 *   level      'outcome' | 'model' (default) | 'math': the least detail at which the view is shown (see LEVELS)
 *   pinned     the canvas only: already on the page, never placed in a dock
 */
export class ViewRegistry {
    constructor() { this.defs = new Map(); }

    register(def) {
        if (!isObj(def)) throw new TypeError('a view type is an object');
        const { type, kind } = def;
        if (typeof type !== 'string' || !TYPE_RE.test(type)) throw new TypeError(`view type ${JSON.stringify(type)}: lower-case letters, digits and hyphens, starting with a letter`);
        if (!KINDS.includes(kind)) throw new TypeError(`view ${type}: kind must be one of ${KINDS.join(', ')}`);
        if (kind === 'panel' && !DOCKS.includes(def.dock)) throw new TypeError(`view ${type}: dock must be one of ${DOCKS.join(', ')}`);
        if (typeof def.render !== 'function') throw new TypeError(`view ${type}: render(host, payload, ctx) is required`);
        if (def.level !== undefined && !LEVELS.includes(def.level)) throw new TypeError(`view ${type}: level must be one of ${LEVELS.join(', ')}`);
        const full = Object.freeze({ singleton: true, live: true, title: type, level: 'model', ...def });
        this.defs.set(type, full);
        return full;
    }

    has(type) { return this.defs.has(type); }
    get(type) { return this.defs.get(type) || null; }

    /** What the registry offers, for a `hello` event, the palette and the docs: sorted by type. */
    types() {
        return [...this.defs.values()]
            .map((d) => ({ type: d.type, kind: d.kind, level: d.level, ...(d.kind === 'panel' ? { dock: d.dock } : {}), title: d.title }))
            .sort((a, b) => a.type.localeCompare(b.type));
    }
}

// ---------------------------------------------------------------------------
// Planning an open: a `show` event in, what to open out (pure)
// ---------------------------------------------------------------------------

/** The id of a panel instance: the type for a singleton, `type:n` for the nth of a kind that may repeat. */
export function instanceId(def, n = 0) {
    return def.singleton === false && n > 0 ? `${def.type}:${n}` : def.type;
}

const clip = (s, n) => (typeof s === 'string' ? s.slice(0, n) : '');

/**
 * Decide what an event opens. Returns {ok:true, plan} or {ok:false, error}. The plan:
 *   {type, def, kind, dock, payload: {net?, cid?, params, note, request_id}, fallback}
 * `fallback` is true when the type was not registered and the generic `result` modal stands in for it.
 */
export function planOpen(registry, evt) {
    if (!isObj(evt)) return { ok: false, error: 'an event is an object' };
    const view = evt.view;
    if (typeof view !== 'string' || !TYPE_RE.test(view)) return { ok: false, error: 'view: a lower-case name' };
    if (evt.params !== undefined && !isObj(evt.params)) return { ok: false, error: 'params: an object' };
    if (evt.net !== undefined) {
        if (!isObj(evt.net)) return { ok: false, error: 'net: an object' };
        if (JSON.stringify(evt.net).length > MAX_NET_BYTES) return { ok: false, error: `net: more than ${MAX_NET_BYTES >> 10} KiB` };
    }
    if (evt.cid !== undefined && (typeof evt.cid !== 'string' || evt.cid.length > 128)) return { ok: false, error: 'cid: a string' };
    // A stored net arrives with both: `net` is its bytes and `cid` names them (cmd/webserver/tabs.go mcpShow, recorded in
    // testdata/tab-teach/show-cid.json). A cid alone is a stored composition (the categorical view).
    const params = isObj(evt.params) ? evt.params : {};
    const note = clip(evt.note, MAX_NOTE);
    // `auto`: the event asks for a result (an MCP push, or a local action with settings), so a view runs at once; a plain
    // open of a panel waits for the person to press Run.
    const auto = evt.request_id !== undefined || evt.net !== undefined || evt.cid !== undefined || Object.keys(params).length > 0;
    const payload = { auto, params, note, ...(evt.net !== undefined ? { net: evt.net } : {}), ...(evt.cid !== undefined ? { cid: evt.cid } : {}), ...(typeof evt.request_id === 'string' ? { request_id: evt.request_id.slice(0, 64) } : {}) };
    let def = registry.get(view);
    let fallback = false;
    if (!def) {
        def = registry.get('result');
        if (!def) return { ok: false, error: `no view type ${view}` };
        fallback = true;
        payload.title = view;
        payload.text = note || JSON.stringify(params, null, 2).slice(0, MAX_NOTE);
    }
    return { ok: true, plan: { type: def.type, def, kind: def.kind, dock: def.kind === 'panel' ? def.dock : null, payload, fallback } };
}

// ---------------------------------------------------------------------------
// The layout (pure, serialisable, no payloads)
// ---------------------------------------------------------------------------

export const DEFAULT_SIZES = Object.freeze({ left: 240, right: 340, bottom: 280 });
export const SIZE_LIMITS = Object.freeze({ left: [160, 560], right: [220, 720], bottom: [120, 720] });

export function emptyLayout() {
    return { v: 1, docks: { left: [], center: [], right: [], bottom: [] }, active: { left: null, center: null, right: null, bottom: null }, sizes: { ...DEFAULT_SIZES }, phone: 'canvas', level: 'model' };
}

/**
 * The layout a first visit to a bare `/` gets: the outcome level, with the Answer panel as the centre (it holds the
 * pitch and the placement chip until something has been explained). docs/roadmap-rubric.md item 1.5.
 */
export function firstLayout() {
    const out = emptyLayout();
    out.docks.center.push({ id: 'answer', type: 'answer' });
    out.active.center = 'answer';
    out.level = 'outcome';
    return out;
}

/**
 * Whether this visit opens on the outcome level: nothing is remembered (a person who chose a level keeps it) and the
 * link names no model, view or tab (someone who opens a model asked to see one).
 * @param {{search?: string, hash?: string, stored?: any}} o
 */
export function opensOnOutcome({ search = '', hash = '', stored = null } = {}) {
    if (stored) return false;
    let q;
    let f;
    try { q = new URLSearchParams(String(search)); f = new URLSearchParams(String(hash).replace(/^#/, '')); } catch { return false; }
    if (['cid', 'data', 'v', 'tab', 'route'].some((k) => q.has(k))) return false;
    return !f.has('view');
}

const clamp = (n, [lo, hi]) => Math.min(hi, Math.max(lo, Math.round(n)));

/** A layout read from storage, made safe: unknown docks, types and sizes are dropped, never trusted. */
export function sanitizeLayout(raw, registry) {
    const out = emptyLayout();
    if (!isObj(raw) || raw.v !== 1) return out;
    const seen = new Set();
    for (const dock of DOCKS) {
        const list = isObj(raw.docks) && Array.isArray(raw.docks[dock]) ? raw.docks[dock] : [];
        for (const item of list.slice(0, 12)) {
            if (!isObj(item) || typeof item.id !== 'string' || typeof item.type !== 'string') continue;
            const def = registry.get(item.type);
            if (!def || def.kind !== 'panel' || seen.has(item.id) || levelIndex(def.level) > levelIndex(LEVELS.includes(raw.level) ? raw.level : 'model')) continue;
            seen.add(item.id);
            out.docks[dock].push({ id: item.id, type: item.type });
        }
        const act = isObj(raw.active) ? raw.active[dock] : null;
        out.active[dock] = out.docks[dock].some((p) => p.id === act) ? act : (out.docks[dock][0]?.id ?? null);
    }
    for (const k of Object.keys(DEFAULT_SIZES)) {
        const n = isObj(raw.sizes) ? Number(raw.sizes[k]) : NaN;
        if (Number.isFinite(n)) out.sizes[k] = clamp(n, SIZE_LIMITS[k]);
    }
    out.level = LEVELS.includes(raw.level) ? raw.level : 'model';
    out.phone = typeof raw.phone === 'string' && (raw.phone === 'canvas' || seen.has(raw.phone)) ? raw.phone : 'canvas';
    return out;
}

export function findPanel(layout, id) {
    for (const dock of DOCKS) {
        const p = layout.docks[dock].find((q) => q.id === id);
        if (p) return { ...p, dock };
    }
    return null;
}

/** Put a panel in a dock (or reveal it where it is) and make it that dock's active tab. */
export function openPanel(layout, { id, type, dock }) {
    const next = structuredClone(layout);
    const at = findPanel(next, id);
    if (at) {
        next.active[at.dock] = id;
        next.phone = id;
        return next;
    }
    next.docks[dock].push({ id, type });
    next.active[dock] = id;
    next.phone = id;
    return next;
}

export function closePanel(layout, id) {
    const next = structuredClone(layout);
    const at = findPanel(next, id);
    if (!at) return next;
    const list = next.docks[at.dock];
    const i = list.findIndex((p) => p.id === id);
    list.splice(i, 1);
    if (next.active[at.dock] === id) next.active[at.dock] = (list[i] || list[i - 1] || null)?.id ?? null;
    if (next.phone === id) next.phone = 'canvas';
    return next;
}

export function movePanel(layout, id, dock) {
    if (!DOCKS.includes(dock)) return layout;
    const at = findPanel(layout, id);
    if (!at || at.dock === dock) return layout;
    const next = closePanel(layout, id);
    next.docks[dock].push({ id, type: at.type });
    next.active[dock] = id;
    next.phone = id;
    return next;
}

export function resizeDock(layout, dock, px) {
    if (!SIZE_LIMITS[dock]) return layout;
    const next = structuredClone(layout);
    next.sizes[dock] = clamp(px, SIZE_LIMITS[dock]);
    return next;
}

// ---------------------------------------------------------------------------
// Targets: how an event points at something (shared with the notation panel and the MCP verbs)
// ---------------------------------------------------------------------------

/**
 * `node:<id>` a place or transition on the canvas (and its line in the notation), `line:<n>` and `range:<a>-<b>` lines of
 * the notation text, `panel:<id>` an open panel, `view:<type>` a view type (opens it). Anything else is null.
 */
export function parseTarget(t) {
    if (typeof t !== 'string' || t.length > 200) return null;
    const m = /^(node|line|range|panel|view):(.+)$/.exec(t);
    if (!m) return null;
    const [, kind, rest] = m;
    if (kind === 'node') return rest.length <= 128 ? { kind, id: rest } : null;
    if (kind === 'line') return /^[1-9]\d{0,5}$/.test(rest) ? { kind, line: +rest } : null;
    if (kind === 'range') { const r = /^([1-9]\d{0,5})-([1-9]\d{0,5})$/.exec(rest); return r && +r[1] <= +r[2] ? { kind, from: +r[1], to: +r[2] } : null; }
    if (kind === 'panel') return TYPE_RE.test(rest.split(':')[0]) ? { kind, id: rest } : null;
    return TYPE_RE.test(rest) ? { kind, type: rest } : null;
}

// ---------------------------------------------------------------------------
// The controller
// ---------------------------------------------------------------------------

/**
 * The shell's state machine. It decides; subscribers (petri-shell-ui.js) draw.
 * Events to subscribers: {kind:'open'|'close'|'move'|'activate'|'resize', id, ...}.
 *
 * `open(evt)` returns {ok, id?, type?, kind?, fallback?, error?}; it never throws on a bad event (an MCP push must get
 * an answer, not an exception).
 */
export class Shell {
    constructor({ registry = new ViewRegistry(), layout = null } = {}) {
        this.registry = registry;
        this.layout = layout ? sanitizeLayout(layout, registry) : emptyLayout();
        /** @type {Map<string, {id: string, type: string, payload: any}>} open panels, with the payload they were opened with (memory only) */
        this.panels = new Map();
        /** @type {{id: string, type: string, payload: any}|null} */
        this.modal = null;
        this.subs = new Set();
        /** @type {{id: string, target: string|null, text: string}[]} the narration an agent attached (annotate) */
        this.annotations = [];
        /** @type {string[]} what is highlighted now (target ids) */
        this.highlights = [];
        /** @type {{title: string, steps: any[], i: number, say?: string, result?: any}|null} */
        this.tour = null;
        /** the caption of the current highlight ('' when none, or when the highlight was replaced without one) */
        this.highlightLabel = '';
        /**
         * What the page can tell about targets, so a bad one is refused with a reason instead of "succeeding": set by the
         * UI (petri-shell-ui.js). hasNode(id): a place or transition on the canvas; lineCount(): the lines of the open
         * notation panel, null when none is open, undefined while its text is still on the way. Left unset (a headless shell), targets are checked for form only.
         * @type {{hasNode?: (id: string) => boolean, lineCount?: () => number|null}}
         */
        this.world = {};
        for (const p of Object.values(this.layout.docks).flat()) this.panels.set(p.id, { id: p.id, type: p.type, payload: null });
    }

    subscribe(fn) { this.subs.add(fn); return () => this.subs.delete(fn); }
    emit(ev) { for (const fn of this.subs) fn(ev, this); }

    /**
     * What open(evt) would answer, with no side effect: the plan, or the refusal (malformed, or a view above the level).
     * A tab push asks this first, so a refused push changes nothing, the net on the canvas included.
     */
    check(evt) {
        const planned = planOpen(this.registry, evt);
        if (!planned.ok) return planned;
        const { def } = planned.plan;
        if (levelIndex(def.level) > levelIndex(this.level)) {
            return { ok: false, error: `${def.title} is a ${def.level}-level view and the shell is at the ${this.level} level`, needs: def.level, level: this.level };
        }
        return { ok: true, plan: planned.plan };
    }

    open(evt) {
        const checked = this.check(evt);
        if (!checked.ok) {
            // Not refused silently: the person is told, and the shell offers the step down (petri-shell-ui.js).
            if (checked.needs) this.emit({ kind: 'refused', view: evt.view, needs: checked.needs, evt });
            return checked;
        }
        const { plan } = checked;
        const { def, payload } = plan;
        // The note an agent sent with the view, shown with it (labelled as Claude's) until the view closes or is replaced.
        const noteKey = plan.kind === 'modal' ? def.type : def.pinned ? 'canvas' : null;
        if (noteKey) this.#setNote(noteKey, payload.note);
        if (plan.kind === 'modal') {
            if (this.modal) this.emit({ kind: 'close', id: this.modal.id, modal: true, replaced: true });
            this.modal = { id: def.type, type: def.type, payload };
            this.#focus(def.type);
            this.emit({ kind: 'open', id: def.type, type: def.type, modal: true, payload, fallback: plan.fallback });
            return { ok: true, id: def.type, type: def.type, kind: 'modal', fallback: plan.fallback };
        }
        if (def.pinned) {
            // The canvas: already on the page, never placed in a dock. Opening it reveals it.
            this.layout = { ...this.layout, phone: 'canvas', active: { ...this.layout.active, center: null } };
            this.#focus('canvas');
            this.emit({ kind: 'open', id: def.type, type: def.type, pinned: true, payload });
            return { ok: true, id: def.type, type: def.type, kind: 'panel', dock: 'center', fallback: false };
        }
        const id = def.singleton === false && findPanel(this.layout, def.type) ? this.#nextId(def) : instanceId(def);
        this.layout = openPanel(this.layout, { id, type: def.type, dock: plan.dock });
        const at = findPanel(this.layout, id);
        this.panels.set(id, { id, type: def.type, payload });
        this.#setNote(id, payload.note);
        this.#focus(id);
        this.emit({ kind: 'open', id, type: def.type, dock: at.dock, payload, fallback: plan.fallback });
        return { ok: true, id, type: def.type, kind: 'panel', dock: at.dock, fallback: plan.fallback };
    }

    #setNote(id, note) {
        this.notes ||= new Map();
        if (note) this.notes.set(id, clip(note, MAX_NOTE)); else this.notes.delete(id);
    }

    /** The note Claude sent with the view now open as `id` ('canvas' for the canvas), or ''. */
    noteFor(id) { return this.notes?.get(id) || ''; }

    /** The panel, window or canvas the person's attention was last sent to (most recent last). */
    #focus(id) {
        this.focusOrder = (this.focusOrder || []).filter((x) => x !== id);
        this.focusOrder.push(id);
        if (this.focusOrder.length > 30) this.focusOrder.shift();
    }

    /** The type of what has the focus now: the newest of what was opened or activated and is still open; else the canvas. */
    get focus() {
        for (const id of [...(this.focusOrder || [])].reverse()) {
            if (id === 'canvas') return this.layout.level === 'outcome' ? (this.panels.has('answer') ? 'answer' : 'canvas') : 'canvas';
            if (this.modal && this.modal.id === id) return this.modal.type;
            if (this.panels.has(id) && findPanel(this.layout, id)) return this.panels.get(id).type;
        }
        return this.layout.level === 'outcome' && this.panels.has('answer') ? 'answer' : 'canvas';
    }

    #nextId(def) {
        let n = 1;
        while (this.panels.has(instanceId(def, n))) n++;
        return instanceId(def, n);
    }

    /** Close one panel or the modal by id; with no id, the modal if there is one. Returns whether anything closed. */
    close(id) {
        if (id === undefined || id === null) {
            if (this.modal) id = this.modal.id;
            else return false;
        }
        this.notes?.delete(id);
        if (this.modal && this.modal.id === id) {
            this.modal = null;
            this.emit({ kind: 'close', id, modal: true });
            return true;
        }
        if (!this.panels.has(id) || !findPanel(this.layout, id)) return false;
        this.layout = closePanel(this.layout, id);
        this.panels.delete(id);
        this.emit({ kind: 'close', id });
        return true;
    }

    /** An MCP `stop`: the modal and every panel a push opened go; the canvas, and panels the person opened by hand, stay. */
    stop() {
        let n = 0;
        if (this.close()) n++;
        for (const p of [...this.panels.values()]) if (p.payload?.auto && this.close(p.id)) n++;
        return n;
    }

    move(id, dock) {
        const before = findPanel(this.layout, id);
        if (!before) return false;
        this.layout = movePanel(this.layout, id, dock);
        this.emit({ kind: 'move', id, dock });
        return true;
    }

    activate(id) {
        const at = findPanel(this.layout, id);
        if (id !== 'canvas' && !at) return false;
        if (at) this.layout = openPanel(this.layout, { id, type: at.type, dock: at.dock });
        else this.layout = { ...this.layout, phone: 'canvas', active: { ...this.layout.active, center: null } };
        this.#focus(id);
        this.emit({ kind: 'activate', id });
        return true;
    }

    resize(dock, px) {
        this.layout = resizeDock(this.layout, dock, px);
        this.emit({ kind: 'resize', dock, px: this.layout.sizes[dock] });
    }

    get level() { return this.layout.level; }

    /**
     * Set the abstraction level. Panels and the modal above the new level close (their state is cheap to recompute and
     * a view the level does not allow must not linger). Returns whether the level is now `level`.
     */
    setLevel(level) {
        if (!LEVELS.includes(level)) return false;
        this.layout = { ...this.layout, level };
        const cut = levelIndex(level);
        const above = (type) => levelIndex(this.registry.get(type)?.level ?? 'model') > cut;
        /** what this closed, by title: the person is told (petri-shell-ui.js), never left to find the panels gone */
        const closed = [];
        if (this.modal && above(this.modal.type)) { closed.push(this.registry.get(this.modal.type)?.title ?? this.modal.type); this.close(); }
        for (const p of Object.values(this.layout.docks).flat()) {
            if (above(p.type)) { closed.push(this.registry.get(p.type)?.title ?? p.type); this.close(p.id); }
        }
        this.lastClosed = closed;
        this.emit({ kind: 'level', level, closed });
        return true;
    }

    /**
     * Why a target cannot be shown on this page now, or '' when it can. The form always; what the page knows (the net's
     * nodes, the notation's lines, the open panels, the view types) when it is known. `ahead` skips the checks that depend
     * on what a later tour step may open (the notation's lines).
     */
    targetProblem(t, { ahead = false } = {}) {
        const p = parseTarget(t);
        if (!p) return `${JSON.stringify(String(t).slice(0, 60))} is not a target: node:<id>, line:<n>, range:<a>-<b>, panel:<id> or view:<type>`;
        if (p.kind === 'node' && typeof this.world.hasNode === 'function' && !this.world.hasNode(p.id)) return `no place or transition ${p.id} in the net on the canvas`;
        if ((p.kind === 'line' || p.kind === 'range') && !ahead && typeof this.world.lineCount === 'function') {
            const n = this.world.lineCount(); // null: no notation panel; undefined: one is open and its text not in yet
            if (n === null) return `no notation panel is open to show ${t} in: open it first (view:notation)`;
            const hi = p.kind === 'line' ? p.line : p.to;
            if (typeof n === 'number' && hi > n) return `${t} is past the end of the notation (${n} line${n === 1 ? '' : 's'})`;
        }
        if (p.kind === 'panel' && p.id !== 'canvas' && !findPanel(this.layout, p.id) && this.modal?.id !== p.id) {
            const open = ['canvas', ...Object.values(this.layout.docks).flat().map((x) => x.id), ...(this.modal ? [this.modal.id] : [])];
            return `no open panel ${p.id} (open: ${open.join(', ')})`;
        }
        if (p.kind === 'view' && !this.registry.has(p.type)) return `no view type ${p.type} (views: ${this.registry.types().map((v) => v.type).join(', ')})`;
        return '';
    }

    /** Mark targets on the canvas and in the notation (see parseTarget). `[]` clears. Returns how many are marked. */
    highlight(targets, label = '') {
        const list = (Array.isArray(targets) ? targets : []).filter((t) => parseTarget(t)).slice(0, MAX_TARGETS);
        this.highlights = list;
        this.highlightLabel = list.length ? clip(label, 200) : '';
        this.emit({ kind: 'highlight', targets: list, label: this.highlightLabel });
        return list.length;
    }

    /**
     * Attach a line of narration, optionally to a target, which is then highlighted ALONG WITH what already is (an
     * annotation adds a pointer; it does not take the others away). Empty text removes the annotation with that id.
     */
    annotate({ id, target = null, text = '' }) {
        const key = typeof id === 'string' && id ? id.slice(0, 40) : `a${this.annotations.length + 1}`;
        const t = clip(text, MAX_NOTE);
        this.annotations = this.annotations.filter((a) => a.id !== key);
        if (t) this.annotations.push({ id: key, target: target && parseTarget(target) ? target : null, text: t });
        this.annotations = this.annotations.slice(-20);
        this.emit({ kind: 'annotate', id: key, target, text: t });
        if (t && target && parseTarget(target) && !this.highlights.includes(target)) this.highlight([...this.highlights, target], this.highlightLabel);
        return key;
    }

    /**
     * A tour: an ordered list of events (any event dispatch() takes, but a tour), each with an optional `say` line of
     * narration. Starting one runs step 1; the person (or the agent) moves with tourGo / tourNext / tourBack / tourEnd.
     */
    /**
     * What would stop each step of a tour, found before it starts: a view above the level the tour has reached by then
     * (each `level` step moves it), and targets the page can already tell are wrong. One line per refused step.
     */
    tourProblems(steps) {
        const out = [];
        let level = this.level;
        steps.forEach((st, i) => {
            const n = `step ${i + 1}`;
            const type = st.type ?? (st.view !== undefined ? 'show' : null);
            const needs = (view) => {
                const def = this.registry.get(view);
                if (def && levelIndex(def.level) > levelIndex(level)) out.push(`${n}: ${def.title} needs the ${def.level} level and the tour is at the ${level} level there (put a level step before it)`);
            };
            if (type === 'level') { if (LEVELS.includes(st.level)) level = st.level; else out.push(`${n}: level is one of ${LEVELS.join(', ')}`); return; }
            if (type === 'show') { const c = planOpen(this.registry, st); if (!c.ok) out.push(`${n}: ${c.error}`); else needs(c.plan.def.type); return; }
            const targets = type === 'highlight' ? (Array.isArray(st.targets) ? st.targets : []) : st.target ? [st.target] : [];
            for (const t of targets) {
                const why = this.targetProblem(t, { ahead: true });
                if (why) { out.push(`${n}: ${why}`); return; }
            }
            if (type === 'focus') { const p = parseTarget(st.target); if (p?.kind === 'view') needs(p.type); }
        });
        return out;
    }

    startTour({ title = 'Tour', steps }) {
        if (!Array.isArray(steps) || !steps.length || steps.length > MAX_STEPS) return { ok: false, error: `steps: 1 to ${MAX_STEPS} events` };
        for (const st of steps) {
            if (!isObj(st) || st.type === 'tour') return { ok: false, error: 'a step is an event, and not a tour' };
        }
        const problems = this.tourProblems(steps);
        if (problems.length) return { ok: false, error: `the tour was not started: ${problems.join('; ')}`, refused_steps: problems.length };
        this.tour = { title: clip(String(title), 80), steps: steps.map((st) => structuredClone(st)), i: -1 };
        this.tourGo(0);
        const first = this.tour?.result;
        return { ok: true, steps: steps.length, ...(first && first.ok === false ? { step_1: first.error } : {}) };
    }

    tourGo(i) {
        const t = this.tour;
        if (!t || i < 0 || i >= t.steps.length) return false;
        t.i = i;
        const step = t.steps[i];
        t.say = clip(step.say, MAX_NOTE);
        this.emit({ kind: 'tour', title: t.title, step: i + 1, of: t.steps.length, say: clip(step.say, MAX_NOTE) });
        const { say: _say, ...evt } = step;
        const res = Object.keys(evt).length ? this.dispatch(evt) : { ok: true };
        // What the step did, for tour_control's answer: a step the page refused is reported, not passed off as done.
        t.result = isObj(res) && res.ok === false
            ? { ok: false, step: i + 1, error: `step ${i + 1} was refused: ${res.error || 'the page refused it'}`, ...(res.needs ? { needs: res.needs, level: res.level } : {}) }
            : { ok: true, step: i + 1 };
        return true;
    }

    tourNext() { return this.tour ? this.tourGo(this.tour.i + 1) : false; }
    tourBack() { return this.tour ? this.tourGo(this.tour.i - 1) : false; }
    tourEnd() {
        if (!this.tour) return false;
        this.tour = null;
        this.emit({ kind: 'tour', ended: true });
        return true;
    }

    /**
     * The one entry for every event an agent or a local action sends. `type` defaults to `show`:
     *   show       open a view                   {view, net|cid, params, note, request_id}
     *   level      set the abstraction level     {level}
     *   highlight  mark targets                  {targets: [...], label?}   (empty targets clear)
     *   annotate   narrate, optionally at a target {id?, target?, text}
     *   focus      bring a target into view      {target}   (panel:<id> or view:<type> opens/activates; node:/line: highlights)
     *   tour       start a guided sequence       {title?, steps: [event + say, ...]}
     *   tour_control  {action: 'next'|'back'|'end'}
     *   stop       close what a push opened
     * Returns {ok, ...}; never throws on a bad event.
     */
    dispatch(evt) {
        if (!isObj(evt)) return { ok: false, error: 'an event is an object' };
        const type = evt.type ?? 'show';
        switch (type) {
            case 'show': return this.open(evt);
            case 'level': {
                if (!LEVELS.includes(evt.level)) return { ok: false, error: `level: one of ${LEVELS.join(', ')}` };
                const ok = this.setLevel(evt.level);
                return { ok, level: this.level, ...(this.lastClosed?.length ? { closed: this.lastClosed.join(', ') } : {}) };
            }
            case 'highlight': {
                const targets = evt.targets ?? (evt.target ? [evt.target] : []);
                if (!Array.isArray(targets)) return { ok: false, error: 'targets: a list ([] clears)' };
                // A target the page cannot show refuses the whole call, and nothing changes (the old highlight stays).
                for (const t of targets) { const why = this.targetProblem(t); if (why) return { ok: false, error: why }; }
                return { ok: true, count: this.highlight(targets, evt.label) };
            }
            case 'annotate': {
                if (typeof evt.text !== 'string') return { ok: false, error: 'text: a string' };
                if (evt.target) { const why = this.targetProblem(evt.target); if (why) return { ok: false, error: why }; }
                return { ok: true, id: this.annotate(evt) };
            }
            case 'focus': {
                const why = this.targetProblem(evt.target);
                if (why) return { ok: false, error: why };
                const t = parseTarget(evt.target);
                if (t.kind === 'panel') return { ok: this.activate(t.id), id: t.id };
                if (t.kind === 'view') return this.open({ view: t.type });
                this.highlight([evt.target]);
                return { ok: true };
            }
            case 'tour': return this.startTour(evt);
            case 'tour_control': {
                const act = { next: () => this.tourNext(), back: () => this.tourBack(), end: () => this.tourEnd() }[evt.action];
                if (!act) return { ok: false, error: 'action: next, back or end' };
                if (!this.tour) return { ok: false, error: 'no tour is open' };
                const moved = act();
                if (!moved) return { ok: false, error: evt.action === 'next' ? 'the tour is at its last step (end it, or go back)' : evt.action === 'back' ? 'the tour is at its first step' : 'no tour is open' };
                if (evt.action === 'end') return { ok: true, ended: true };
                return this.tour?.result ?? { ok: true };
            }
            case 'stop': return { ok: true, closed: this.stop() };
            default: return { ok: false, error: `unknown event type ${JSON.stringify(String(type).slice(0, 40))}` };
        }
    }

    /**
     * The one line the narration strip shows: during a tour, the tour's own line (annotations are not stacked beside it;
     * the Answer panel lists them); otherwise the newest annotation, with how many are behind it.
     * @returns {{text: string, more: number}}
     */
    narration() {
        if (this.tour) return { text: this.tour.say || '', more: 0 };
        const last = this.annotations[this.annotations.length - 1];
        return last ? { text: last.text, more: this.annotations.length - 1 } : { text: '', more: 0 };
    }

    /** What an agent may read back (merged into a tab push's `report`): ids and types only, never payloads. */
    state() {
        const panels = Object.entries(this.layout.docks).flatMap(([dock, list]) => list.map((p) => ({ id: p.id, type: p.type, dock, active: this.layout.active[dock] === p.id })));
        return { shell: 1, level: this.level, focus: this.focus, tour: this.tour ? { title: this.tour.title, step: this.tour.i + 1, of: this.tour.steps.length } : null, panels, modal: this.modal ? { id: this.modal.id, type: this.modal.type } : null, highlights: this.highlights.slice(), views: this.registry.types().map((v) => v.type) };
    }

    /** The layout as it may be stored: ids, types, docks, sizes. No payload is in it, so no pushed net can be. */
    persist() { return JSON.stringify(this.layout); }

    /** Palette entries for the shell's own actions: open each view, move a panel, reset the layout. */
    commands() {
        const out = [];
        for (const v of this.registry.types()) {
            out.push({ id: `view.open.${v.type}`, label: `Open ${v.title}`, group: v.kind === 'modal' ? 'Windows' : 'Panels', run: { open: { view: v.type } } });
        }
        for (const [dock, list] of Object.entries(this.layout.docks)) {
            for (const p of list) {
                for (const to of DOCKS) {
                    if (to !== dock && to !== 'center') out.push({ id: `view.move.${p.id}.${to}`, label: `Move ${this.registry.get(p.type)?.title ?? p.type} to ${to}`, group: 'Layout', run: { move: { id: p.id, dock: to } } });
                }
                out.push({ id: `view.close.${p.id}`, label: `Close ${this.registry.get(p.type)?.title ?? p.type}`, group: 'Layout', run: { close: { id: p.id } } });
            }
        }
        out.push({ id: 'view.reset', label: 'Reset layout', group: 'Layout', run: { reset: true } });
        return out;
    }
}

/**
 * The palette's entries for the tab-push link, the same action as File > Link to Claude (petri-menu.js), so a search
 * for "link" or "claude" finds it. Offered when the server has tab push and the person is signed in.
 * @param {{enabled: boolean, linked: boolean}} o
 */
export function linkCommands({ enabled = false, linked = false } = {}) {
    if (!enabled) return [];
    return [linked
        ? { id: 'tab.unlink', label: 'Unlink from Claude', group: 'Claude', run: { tabLink: true } }
        : { id: 'tab.link', label: 'Link to Claude', group: 'Claude', run: { tabLink: true } }];
}

// ---------------------------------------------------------------------------
// The palette's filter: a subsequence match, ranked (pure)
// ---------------------------------------------------------------------------

/** Score of `query` against `label`: -1 for no match; prefix and word-start matches rank first. */
export function matchScore(query, label) {
    const q = query.trim().toLowerCase();
    if (!q) return 0;
    const l = label.toLowerCase();
    if (l.startsWith(q)) return 1000 - l.length;
    const at = l.indexOf(q);
    if (at >= 0) return 800 - at - l.length / 100;
    let i = 0, gaps = 0, last = -1;
    for (let j = 0; j < l.length && i < q.length; j++) {
        if (l[j] === q[i]) { if (last >= 0 && j !== last + 1) gaps++; last = j; i++; }
    }
    return i === q.length ? 400 - gaps * 10 - l.length / 100 : -1;
}

export function filterCommands(commands, query) {
    return commands
        .map((c) => ({ c, s: matchScore(query, c.label) }))
        .filter((x) => x.s >= 0)
        .sort((a, b) => b.s - a.s || a.c.label.localeCompare(b.c.label))
        .map((x) => x.c);
}

// ---------------------------------------------------------------------------
// Whether the shell is on (a flag, on by default)
// ---------------------------------------------------------------------------

/**
 * On unless this browser opted out: `?shell=0` turns it off (remembered), `?shell=1` turns it back on; with neither, the
 * remembered choice. `store` is localStorage or null (no storage: the query alone decides, for this visit).
 */
export function shellEnabled(search, store) {
    // On by default: / opens straight into the IDE. ?shell=0 opts out (remembered as '0'), ?shell=1 opts back in.
    const q = new URLSearchParams(search).get('shell');
    try {
        if (q === '1') { store?.setItem('pflow_shell', '1'); return true; }
        if (q === '0') { store?.setItem('pflow_shell', '0'); return false; }
        return store?.getItem('pflow_shell') !== '0';
    } catch {
        return q !== '0';
    }
}
