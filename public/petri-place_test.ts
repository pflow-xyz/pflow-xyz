// petri-place_test.ts — placement is a table and a sum (docs/ONBOARDING-DESIGN.md section 5).
import { assert, assertEquals, assertThrows } from "https://deno.land/std@0.224.0/assert/mod.ts";
import { chipText, checkTable, formatPlace, modelTerms, parsePlace, place, placedLevel, withPlace } from "./petri-place.js";

const table = JSON.parse(await Deno.readTextFile(new URL("./placement.json", import.meta.url)));
const examples = JSON.parse(await Deno.readTextFile(new URL("./examples.json", import.meta.url)));
const status = JSON.parse(await Deno.readTextFile(new URL("./status.json", import.meta.url)));

Deno.test("placement: the table is usable, and what it names exists", () => {
    checkTable(table);
    const ids = new Set((examples.examples ?? examples).map((e: { id: string }) => e.id));
    const paths = new Set(status.paths.map((p: { id: string }) => p.id));
    for (const [id, p] of Object.entries<any>(table.personas)) {
        if (p.example !== null) assert(ids.has(p.example), `${id}: example ${p.example} is not in examples.json`);
        if (p.status) assert(paths.has(p.status), `${id}: status ${p.status} is not a path in status.json`);
    }
    assertEquals(table.questions.map((q: { id: string }) => q.id), ["goal", "depth", "code", "ai"]);
});

Deno.test("placement: no answers is the floor (the design's P1 at the outcome depth, Explore alone)", () => {
    const pl = place(table, {});
    assertEquals([pl.persona, pl.level, pl.path, pl.words, pl.start, pl.given], ["P1", "outcome", "A", "plain", ["Explore"], []]);
    assertEquals(pl.answers, { goal: "unsure", depth: "answer", code: "none", ai: "none" });
    // a reason is something the person said: with nothing said the chip claims nothing about them
    assertEquals(pl.reasons, []);
    assertEquals(chipText(pl).because, "Because: nothing is answered yet, so this is where everyone starts.");
});

Deno.test("placement: the design's own example", () => {
    const pl = place(table, { goal: "understand", depth: "answer", ai: "claude" });
    const chip = chipText(pl);
    assertEquals(chip.line, "Start here: Explore, then Converse   ·   Path: First verdict   ·   Words: plain   ·   Depth: outcome");
    assertEquals(chip.because, "Because: you want to understand a system; you want the answer, not the inside; you have Claude.");
});

Deno.test("placement: each goal reaches its own starting point, and the goal outweighs a nudge", () => {
    const want: Record<string, string> = { understand: "P1", contract: "P2", workflow: "P3", prove: "P4", teach: "P5", music: "P6", unsure: "P1" };
    for (const [goal, persona] of Object.entries(want)) {
        assertEquals(place(table, { goal }).persona, persona, goal);
        assertEquals(place(table, { goal, depth: "math", code: "solidity" }).persona, goal === "unsure" ? "P1" : persona, `${goal} with nudges`);
    }
    // with no goal a single nudge decides, and two that disagree tie, which goes to the floor
    assertEquals(place(table, { code: "solidity" }).persona, "P2");
    assertEquals(place(table, { depth: "math" }).persona, "P4");
    assertEquals(place(table, { depth: "math", code: "solidity" }).persona, "P1");
});

Deno.test("placement: depth is the shell's level, and the toolchain follows the code answer", () => {
    assertEquals(["answer", "built", "math"].map((depth) => place(table, { depth }).level), ["outcome", "model", "math"]);
    assertEquals(place(table, { code: "rust" }).toolchain, "rust");
    assertEquals(place(table, { code: "read" }).toolchain, null);
    assertEquals(place(table, { goal: "workflow" }).status, "mining");
    const music = place(table, { goal: "music" });
    assertEquals([music.example, music.path, music.pathTitle, music.note], ["lost-outro", "F", "Your track, taken apart", null]);
    const card = (examples.examples ?? examples).find((e: any) => e.id === music.example);
    assertEquals(card.program.language, "BeatScript", "the music goal opens on a track, with its program");
});

