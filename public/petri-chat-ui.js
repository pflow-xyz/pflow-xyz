// petri-chat-ui.js — the Find a check pane: one docked panel beside the net (docs/design/agent-first-analysis.md sections 3, 4, 6, 9).
//
// The page asks no model (2026-12-06): a person who wants to build or change a net in their own words connects pflow to
// their own AI client over MCP, and that client drives this canvas (docs/design/tab-push.md). What is left here needs no
// model: the words typed go to the keyword router (the closest goals as cards), the empty log offers suggested questions
// for this net and every goal card, and a goal runs on the net through ChatSession.runCall('run_goal'), behind the engine
// guard, landing as a result card (petri-results-pane.js).
//
// What the pane is made of:
//   the head          the title, New, close
//   the state line    one line saying how to ask in your own words: connect pflow in your AI client
//   the log           the session list: what the person typed, the router's cards, and every RESULT as a card
//   the pending card  edits waiting to be applied, with Apply / Discard
//   Tools             what has run; the rest is under Tools (Cmd/Ctrl-K)
//   the input         one box; the words go to the keyword router
//
// The logic is petri-ask-pane.js (and petri-ask.js, petri-chat.js, tested with deno); this file is the DOM and stays thin.
// The conversation outlives the panel: closing it detaches the element (the cards keep their wiring) and the next open puts
// it back. <petri-view> loads this only when asked.

import { fitPanel } from './petri-panel-frame.js';
import { renderMarkdown } from './petri-markdown.js';
import { FIND_CHECK_LABEL } from './petri-menu.js';
import { askState, suggestPrompts, suggestPromptsFor } from './petri-ask.js';
import {
    availableGoals, cardForm, emptyCanvas, gateOf, goalCard, routeCards, toolsInfo,
} from './petri-ask-pane.js';
import { ResultsList } from './petri-results-pane.js';
import { withPlain } from './petri-plain.js';
import { atModelDepth } from './petri-term-links.js';
import { readForm, renderFormHtml, showFormErrors } from './petri-schema-form.js';

/**
 * With the IDE shell on a wide screen the pane docks: the shell gives up a column on the right for it (petri-shell.css
 * body.pv-ask-docked), so the canvas and the panels are beside it, not under it. Without the shell, and on a phone,
 * it stays the floating panel it was.
 */
function dockAsk(on) {
    document.body.classList.toggle('pv-ask-docked', !!on && !!document.querySelector('.pf-shell'));
    window.dispatchEvent(new Event('resize')); // the canvas refits to the width it now has
}

// The Tools section's groups, by the command's prefix. One that is not named here is listed under its prefix.
const TOOL_GROUPS = { file: 'File', edit: 'Edit', net: 'Net', sim: 'Simulate', opt: 'Optimize', analysis: 'Analysis', view: 'Canvas', artifact: 'Results' };
function esc(s) {
    return String(s ?? '').replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#39;');
}

const loadedJson = new Map();
/** A static JSON file next to this module, fetched once. Null for a file the server does not have. */
function loadJson(name) {
    if (!loadedJson.has(name)) {
        loadedJson.set(name, fetch(new URL(`./${name}`, import.meta.url)).then((r) => {
            if (!r.ok) throw new Error(`${name}: ${r.status}`);
            return r.json();
        }));
    }
    return loadedJson.get(name);
}

/** The first sentence of a goal's answer shape, for its card in the grid. (No lookbehind: old Safari.) */
function firstSentence(text) {
    const m = /^[\s\S]*?\.(?=\s|$)/.exec(String(text || ''));
    return (m ? m[0] : String(text || '')).trim();
}

const INPUT_WORDS = { router: 'Say what you want to know…' };

class AskPane {
    constructor(view) {
        this.view = view;
        this.busy = false;
        this.lastText = '';
        this.userBubble = null;
        this.pendingToken = 0;
        this.emptyToken = 0;
        this.turnStart = null; // a marker in the log where the last turn began
        this.toolsListed = null;
        this.panel = null;
    }

    // ---- set up ----

