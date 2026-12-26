package main

import (
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
)

// What each lesson asks, and what the engine is asked (docs/ONBOARDING-DESIGN.md
// section 6.8). A lesson's name, payoff, prerequisites and net come from the
// ontology (internal/ontology); this file holds the runnable half, by lesson
// id. mcp_tutorial_test.go fails when the two lists differ, and runs every
// question.
//
// No answer is stored as an answer: `read` takes it from the engine's result.
// `expect` is the answer the reveal's words were written for, so a changed
// engine is refused (tutorialAnswer) instead of being narrated wrongly.

type tutorialChoice struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	value string // what the engine's answer reads as when this choice is right
}

// say is one line at each depth: outcome (no modelling words), model, math.
type say struct{ outcome, model, math string }

func (s say) at(depth string) string {
	switch depth {
	case "math":
		return s.math
	case "model":
		return s.model
	}
	return s.outcome
}

type tutorialQuestion struct {
	text    string
	choices []tutorialChoice
	change  func(net map[string]any) // the one change a review makes; nil for the lesson's own net
	// instances is that change for a lesson about a composition: other parts
	instances []any
	args      map[string]any // the engine call, beside the net
	second    *secondCall    // when the answer takes two calls
	read      func(result, second map[string]any) (value string, facts map[string]string, err error)
	expect    string
	reveal    say
	targets   []string // what the reveal points at
}

// secondCall is another engine call on the same model: a run to compare with, or
// the first call's own answer put to another tool. It stands beside the first in
// the answer's engine part, under `as`.
type secondCall struct {
	as   string
	tool string // the lesson's own when empty
	args func(result map[string]any) (map[string]any, error)
}

// comparedWith is a second call whose arguments do not depend on the first.
func comparedWith(args map[string]any) *secondCall {
	return &secondCall{as: "compared_with", args: func(map[string]any) (map[string]any, error) { return args, nil }}
}

type tutorialLesson struct {
	id          string
	tool        string
	instances   []any // the parts of the composition the lesson is about; nil for a plain net
	setup       say
	ask, review tutorialQuestion
	simplify    string // what the model leaves out
}

func placeOf(net map[string]any, id string) map[string]any {
	p, _ := net["places"].(map[string]any)[id].(map[string]any)
	return p
}

func eachArc(net map[string]any, f func(source, target string, arc map[string]any)) {
	arcs, _ := net["arcs"].([]any)
	for _, a := range arcs {
		arc, _ := a.(map[string]any)
		source, _ := arc["source"].(string)
		target, _ := arc["target"].(string)
		f(source, target, arc)
	}
}

// number is a JSON number as a person writes it.
func number(v any) string {
	f, ok := v.(float64)
	if !ok {
		return "?"
	}
	return fmt.Sprintf("%g", f)
}