Deno.test("placement: the contract goal opens on the token supply at the model level, unless another depth is asked for", () => {
    const pl = place(table, { goal: "contract" });
    assertEquals([pl.persona, pl.example, pl.level], ["P2", "token-supply", "model"]);
    assertEquals(["answer", "built", "math"].map((depth) => place(table, { goal: "contract", depth }).level), ["outcome", "model", "math"]);
    const card = (examples.examples ?? examples).find((e: any) => e.id === pl.example);
    assert(card.certificate, "the contract goal's example carries a proof");
    const bad = structuredClone(table);
    bad.personas.P2.level = "deep";
    assertThrows(() => checkTable(bad), TypeError, "deep");
});

Deno.test("placement: the fragment round trips, keeps a #view= and drops what it does not know", () => {
    const a = { goal: "contract", depth: "built", code: "go", ai: "claude" };
    assertEquals(formatPlace(a, table), "goal:contract,depth:built,code:go,ai:claude");
    assertEquals(parsePlace("#place=goal:contract,depth:built,code:go,ai:claude", table), a);
    assertEquals(parsePlace("#view=abc&place=depth:math", table), { depth: "math" });
    assertEquals(parsePlace("#place=goal:rm-rf,depth:built,x:y,<script>:1,goal", table), { depth: "built" });
    assertEquals(parsePlace("", table), {});
    assertEquals(parsePlace("#place=%E0%A4%A", table), {});
    assertEquals(withPlace("#view=abc", { depth: "math" }, table), "#view=abc&place=depth:math");
    assertEquals(withPlace("#view=abc&place=goal:teach", {}, table), "#view=abc");
    assertEquals(withPlace("#place=goal:teach", {}, table), "");
    assertEquals(placedLevel("#place=depth:built", table), "model");
    assertEquals(placedLevel("#place=goal:teach", table), null);
    assertEquals(placedLevel("#view=abc", table), null);
    assertEquals(placedLevel("", table), null);
    assertEquals(placedLevel("#place=goal:contract", table), "model");
    assertEquals(placedLevel("#place=goal:contract,depth:answer", table), "outcome");
});

Deno.test("placement: a broken table is refused, not guessed at", () => {
    assertThrows(() => place({ version: 2 }, {}), TypeError);
    const bad = structuredClone(table);
    bad.questions[0].answers[0].weights = { P9: 1 };
    assertThrows(() => checkTable(bad), TypeError, "P9");
});

Deno.test("placement: nothing the first screen can show uses a modelling term", () => {
    assertEquals(modelTerms("Each place holds tokens; a transition fires."), ["place", "tokens", "transition", "fires"]);
    assertEquals(modelTerms("A marketplace of replaceable parts, with a network."), []);
    const texts: string[] = [];
    for (const q of table.questions) { texts.push(q.text); for (const a of q.answers) texts.push(a.text, a.because); }
    for (const p of Object.values<any>(table.personas)) for (const t of [p.note, p.offer]) if (t) texts.push(t);
    texts.push(...Object.values<string>(table.paths), ...Object.values<string>(table.levels));
    for (const answers of [{}, { goal: "contract", ai: "claude" }, { goal: "music", depth: "answer" }]) {
        const chip = chipText(place(table, answers));
        texts.push(chip.line, chip.because);
    }
    for (const t of texts) assertEquals(modelTerms(t), [], t);
});

Deno.test("finding 16: the chip's Depth is the level the page is at now, not the one the placement first chose", () => {
    const pl = place(table, { goal: "understand", depth: "answer", ai: "claude" });
    assertEquals(pl.level, "outcome");
    assert(chipText(pl, "math").line.endsWith("Depth: math"), chipText(pl, "math").line);
    assert(chipText(pl).line.endsWith("Depth: outcome"));
});
