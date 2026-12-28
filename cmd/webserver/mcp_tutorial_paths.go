package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/pflow-xyz/pflow-xyz/internal/leancert"
	"github.com/pflow-xyz/pflow-xyz/internal/static"
)

// The lessons paths B to F add to path A's (docs/roadmap-rubric.md items 2.5
// and 3.3): Contracts, Systems, Prove it, Teach it, and Your track, taken apart.
// They have the shape of path A's and nothing of their own but data and the
// functions that read an engine's answer.
//
// On path B a line speaks about the model of a contract and never about its
// code: a contract conforms to its net, and the net's properties are proved.
// tutorialPathNotes says which two lessons of that path are still to come.

// shopParts are the parts of the order, worker and payment composition. Its
// flat net is the catalog's teach-order-payment.
var shopParts = []any{"orders", "workers", "payment"}

// property is the arguments of pflow_verify or pflow_lean for one property.
func property(kind, expr string) map[string]any {
	p := map[string]any{"kind": kind}
	if expr != "" {
		p["expr"] = expr
	}
	return map[string]any{"properties": []any{p}}
}

const supplyLaw = "alice + bob + carol == total_supply"

func sequence(ts ...any) map[string]any { return map[string]any{"sequence": ts} }

// readParts reads the marking a script on a composition ends in: how many are
// in one place, with every place's count as a fact ("workers/available").
func readParts(place string) func(map[string]any, map[string]any) (string, map[string]string, error) {
	return func(result, _ map[string]any) (string, map[string]string, error) {
		facts := counts(result["final_marking"])
		if result["completed"] != true || facts[place] == "" {
			return "", nil, errors.New("the script did not run to its end")
		}
		return facts[place], facts, nil
	}
}

func readRefund(result, second map[string]any) (string, map[string]string, error) {
	n, facts, err := readParts("payment/customer")(result, second)
	if err != nil {
		return "", nil, err
	}
	if n == "0" {
		return "no", facts, nil
	}
	return "yes", facts, nil
}

var schemasDiffer = regexp.MustCompile(`"([^"]*)" vs "([^"]*)"`)

// readJoin is what the engine says about joining to one port: "ok", or the code
// it refuses with.
func readJoin(subnet, port string) func(map[string]any, map[string]any) (string, map[string]string, error) {
	return func(result, _ map[string]any) (string, map[string]string, error) {
		candidates, _ := result["candidates"].([]any)
		for _, raw := range candidates {
			c, _ := raw.(map[string]any)
			ref, _ := c["ref"].(map[string]any)
			if ref["subnet"] != subnet || ref["port"] != port {
				continue
			}
			facts := map[string]string{"legal": number(result["lit"]), "asked": fmt.Sprint(len(candidates))}
			if c["ok"] == true {
				return "ok", facts, nil
			}
			tried, _ := c["tried"].([]any)
			if len(tried) == 0 {
				break
			}
			first, _ := tried[0].(map[string]any)
			verdict, _ := first["verdict"].(map[string]any)
			errs, _ := verdict["errors"].([]any)
			if len(errs) == 0 {
				break
			}
			e, _ := errs[0].(map[string]any)
			facts["code"], _ = e["code"].(string)
			message, _ := e["message"].(string)
			if m := schemasDiffer.FindStringSubmatch(message); m != nil {
				facts["from"], facts["to"] = m[1], m[2]
			}
			return facts["code"], facts, nil
		}
		return "", nil, fmt.Errorf("no verdict on joining to %s:%s", subnet, port)
	}
}

// readWhatIf compares how many are in one place at the end of the two
// scenarios. Half of one is the least difference it calls a difference.
func readWhatIf(place string) func(map[string]any, map[string]any) (string, map[string]string, error) {
	return func(result, _ map[string]any) (string, map[string]string, error) {
		table, _ := result["table"].(map[string]any)
		columns, rows := names(table["columns"]), []any{}
		rows, _ = table["rows"].([]any)
		at := -1
		for i, c := range columns {
			if c == place {
				at = i
			}
		}
		if at < 0 || len(rows) != 2 {
			return "", nil, fmt.Errorf("no two scenarios for %s", place)
		}
		value := func(row any) float64 {
			cells, _ := row.([]any)
			if at >= len(cells) {
				return 0
			}
			f, _ := cells[at].(float64)
			return f
		}
		before, after := value(rows[0]), value(rows[1])
		facts := map[string]string{"before": fmt.Sprintf("%.1f", before), "after": fmt.Sprintf("%.1f", after)}
		switch {
		case after-before > 0.5:
			return "up", facts, nil
		case before-after > 0.5:
			return "down", facts, nil
		}
		return "same", facts, nil
	}
}

// readVerdict is the verdict itself: proved, refuted or unknown.
func readVerdict(result, _ map[string]any) (string, map[string]string, error) {
	verdicts, _ := result["verdicts"].([]any)
	if len(verdicts) != 1 {
		return "", nil, fmt.Errorf("%d verdicts", len(verdicts))
	}
	v, _ := verdicts[0].(map[string]any)
	facts := map[string]string{"states": number(result["state_count"])}
	for _, k := range []string{"method", "evidence"} {
		facts[k], _ = v[k].(string)
	}
	status, _ := v["status"].(string)
	return status, facts, nil
}

// replayed puts the steps of a refutation to the engine that takes them.
var replayed = &secondCall{as: "replayed_with", tool: "pflow_fire", args: func(result map[string]any) (map[string]any, error) {
	verdicts, _ := result["verdicts"].([]any)
	if len(verdicts) != 1 {
		return nil, fmt.Errorf("%d verdicts", len(verdicts))
	}
	v, _ := verdicts[0].(map[string]any)
	ce, _ := v["counterexample"].(map[string]any)
	trace, _ := ce["trace"].([]any)
	if v["status"] != "refuted" || len(trace) == 0 {
		return nil, fmt.Errorf("the verdict is %v, with no steps to replay", v["status"])
	}
	return map[string]any{"sequence": trace}, nil
}}

func replayFacts(result, replay map[string]any) (map[string]string, error) {
	_, facts, err := readHolds(result, nil)
	if err != nil {
		return nil, err
	}
	if replay["fired"] != true {
		return nil, errors.New("the counterexample does not replay")
	}
	return facts, nil
}

func readReplayStuck(result, replay map[string]any) (string, map[string]string, error) {
	facts, err := replayFacts(result, replay)
	if err != nil {
		return "", nil, err
	}
	if len(names(replay["enabled"])) == 0 {
		return "nothing", facts, nil
	}
	return "something", facts, nil
}

func readReplayEats(result, replay map[string]any) (string, map[string]string, error) {
	facts, err := replayFacts(result, replay)
	if err != nil {
		return "", nil, err
	}
	facts["eating"] = counts(replay["marking"])["a_eating"]
	if facts["eating"] == "1" {
		return "yes", facts, nil
	}
	return "no", facts, nil
}