    async init() {
        const { view } = this;
        const [chatMod, fullManifest, goalManifest, catalog, live] = await Promise.all([
            import('./petri-chat.js'), loadJson('llm-tools.json'), loadJson('llm-goal-tools.json').catch(() => null), loadJson('goals.json'),
            view.commands(),
        ]);
        this.chatMod = chatMod;
        this.fullManifest = fullManifest;
        this.goalManifest = goalManifest;
        this.catalog = catalog;
        this.live = live;
        if (!view._solverModule) view._solverModule = await import('./petri-solver.js');
        this.session();
        this.build();
        this.results = await new ResultsList(this.env()).load();
        this.paintAll();
        this.fit();
        this.watch();
    }

    /** What the cards ask of the pane (petri-results-pane.js ResultsList). */
    env() {
        const self = this;
        return {
            view: this.view, catalog: this.catalog, live: this.live,
            get host() { return self.log; },
            get chat() { return self.chat; },
            get runner() { return self.runner; },
            announce: (t) => this.announce(t),
            toast: (m, k) => this.view._toast(m, k),
            scrolled: (el) => this.scrolled(el),
            followUp: (question) => this.followUp(question),
            notThat: () => {},
        };
    }

    /** The session that runs goals and commands on a sandbox of the net. It never asks a model: the page has none. */
    session() {
        const { ChatSession } = this.chatMod;
        this.chat = new ChatSession({
            live: this.live, manifest: this.goalManifest || this.fullManifest, allManifest: this.fullManifest, goals: this.catalog,
            toolset: this.goalManifest ? 'goals' : 'all', mode: 'analyse', netCid: this.view._originalCid || null,
            post: async () => { throw new Error('this page asks no model: connect pflow in your own AI client'); },
        });
        this.runner = this.chat.toolset === 'goals' ? this.chat : null;
        // The app's build, so a card's version line names it (/health's X-Build-Revision; left out when unreadable).
        const chat = this.chat;
        Promise.resolve(this.view._appRevision?.()).then(async (app) => {
            if (!app || app === 'unknown') return;
            const { defaultVersions } = await import('./petri-provenance.js');
            chat.versions = defaultVersions({ app });
        }).catch(() => {});
    }

    build() {
        const panel = document.createElement('aside');
        panel.className = 'pv-chat pv-ask';
        panel.setAttribute('aria-label', FIND_CHECK_LABEL);
        panel.innerHTML = `
            <div class="pv-chat-head">
                <strong>${FIND_CHECK_LABEL}</strong>
                <button type="button" class="pv-btn" data-act="new" title="Start a new conversation">New</button>
                <button type="button" class="pv-dialog-close-icon" data-act="close" title="Close" aria-label="Close">×</button>
            </div>
            <p class="pv-ask-state" role="status" hidden></p>
            <div class="pv-chat-log" role="log" aria-live="off" aria-label="Conversation and results" tabindex="-1"></div>
            <div class="pv-chat-pending" hidden></div>
            <details class="pv-chat-tools">
                <summary>Tools <span class="pv-chat-tools-count pv-result-dim"></span></summary>
                <div class="pv-chat-tools-runs">
                    <div class="pv-chat-tools-head">Run in this conversation</div>
                    <p class="pv-chat-calls-empty pv-result-dim">None yet. Each question you run is listed here with its arguments and result, to rerun or copy as an MCP call.</p>
                    <ol class="pv-chat-calls"></ol>
                </div>
                <div class="pv-chat-tools-head">What it can use</div>
                <p class="pv-chat-tools-note pv-result-dim" hidden></p>
                <div class="pv-chat-avail"></div>
            </details>
            <div class="pv-chat-status pv-result-dim"></div>
            <div class="pv-ask-sr" aria-live="polite" aria-atomic="true"></div>
            <form class="pv-chat-form">
                <textarea class="pv-chat-input" rows="2" aria-label="${FIND_CHECK_LABEL}"></textarea>
                <button type="submit" class="pv-btn pv-btn-primary">Find questions</button>
            </form>`;
        this.panel = panel;
        panel._ask = this;
        document.body.appendChild(panel);
        dockAsk(true);
        this.log = this.$('.pv-chat-log');
        this.input = this.$('.pv-chat-input');
        this.sendBtn = this.$('.pv-chat-form button');
        this.view._chatPanel = panel;
        this.view._chatKeep = { chat: this.chat };
        this.wire();
    }

    $(sel) {
        return this.panel.querySelector(sel);
    }

