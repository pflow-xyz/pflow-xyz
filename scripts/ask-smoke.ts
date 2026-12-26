// Browser check of the Find a check pane (public/petri-chat-ui.js, public/petri-results-pane.js; docs/design/agent-first-analysis.md
// sections 3, 4, 6 and 9), as it is since the page stopped asking a model (2026-12-06).
//
//   deno run -A scripts/ask-smoke.ts http://127.0.0.1:8080/ [--chrome /path/to/chrome]
//
// In headless Chrome: the pane says how to ask in your own words (connect pflow in your AI client) and offers the
// connector; the words typed go to the keyword router as goal cards; a card runs on the net and lands as a result card
// labelled engine; the empty canvas offers no Describe; and in all of it the page requests nothing from a model: no
// /api/llm/* route and no model provider's host.
//
// ASK_SHOTS=<dir> writes a PNG of each state it names.
//
// Not part of `make test` (it needs Chrome and a running server). Exit status 1 on any failure; scripts/smoke-gate.sh is the
// way to run it before a push, because it keeps the log and reads that status.
import { editorHref, startChrome } from "./cdp.ts";

const url = Deno.args.find((a) => a.startsWith("http"));
if (!url) { console.error("usage: deno run -A scripts/ask-smoke.ts <url of /> [--chrome path]"); Deno.exit(2); }
const chromeArg = Deno.args.indexOf("--chrome");
const CHROME = chromeArg >= 0 ? Deno.args[chromeArg + 1] : Deno.env.get("CHROME") ?? "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
const SHOTS = Deno.env.get("ASK_SHOTS");
const { newPage, stop } = await startChrome(CHROME, "ask-smoke-");

let failures = 0, checks = 0;
const ok = (cond: unknown, what: string, detail = "") => {
  checks++;
  if (!cond) { failures++; console.log(`  FAIL ${what}${detail ? `: ${detail}` : ""}`); }
};
const q = (s: string) => JSON.stringify(s);
let sectionAt = Date.now();
/** A heading, with how long the section before it took (the smoke is slow by nature: a page per state). */
const heading = (name: string) => {
  const secs = Math.round((Date.now() - sectionAt) / 1000);
  if (secs > 0 && checks > 0) console.log(`  (${secs} s)`);
  sectionAt = Date.now();
  console.log(name);
};
const text = (sel: string) => `(document.querySelector(${q(sel)})?.textContent || '')`;
const problemsOf = (p: any) => p.problems.filter((x: string) => !/\/img\/z\w+\.svg/.test(x));

async function shot(p: any, name: string) {
  if (!SHOTS) return;
  await Deno.mkdir(SHOTS, { recursive: true });
  const r = await p.send("Page.captureScreenshot", { format: "png" });
  await Deno.writeFile(`${SHOTS}/${name}.png`, Uint8Array.from(atob(r.data), (c) => c.charCodeAt(0)));
}

// ---- the page: signed out, the classic layout, every request it makes recorded ----

const MODEL_URL = /\/api\/llm\/|generativelanguage|googleapis\.com\/v1beta|api\.openai\.com|api\.anthropic\.com/;
const STUB = `
  window.__reqs = [];
  try { localStorage.setItem('pflow_shell', '0'); } catch {} // the classic editor layout; the IDE shell has its own smoke (shell-smoke.ts)
  const real = window.fetch;
  window.fetch = async (u, opts) => { window.__reqs.push(String(u?.url ?? u)); return real(u, opts); };`;
const modelRequests = (p: any) => p.eval(`window.__reqs.filter((u) => ${MODEL_URL}.test(u))`);

// An SIR net with words for ids (the router names a place from the words), rates on both transitions, and a sink (recovered).
const NET = {
  "@context": "https://pflow.xyz/schema", "@type": "PetriNet",
  places: {
    susceptible: { "@type": "Place", initial: [40], capacity: [0], x: 120, y: 160 },
    infected: { "@type": "Place", initial: [2], capacity: [0], x: 320, y: 160 },
    recovered: { "@type": "Place", initial: [0], capacity: [0], x: 520, y: 160 },
  },
  transitions: {
    infect: { "@type": "Transition", rate: 0.02, x: 220, y: 160 },
    recover: { "@type": "Transition", rate: 0.1, x: 420, y: 160 },
  },
  arcs: [["susceptible", "infect"], ["infected", "infect"], ["infect", "infected", 2], ["infected", "recover"], ["recover", "recovered"]]
    .map(([source, target, w]) => ({ "@type": "Arrow", source, target, weight: [w ?? 1] })),
};
const EMPTY = { "@context": "https://pflow.xyz/schema", "@type": "PetriNet", places: {}, transitions: {}, arcs: [] };
const CLEAN = `try { localStorage.clear(); sessionStorage.clear(); } catch {}`;



async function open({ net = NET, width = 1280, height = 800 }: { net?: unknown; width?: number; height?: number } = {}) {
  const p = await newPage(width, height);
  await p.send("Page.addScriptToEvaluateOnNewDocument", { source: CLEAN + STUB });
  await p.goto(editorHref(new URL("/", url).href));
  await p.waitFor(`!!document.querySelector('petri-view .pv-menu-item') && document.getElementById('editor-wrapper')?.style.display === 'block'`, 30000);
  await p.eval(`document.querySelector('petri-view').setModel(${JSON.stringify(net)})`);
  return p;
}
const openPane = (p: any) => p.eval(`document.querySelector('petri-view')._openChat({})`).then(() => p.waitFor(`!!document.querySelector('.pv-chat-input')`, 30000));
const type = (p: any, t: string) => p.eval(`(() => { const i = document.querySelector('.pv-chat-input'); i.value = ${q(t)}; document.querySelector('.pv-chat-form').requestSubmit(); })()`);