// readSameRun says whether two runs are the same run: every number of every
// series, as doubles.
func readSameRun(result, other map[string]any) (string, map[string]string, error) {
	mean := func(run map[string]any) string {
		metrics, _ := run["metrics"].(map[string]any)
		means, _ := metrics["mean"].(map[string]any)
		f, _ := means["bikes_done"].(float64)
		return fmt.Sprintf("%.2f", f)
	}
	facts := map[string]string{"first": mean(result), "second": mean(other)}
	if result["series"] == nil {
		return "", nil, errors.New("the run has no series")
	}
	if reflect.DeepEqual(result["series"], other["series"]) {
		return "same", facts, nil
	}
	return "different", facts, nil
}

func readSameEnd(result, other map[string]any) (string, map[string]string, error) {
	if result["fired"] != true || other["fired"] != true {
		return "", nil, errors.New("an order of steps did not run")
	}
	if reflect.DeepEqual(result["marking"], other["marking"]) {
		return "same", counts(result["marking"]), nil
	}
	return "different", counts(result["marking"]), nil
}

// leanSaid is what Lean said about the file in this very call. Nothing but
// "pass" lets a line call the file proved.
func leanSaid(result map[string]any) (map[string]string, error) {
	facts := map[string]string{}
	switch result["checked"] {
	case leancert.CheckPass:
		facts["lean"] = "Lean read this file here and accepted it."
	case leancert.CheckPending:
		facts["lean"] = "Lean has not finished reading this file here, so nothing in it counts as proved yet."
	case leancert.CheckFail:
		return nil, errors.New("Lean rejected the file")
	default:
		facts["lean"] = "Lean did not read this file on this server, so nothing in it counts as proved here."
	}
	source, _ := result["lean_source"].(string)
	if kept := keptCertificate(source); kept != "" {
		if result["checked"] == leancert.CheckPass {
			facts["lean"] += " A copy is kept at https://pflow.xyz/" + kept + "."
		} else {
			facts["lean"] += " A copy that Lean did accept, the same to the byte, is kept at https://pflow.xyz/" + kept + "."
		}
	}
	return facts, nil
}

// keptCertificate is the catalog's certificate with exactly these bytes, if the
// kernel accepted it (public/catalog/certificates.json).
func keptCertificate(source string) string {
	publicFS, err := static.Public()
	if err != nil {
		return ""
	}
	raw, err := fs.ReadFile(publicFS, certsIndex)
	if err != nil {
		return ""
	}
	var index certsFile
	if json.Unmarshal(raw, &index) != nil {
		return ""
	}
	sum := sha256.Sum256([]byte(source))
	for _, c := range index.Certificates {
		if c.Lean.SHA256 == hex.EncodeToString(sum[:]) && c.Lean.Checked == leancert.CheckPass {
			return c.File
		}
	}
	return ""
}

// readListed is how many states the file goes through one by one.
func readListed(result, _ map[string]any) (string, map[string]string, error) {
	facts, err := leanSaid(result)
	if err != nil {
		return "", nil, err
	}
	props, _ := result["properties"].([]any)
	if len(props) != 1 {
		return "", nil, fmt.Errorf("%d properties", len(props))
	}
	p, _ := props[0].(map[string]any)
	facts["certificate"], _ = p["certificate"].(string)
	facts["statement"], _ = p["statement"].(string)
	switch facts["certificate"] {
	case leancert.CertInvariant:
		return "none", facts, nil
	case leancert.CertExhaustive:
		return "all", facts, nil
	}
	return "", nil, fmt.Errorf("the certificate is %q", facts["certificate"])
}

// readClaim is what the file does with a claim: proves it, or refutes it.
func readClaim(result, _ map[string]any) (string, map[string]string, error) {
	facts, err := leanSaid(result)
	if err != nil {
		return "", nil, err
	}
	props, _ := result["properties"].([]any)
	if len(props) != 1 {
		return "", nil, fmt.Errorf("%d properties", len(props))
	}
	p, _ := props[0].(map[string]any)
	facts["steps"] = strings.Join(names(p["trace"]), ", then ")
	for id, n := range counts(p["marking"]) {
		facts[id] = n
	}
	status, _ := p["status"].(string)
	if status == leancert.Unchecked {
		status, _ = p["if_lean_passes"].(string)
	}
	return status, facts, nil
}

// The lessons of path F are about one BeatScript program, public/catalog/programs/
// lost-outro.beatscript, by the net BeatScript's own tool lowers it to
// (scripts/lower-program.mjs). A line may say what the program says and what the
// net answers; the net has no notes, sounds or tempo, so no line speaks of how
// the track sounds.
var (
	songPlaces = []string{"ready", "bar0", "bar2", "bar4", "bar6", "bar7", "bar9", "before_arrangement_close", "before_section_outro", "in_section_outro"}
	songDecks  = []string{"A_kick", "A_bass", "B_bass"}
)

// readHeld is which of some places hold the mark after a sequence: where a song
// is, or which of its parts play.
func readHeld(places []string) func(map[string]any, map[string]any) (string, map[string]string, error) {
	return func(result, _ map[string]any) (string, map[string]string, error) {
		if result["fired"] != true {
			return "", nil, errors.New("the sequence did not run")
		}
		facts, held := counts(result["marking"]), []string{}
		for _, p := range places {
			switch facts[p] {
			case "0":
			case "1":
				held = append(held, p)
			default:
				return "", nil, fmt.Errorf("%s holds %q", p, facts[p])
			}
		}
		facts["enabled"] = strings.Join(names(result["enabled"]), ", ")
		facts["held"] = strings.Join(held, " and ")
		return strings.Join(held, "+"), facts, nil
	}
}

// readHeard says whether a step is in no run at all, by a search that finished.
func readHeard(step string) func(map[string]any, map[string]any) (string, map[string]string, error) {
	return func(result, _ map[string]any) (string, map[string]string, error) {
		if result["complete"] != true {
			return "", nil, errors.New("the search stopped before an answer")
		}
		dead := names(result["dead_transitions"])
		facts := map[string]string{"states": number(result["states"]), "dead": strings.Join(dead, " and ")}
		if slices.Contains(dead, step) {
			return "never", facts, nil
		}
		return "heard", facts, nil
	}
}

// withoutLoop is the program with the word loop taken out: the last step of the
// reply leads on to the close and no longer back to the call.
func withoutLoop(net map[string]any) {
	arcs := []any{}
	eachArc(net, func(source, target string, arc map[string]any) {
		if source != "again" {
			arcs = append(arcs, arc)
		} else if target == "bar2" {
			arc["target"] = "before_arrangement_close"
			arcs = append(arcs, arc)
		}
	})
	net["arcs"] = arcs
}

