// The editor's validator against the net JSON Schema (internal/netschema/net.schema.json,
// served at https://pflow.xyz/schema/net.json). The schema's own verdicts are checked in Go
// (internal/netschema/cases_test.go); this file holds the editor's half of the same vectors
// and keeps the two vocabularies equal, so neither can gain a key the other does not know.
import { assert, assertEquals } from "https://deno.land/std@0.224.0/assert/mod.ts";
import {
    ARC_KEYS, NET_KEYS, NET_TYPES, PLACE_KEYS, TRANSITION_KEYS, VIEW_ROLES, validateNet,
} from "./petri-validate.js";
import { enabled, fire, isColored, marking } from "./petri-sim.js";
import { fromJSON, setState } from "./petri-solver.js";

const schema = JSON.parse(await Deno.readTextFile(new URL("../internal/netschema/net.schema.json", import.meta.url)));
const vectors = JSON.parse(await Deno.readTextFile(new URL("../internal/netschema/testdata/cases.json", import.meta.url)));

// Keys the schema allows and the editor does not write, each with the reason.
// The editor's strict mode refuses them; tests below hold the list to both files.
const SCHEMA_ONLY: Record<string, Record<string, string>> = {};

const sorted = (xs: Iterable<string>) => [...xs].sort();

Deno.test("schema and editor know the same keys", () => {
    const pairs: Array<[string, Set<string>, object]> = [
        ["net", NET_KEYS, schema.properties],
        ["place", PLACE_KEYS, schema.$defs.Place.properties],
        ["transition", TRANSITION_KEYS, schema.$defs.Transition.properties],
        ["arc", ARC_KEYS, schema.$defs.Arc.properties],
    ];
    for (const [kind, editorKeys, props] of pairs) {
        const extra = Object.keys(SCHEMA_ONLY[kind] ?? {});
        assertEquals(sorted(Object.keys(props)), sorted([...editorKeys, ...extra]), `${kind} keys`);
        for (const k of extra) assert(!editorKeys.has(k), `${kind}.${k} is now an editor key: take it off SCHEMA_ONLY`);
    }
});

Deno.test("schema and editor agree on net types and view roles", () => {
    assertEquals(sorted(schema.properties["@type"].enum), sorted(NET_TYPES));
    assertEquals(sorted(schema.$defs.View.properties.role.enum), sorted(["", ...VIEW_ROLES]));
});

Deno.test("the shared vectors: the editor's verdicts", () => {
    assert(vectors.cases.length > 0);
    for (const c of vectors.cases) {
        const r = validateNet(structuredClone(c.doc), { strict: true });
        assertEquals(r.ok, c.editor, `${c.name}: ${JSON.stringify(r.errors)}`);
    }
});

// The shared firing vectors. go-pflow and pflow-rs replay the same steps through
// their own engines (parser/net_schema_test.go, crates/pflow-parser/tests).
Deno.test("the shared vectors: petri-sim fires them", () => {
    let fired = 0;
    for (const c of vectors.cases) {
        if (!c.fires) continue;
        let marks = marking(c.doc);
        for (const [i, step] of c.fires.entries()) {
            fired++;
            assertEquals(enabled(c.doc, step.transition, marks), step.marking !== null, `${c.name}: step ${i}`);
            const next = fire(c.doc, step.transition, marks);
            assertEquals(next, step.marking, `${c.name}: step ${i}`);
            if (next) marks = next;
        }
    }
    assert(fired > 0);
});

Deno.test("the shared vectors: petri-solver reads a lone 0 as the firing rule does", () => {
    for (const c of vectors.cases) {
        if (!c.fires || isColored(c.doc)) continue;
        const net = fromJSON(c.doc);
        assert(setState(net));
        for (const a of net.arcs) assertEquals(a.getWeightSum(), 1, c.name);
    }
});
