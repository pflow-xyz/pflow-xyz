// The shell's built-in views: the pure parts (what a view runs, what it says about it). The DOM is scripts/shell-smoke.ts's.
import { assert, assertEquals, assertStringIncludes } from "https://deno.land/std@0.224.0/assert/mod.ts";
import { plotCall } from "./petri-shell-views.js";
import { labelSeries, odeCapacityCaveat } from "./petri-results.js";
import { Registry, createHeadlessHost } from "./petri-commands.js";

const coffee = JSON.parse(await Deno.readTextFile(new URL("../examples/landing/coffee-shop.jsonld", import.meta.url)));

Deno.test("finding 3: a plot pushed with engine ssa runs the SSA with its runs and seed; ODE otherwise", async () => {
    assertEquals(plotCall({ engine: "ssa", runs: 20, seed: 7, t_end: 30 }), { id: "sim.ssa", args: { t_end: 30, runs: 20, seed: 7 } });
    assertEquals(plotCall({ t_end: 20 }), { id: "sim.ode", args: { t_end: 20 } });
    assertEquals(plotCall({ engine: "ode", runs: 20, seed: 7 }), { id: "sim.ode", args: { t_end: 10 } }); // the ODE takes neither
    assertEquals(plotCall(undefined), { id: "sim.ode", args: { t_end: 10 } });
    // the call is one the registry accepts, and it is the SSA that answers
    const reg = new Registry(createHeadlessHost(structuredClone(coffee)));
    const call = plotCall({ engine: "ssa", runs: 3, seed: 7, t_end: 5, points: 11 });
    const r: any = await reg.execute(call.id, call.args);
    const art: any = reg.artifact(r.artifact);
    assertEquals(art.source.command, "sim.ssa");
    assertEquals(art.data.x.length, 11);
});

Deno.test("finding 12: the legend names places by label, and the ODE plot says it ignores capacities", async () => {
    const reg = new Registry(createHeadlessHost(structuredClone(coffee)));
    const r: any = await reg.execute("sim.ode", { t_end: 20 });
    const art: any = reg.artifact(r.artifact);
    const labelled: any = labelSeries(art, coffee);
    assertEquals(labelled.data.series.map((s: any) => s.label), ["Coffee Beans", "Empty Cups", "Served Coffee", "Waiting Customers"]);
    assertEquals(labelled.data.series.map((s: any) => s.name), art.data.series.map((s: any) => s.name)); // ids still key everything
    assert(art.data.series.every((s: any) => s.label === undefined), "the artifact itself is not changed");
    const caveat = odeCapacityCaveat(coffee, art);
    assertStringIncludes(caveat, "does not enforce capacities");
    // the live report: Empty Cups climbs past 40 with capacity 10, and the plot said nothing
    assertStringIncludes(caveat, "Empty Cups (capacity 10) reaches 43");
    // no capacity, no caveat
    const free = structuredClone(coffee);
    for (const p of Object.values(free.places) as any[]) p.capacity = [0, 0, 0];
    assertEquals(odeCapacityCaveat(free, art), "");
    // two places with one label are told apart by their ids
    const twin = structuredClone(coffee);
    twin.places.ServedCoffee.label = "Coffee Beans";
    assertEquals((labelSeries(art, twin) as any).data.series.slice(0, 3).map((s: any) => s.label), ["Coffee Beans (CoffeeBeans)", "Empty Cups", "Coffee Beans (ServedCoffee)"]);
});