// startAtClose is the program with "start close" in place of "start open".
func startAtClose(net map[string]any) {
	placeOf(net, "ready")["initial"] = []any{float64(0)}
	placeOf(net, "before_arrangement_close")["initial"] = []any{float64(1)}
}

func neverBoth(a, b string) map[string]any {
	return map[string]any{"properties": []any{map[string]any{"kind": "mutual-exclusion", "places": []any{a, b}, "bound": float64(1)}}}
}

var moreLessons = []tutorialLesson{
	// ---- E, Teach it ----
	{
		id:   "classroom",
		tool: "pflow_fire",
		setup: say{
			"One breakfast order: eggs and toast. The two are made separately, and it is served when both are ready.",
			"take_order puts a token in toast_to_make and one in eggs_to_cook. make_toast and cook_eggs each move their own, and serve needs both.",
			"take_order forks the marking in two, and serve joins it. make_toast and cook_eggs share no place, so neither can disable the other.",
		},
		ask: tutorialQuestion{
			text:    "Two people each make this breakfast. One makes the toast first, the other cooks the eggs first. Once both jobs are done, are the two kitchens in the same situation?",
			choices: []tutorialChoice{{"a", "Yes, exactly the same", "same"}, {"b", "No, the order leaves a trace", "different"}},
			args:    sequence("take_order", "make_toast", "cook_eggs"),
			second:  comparedWith(sequence("take_order", "cook_eggs", "make_toast")),
			read:    readSameEnd, expect: "same",
			reveal: say{
				"The same. What counts is what is ready, not who did it first. This course works that way too: each answer carries one short string for everything you have learned so far, and two people who learned the same things have the same string, whatever order they took. A class can compare that one string and nothing else.",
				"Both sequences reach one marking: eggs_ready {eggs_ready}, toast_ready {toast_ready}. Your progress in this course is a marking as well, and progress_cid is its content ID, so the same lessons give the same string in any order.",
				"The two firings commute, so both orders reach the same marking. progress_cid is the content ID of the syllabus net at your marking: a function of the state, not of the sequence that led to it.",
			},
			targets: []string{"node:eggs_ready", "node:toast_ready"},
		},
		review: tutorialQuestion{
			text:    "This time one of them has made the toast and not cooked the eggs yet, and the other has done both. Are the two kitchens in the same situation?",
			choices: []tutorialChoice{{"a", "Yes, exactly the same", "same"}, {"b", "No", "different"}},
			args:    sequence("take_order", "make_toast"),
			second:  comparedWith(sequence("take_order", "make_toast", "cook_eggs")),
			read:    readSameEnd, expect: "different",
			reveal: say{
				"No: one of them still has eggs to cook. Two strings that differ mean the two people have not learned the same things yet. They do not say who is ahead, and they do not carry a name.",
				"The markings differ: eggs_to_cook still holds {eggs_to_cook} in the first. A different marking has a different content ID.",
				"The first marking is the second with one firing of cook_eggs still to come, so the two documents differ and so do their content IDs.",
			},
			targets: []string{"node:eggs_to_cook", "node:eggs_ready"},
		},
		simplify: "The string says whether two people have learned the same lessons. It does not say how well, and it is not a mark.",
	},

	// ---- B, Contracts: the lessons that need nothing installed ----
	{
		id:   "supply",
		tool: "pflow_verify",
		setup: say{
			"A coin with three owners: Alice has 5, Bob has 3 and Carol has 2. The contract also keeps its own count of how many coins exist: 10. Owners pay each other, coins are made, and coins are destroyed.",
			"Four places: alice 5, bob 3, carol 2 and total_supply 10. A payment moves a token between owners. mint_to_ puts one in an owner and one in total_supply; burn_from_ takes one from each.",
			"The property is the linear invariant " + supplyLaw + ". It is what ERC-20 states as sum(balances) == totalSupply, here for three owners.",
		},
		ask: tutorialQuestion{
			text:    "Payments, new coins and destroyed coins, in any order. Can the three balances ever stop adding up to the contract's count?",
			choices: []tutorialChoice{{"a", "Yes, after enough of them", "yes"}, {"b", "No, never", "no"}},
			args:    property("invariant", supplyLaw),
			read:    readHolds, expect: "no",
			reveal: say{
				"Never. The count itself goes up and down, but every step that makes or destroys a coin changes a balance and the count by the same amount, and a payment only moves coins. This is about the model. Whether a contract's code does what the model does is a separate check.",
				supplyLaw + " is proved for this net. Each mint adds to both sides, each burn takes from both, and a payment leaves both alone. That a contract conforms to the net is a separate check.",
				"Proved from the arcs, without listing the states, which have no end here. The engine's evidence: {evidence}.",
			},
			targets: []string{"node:total_supply", "node:mint_to_bob", "node:burn_from_bob"},
		},
		review: tutorialQuestion{
			text:    "Somebody forgets one line: when a coin is made for Bob, the contract's count does not go up. Can the balances and the count disagree now?",
			choices: []tutorialChoice{{"a", "Yes", "yes"}, {"b", "No, never", "no"}},
			change: func(net map[string]any) {
				kept := []any{}
				for _, a := range net["arcs"].([]any) {
					if arc := a.(map[string]any); arc["source"] != "mint_to_bob" || arc["target"] != "total_supply" {
						kept = append(kept, a)
					}
				}
				net["arcs"] = kept
			},
			args: property("invariant", supplyLaw),
			read: readHolds, expect: "yes",
			reveal: say{
				"Yes, and the number of steps it takes is {steps}. Bob then has {bob} coins and the contract still counts {total_supply} in all. The promise was kept by one line in each step, and one of them is gone.",
				"Refuted: {trace} leaves bob at {bob} and total_supply at {total_supply}. The missing arc was half of what kept the two sides equal.",
				"Refuted, with a sequence of length {steps} that replays: {trace}. mint_to_bob's column no longer sums to zero against the invariant's weights.",
			},
			targets: []string{"node:mint_to_bob", "node:total_supply"},
		},
		simplify: "Three owners, one coin at a time. Allowances, pausing and who may make coins are left out: they decide who may act, not how many coins there are.",
	},
	{
		id:   "guard",
		tool: "pflow_fire",
		setup: say{
			"Alice has 3 coins and Bob has 4. There are two buttons: one pays 5 coins from Alice to Bob, the other pays 2 coins from Bob to Alice.",
			"Two places, alice 3 and bob 4. alice_pays_bob_5 has weight 5 on both of its arcs, and bob_pays_alice_2 has weight 2 on both.",
			"alice_pays_bob_5 has input weight 5 on alice, and the marking has alice at 3.",
		},
		ask: tutorialQuestion{
			text:    "Alice presses her button now. What happens?",
			choices: []tutorialChoice{{"a", "Bob gets the 3 coins she has", "part"}, {"b", "Nothing moves", "false"}, {"c", "Bob gets 5 and Alice owes 2", "owes"}},
			args:    sequence("alice_pays_bob_5"),
			read:    readFired, expect: "false",
			reveal: say{
				"Nothing moves. The payment takes 5 and there are {alice}, so it waits. Nobody wrote a separate rule that says so: the amount is part of the step.",
				"alice_pays_bob_5 does not fire: its arc from alice weighs 5 and alice holds {alice}. The arc weight is what holds it back. Enabled: {enabled}.",
				"The transition is enabled when M(alice) >= 5, and M(alice) is {alice}. A bound from below on one place needs no guard: an arc weight says it.",
			},
			targets: []string{"node:alice", "node:alice_pays_bob_5"},
		},
		review: tutorialQuestion{
			text:    "Bob presses his button first, which pays Alice 2. Can Alice's payment of 5 go through after that?",
			choices: []tutorialChoice{{"a", "Yes", "true"}, {"b", "No", "false"}},
			args:    sequence("bob_pays_alice_2", "alice_pays_bob_5"),
			read:    readFired, expect: "true",
			reveal: say{
				"Yes. Her 3 and his 2 make 5, which is exactly enough. Alice is left with {alice} and Bob with {bob}.",
				"The sequence fires: alice goes 3, 5, {alice}, and bob ends at {bob}. The step became possible because the marking changed.",
				"The sequence fires, since M(alice) reaches 5 before the second step. It ends at alice {alice}, bob {bob}.",
			},
			targets: []string{"node:bob_pays_alice_2", "node:alice_pays_bob_5", "node:alice"},
		},
		simplify: "The amounts are fixed, 5 and 2. In a real contract the caller picks the amount, and that takes a guard written as a formula, which this kind of model leaves out.",
	},

	// ---- C, Systems ----
	{
		id:        "compose",
		tool:      "pflow_bundle_run",
		instances: shopParts,
		setup: say{
			"An online shop made of three parts: a line with 2 orders in it, 2 workers, and a payment that goes through in stages. The parts are joined: taking an order from the line, giving it to a worker and starting its payment is one single step.",
			"Three subnets: orders holds 2 items, workers has 2 available, and payment is a saga that reserves, then charges, then commits. One event link joins orders' dequeue to workers' acquire, another joins it to payment's do:reserve.",
			"Three open nets glued along their boundaries. An event link identifies two transitions, so the flat net has one transition for dequeue, acquire and do:reserve together.",
		},
		ask: tutorialQuestion{
			text:    "The next order is taken from the line. How many of the 2 workers are still free?",
			choices: []tutorialChoice{{"a", "2: the line is a separate part", "2"}, {"b", "1", "1"}, {"c", "None", "0"}},
			args:    map[string]any{"script": []any{"orders/dequeue"}},
			read:    readParts("workers/available"), expect: "1",
			reveal: say{
				"The number still free is {workers/available}. Nobody sent the workers a message: the step belongs to all three parts at once, so they move together or not at all.",
				"workers/available holds {workers/available} and workers/in_use holds {workers/in_use}. dequeue, acquire and do:reserve are one transition in the joined net, so firing any one of them is firing all three.",
				"The glued transition's column is the sum of the three. It takes one from orders/items and one from workers/available, which now reads {workers/available}.",
			},
			targets: []string{"node:orders/items", "node:workers/available", "node:workers/in_use"},
		},
		review: tutorialQuestion{
			text:    "The payment for that order is then charged, and goes through. How many workers are free now?",
			choices: []tutorialChoice{{"a", "1: somebody still has to send the worker back", "1"}, {"b", "2", "2"}, {"c", "None", "0"}},
			args:    map[string]any{"script": []any{"orders/dequeue", "payment/do_charge", "payment/commit"}},
			read:    readParts("workers/available"), expect: "2",
			reveal: say{
				"The number free is {workers/available} again. The payment going through and the worker coming back are one step as well.",
				"workers/available holds {workers/available}: the third event link joins workers' release to payment's commit, so the commit released the worker.",
				"release and commit are one transition in the glued net, so commit's column returns the unit, and workers/available reads {workers/available}.",
			},
			targets: []string{"node:payment/completed", "node:workers/available"},
		},
		simplify: "There is one payment here. A real shop runs many at once, and each would be another copy of the same part.",
	},
	{
		id:        "legal-links",
		tool:      "pflow_bundle_candidates",
		instances: shopParts,
		setup: say{
			"The same shop. Each part has openings where another part can be joined on. Orders come out of the line; money goes in and out of the customer's wallet.",
			"Every subnet has ports. orders has the out-port out, where items leave, and payment has the port account:customer. A token link would make the two places one.",
			"Each open net has a boundary of typed ports. A token link glues along places, and it is legal when the types and directions of the two ports agree.",
		},
		ask: tutorialQuestion{
			text:    "Could the line hand its orders straight into the customer's wallet?",
			choices: []tutorialChoice{{"a", "Yes, any two parts can be joined", "ok"}, {"b", "No: one holds orders, and the other holds money", "E_SCHEMA_MISMATCH"}, {"c", "No: the wallet belongs to the same part as the line", "PAGE_SAME_SUBNET"}},
			args:    map[string]any{"from": map[string]any{"subnet": "orders", "port": "out"}, "prefer": "token"},
			read:    readJoin("payment", "account:customer"), expect: "E_SCHEMA_MISMATCH",
			reveal: say{
				"No. Each opening says what passes through it, and these two do not agree, so the join is refused before anything runs.",
				"Refused with {code}: orders' port out carries {from} and account:customer carries {to}. The engine tried {asked} ports and allows {legal}.",
				"The link is not in the language: the port types {from} and {to} differ, so there is no common interface to glue along ({code}).",
			},
			targets: []string{"node:orders/items", "node:payment/customer"},
		},
		review: tutorialQuestion{
			text:      "Now there is a second line for orders beside the first one. Could the first line hand its orders on to it?",
			choices:   []tutorialChoice{{"a", "Yes", "ok"}, {"b", "No: they do not hold the same thing", "E_SCHEMA_MISMATCH"}},
			instances: []any{"orders", "workers", "payment", "orders2"},
			args:      map[string]any{"from": map[string]any{"subnet": "orders", "port": "out"}, "prefer": "token"},
			read:      readJoin("orders2", "in"), expect: "ok",
			reveal: say{
				"Yes. Orders come out of one and orders go into the other, so the two openings fit.",
				"The token link from orders' out to orders2's in is legal: both ports carry the same type, and one goes out while the other goes in. Of {asked} ports tried, the number allowed is {legal}.",
				"The types agree and the directions are opposite, so the gluing is defined. Of {asked} ports, {legal} can be glued to this one by a token link.",
			},
			targets: []string{"node:orders/items", "node:orders2/items"},
		},
		simplify: "A join that fits is not always a join that is wise. This says the openings match, not that the joined system does what anybody wants.",
	},
	{
		id:        "failure",
		tool:      "pflow_bundle_run",
		instances: shopParts,
		setup: say{
			"The same shop, on a bad day. An order is taken, a worker gets it, the customer is charged, and then the last stage of the payment fails. Every stage has an undo, and the undos run.",
			"The scenario refund fires dequeue, do_charge and fail_commit, and then the saga unwinds with undo_charge and undo_reserve until rolled_back holds a token.",
			"The question is about the marking the compensating run ends in, and what is still reachable from there.",
		},
		ask: tutorialQuestion{
			text:    "When the undoing is over, how many of the 2 workers are free?",
			choices: []tutorialChoice{{"a", "2: everything was put back", "2"}, {"b", "1: one worker is still busy", "1"}, {"c", "None", "0"}},
			args:    map[string]any{"scenario": "refund"},
			read:    readParts("workers/available"), expect: "1",
			reveal: say{
				"The number free is {workers/available}. The payment undid its own work, and nobody gave the worker back. No part is broken by itself: the gap is in how they are joined, because a worker only comes back when a payment goes through.",
				"workers/available holds {workers/available} and workers/in_use holds {workers/in_use}. release is joined to commit, and a saga that ends in rolled_back never fires commit.",
				"In the marking the run ends in, the transition that fuses release and commit is dead: no sequence from here enables it again, so workers/in_use stays at {workers/in_use}.",
			},
			targets: []string{"node:payment/rolled_back", "node:workers/in_use", "node:workers/available"},
		},
		review: tutorialQuestion{
			text:    "And the customer, who was charged before it failed: do they have their money at the end?",
			choices: []tutorialChoice{{"a", "Yes", "yes"}, {"b", "No", "no"}},
			args:    map[string]any{"scenario": "refund"},
			read:    readRefund, expect: "yes",
			reveal: say{
				"Yes. Giving the money back is an undo inside the payment itself, so it ran. The worker belongs to another part, and no undo reaches that far.",
				"payment/customer holds {payment/customer} and payment/merchant holds {payment/merchant}: undo_charge put it back. The saga compensates its own steps, and only those.",
				"payment/customer is back at {payment/customer}. Each do has an undo inside the payment subnet; the fused acquire has none in workers.",
			},
			targets: []string{"node:payment/customer", "node:payment/merchant"},
		},
		simplify: "Only one thing fails here, at one moment. Where else it could fail is a question for the engine as well, and each answer comes back as steps.",
	},
	{
		id:   "what-if",
		tool: "pflow_what_if",
		setup: say{
			"A bike repair shop: 30 bikes waiting and one mechanic. A repair takes an hour on average, sometimes less and sometimes more, so the same ten hours are played 50 times.",
			"bikes_waiting holds 30 tokens and mechanics_free holds 1. start_repair takes one of each, finish_repair gives the mechanic back, and both have rate 1.",
			"Two ensembles of 50 seeded runs to time 10, equal but for one added unit in the initial marking. The numbers are means of the final markings.",
		},
		ask: tutorialQuestion{
			text:    "Five more bikes are brought in. Do more bikes get repaired in those ten hours?",
			choices: []tutorialChoice{{"a", "Yes, clearly more", "up"}, {"b", "About the same", "same"}, {"c", "Fewer", "down"}},
			args:    map[string]any{"place": "bikes_waiting", "delta": float64(5), "t_end": float64(10), "runs": float64(50), "samples": float64(11), "seed": float64(1)},
			read:    readWhatIf("bikes_done"), expect: "same",
			reveal: say{
				"About the same: {before} on average as it was, and {after} with five more waiting. The shop was never short of bikes, so more of them only makes the queue longer.",
				"The mean of bikes_done goes from {before} to {after}. bikes_waiting was never empty, so it was not what held start_repair back.",
				"The mean of bikes_done is {before} in one ensemble and {after} in the other. While mechanics_free is what start_repair waits for, more in bikes_waiting does not raise the throughput.",
			},
			targets: []string{"node:bikes_waiting", "node:bikes_done"},
		},
		review: tutorialQuestion{
			text:    "Take the five away again, and hire one more mechanic instead. Do more bikes get repaired?",
			choices: []tutorialChoice{{"a", "Yes, clearly more", "up"}, {"b", "About the same", "same"}, {"c", "Fewer", "down"}},
			args:    map[string]any{"place": "mechanics_free", "delta": float64(1), "t_end": float64(10), "runs": float64(50), "samples": float64(11), "seed": float64(1)},
			read:    readWhatIf("bikes_done"), expect: "up",
			reveal: say{
				"Clearly more: {after} on average instead of {before}. The mechanic was what every bike waited for, so that is where one more counts.",
				"The mean of bikes_done goes from {before} to {after}. mechanics_free is the place that start_repair was waiting for.",
				"The mean of bikes_done rises from {before} to {after}: mechanics_free was the binding input of start_repair.",
			},
			targets: []string{"node:mechanics_free", "node:bikes_done"},
		},
		simplify: "The second mechanic is as fast as the first and never in the way. The numbers are averages of made-up days, not a forecast for a real shop.",
	},

	// ---- D, Prove it ----
	{
		id:   "verdicts",
		tool: "pflow_verify",
		setup: say{
			"A coin with three owners and a count of how many coins exist. Coins can always be made, so there is no end to the situations it can be in.",
			"The net token-supply: alice, bob, carol and total_supply, with payments, mints and burns. The mints have no input, so its reachable markings are infinitely many.",
			"An unbounded net. A search with a budget sees a finite part of its reachability graph, while an argument on the incidence matrix covers all of it.",
		},
		ask: tutorialQuestion{
			text:    "We ask whether the coin can ever get stuck. The engine looks at the first 2000 situations it comes to, and none of them is stuck. What does it answer?",
			choices: []tutorialChoice{{"a", "It never gets stuck: proved", "proved"}, {"b", "It can get stuck: refuted", "refuted"}, {"c", "Unknown", "unknown"}},
			args:    map[string]any{"properties": []any{map[string]any{"kind": "deadlock-free"}}, "max_states": float64(2000)},
			read:    readVerdict, expect: "unknown",
			reveal: say{
				"Unknown. Having looked at {states} and found nothing is not the same as knowing there is nothing. Unknown is an honest answer, and it is never a yes.",
				"The verdict is unknown, by method {method}: no deadlock among the {states} markings the search reached, and it stopped at its budget with more to see.",
				"Unknown ({method}): the search was cut at {states} states of an infinite reachability graph. It is neither a proof nor a counterexample.",
			},
			targets: []string{"node:mint_to_alice", "node:total_supply"},
		},
		review: tutorialQuestion{
			text:    "Now we ask whether the balances always add up to the count. There is still no end to the situations. What does the engine answer?",
			choices: []tutorialChoice{{"a", "Always: proved", "proved"}, {"b", "Not always: refuted", "refuted"}, {"c", "Unknown again: there are too many", "unknown"}},
			args:    property("invariant", supplyLaw),
			read:    readVerdict, expect: "proved",
			reveal: say{
				"Proved, and it did not go through the situations at all. It read the steps: none of them can change the difference between the two sides, so nothing ever will.",
				"Proved, by method {method}: an invariant read off the arcs, which holds in every reachable marking however many there are. So read the method beside the verdict.",
				"Proved ({method}). The evidence: {evidence}. The size of the reachability graph does not enter into it.",
			},
			targets: []string{"node:alice", "node:bob", "node:carol", "node:total_supply"},
		},
		simplify: "A larger budget would look further and still see only a part. For this coin no budget is large enough, and for a small system the same search does reach the end.",
	},
	{
		id:   "counterexample",
		tool: "pflow_verify",
		setup: say{
			"Two people at a table, and two forks between them. Each picks up the fork on their left, then the one on their right, eats, and puts both down.",
			"Two philosophers and two forks: each moves from thinking to waiting to eating, and takes one fork at a time.",
			"The claim is deadlock-freedom. A refutation comes with a firing sequence from the initial marking, and pflow_fire takes that sequence on its own.",
		},
		ask: tutorialQuestion{
			text:    "We claim that these two never get stuck. The engine says the claim is wrong, and hands us two steps to try. We take those two steps ourselves. What can happen next?",
			choices: []tutorialChoice{{"a", "One of them can start to eat", "something"}, {"b", "Nothing at all", "nothing"}, {"c", "One of them can put a fork down", "putdown"}},
			args:    property("deadlock-free", ""),
			second:  replayed,
			read:    readReplayStuck, expect: "nothing",
			reveal: say{
				"Nothing at all. Each has one fork and waits for the other's. You did not have to believe the engine: it gave the steps, and anybody can take them and look.",
				"Firing {trace} leaves an empty enabled set. The refutation is a sequence of {steps} firings, and a second tool replayed it.",
				"The sequence {trace} is a witness: replayed from the initial marking it reaches a dead marking. Checking it costs {steps} firings, whatever finding it cost.",
			},
			targets: []string{"node:a_takes_left", "node:b_takes_left"},
		},
		review: tutorialQuestion{
			text:    "Another claim: the first person never gets to eat. The engine says that is wrong as well, and gives two steps. After we take them, is the first person eating?",
			choices: []tutorialChoice{{"a", "Yes", "yes"}, {"b", "No", "no"}},
			args:    property("invariant", "a_eating == 0"),
			second:  replayed,
			read:    readReplayEats, expect: "yes",
			reveal: say{
				"Yes: the left fork, then the right one. A single case is enough to end a claim that says never.",
				"Firing {trace} puts {eating} token in a_eating, which the claim said stays at 0.",
				"The replay of {trace} reaches a marking with a_eating = {eating}, so the invariant a_eating == 0 is refuted by {steps} firings.",
			},
			targets: []string{"node:a_takes_left", "node:a_takes_right", "node:a_eating"},
		},
		simplify: "The steps show that something can happen. They do not say that it is likely, or that it is the only way there.",
	},
	{
		id:   "reproduce",
		tool: "pflow_ssa",
		setup: say{
			"The bike repair shop, played once with chance in it: every repair takes a random time. The program that rolls the dice starts from a number you choose.",
			"bikes_waiting 30, mechanics_free 1. A stochastic run fires one transition at a time, at random times drawn from a seeded generator.",
			"One realization of the continuous-time Markov chain, by Gillespie's direct method, with the generator and the logarithm pinned so that a seed fixes every double.",
		},
		ask: tutorialQuestion{
			text:    "You and a friend both choose the number 1, on different computers. Do you get the same day at the shop?",
			choices: []tutorialChoice{{"a", "Roughly the same", "close"}, {"b", "Exactly the same, to the last digit", "same"}, {"c", "No, chance is chance", "different"}},
			args:    map[string]any{"t_end": float64(4), "points": float64(9), "seed": float64(1)},
			second:  comparedWith(map[string]any{"t_end": float64(4), "points": float64(9), "seed": float64(1)}),
			read:    readSameRun, expect: "same",
			reveal: say{
				"Exactly the same. Three programs in three languages, Go, JavaScript and Rust, give this same day to the last digit. So you can hand somebody the question and the number, and they can check your answer without trusting you.",
				"Both runs agree in every sample. The seed is part of the call, and go-pflow, this site's JavaScript and pflow-rs's build for the browser return the same doubles for this net.",
				"Seed 1 gives one trajectory, bit for bit: the time average of bikes_done is {first} in both. The generator is xoshiro256** and the logarithm is a pinned port, so no platform's own library enters.",
			},
			targets: []string{"node:bikes_done"},
		},
		review: tutorialQuestion{
			text:    "This time your friend types 2, and you keep 1. Do you still get the same day?",
			choices: []tutorialChoice{{"a", "Yes, the shop is the same", "same"}, {"b", "No, another day", "different"}},
			args:    map[string]any{"t_end": float64(4), "points": float64(9), "seed": float64(1)},
			second:  comparedWith(map[string]any{"t_end": float64(4), "points": float64(9), "seed": float64(2)}),
			read:    readSameRun, expect: "different",
			reveal: say{
				"Another day at the same shop. That is why a result made with chance has to come with its number: without it nobody can check it.",
				"The runs differ: the time average of bikes_done is {first} with seed 1 and {second} with seed 2. A result from a stochastic run names its seed.",
				"Two realizations of one process: the time averages of bikes_done are {first} and {second}. The seed belongs to the evidence, beside the net's content ID and the engine's version.",
			},
			targets: []string{"node:bikes_done"},
		},
		simplify: "One day proves nothing about a usual day. Repeating a run shows that it was reported faithfully; many runs with different numbers show what is usual.",
	},
	{
		id:   "lean",
		tool: "pflow_lean",
		setup: say{
			"The coin again: three balances and a count. This time the engine writes its reasons down in a file, for Lean, a separate program that does one thing: it checks proofs, and accepts nothing on trust.",
			"token-supply again, and the law " + supplyLaw + ". pflow_lean writes the net and the law as a Lean file with a certificate, and the Lean kernel decides whether the file holds.",
			"The theorem ranges over every marking reachable in the net. Its certificate is the P-invariant's weight vector, and the kernel checks it against each transition's column.",
		},
		ask: tutorialQuestion{
			text:    "There is no end to the situations this coin can be in. How many of them does the file go through to show that the balances always add up?",
			choices: []tutorialChoice{{"a", "All of them", "all"}, {"b", "None of them", "none"}, {"c", "Enough to be fairly sure", "some"}},
			args:    property("invariant", supplyLaw),
			read:    readListed, expect: "none",
			reveal: say{
				"None. The file goes through the steps instead, and there are only twelve of those: none can break the match, so no situation ever will. {lean}",
				"None: the certificate is a {certificate}, checked once for each of the twelve transitions. {lean}",
				"The statement is: {statement}. The proof is by induction on firings with a {certificate} certificate, so its size follows the net and not the state space. {lean}",
			},
			targets: []string{"node:total_supply"},
		},
		review: tutorialQuestion{
			text:    "Somebody asks for a file that says Alice never has more than 5 coins. What is in the file they get?",
			choices: []tutorialChoice{{"a", "A proof of it", "proved"}, {"b", "Steps that break it", "refuted"}, {"c", "Nothing, only that it is unknown", "unknown"}},
			args:    property("invariant", "alice <= 5"),
			read:    readClaim, expect: "refuted",
			reveal: say{
				"Steps that break it: after them Alice has {alice}. A proof checker is no help to a claim that is false. {lean}",
				"A refutation: {steps} reaches alice = {alice}, and the file states that this marking is reachable. {lean}",
				"The theorem is the negation, by a witness: the sequence {steps} and the marking it reaches, with alice at {alice}. {lean}",
			},
			targets: []string{"node:alice"},
		},
		simplify: "The file is about the model. That a real contract or program conforms to the model is another check, and Lean does not make it.",
	},
	// ---- F, Your track, taken apart ----
	{
		id:   "song-position",
		tool: "pflow_fire",
		setup: say{
			"One track, written in BeatScript: an intro of 2 bars, a call of 4 and a reply of 4, and then the call and the reply again. An outro of 2 bars is written after them. We follow the song from one change to the next: each step is a bar where something starts or stops. Bars count from 0, as BeatScript counts them.",
			"BeatScript's own tool made this net from the program. One token says where the song is: in ready, then bar0, bar2 and so on, and each to_bar step moves it.",
			"The program is lowered to a net with one position token. ready, the bar places, and the places of the parts that are written and not in the song's order never hold more than one token between them.",
		},
		ask: tutorialQuestion{
			text:    "Press play. The intro starts, then the call starts, and then the filter that opens over the call's first 2 bars is done. Where is the song now?",
			choices: []tutorialChoice{{"a", "In the intro, at bar 2", "bar2"}, {"b", "In the call, at bar 4", "bar4"}, {"c", "In the reply, at bar 6", "bar6"}},
			args:    sequence("to_bar0", "to_bar2", "to_bar4"),
			read:    readHeld(songPlaces), expect: "bar4",
			reveal: say{
				"In the call, at bar 4: 2 bars of intro and 2 bars of call. A song is in one spot at a time, and each step moves it to the next.",
				"The token is in {held}, whose label is \"call, from bar 4\". What can happen next: {enabled}.",
				"Three firings carry the one position token from ready to {held}. The only enabled transition is {enabled}, so the run up to here is the only one there is.",
			},
			targets: []string{"node:bar4", "node:to_bar4"},
		},
		review: tutorialQuestion{
			text:    "The song plays on, and the reply comes to its end. Where is the song after that?",
			choices: []tutorialChoice{{"a", "At the start of the outro", "in_section_outro"}, {"b", "Back at the start of the call", "bar2"}, {"c", "Back at the start of the intro", "bar0"}},
			args:    sequence("to_bar0", "to_bar2", "to_bar4", "to_bar6", "to_bar7", "to_bar9", "again"),
			read:    readHeld(songPlaces), expect: "bar2",
			reveal: say{
				"Back at the start of the call. The program says that the call and the reply loop. The intro was only the way in, and it does not come round again.",
				"The step again takes the token from bar9 back to {held}. Nothing leads back to bar0.",
				"again closes a cycle through bar2, bar4, bar6, bar7 and bar9. ready and bar0 lie before the cycle, and no firing returns the token to them.",
			},
			targets: []string{"node:again", "node:bar2"},
		},
		simplify: "This is the order of the song as it is written, and nothing about how it sounds. Notes, sounds and tempo are left out, and so is how long each stretch lasts.",
	},
	{
		id:   "song-parts",
		tool: "pflow_fire",
		setup: say{
			"The same track. Deck A has a kick and a bass, and deck B has a bass of its own. Each section says which of them play. The intro is the kick alone.",
			"A_kick, A_bass and B_bass each hold a token while that part plays. The step into a section takes and puts those tokens as it moves the song on.",
			"Each part of a deck is one place with 0 or 1 tokens. A step into a section moves the position token and updates the parts in the same firing.",
		},
		ask: tutorialQuestion{
			text:    "The intro is over, and the call starts at bar 2. What is playing now?",
			choices: []tutorialChoice{{"a", "Deck A's kick", "A_kick"}, {"b", "Deck A's kick and deck A's bass", "A_kick+A_bass"}, {"c", "Deck A's kick and deck B's bass", "A_kick+B_bass"}},
			args:    sequence("to_bar0", "to_bar2"),
			read:    readHeld(songDecks), expect: "A_kick+A_bass",
			reveal: say{
				"The kick and deck A's bass. The kick was there from the intro and plays on; the start of the call brings in the bass.",
				"A token in each of {held}. to_bar0 put the first one there, and to_bar2 the second, as it moved the song into the call.",
				"The marking restricted to the parts is {held}. to_bar2 has an arc into A_bass and none to or from A_kick, so the kick is untouched by it.",
			},
			targets: []string{"node:A_kick", "node:A_bass", "node:to_bar2"},
		},
		review: tutorialQuestion{
			text:    "Later the reply starts, at bar 6. What is playing now?",
			choices: []tutorialChoice{{"a", "Deck A's kick and both basses", "A_kick+A_bass+B_bass"}, {"b", "Deck B's bass", "B_bass"}, {"c", "Deck A's kick and deck B's bass", "A_kick+B_bass"}},
			args:    sequence("to_bar0", "to_bar2", "to_bar4", "to_bar6"),
			read:    readHeld(songDecks), expect: "A_kick+B_bass",
			reveal: say{
				"The kick and deck B's bass. One step does both: it takes deck A's bass out and brings deck B's bass in, on the same bar.",
				"A token in each of {held}. to_bar6 takes the token from A_bass and puts one in B_bass.",
				"to_bar6 consumes A_bass and produces B_bass in one firing, so no marking has the reply under way with deck A's bass still in.",
			},
			targets: []string{"node:to_bar6", "node:A_bass", "node:B_bass"},
		},
		simplify: "It says which parts play, and not what they play. The notes are not in it: write another bass line and these answers stay the same.",
	},
	{
		id:   "song-loop",
		tool: "pflow_reachability",
		setup: say{
			"The same track. The program names three stretches: it opens with the intro, then comes a set, which is the call and the reply, and a close, which is the outro and then the end.",
			"The same net. A song that ends would be a run that comes to a marking where nothing can fire. pflow_reachability looks for one from the start.",
			"The song ends by itself exactly when some reachable marking is dead. The graph is small enough to list in full.",
		},
		ask: tutorialQuestion{
			text:    "Nobody touches it. Does this track ever come to its end?",
			choices: []tutorialChoice{{"a", "Yes, after the outro", "yes"}, {"b", "No, it goes round for ever", "no"}},
			args:    map[string]any{},
			read:    readStuck, expect: "no",
			reveal: say{
				"No, it goes round for ever. The engine listed every spot this song can be in, all {states} of them, and from each one it goes on. That is an answer about the whole song, however long it is left running.",
				"All {states} states were listed, and each has a step that can fire. After bar9 that step is again, back to bar2.",
				"The graph has {states} markings and no dead one. It is one path into one cycle, so the run is infinite and the only one.",
			},
			targets: []string{"node:again", "node:bar9"},
		},
		review: tutorialQuestion{
			text:    "The set says loop. Take that one word out, and the song goes on from the reply to the close. Does it come to its end now?",
			choices: []tutorialChoice{{"a", "Yes", "yes"}, {"b", "No, it still goes round for ever", "no"}},
			change:  withoutLoop,
			args:    map[string]any{},
			read:    readStuck, expect: "yes",
			reveal: say{
				"Yes. One word made the difference: now the reply leads to the outro, and after the outro there is nothing left to come.",
				"Now there is a marking where nothing can fire. The steps to it: {trace}.",
				"The cycle is gone, and the graph is a path with a dead marking at its end, reached by {trace}.",
			},
			targets: []string{"node:again", "node:in_section_outro"},
		},
		simplify: "This is the program left alone. Somebody at the decks can stop it at any moment, and that is not in the program.",
	},
	{
		id:   "song-unheard",
		tool: "pflow_reachability",
		setup: say{
			"The same track, as it was, with its loop. The last section in the program is the outro: 2 bars, the kick on its own.",
			"The same net. to_section_outro is the step that starts the outro. A step that is in no run at all is called dead.",
			"to_section_outro is in the net because the program writes the section. Whether it is live at all is a question about the reachable markings.",
		},
		ask: tutorialQuestion{
			text:    "Somebody lets this track run all night. When do they hear the outro?",
			choices: []tutorialChoice{{"a", "After every reply", "round"}, {"b", "Once, at the very end", "once"}, {"c", "Never", "never"}},
			args:    map[string]any{},
			read:    readHeard("to_section_outro"), expect: "never",
			reveal: say{
				"Never. The set loops, so the song does not get to its close, and the outro is written and not heard. BeatScript warns about this when it checks the program, and the engine here agrees: it went through all {states} spots the song can be in, and none is the outro.",
				"Two steps can never fire, in any run: {dead}. The search covered all {states} states, so that is certain.",
				"{dead} are dead transitions: enabled in none of the {states} reachable markings. The search was complete, so this is a proof and not a sample.",
			},
			targets: []string{"node:to_section_outro", "node:to_arrangement_close"},
		},
		review: tutorialQuestion{
			text:    "Change one line of the program, so that the song starts at its close. Is the outro heard now?",
			choices: []tutorialChoice{{"a", "Yes", "heard"}, {"b", "No, still never", "never"}},
			change:  startAtClose,
			args:    map[string]any{},
			read:    readHeard("to_section_outro"), expect: "heard",
			reveal: say{
				"Yes, and now it is the rest that nobody hears: the intro, the call and the reply. What is heard follows from where a song starts and where it can go, and not from what is written in it.",
				"With the token in before_arrangement_close at the start, to_section_outro can fire. Now these never can: {dead}.",
				"Liveness is relative to the initial marking. From this one {states} markings are reachable, and the dead transitions are {dead}.",
			},
			targets: []string{"node:before_arrangement_close", "node:to_section_outro"},
		},
		simplify: "Never heard means never reached by the song as it is written. It does not say that the outro is a mistake: somebody may keep it there on purpose.",
	},
	{
		id:   "song-turns",
		tool: "pflow_verify",
		setup: say{
			"The same track. Two basses at once can turn to mud, so this one has them take turns: deck A plays its bass in the call, and deck B plays its own in the reply.",
			"A_bass and B_bass hold a token while they play. pflow_verify takes the claim that the two together never hold more than one.",
			"The property is A_bass + B_bass <= 1 at every reachable marking. A P-invariant that covers both places settles it from the arcs alone.",
		},
		ask: tutorialQuestion{
			text:    "However long the song runs, is there ever a moment when both basses play?",
			choices: []tutorialChoice{{"a", "Yes, for a moment as the sections change", "yes"}, {"b", "No, never", "no"}},
			args:    neverBoth("A_bass", "B_bass"),
			read:    readHolds, expect: "no",
			reveal: say{
				"No, never, and that is proved. Every step that brings one bass in takes the other out, so the engine has it from how the song is put together. It did not have to play it through.",
				"Proved from the arcs: {evidence}. One token is shared between the two basses and the bars before them.",
				"The invariant is {evidence}. It covers A_bass and B_bass with weight 1 each, so their sum is at most 1 in every reachable marking.",
			},
			targets: []string{"node:A_bass", "node:B_bass"},
		},
		review: tutorialQuestion{
			text:    "Now deck A's kick and deck B's bass. Do those two ever play at the same time?",
			choices: []tutorialChoice{{"a", "Yes", "yes"}, {"b", "No, never", "no"}},
			args:    neverBoth("A_kick", "B_bass"),
			read:    readHolds, expect: "yes",
			reveal: say{
				"Yes, and the engine says where: {steps} steps in, when the reply starts at bar 6. Asked about two parts of a song, it gives either a proof that they never meet or the way to a bar where they do.",
				"Refuted in {steps} steps: {trace}. After them A_kick and B_bass each hold a token.",
				"A counterexample of length {steps}: {trace}. It reaches A_kick = {A_kick} and B_bass = {B_bass}, a sum of 2.",
			},
			targets: []string{"node:A_kick", "node:B_bass", "node:to_bar6"},
		},
		simplify: "The engine goes by which parts are written to play. Whether two of them get in each other's way is for the ear.",
	},
}