    fit() {
        fitPanel(this.view, this.panel, {
            around: (apply) => {
                const pinned = this.log.scrollTop + this.log.clientHeight >= this.log.scrollHeight - 8;
                apply();
                if (pinned) this.log.scrollTop = this.log.scrollHeight; // the newest message stays in sight as the panel shrinks
            },
        });
    }

    wire() {
        this.$('[data-act="close"]').addEventListener('click', () => this.close());
        this.$('[data-act="new"]').addEventListener('click', () => this.newConversation());
        this.input.addEventListener('keydown', (e) => {
            if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); this.$('.pv-chat-form').requestSubmit(); }
        });
        this.$('.pv-chat-form').addEventListener('submit', (e) => {
            e.preventDefault();
            this.submit(this.input.value);
        });
        this.$('.pv-ask-state').addEventListener('click', (e) => {
            if (e.target.closest('[data-ask="connect"]')) this.openConnect();
        });
        this.log.addEventListener('click', (e) => this.onLogClick(e));
        this.$('.pv-chat-tools').addEventListener('click', (e) => {
            if (e.target.closest('[data-ask="palette"]')) import('./petri-palette-ui.js').then((m) => m.openPalette(this.view)).catch((err) => this.view._toast(`Tools are not available here: ${err.message}`, 'error'));
        });
    }

    /** The net changes under the pane: results made on the old one are stale, and the suggested questions are for this net. */
    watch() {
        let timer = null;
        const changed = () => {
            clearTimeout(timer);
            timer = setTimeout(() => { this.results?.refreshStale(); this.refreshEmpty().catch(() => {}); }, 250);
        };
        for (const ev of ['jsonld-updated', 'marking-changed']) this.view.addEventListener(ev, changed);
        this.changed = changed;
    }

    // ---- reopening ----

    reopen() {
        if (!this.panel.isConnected) {
            document.body.appendChild(this.panel);
            dockAsk(true);
            this.view._chatPanel = this.panel;
            this.fit();
        }
        return this;
    }

    close() {
        this.panel.remove();
        dockAsk(false);
    }

    focus() {
        this.input.focus();
    }

    newConversation() {
        if (this.busy) return; // a turn still running would land its answer in the new conversation
        this.session();
        this.results.reset();
        this.log.innerHTML = '';
        this.$('.pv-chat-calls').innerHTML = '';
        this.toolsListed = null;
        this.paintAll();
        this.view._chatKeep = { chat: this.chat };
    }

    /** A goal is running: the box and New wait for it; nothing else about the pane changes. */
    setBusy(on) {
        this.busy = on;
        this.sendBtn.disabled = on;
        const fresh = this.$('[data-act="new"]');
        fresh.disabled = on;
        fresh.title = on ? 'Available when the answer has finished' : 'Start a new conversation';
        if (on) this.panel.setAttribute('aria-busy', 'true');
        else this.panel.removeAttribute('aria-busy');
    }

    // ---- the state ----

    /** The input's state: always the router and the cards (askState with no model), with the line that says how to connect one. */
    get ask() {
        return askState(null);
    }

    /** Everything that depends on the state: the line, the box, the empty log, the pending card, Tools. */
    paintAll() {
        this.paintState();
        this.refreshEmpty().catch(() => {});
        this.renderTools();
        this.renderPending();
    }

    paintState() {
        const a = this.ask;
        const line = this.$('.pv-ask-state');
        this.panel.dataset.state = a.state;
        line.hidden = !a.words;
        line.innerHTML = a.words ? `${esc(a.words)} <button type="button" class="pv-prov-link" data-ask="connect">How to connect</button>` : '';
        line.dataset.state = a.state;
        this.input.placeholder = INPUT_WORDS.router;
    }

    /** The shell's Connect window when the page has the shell, else the connector page. */
    openConnect() {
        const shell = globalThis.pflowShell;
        try { if (shell?.open) { shell.open({ view: 'connect' }); return; } } catch { /* fall through to the page */ }
        globalThis.open('/mcp.html', '_blank', 'noopener');
    }

    setStatusLine(text) {
        this.$('.pv-chat-status').textContent = text;
    }

    // ---- the log ----

    say(who, text) {
        const p = document.createElement('div');
        p.className = `pv-chat-msg pv-chat-${who}`;
        if (who === 'assistant') p.innerHTML = renderMarkdown(text);
        else p.textContent = text;
        this.log.appendChild(p);
        this.log.scrollTop = this.log.scrollHeight;
        if (who !== 'user') this.announce(text);
        return p;
    }

    announce(text) {
        const sr = this.$('.pv-ask-sr');
        sr.textContent = '';
        // (a change of text is what a live region reads: clear it first so the same sentence is read again)
        setTimeout(() => { sr.textContent = String(text).slice(0, 300); }, 20);
    }

    /** Keep the newest thing in sight: a card, a form opened on one or the router's cards from their top, anything else at the end. The page does not scroll with it. */
    scrolled(el) {
        if (el && (el.classList?.contains('pv-ask-card') || el.classList?.contains('pv-ask-edit') || el.classList?.contains('pv-ask-route'))) this.log.scrollTop = Math.max(0, el.offsetTop - this.log.offsetTop - 4);
        else this.log.scrollTop = this.log.scrollHeight;
    }

    onLogClick(e) {
        const b = e.target.closest('[data-pane]');
        if (!b || !this.log.contains(b)) return;
        const act = b.dataset.pane;
        if (act === 'suggest') this.submit(b.dataset.text);
        if (act === 'goal') this.openGoalCard(b.dataset.goal);
    }

    // ---- the empty log: suggested questions and the goal cards ----

    /** The conversation has begun: the empty state goes, and one still being made (it awaits the suggestions) is not wanted any more. */
    hideEmpty() {
        this.emptyToken++;
        this.log.querySelector('.pv-ask-empty')?.remove();
    }

    /** The empty state, while the log holds nothing else: suggestions for this net (changing with it) and the goal cards. */
    async refreshEmpty() {
        const fresh = () => [...this.log.children].every((c) => c.classList.contains('pv-ask-empty'));
        if (!fresh()) return;
        const token = ++this.emptyToken;
        const model = this.view.getModel();
        const box = document.createElement('div');
        box.className = 'pv-ask-empty';
        if (emptyCanvas(model)) {
            box.innerHTML = `<p class="pv-ask-hint">The canvas is empty. Add a place and a transition, or open an example. To build a net from a description in your own words, connect pflow in your AI client: it drives this canvas.</p>`;
        } else {
            let prompts;
            try { prompts = await suggestPromptsFor(this.live, this.catalog); } catch { prompts = suggestPrompts(model, this.catalog); }
            if (token !== this.emptyToken) return; // a newer repaint
            const goals = availableGoals(this.catalog, model);
            box.innerHTML = `<p class="pv-ask-hint">Pick a question; it runs on this net, no model involved.</p>
                <div class="pv-ask-suggest" role="group" aria-label="Suggested questions">${prompts.map((p) => `<button type="button" class="pv-btn" data-pane="suggest" data-text="${esc(p.text)}" title="${esc(p.why)}">${esc(p.text)}</button>`).join('')}</div>
                <div class="pv-ask-label">All the questions</div>
                <div class="pv-ask-grid" role="list">${goals.map((g) => `<button type="button" class="pv-ask-goalcard" role="listitem" data-pane="goal" data-goal="${esc(g.id)}"><b>${esc(g.question)}</b><span class="pv-result-dim">${esc(firstSentence(g.answer))}</span></button>`).join('')}</div>`;
        }
        // (the suggestions take a moment: a message sent meanwhile, or a card that landed, means the log is not empty any more)
        if (token !== this.emptyToken || !fresh()) return;
        const old = this.log.querySelector('.pv-ask-empty');
        if (old) old.replaceWith(box);
        else this.log.appendChild(box);
    }

    /** A marker in the log where a turn begins, so that "Not what I meant" can take the whole turn out of it. */
    markTurn() {
        const m = document.createElement('div');
        m.className = 'pv-ask-turn';
        m.setAttribute('aria-hidden', 'true');
        this.log.appendChild(m);
        this.turnStart = m;
    }

    /** What the withdrawn turn left in the log: the message, the assistant's replies and the cards go (the message is sent again). */
    dropTurnFromLog() {
        const from = this.turnStart;
        if (!from?.isConnected) return;
        let n = from.nextSibling;
        while (n) {
            const next = n.nextSibling;
            if (n.classList?.contains('pv-ask-card')) this.results.items.delete(n.dataset.result);
            n.remove();
            n = next;
        }
        from.remove();
        this.turnStart = null;
        this.userBubble = null;
    }

    // ---- sending ----

    /** What the person typed (or a suggestion, or a follow-up) goes to the keyword router: the closest goals as cards. */
    submit(raw) {
        const text = String(raw ?? '').trim();
        if (!text || this.busy) return;
        this.input.value = '';
        this.hideEmpty();
        this.lastText = text;
        this.markTurn();
        this.userBubble = this.say('user', text);
        return this.route(text);
    }

    /** No model: the closest questions as cards, each with what it assumes and a small form for what it still needs. */
    route(text, { announce = true } = {}) {
        const model = this.view.getModel();
        const block = document.createElement('div');
        block.className = 'pv-ask-route';
        block.setAttribute('role', 'group');
        block.setAttribute('aria-label', 'Closest questions');
        if (emptyCanvas(model)) {
            block.innerHTML = '<p class="pv-ask-hint">The net is empty, so there is nothing to check yet. Add a place and a transition, or open an example. To build one from a description, connect pflow in your AI client.</p>';
            this.log.appendChild(block);
            this.scrolled();
            return;
        }
        const cards = routeCards(this.catalog, model, text);
        block.innerHTML = cards.length
            ? '<p class="pv-ask-hint">The closest questions, each run on this net:</p>'
            : '<p class="pv-ask-hint">No question matches those words. Pick one of these; each runs on this net:</p>';
        const list = cards.length ? cards : availableGoals(this.catalog, model).map((g) => goalCard(g, model, text));
        for (const card of list) block.appendChild(this.routeCard(card, text));
        this.log.appendChild(block);
        this.scrolled(block);
        if (announce) this.announce(`${list.length} question${list.length === 1 ? '' : 's'} to run on this net.`);
    }

    openGoalCard(id) {
        const goal = this.catalog.goals.find((g) => g.id === id);
        if (!goal) return;
        this.hideEmpty();
        const block = document.createElement('div');
        block.className = 'pv-ask-route';
        block.setAttribute('role', 'group');
        block.setAttribute('aria-label', 'Question');
        block.appendChild(this.routeCard(goalCard(goal, this.view.getModel(), ''), ''));
        this.log.appendChild(block);
        this.scrolled(block);
        block.querySelector('select, input, button')?.focus();
    }

    /** One goal as a card: what it needs, what was assumed from the words (with a select to change it), the form, Run. */
    routeCard(card, text) {
        const { goal } = card;
        const model = this.view.getModel();
        const places = Object.keys(model.places || {});
        const transitions = Object.keys(model.transitions || {});
        const el = document.createElement('form');
        el.className = 'pv-ask-rcard';
        el.dataset.goal = goal.id;
        el.noValidate = true;
        const needs = card.missing.length ? `Needs: ${card.missing.map((i) => i.label || i.name).join('; ')}.` : 'Needs nothing: it uses the defaults the engine recommends.';
        const form = card.form.noForm ? card.form : cardForm(card);
        el.innerHTML = `<b class="pv-ask-q-text">${esc(goal.question)}</b>
            <p class="pv-result-dim">${esc(needs)}</p>
            ${card.assumed.length ? `<ul class="pv-ask-assumed-list">${card.assumed.map((a) => `<li>${esc(a.text)}</li>`).join('')}</ul>` : ''}
            ${form.noForm ? `<p class="pv-result-dim">${esc(form.noForm)}</p>` : form.fields.length ? renderFormHtml(form, { esc, places, transitions, idPrefix: `pv-rc-${goal.id}-${Math.random().toString(36).slice(2, 6)}` }) : ''}
            <div class="pv-form-summary" role="alert" hidden></div>
            <div class="pv-ask-acts">${goal.available === false || form.noForm ? '' : '<button type="submit" class="pv-btn pv-btn-primary pv-btn-sm">Run</button>'}</div>`;
        el.addEventListener('submit', async (e) => {
            e.preventDefault();
            const summary = el.querySelector('.pv-form-summary');
            const { args, errors } = form.fields.length ? readForm(el, form) : { args: {}, errors: [] };
            showFormErrors(el, errors);
            if (errors.length) { summary.hidden = false; summary.textContent = errors.map((x) => x.message).join(' · '); return; }
            summary.hidden = true;
            await this.runLocal(goal, { ...card.inputs, ...args }, text, el);
        });
        return el;
    }

    /** Run a goal with no model (ChatSession.runCall('run_goal'): through the engine guard) and land the result as a card. */
    async runLocal(goal, inputs, userText, formEl) {
        const summary = formEl?.querySelector('.pv-form-summary');
        if (!this.runner) {
            if (summary) { summary.hidden = false; summary.textContent = 'The goal tools are not available on this server.'; }
            return;
        }
        const btn = formEl?.querySelector('button[type="submit"]');
        btn?.setAttribute('aria-disabled', 'true');
        this.setStatusLine(`Running “${goal.question}”…`);
        const epoch = this.results.epoch;
        try {
            const entry = await this.runner.runCall({ name: 'run_goal', args: { goal_id: goal.id, inputs: JSON.stringify(inputs) } }, 0, { userText });
            if (epoch !== this.results.epoch) return; // New was pressed while it ran: this card belongs to the old conversation
            this.renderCall(entry);
            if (!entry.ok) {
                if (summary) { summary.hidden = false; summary.textContent = entry.error; }
                return;
            }
            this.results.beginTurn();
            this.results.add(entry.result, { pickedBy: 'you' });
            this.renderTools();
        } finally {
            btn?.removeAttribute('aria-disabled');
            this.setStatusLine('');
        }
    }

    shortcut() {
        return /mac|iphone|ipad|ipod/i.test(navigator.userAgentData?.platform || navigator.platform || '') ? '⌘K' : 'Ctrl K';
    }

    // ---- results ----

    /** A result from elsewhere (the Tools palette, an opened link): a card in this list. */
    async showResult(result) {
        await this.results.load();
        this.hideEmpty();
        this.results.beginTurn();
        return this.results.add(result, { pickedBy: 'you' });
    }

    /** A follow-up question goes in the box and is sent to the router. */
    followUp(question) {
        if (!question) return;
        this.input.value = question;
        this.submit(question);
    }

    // ---- pending edits ----

    async renderPending() {
        const token = ++this.pendingToken;
        const { chat } = this;
        const box = this.$('.pv-chat-pending');
        if (!chat.pending) { box.hidden = true; box.innerHTML = ''; return; }
        let gate = '';
        let worse = false;
        try {
            const w = await chat.weights();
            const parts = (r) => [...r.dead_transitions.map((t) => `dead ${t}`), ...r.unmarked_siphons.map((s) => `empty siphon {${s.join(', ')}}`),
                ...r.unreachable_goals.map((g) => `unreachable goal: ${g}`), ...r.lost_laws.map((l) => `lost law ${l}`)];
            worse = w.worse;
            gate = `<p class="${w.worse ? 'pv-chat-err' : 'pv-result-dim'}">Defect weight ${w.before.weight} → ${w.after.weight}${w.worse ? ': these edits make the net worse' : ''}.
                ${parts(w.after).length ? `<br>${esc(parts(w.after).join('; '))}` : ''}</p>`;
        } catch { /* the gate is advice */ }
        if (token !== this.pendingToken || !chat.pending) return;
        const d = chat.diff();
        const lines = [...d.added.map((x) => `+ ${x}`), ...d.removed.map((x) => `− ${x}`), ...d.changed.map((x) => `~ ${x}`),
            ...d.arcsAdded.map((x) => `+ arc ${x}`), ...d.arcsRemoved.map((x) => `− arc ${x}`)];
        box.hidden = false;
        box.dataset.worse = worse ? '1' : '';
        // The buttons come first: a described net's notes and a long diff are taller than the card, and Apply must not be below the fold.
        const shown = lines.length;
        box.innerHTML = `<div class="pv-ask-pending-head"><strong>Pending edits</strong> <span class="pv-result-dim">(not on the net yet)</span></div>
            <div class="pv-ask-acts">
                <button type="button" class="pv-btn pv-btn-primary" data-act="apply">${worse ? 'Apply anyway' : 'Apply'} (one undo step)</button>
                <button type="button" class="pv-btn" data-act="discard">Discard</button>
            </div>
            <div class="pv-ask-problems" role="region" aria-label="Problems found" hidden></div>
            ${gate}
            <details class="pv-ask-diffbox"${shown <= 8 ? ' open' : ''}><summary>${d.empty ? 'No structural change' : `${shown} change${shown === 1 ? '' : 's'}`}</summary>
                <ul class="pv-ask-diff">${lines.slice(0, 30).map((l) => `<li><code>${esc(l)}</code></li>`).join('')}${lines.length > 30 ? `<li>… ${lines.length - 30} more</li>` : ''}${d.empty ? '<li>no structural change (marking or undo only)</li>' : ''}</ul></details>`;
        this.wirePending(box);
    }

    wirePending(box) {
        const { chat } = this;
        const apply = box.querySelector('[data-act="apply"]');
        let seen = false;
        apply.addEventListener('click', async () => {
            // The problems check goes first: when it warns, the list is shown and a second click applies. The person decides.
            if (!seen) {
                const g = await gateOf(this.view, chat);
                if (g.warn) {
                    seen = true;
                    const P = await import('./petri-problems.js');
                    const out = box.querySelector('.pv-ask-problems');
                    out.hidden = false;
                    out.innerHTML = `<p class="pv-chat-err">${esc(g.message)}</p>${g.summary ? P.problemsListHtml(g.summary, { esc }) : ''}`;
                    apply.textContent = 'Apply anyway (one undo step)';
                    apply.focus();
                    this.announce(g.message);
                    return;
                }
            }
            this.apply();
        });
        box.querySelector('[data-act="discard"]').addEventListener('click', () => {
            chat.discard();
            this.say('note', 'Discarded the pending edits.');
            this.after();
        });
    }

    apply() {
        this.chat.apply();
        this.say('note', 'Applied. Undo brings the previous net back.');
        this.after();
    }

    after() {
        this.results.refreshStale();
        this.refreshEmpty().catch(() => {});
        this.renderPending();
    }

    // ---- Tools: what it can use, what it has run ----

    renderTools() {
        const { chat } = this;
        const a = this.ask;
        const tools = chat.tools;
        const runs = chat.calls.length;
        const info = toolsInfo({ toolset: chat.toolset, tools, manifest: chat.manifest, runs, state: a.state, mode: chat.effectiveMode, shortcut: this.shortcut() });
        this.$('.pv-chat-tools-count').textContent = info.count;
        this.$('.pv-chat-tools-runs').hidden = !info.showRuns;
        this.$('.pv-chat-calls-empty').hidden = runs > 0;
        const note = this.$('.pv-chat-tools-note');
        note.hidden = !info.note;
        note.innerHTML = info.note ? `${esc(info.note)}${chat.toolset === 'goals' && a.state !== 'signed-out' ? ' <button type="button" class="pv-prov-link" data-ask="palette">Open Tools</button>' : ''}` : '';
        const key = `${chat.toolset}:${tools.length}`;
        if (this.toolsListed === key) return; // the list changes with the mode, and redrawing it would close what is open
        this.toolsListed = key;
        const groups = new Map();
        for (const t of tools) {
            const prefix = t.command ? t.command.split('.')[0] : '';
            const name = t.command ? TOOL_GROUPS[prefix] || prefix[0].toUpperCase() + prefix.slice(1) : FIND_CHECK_LABEL;
            groups.set(name, [...(groups.get(name) || []), t]);
        }
        this.$('.pv-chat-avail').innerHTML = [...groups].map(([name, ts]) => `<details class="pv-chat-avail-group"><summary>${esc(name)} <span class="pv-result-dim">(${ts.length})</span></summary>
            <ul>${ts.map((t) => `<li><code>${esc(t.command || t.name)}</code> ${esc(t.description)}</li>`).join('')}</ul></details>`).join('');
    }

    /** One call the loop made, in the Tools section: its arguments and time, its artifacts, Rerun, Copy MCP call. */
    renderCall(entry) {
        const li = document.createElement('li');
        li.className = entry.ok ? 'pv-chat-call' : 'pv-chat-call pv-chat-call-err';
        const args = JSON.stringify(entry.args);
        const mcp = this.mcpFor(entry);
        li.innerHTML = `<code>${esc(entry.command || entry.name)}</code> <span class="pv-result-dim">${esc(args.length > 120 ? args.slice(0, 117) + '…' : args)} · ${entry.ms} ms</span>
            ${entry.ok ? '' : `<div class="pv-chat-err">${esc(entry.error)}</div>`}
            ${entry.warning ? `<div><span class="pv-engine-warn">${esc(entry.warning)}</span></div>` : ''}
            <div class="pv-chat-call-acts">
                ${(entry.artifacts || []).map((id) => `<button type="button" class="pv-btn" data-show="${esc(id)}">${esc(id)}</button>`).join('')}
                ${entry.kind === 'ask' || entry.kind === 'view' ? '' : '<button type="button" class="pv-btn" data-act="rerun">Rerun</button>'}
                ${mcp ? '<button type="button" class="pv-btn" data-act="mcp">Copy MCP call</button>' : ''}
            </div>
            <div class="pv-chat-art"></div>`;
        const R = this.results.R;
        li.querySelectorAll('[data-show]').forEach((b) => b.addEventListener('click', () => {
            const art = this.live.artifact(b.dataset.show);
            const box = li.querySelector('.pv-chat-art');
            const net = this.live.host.getModel();
            const r = withPlain(this.results.T, art, R.renderArtifact(this.view._solverModule, art, { width: 520, height: 300, net }), { net, outcome: !atModelDepth() });
            box.innerHTML = `<div class="pv-result-dim">${esc(art.title)}</div>${r.svg || ''}${r.html}`;
            if (r.plotData) this.view._solverModule.SVGPlotter.setupInteractivity(r.plotData);
            R.wireArtifact(box, art, (cid, cargs) => this.live.execute(cid, cargs), (m) => this.say('note', m));
        }));
        li.querySelector('[data-act="rerun"]')?.addEventListener('click', async () => {
            const epoch = this.results.epoch;
            const again = await this.chat.rerun(entry);
            if (epoch !== this.results.epoch) return;
            this.renderCall(again);
            if (again.ok && again.kind === 'goal') this.results.add(again.result, { pickedBy: 'you' });
            this.renderPending();
        });
        li.querySelector('[data-act="mcp"]')?.addEventListener('click', () => {
            if (this.view._copyToClipboard) this.view._copyToClipboard(mcp, () => this.view._toast('MCP call copied'), () => this.view._toast(mcp));
            else this.view._toast(mcp);
        });
        this.$('.pv-chat-calls').appendChild(li);
        this.renderTools();
    }

    /** The MCP tools/call params that repeat a logged call, or '' for the interface's own tools (a question card, a view). */
    mcpFor(entry) {
        if (entry.kind === 'goal' && entry.result?.record?.calls?.length) {
            const calls = entry.result.record.calls.map((c) => ({ name: c.command, arguments: c.args || {} }));
            return JSON.stringify(calls.length === 1 ? calls[0] : calls, null, 2);
        }
        if (entry.kind === 'ask' || entry.kind === 'view' || entry.kind === 'schema' || entry.kind === 'goal') return '';
        const command = entry.kind === 'command' ? entry.command : entry.command || entry.name;
        const args = entry.kind === 'command' ? entry.commandArgs : entry.args;
        return command ? JSON.stringify({ name: command, arguments: args || {} }, null, 2) : '';
    }
}

/**
 * Open (or focus) the Find a check pane. `message` goes to the router (the menu's Find a check bar, words kept across a sign-in). A `mode` a
 * caller passes (an old /?route=build link) is ignored: there is no model to give it to. `focus: false` opens it without
 * taking the keyboard (a result landing). Resolves to the panel element; its `_ask` is the pane.
 */
export async function openChat(view, { message, focus = true } = {}) {
    let pane = view._askPane;
    if (pane?.panel) {
        pane.reopen();
        pane.paintAll();
    } else {
        view._askOpening ||= (async () => {
            const p = new AskPane(view);
            await p.init();
            view._askPane = p;
            return p;
        })();
        try { pane = await view._askOpening; } finally { view._askOpening = null; }
        pane.reopen();
    }
    if (message) {
        pane.input.value = message;
        pane.submit(message);
    }
    if (focus) pane.focus();
    return pane.panel;
}