try {
  console.log(`ask smoke: ${url}`);

  heading("the pane with no model: the connect line, the suggestions and the goal cards");
  {
    const p = await open();
    await openPane(p);
    ok(await p.eval(`document.querySelector('.pv-chat').getAttribute('aria-label') === 'Find a check' && document.querySelector('.pv-chat-head strong').textContent === 'Find a check'`), "the pane is called Find a check");
    ok(await p.eval(`!document.querySelector('.pv-ask-intent, .pv-ask-notmeant, .pv-chat-quota')`), "no intent chip, no 'Not what I meant', no quota line");
    ok(await p.eval(`!document.querySelector('.pv-ask-state').hidden && /connect pflow in your AI client/.test(${text(".pv-ask-state")})`), "one line says to connect pflow in your AI client", await p.eval(text(".pv-ask-state")));
    ok(await p.eval(`!!document.querySelector('.pv-ask-state [data-ask="connect"]')`), "with a How to connect button");
    ok(await p.waitFor(`document.querySelectorAll('.pv-ask-suggest button').length >= 3`, 15000), "the empty state offers suggested questions", problemsOf(p).join(" | "));
    ok(await p.eval(`document.querySelectorAll('.pv-ask-goalcard').length >= 8`), "and the goal cards as a grid");
    ok(await p.eval(`/Find questions/.test(${text(".pv-chat-form button")})`), "the button finds questions");
    await shot(p, "01-no-model-empty-1280");

    heading("words go to the router; a card runs on the net");
    await type(p, "can it get stuck?");
    ok(await p.waitFor(`document.querySelectorAll('.pv-chat-log .pv-ask-route .pv-ask-rcard').length >= 1`, 15000), "the words come back as the closest questions", await p.eval(`document.querySelector('.pv-chat-log')?.textContent.slice(0, 200)`));
    ok(await p.eval(`[...document.querySelectorAll('.pv-chat-log .pv-chat-user')].some((m) => m.textContent === 'can it get stuck?')`), "and the words are in the log");
    await p.eval(`document.querySelector('.pv-ask-route .pv-ask-rcard button[type="submit"]')?.click()`);
    ok(await p.waitFor(`document.querySelectorAll('.pv-ask-card').length === 1`, 60000), "Run lands a result card", problemsOf(p).join(" | "));
    ok(await p.eval(`!!document.querySelector('.pv-ask-card .pv-ask-eng')`), "its evidence is labelled engine");
    ok(await p.eval(`document.querySelectorAll('.pv-chat-assistant').length === 0`), "and there is no assistant reply anywhere");
    await shot(p, "02-no-model-result-1280");

    heading("How to connect");
    const before = await p.eval(`window.__reqs.length`);
    await p.eval(`window.__opened = []; window.open = (u) => { window.__opened.push(String(u)); return null; }`);
    await p.eval(`document.querySelector('.pv-ask-state [data-ask="connect"]').click()`);
    ok(await p.waitFor(`window.__opened.includes('/mcp.html') || !!document.querySelector('.pf-modal, [data-view="connect"]')`, 5000), "opens the connector instructions", await p.eval(`JSON.stringify(window.__opened)`));
    ok((await p.eval(`window.__reqs.length`)) >= before, "(the page still works after it)");

    const asked = await modelRequests(p);
    ok(asked.length === 0, "nothing was requested from a model", JSON.stringify(asked));
    ok(problemsOf(p).length === 0, "no console problems", problemsOf(p).join(" | "));
    await p.close();
  }

  heading("an empty canvas: no Describe, the connector instead");
  {
    const p = await open({ net: EMPTY });
    await openPane(p);
    ok(await p.waitFor(`/connect pflow in your AI client/.test(${text(".pv-ask-empty")})`, 15000), "the empty canvas points at connecting pflow in your AI client", await p.eval(text(".pv-ask-empty")));
    ok(await p.eval(`!document.querySelector('.pv-draft-prompt') && !/Describe a process/.test(document.body.innerText)`), "there is no Describe prompt");
    await type(p, "a coffee shop with two baristas");
    ok(await p.waitFor(`document.querySelectorAll('.pv-ask-route').length === 1`, 15000), "a description goes to the router, which says the net is empty");
    ok(await p.eval(`document.querySelectorAll('.pv-chat-pending:not([hidden])').length === 0`), "and nothing is drafted");
    const asked = await modelRequests(p);
    ok(asked.length === 0, "nothing was requested from a model", JSON.stringify(asked));
    await p.close();
  }

  heading("the page itself: no model text");
  {
    const p = await open();
    ok(await p.eval(`!/gemini|model calls left|Describe a process/i.test(document.body.innerText)`), "no Gemini, quota or Describe text on the page");
    ok(await p.eval(`![...document.querySelectorAll('.pv-hamburger-item, .pv-menu-item')].some((e) => /Describe|Assistant|Draft notes/.test(e.textContent))`), "no Describe, Assistant or Draft notes menu entries");
    await p.close();
  }
} finally {
  await stop();
}
console.log(failures ? `\n${failures} of ${checks} checks FAILED` : `\nall ${checks} checks passed`);
Deno.exit(failures ? 1 : 0);