func names(v any) []string {
	out := []string{}
	list, _ := v.([]any)
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func readMarking(place string) func(map[string]any, map[string]any) (string, map[string]string, error) {
	return func(result, _ map[string]any) (string, map[string]string, error) {
		m, _ := result["marking"].(map[string]any)
		if result["fired"] != true || m[place] == nil {
			return "", nil, fmt.Errorf("the sequence did not fire")
		}
		return number(m[place]), map[string]string{"count": number(m[place])}, nil
	}
}

func readEnabled(result, _ map[string]any) (string, map[string]string, error) {
	return strings.Join(names(result["enabled"]), "+"), map[string]string{"enabled": strings.Join(names(result["enabled"]), ", ")}, nil
}

func readFired(result, _ map[string]any) (string, map[string]string, error) {
	facts := counts(result["marking"])
	facts["enabled"] = strings.Join(names(result["enabled"]), ", ")
	return fmt.Sprint(result["fired"]), facts, nil
}

// counts is a marking as facts a line can name.
func counts(marking any) map[string]string {
	out := map[string]string{}
	m, _ := marking.(map[string]any)
	for id, n := range m {
		out[id] = number(n)
	}
	return out
}

// readTotal says whether the plain total of every place is one of the
// invariants the engine found.
func readTotal(result, _ map[string]any) (string, map[string]string, error) {
	invariants, _ := result["p_invariants"].([]any)
	if len(invariants) == 0 {
		return "", nil, fmt.Errorf("no invariant")
	}
	facts := map[string]string{}
	for _, raw := range invariants {
		inv, _ := raw.(map[string]any)
		coefficients, _ := inv["coefficients"].(map[string]any)
		facts["equation"], _ = inv["equation"].(string)
		plain := len(coefficients) == 3
		for _, c := range coefficients {
			plain = plain && c == float64(1)
		}
		if plain {
			facts["value"] = number(inv["value"])
			return "fixed", facts, nil
		}
	}
	return "changes", facts, nil
}

func readStuck(result, _ map[string]any) (string, map[string]string, error) {
	facts := map[string]string{"states": number(result["states"])}
	switch result["deadlock_free"] {
	case true:
		return "no", facts, nil
	case false:
		w, _ := result["witness"].(map[string]any)
		facts["trace"] = strings.Join(names(w["trace"]), ", then ")
		return "yes", facts, nil
	}
	return "", nil, fmt.Errorf("the search stopped before an answer")
}

func readHolds(result, _ map[string]any) (string, map[string]string, error) {
	verdicts, _ := result["verdicts"].([]any)
	if len(verdicts) != 1 {
		return "", nil, fmt.Errorf("%d verdicts", len(verdicts))
	}
	v, _ := verdicts[0].(map[string]any)
	ce, _ := v["counterexample"].(map[string]any)
	facts := counts(ce["marking"])
	facts["evidence"], _ = v["evidence"].(string)
	switch v["status"] {
	case "proved":
		return "no", facts, nil
	case "refuted":
		facts["steps"], facts["trace"] = fmt.Sprint(len(names(ce["trace"]))), strings.Join(names(ce["trace"]), ", then ")
		return "yes", facts, nil
	}
	return "", nil, fmt.Errorf("the verdict is %v", v["status"])
}

// readPeak compares the largest sampled value of `infected` in the two runs.
func readPeak(result, base map[string]any) (string, map[string]string, error) {
	peak := func(run map[string]any) (float64, error) {
		series, _ := run["series"].(map[string]any)
		list, _ := series["infected"].([]any)
		if len(list) == 0 || run["truncated"] != false {
			return 0, fmt.Errorf("the run did not finish")
		}
		most := math.Inf(-1)
		for _, v := range list {
			f, _ := v.(float64)
			most = max(most, f)
		}
		return most, nil
	}
	after, err := peak(result)
	if err != nil {
		return "", nil, err
	}
	before, err := peak(base)
	if err != nil {
		return "", nil, err
	}
	facts := map[string]string{"before": fmt.Sprintf("%.1f", before), "after": fmt.Sprintf("%.1f", after)}
	switch {
	case after-before > 0.05:
		return "up", facts, nil
	case before-after > 0.05:
		return "down", facts, nil
	}
	return "same", facts, nil
}

// tutorialLessons is every lesson, by its position in the ontology: path A's
// here, and those the other paths add in mcp_tutorial_paths.go.
var tutorialLessons = slices.Concat(firstLessons, moreLessons)

var firstLessons = []tutorialLesson{
	{
		id:   "tokens",
		tool: "pflow_fire",
		setup: say{
			"A drinks machine. You have 3 coins in your wallet, the machine holds 2 drinks, and it shows no credit yet.",
			"Four places: wallet holds 3 tokens, stock holds 2, credit and sold hold none. The transition insert_coin takes one token from wallet and puts one in credit.",
			"The marking is wallet 3, credit 0, stock 2, sold 0. Firing insert_coin adds its column of the incidence matrix: wallet -1, credit +1.",
		},
		ask: tutorialQuestion{
			text:    "You put in one coin. How much credit does the machine show?",
			choices: []tutorialChoice{{"a", "None: nothing has been sold yet", "0"}, {"b", "1", "1"}, {"c", "3: everything in the wallet", "3"}},
			args:    map[string]any{"sequence": []any{"insert_coin"}},
			read:    readMarking("credit"), expect: "1",
			reveal: say{
				"The credit is {count}. One coin left the wallet and one credit appeared. Nothing else moved.",
				"credit holds {count} token. A transition moves only what its arcs name: one token out of wallet, one into credit.",
				"The new marking is the old one plus insert_coin's column of the incidence matrix, and credit reads {count}.",
			},
			targets: []string{"node:insert_coin", "node:credit"},
		},
		review: tutorialQuestion{
			text:    "This time you put in all three coins and buy one drink. How much credit is left?",
			choices: []tutorialChoice{{"a", "None", "0"}, {"b", "1", "1"}, {"c", "2", "2"}, {"d", "3", "3"}},
			args:    map[string]any{"sequence": []any{"insert_coin", "insert_coin", "insert_coin", "vend"}},
			read:    readMarking("credit"), expect: "2",
			reveal: say{
				"The credit is {count}. Three coins went in, and the drink used one of them.",
				"credit holds {count} tokens: insert_coin put three in, vend took one out.",
				"Three times insert_coin's column plus vend's column leaves credit at {count}.",
			},
			targets: []string{"node:vend", "node:credit"},
		},
		simplify: "One coin buys one drink. A real machine has prices, change and a coin return, and each would be more of the same pieces.",
	},
	{
		id:   "enabled",
		tool: "pflow_info",
		setup: say{
			"A waiting line with room for 3. Right now nobody is in it.",
			"Two places: slots holds 3 tokens, items holds none. enqueue takes a slot and makes an item; dequeue takes an item and gives the slot back.",
			"The marking is items 0, slots 3. A transition is enabled when every input place holds at least its arc's weight.",
		},
		ask: tutorialQuestion{
			text:    "The line is empty. What can happen next?",
			choices: []tutorialChoice{{"a", "Only: somebody joins", "enqueue"}, {"b", "Only: somebody leaves", "dequeue"}, {"c", "Either one", "dequeue+enqueue"}},
			args:    map[string]any{},
			read:    readEnabled, expect: "enqueue",
			reveal: say{
				"Only joining. Nobody can leave an empty line, and nobody had to write that rule down: there is nothing there to take.",
				"The enabled set is {enabled}. dequeue needs a token in items, and items holds none.",
				"The enabled set is {enabled}: dequeue's input place items is at 0, below its arc weight of 1.",
			},
			targets: []string{"node:enqueue", "node:items"},
		},
		review: tutorialQuestion{
			text:    "Now the line is full: 3 waiting, no room left. What can happen next?",
			choices: []tutorialChoice{{"a", "Only: somebody joins", "enqueue"}, {"b", "Only: somebody leaves", "dequeue"}, {"c", "Either one", "dequeue+enqueue"}},
			change: func(net map[string]any) {
				placeOf(net, "items")["initial"] = []any{float64(3)}
				placeOf(net, "slots")["initial"] = []any{float64(0)}
			},
			args: map[string]any{},
			read: readEnabled, expect: "dequeue",
			reveal: say{
				"Only leaving. A full line has no room to take, so joining has to wait.",
				"The enabled set is {enabled}. enqueue needs a token in slots, and slots holds none.",
				"The enabled set is {enabled}: enqueue's input place slots is at 0, below its arc weight of 1.",
			},
			targets: []string{"node:dequeue", "node:slots"},
		},
		simplify: "The line does not keep an order: it counts how many are waiting, not who came first.",
	},
	{
		id:   "weights",
		tool: "pflow_fire",
		setup: say{
			"A coffee recipe: one cup needs 2 beans and 1 water. There is 1 bean out, 2 water, and a sealed bag with 3 more beans.",
			"The arc from beans to brew has weight 2, and the arc from water has weight 1. beans holds 1 token, water 2, bag 1. open_bag puts 3 tokens in beans.",
			"brew's input weights are beans 2 and water 1; the marking has beans 1, water 2, bag 1.",
		},
		ask: tutorialQuestion{
			text:    "With 1 bean out, can it make a cup right now?",
			choices: []tutorialChoice{{"a", "Yes", "true"}, {"b", "No", "false"}},
			args:    map[string]any{"sequence": []any{"brew"}},
			read:    readFired, expect: "false",
			reveal: say{
				"No. The recipe asks for 2 beans and there is {beans}. It waits; it never makes a weak cup. Opening the bag is what can happen.",
				"brew does not fire: its arc from beans weighs 2 and beans holds {beans}. The enabled set is {enabled}.",
				"brew is not enabled at this marking: beans is {beans}, below the weight 2. A firing is all or nothing, so no part of it happens. Enabled: {enabled}.",
			},
			targets: []string{"node:beans", "node:brew"},
		},
		review: tutorialQuestion{
			text:    "Open the bag first, which adds 3 beans to the 1 already out. Can it then make two cups?",
			choices: []tutorialChoice{{"a", "Yes", "true"}, {"b", "No", "false"}},
			args:    map[string]any{"sequence": []any{"open_bag", "brew", "brew"}},
			read:    readFired, expect: "true",
			reveal: say{
				"Yes, exactly two. Four beans and two water make {cups} cups, and {beans} beans are left.",
				"The sequence fires: beans goes 1, 4, 2, {beans}, and cups ends at {cups}.",
				"The sequence fires: beans is 1 + 3 - 2 - 2 = {beans} and never drops below zero on the way, which is what lets it fire.",
			},
			targets: []string{"node:open_bag", "node:brew", "node:cups"},
		},
		simplify: "Amounts are whole numbers here: 2 beans, not 18.5 grams.",
	},
	{
		id:   "conserved",
		tool: "pflow_invariants",
		setup: say{
			"Six people and an illness: 5 are well, 1 is sick. A sick person can pass it on, and a sick person gets better.",
			"Three places: susceptible 5, infected 1, recovered 0. infect takes one of each of the first two and returns two infected; recover moves one from infected to recovered.",
			"The question is about vectors y with y·C = 0, where C is the incidence matrix: those weighted totals hold at every reachable marking.",
		},
		ask: tutorialQuestion{
			text:    "People catch it and get better, in any order. Does the number of people, all three groups together, ever change?",
			choices: []tutorialChoice{{"a", "Yes, it can change", "changes"}, {"b", "No, never", "fixed"}},
			args:    map[string]any{"kind": "p"},
			read:    readTotal, expect: "fixed",
			reveal: say{
				"Never. It is {value} whatever happens. Nothing checks this along the way: every step takes a person out of one group and puts them in another.",
				"The engine found the invariant {equation}. It comes from how the arcs are drawn, so it holds in every order of events.",
				"The engine found the P-invariant {equation}: a y with y·C = 0, so it holds at every marking reachable from this one.",
			},
			targets: []string{"node:susceptible", "node:infected", "node:recovered"},
		},
		review: tutorialQuestion{
			text:    "Suppose somebody writes every recovery down twice by mistake. Is the total of the three groups still fixed?",
			choices: []tutorialChoice{{"a", "Yes, still fixed", "fixed"}, {"b", "No, it changes now", "changes"}},
			change: func(net map[string]any) {
				eachArc(net, func(source, _ string, arc map[string]any) {
					if source == "recover" {
						arc["weight"] = []any{float64(2)}
					}
				})
			},
			args: map[string]any{"kind": "p"},
			read: readTotal, expect: "changes",
			reveal: say{
				"It changes now: each recovery adds one person who is not there. A total that stays fixed is something the wiring gives you, and one wrong count takes it away.",
				"The plain total is no longer an invariant. With the arc into recovered at weight 2, what holds instead is {equation}.",
				"The all-ones vector no longer satisfies y·C = 0. The P-invariant is now {equation}.",
			},
			targets: []string{"node:recover", "node:recovered"},
		},
		simplify: "Nobody is born, dies or moves away in this model. That is a choice the modeller made, and it is why the total is fixed.",
	},
	{
		id:   "stuck",
		tool: "pflow_reachability",
		setup: say{
			"Two people at a table, and two forks between them. Each picks up the fork on their left, then the one on their right, eats, and puts both down.",
			"Each philosopher moves from thinking to waiting to eating. fork_1 and fork_2 hold one token each: a's left fork is fork_1, and b's left fork is fork_2.",
			"The engine lists every reachable marking and looks for a dead one: a marking where no transition is enabled.",
		},
		ask: tutorialQuestion{
			text:    "Can they ever get stuck, so that nobody can do anything?",
			choices: []tutorialChoice{{"a", "Yes", "yes"}, {"b", "No", "no"}},
			args:    map[string]any{},
			read:    readStuck, expect: "yes",
			reveal: say{
				"Yes, in two moves. If both pick up their left fork at once, each holds what the other needs, and nobody can move.",
				"Yes. The firing sequence {trace} reaches a marking where nothing is enabled: both forks are held and both philosophers wait.",
				"Yes. Of {states} reachable markings one is dead, and {trace} replays to it: a_waiting and b_waiting hold a token each and both fork places are empty.",
			},
			targets: []string{"node:a_takes_left", "node:b_takes_left", "node:fork_1", "node:fork_2"},
		},
		review: tutorialQuestion{
			text:    "One change: the second person now reaches for the same fork first as the first person does. Can they still get stuck?",
			choices: []tutorialChoice{{"a", "Yes", "yes"}, {"b", "No", "no"}},
			change: func(net map[string]any) {
				eachArc(net, func(source, target string, arc map[string]any) {
					switch {
					case target == "b_takes_left" && source == "fork_2":
						arc["source"] = "fork_1"
					case target == "b_takes_right" && source == "fork_1":
						arc["source"] = "fork_2"
					}
				})
			},
			args: map[string]any{},
			read: readStuck, expect: "no",
			reveal: say{
				"No, not ever. Whoever gets the first fork will get the second too, so somebody can always finish.",
				"No. The engine went through all {states} reachable markings, and in each of them something can still fire.",
				"No. The state space is complete at {states} markings and none is dead: taking the forks in one order leaves no circular wait.",
			},
			targets: []string{"node:b_takes_left", "node:fork_1"},
		},
		simplify: "Nothing here says how likely it is to get stuck, only whether it can happen at all.",
	},
	{
		id:   "bounded",
		tool: "pflow_verify",
		setup: say{
			"The same waiting line as before, with room for 3.",
			"items and slots again: enqueue takes a slot, dequeue gives it back. slots starts with 3 tokens and items with none.",
			"The property is the linear invariant items <= 3 over every reachable marking.",
		},
		ask: tutorialQuestion{
			text:    "However busy it gets, can there ever be more than 3 in the line?",
			choices: []tutorialChoice{{"a", "Yes, if enough people come at once", "yes"}, {"b", "No, never", "no"}},
			args:    map[string]any{"properties": []any{map[string]any{"kind": "invariant", "expr": "items <= 3"}}},
			read:    readHolds, expect: "no",
			reveal: say{
				"Never. Each person who joins takes one of 3 openings and gives it back on leaving, so a fourth has nothing to take.",
				"items <= 3 is proved. The reason is an invariant: every token in items was paid for with one from slots, and there are 3.",
				"Proved without listing the states. The engine's evidence: {evidence}.",
			},
			targets: []string{"node:items", "node:slots"},
		},
		review: tutorialQuestion{
			text:    "Somebody adds a fourth opening. Can there now be more than 3 in the line?",
			choices: []tutorialChoice{{"a", "Yes", "yes"}, {"b", "No, never", "no"}},
			change: func(net map[string]any) {
				placeOf(net, "slots")["initial"] = []any{float64(4)}
				placeOf(net, "slots")["capacity"] = []any{float64(4)}
				placeOf(net, "items")["capacity"] = []any{float64(4)}
			},
			args: map[string]any{"properties": []any{map[string]any{"kind": "invariant", "expr": "items <= 3"}}},
			read: readHolds, expect: "yes",
			reveal: say{
				"Yes: {items}, after {steps} people join with nobody leaving. The limit was never a rule about the line. It was the number of openings.",
				"items <= 3 is refuted: firing enqueue {steps} times puts {items} tokens in items.",
				"Refuted, with a counterexample of {steps} firings that reaches items = {items}. The invariant's constant is now 4.",
			},
			targets: []string{"node:slots", "node:items"},
		},
		simplify: "People who find the line full simply cannot join. The model does not say where they go.",
	},
	{
		id:   "rates",
		tool: "pflow_simulate",
		setup: say{
			"The same six people and the same illness. Now it has a speed: how fast it spreads, and how fast people get better.",
			"infect and recover each have a rate, 1 to begin with. The engine integrates how much sits in each place over time.",
			"Mass-action kinetics: infect's flux is its rate times susceptible times infected, and recover's is its rate times infected.",
		},
		ask: tutorialQuestion{
			text:    "It now spreads twice as fast. What happens to the worst moment, when the most people are sick at once?",
			choices: []tutorialChoice{{"a", "More are sick at once", "up"}, {"b", "Fewer are sick at once", "down"}, {"c", "The same number, only sooner", "same"}},
			args:    map[string]any{"t_end": float64(10), "points": float64(41), "rates": map[string]any{"infect": float64(2)}},
			second:  comparedWith(map[string]any{"t_end": float64(10), "points": float64(41), "rates": map[string]any{"infect": float64(1)}}),
			read:    readPeak, expect: "up",
			reveal: say{
				"More. The worst moment goes from about {before} sick at once to about {after}. It comes sooner too, but the height is what fills a hospital.",
				"The peak of infected rises from {before} to {after}: tokens arrive in infected faster than recover can move them on.",
				"The largest sampled value of infected goes from {before} to {after}. The ratio of the two rates sets the height; scaling both together would only change the clock.",
			},
			targets: []string{"node:infect", "node:infected"},
		},
		review: tutorialQuestion{
			text:    "Put the spread back as it was, and let people get better twice as fast instead. What happens to the worst moment?",
			choices: []tutorialChoice{{"a", "More are sick at once", "up"}, {"b", "Fewer are sick at once", "down"}, {"c", "The same number, only sooner", "same"}},
			args:    map[string]any{"t_end": float64(10), "points": float64(41), "rates": map[string]any{"recover": float64(2)}},
			second:  comparedWith(map[string]any{"t_end": float64(10), "points": float64(41), "rates": map[string]any{"recover": float64(1)}}),
			read:    readPeak, expect: "down",
			reveal: say{
				"Fewer: about {after} at the worst moment instead of about {before}.",
				"The peak of infected falls from {before} to {after}: recover empties the place faster while infect fills it as before.",
				"The largest sampled value of infected goes from {before} to {after}: the ratio of infect's rate to recover's has halved.",
			},
			targets: []string{"node:recover", "node:infected"},
		},
		simplify: "This run treats people as a flow, so 2.5 people can be sick. With only six people a real outbreak varies from run to run; pflow_ssa plays it one event at a time.",
	},
	{
		id: "yours",
		setup: say{
			"Your turn. Pick something you know: a kitchen, a queue at work, a game, a sign-up form.",
			"Pick something you know, and name what it holds (places), what happens (transitions) and what each step takes and gives (arcs).",
			"Pick something you know, and say which total ought to stay fixed and which state ought never to be reached. Those are the properties to check.",
		},
		ask: tutorialQuestion{
			text: "What is your system, and what do you think could go wrong in it?",
			reveal: say{
				"Good. Now it can be built and asked: what can happen, what never changes, and whether it can get stuck.",
				"Good. Next it becomes a net with those places and transitions, and the engine answers for that net.",
				"Good. Next it becomes a net, and each property gets a verdict: proved, refuted with a sequence that replays, or unknown.",
			},
		},
		simplify: "A model keeps what you put in it. An answer about the model is an answer about your system only as far as the two match.",
	},
}

func tutorialLessonByID(id string) (tutorialLesson, bool) {
	i := slices.IndexFunc(tutorialLessons, func(l tutorialLesson) bool { return l.id == id })
	if i < 0 {
		return tutorialLesson{}, false
	}
	return tutorialLessons[i], true
}

// tutorialEngines are the tools a lesson runs, called as a client would call them.
var tutorialEngines = map[string]func(*Server, *http.Request, map[string]any) (any, error){
	"pflow_fire":         mcpFire,
	"pflow_info":         mcpInfo,
	"pflow_invariants":   mcpInvariants,
	"pflow_reachability": mcpReachability,
	"pflow_verify":       mcpVerify,
	"pflow_simulate":     mcpSimulate,

	"pflow_bundle_run":        mcpBundleRun,
	"pflow_bundle_candidates": mcpBundleCandidates,
	"pflow_what_if":           mcpWhatIf,
	"pflow_ssa":               mcpSSA,
	"pflow_lean":              mcpLean,
}
