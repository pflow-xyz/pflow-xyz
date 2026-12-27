// The plain answers (petri-plain.js, plain-answers.json; docs/roadmap-rubric.md item 3.2): the shared cases internal/plain
// also runs, the word list over every kind and status on the catalog's nets and the examples, and what is never claimed.
import { assert, assertEquals, assertThrows } from 'https://deno.land/std@0.224.0/assert/mod.ts';
import { engineHtml, plainArtifact, plainHtml, plainResult, plainSituations, plainText, plainTotals, plainVerdict, plainWarning, wordsOf } from './petri-plain.js';
import { MODEL_TERMS, VERDICT_TERMS, modelTerms as termsIn } from './petri-place.js';
import { loadEngine } from './petri-wasm.js';
import { replayViewSpec, sandboxRegistry } from './petri-viewspec.js';

const at = (f: string) => new URL(f, import.meta.url);
const read = (f: string) => JSON.parse(Deno.readTextFileSync(at(f)));
const T = read('plain-answers.json');
const KINDS = ['deadlock-free', 'bounded', 'live', 'l4-live', 'terminating', 'conserves', 'reachable', 'unreachable', 'invariant', 'mutual-exclusion'];

const gz = await Deno.readFile(at('vendor/pflow-native-wasm/pflow_native_wasm_bg.wasm.gz'));
await loadEngine({ bytes: new Uint8Array(await new Response(new Blob([gz]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer()), storage: null });

/** A sentence without the names the net itself gave, so what is left is the table's own words. */
function ownWords(text: string, words: any, net: any) {
    const names = [...Object.keys(net.places || {}).map((id) => words.place(id)), ...Object.keys(net.transitions || {}).flatMap((id) => [words.step(id), words.stepQuoted(id)])];
    for (const n of names.sort((a, b) => b.length - a.length)) text = text.split(n).join('…');
    return text;
}

// The plain words keep out the engine's verdict words too, which a lesson may teach.
const modelTerms = (text: string) => termsIn(text, [...MODEL_TERMS, ...VERDICT_TERMS]);

Deno.test('the shared cases: the site says what the hosted tools say', () => {
    const { nets, cases } = read('../testdata/plain-cases.json');
    assert(cases.length > 60);
    for (const c of cases) {
        const net = typeof nets[c.net] === 'string' ? read(`../${nets[c.net]}`) : nets[c.net];
        const words = wordsOf(T, net, c.vocabulary);
        const o = { words, states: c.states ?? 0, goal: c.goal ?? null };
        const a = c.verdict ? plainVerdict(T, c.verdict, o) : c.totals ? plainTotals(T, c.totals.laws, { ...o, truncated: c.totals.truncated }) : plainSituations(T, c.search, o);
        assertEquals(a && plainText(T, a), c.text, c.name);
    }
});

Deno.test('the table has a sentence for every kind the verifier takes and every status', () => {
    for (const kind of KINDS) for (const status of ['proved', 'refuted', 'unknown']) assert(T.kinds[kind]?.[status], `${kind} ${status}`);
});

Deno.test('no sentence of the table uses a word of the model depth', () => {
    const walk = (v: any, path: string): void => {
        if (typeof v === 'string') return assertEquals(modelTerms(v.replace(/\{\w+\}/g, '')), [], `${path}: ${v}`); // a slot's name is never shown
        for (const [k, x] of Object.entries(v)) if (path !== 'warnings' || Array.isArray(v)) walk(x, k);
    };
    const { version: _v, about: _a, questions: _q, warnings, ...rest } = T;
    walk(rest, 'table');
    for (const w of warnings) assertEquals(modelTerms(w.say), [], w.say);
});

Deno.test('every kind and status, asked of the catalog and the examples: no word of the model depth, and an unknown never reads as an answer', async () => {
    const files = [...Deno.readDirSync(at('catalog/nets'))].map((f) => `catalog/nets/${f.name}`)
        .concat(read('examples.json').examples.map((e: any) => `../${e.file}`)).filter((f) => f.endsWith('.jsonld'));
    assert(files.length > 9);
    const seen = new Set<string>();
    let said = 0;
    const check = (a: any, words: any, net: any, where: string) => {
        assert(a, where);
        said++;
        const text = plainText(T, a);
        assertEquals(modelTerms(ownWords(text, words, net)), [], `${where}: ${text}`);
        assert(!/\{\w+\}|undefined|null|NaN/.test(ownWords(text, words, net)), `${where}: ${text}`);
        if (a.status === 'unknown') assert(/neither a yes nor a no/.test(text) && !/^(Yes|No)\./.test(text), `${where}: ${text}`);
    };
    for (const f of files) {
        const net = read(f);
        const ps = Object.keys(net.places || {});
        if (ps.length < 2) continue;
        const words = wordsOf(T, net);
        const props: any[] = KINDS.filter((k) => k !== 'l4-live').map((kind) => ({
            kind, ...(/reach/.test(kind) ? { target: { [ps[0]]: 1 } } : {}), ...(kind === 'invariant' ? { expr: `"${ps[0]}" >= 0` } : {}), ...(kind === 'mutual-exclusion' ? { places: ps.slice(0, 2) } : {}),
        })).concat([{ kind: 'bounded', bound: 1 }, { kind: 'reachable', target: { [ps[1]]: 98765 } }, { kind: 'invariant', expr: `"${ps[0]}" + "${ps[1]}" <= 0` }] as any[]);
        // what the engine answers
        for (const max_states of [300, 2]) {
            let r: any;
            try { r = await sandboxRegistry(net).execute('analysis.verify', { properties: props, max_states }); } catch { continue; } // a net the engine refuses says so itself
            for (const v of r.verdicts) {
                seen.add(`${v.property.kind} ${v.status}`);
                check(plainVerdict(T, v, { words, states: r.state_count, goal: 'can_happen' }), words, net, `${f} ${v.property.kind} ${v.status}`);
            }
        }
        // and every status of every kind, whatever this net's answer is
        for (const p of [...props, { kind: 'l4-live' }]) for (const status of ['proved', 'refuted', 'unknown']) for (const method of ['structural', 'exhaustive', 'witness', 'partial', '']) {
            check(plainVerdict(T, { property: p, status, method, detail: '' }, { words, states: 4 }), words, net, `${f} ${p.kind} ${status} ${method}`);
        }
    }
    assert(said > 1000, String(said));
    for (const kind of ['deadlock-free', 'bounded', 'reachable', 'unreachable', 'invariant']) for (const status of ['proved', 'refuted', 'unknown']) assert(seen.has(`${kind} ${status}`), `the engine never answered ${kind} ${status}`);
});

/** An example card's artifacts, with the call each came from. */
async function example(e: any) {
    const net = read(`../${e.file}`);
    const run: any = await replayViewSpec(e.spec, sandboxRegistry(net));
    const source = new Map(run.steps.flatMap((s: any) => (s.artifacts || []).map((id: string) => [id, { command: s.command, args: s.args ?? {} }])));
    return { net, artifacts: run.artifactData.map((a: any) => ({ ...a, source: source.get(a.id) })) };
}

const FIRST: Record<string, RegExp> = {
    'coffee-shop': /^No\. It never gets stuck/,
    'tic-tac-toe': /^With best play it comes out even: neither side gets ahead\. The best step now: /,
    'enzyme-kinetics': /^By time 1: Substrate \(S\) goes from 50 to 31\.3; /,
    'predator-prey': /^By time 5: Predator goes from 8 to 0\.349, after a peak of 45 near time 0\.118; Prey goes from 40 to almost 0\./,
    'producer-consumer': /^No\. Nothing grows without limit/,
    'usdc-bridge': /^Yes\. This total never changes: .*USDC Base.* = 4,000,000\./,
    'token-supply': /^Yes\. This always holds: alice \+ bob \+ carol = total supply\./,
    'two-philosophers': /^Yes\. It can get stuck: .* 1\. a takes left; 2\. b takes left\. What is left then: a waiting, b waiting\.$/,
    'lost-outro': /^No\. This never happens: section outro\. The engine checked all 7 situations the model can get into\.$/,
};

Deno.test('all nine example cards open with a plain first line, and nothing they say uses a word of the model depth', async () => {
    const { examples } = read('examples.json');
    assertEquals(examples.map((e: any) => e.id).sort(), Object.keys(FIRST).sort());
    for (const e of examples) {
        const { net, artifacts } = await example(e);
        const before = JSON.stringify(artifacts);
        const { answers, known } = plainResult(T, artifacts, { net, goal: e.goal });
        assert(known, e.id);
        assert(FIRST[e.id].test(plainText(T, answers[0])), `${e.id}: ${plainText(T, answers[0])}`);
        const words = wordsOf(T, net);
        for (const a of answers) assertEquals(modelTerms(ownWords(plainText(T, a), words, net)), [], e.id);
        assert(answers.slice(1).every((a: any) => !a.lead), `${e.id}: only the first answer says yes or no`);
        const html = plainHtml(T, artifacts, { net, goal: e.goal });
        assertEquals(html.split(T.model_note).length, 2, `${e.id}: the line about the model is there once`);
        assertEquals(JSON.stringify(artifacts), before, `${e.id}: rendering changes no artifact`);
    }
});

Deno.test('what the table does not know is left to the engine, never guessed', () => {
    const net = { places: { a: {} }, transitions: { t: {} } };
    const art = (command: string, data: any, args = {}) => ({ id: 'a1', title: 'x', source: { command, args }, data });
    assertEquals(plainArtifact(T, art('analysis.diagnose', { kind: 'bars', bars: [] }), { net }), null);
    assertEquals(plainArtifact(T, art('analysis.verify', { kind: 'report', verdicts: [] }), { net }), null);
    assertEquals(plainArtifact(T, art('analysis.verify', { kind: 'report', verdicts: [{ status: 'proved', method: 'exhaustive', property: { kind: 'bounded' } }, { status: 'proved', property: { kind: 'new-kind' } }] }), { net }), null);
    assertEquals(plainArtifact(T, art('analysis.reach', { kind: 'report', answer: 'perhaps' }, { to: { a: 1 } }), { net }), null);
    assertEquals(plainArtifact(T, art('game.move', { kind: 'report', transition: 'gone', value: 0, exact: true }), { net }), null);
    assertEquals(plainArtifact(T, art('sim.ode', { kind: 'timeseries', x: [0, 1], series: [{ name: 'elsewhere', values: [0, 1] }] }), { net }), null);
    assertEquals(plainArtifact(T, null), null);
    assertEquals(plainHtml(T, [art('analysis.diagnose', { kind: 'bars' })], { net }), '');
});

Deno.test('a best move that was not played out is not called a win', () => {
    const net = { places: {}, transitions: { go: {} } };
    const move = (data: any) => plainText(T, plainArtifact(T, { source: { command: 'game.move', args: { sides: { x_: 1, o_: -1 } } }, data: { kind: 'report', transition: 'go', ...data } }, { net })![0]);
    assert(/not known/.test(move({ value: 1, exact: false, nodes: 9 })));
    assert(/comes out ahead: x\./.test(move({ value: 1, exact: true, nodes: 9 })));
    assert(/comes out ahead: o\./.test(move({ value: -1, exact: true, nodes: 9 })));
});

Deno.test('names from a net are escaped in the markup', () => {
    const net = { places: { a: { label: '<img src=x>' } }, transitions: { t: { label: '<b>t</b>' } } };
    const html = plainHtml(T, [{ source: { command: 'analysis.verify', args: {} }, data: { kind: 'report', state_count: 2, verdicts: [{ status: 'refuted', method: 'exhaustive', property: { kind: 'unreachable', target: { a: 1 } }, counterexample: { trace: ['t'], marking: { a: [1] } } }] } }], { net });
    assert(html.includes('&lt;img src=x&gt;') && html.includes('&lt;b&gt;t') && !html.includes('<img') && !html.includes('<b>'));
});

Deno.test('the engine part is a real disclosure, closed', () => {
    const html = engineHtml('<p>x</p>');
    assert(/^<details class="pv-engine-said"><summary>What the engine said<\/summary>/.test(html) && !/<details[^>]* open/.test(html));
});

Deno.test('a warning is said plainly when the table knows it, and is not dropped when it does not', () => {
    for (const w of T.warnings) assertEquals(plainWarning(T, `${w.starts} and more`), w.say);
    assertEquals(plainWarning(T, 'something else'), null);
});

Deno.test('a net with no parts, or none at all, does not break the words', () => {
    assertEquals(wordsOf(T, null).step('go_on'), 'go on');
    assertEquals(wordsOf(T, { places: {} }).isStart({}), false);
    assertThrows(() => plainVerdict(T, { property: { kind: 'bounded' }, status: 'proved' }, undefined as any));
});
