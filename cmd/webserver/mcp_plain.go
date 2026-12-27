package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"sync"

	"github.com/pflow-xyz/pflow-xyz/internal/notation"
	"github.com/pflow-xyz/pflow-xyz/internal/plain"
	"github.com/pflow-xyz/pflow-xyz/internal/static"
)

// Plain answers (docs/roadmap-rubric.md item 3.2): pflow_verify,
// pflow_reachability and pflow_invariants also say what they found in plain
// words, from the table the site uses (public/plain-answers.json,
// internal/plain). The words are an added field; the fields the engine filled
// are not touched. A caller's `vocabulary` names the parts of the net its own
// way, there and in pflow_info's read-back.

// plainField is the added field.
const plainField = "in_plain_words"

var vocabularyArg = map[string]any{
	"type": "object",
	"description": "other names for the net's parts, by id: {places: {id: term | [terms]}, transitions: {id: term | [terms]}}, the shape of pflow_bundle_net's `members`. " +
		"A term \"group/word\" is said as its word. Only the plain words use them, before the net's own labels; no id and no other field changes",
	"properties": map[string]any{"places": map[string]any{"type": "object"}, "transitions": map[string]any{"type": "object"}},
}

const plainDescription = "`in_plain_words` says the same in short sentences without modelling terms, in the net's own labels or in the names `vocabulary` gives its parts: `answers` and, once, `about`. Code writes them from the fields beside them (no language model), and they claim no more than those fields do."

var plainTable = sync.OnceValues(func() (*plain.Table, error) {
	publicFS, err := static.Public()
	if err != nil {
		return nil, err
	}
	raw, err := fs.ReadFile(publicFS, "plain-answers.json")
	if err != nil {
		return nil, err
	}
	return plain.Load(raw)
})

type mcpRun = func(*Server, *http.Request, map[string]any) (any, error)

func vocabularyOf(args map[string]any) (*plain.Vocabulary, error) {
	v, given := args["vocabulary"]
	if !given || v == nil {
		return nil, nil
	}
	vocab, err := plain.ReadVocabulary(v)
	if err != nil {
		return nil, fmt.Errorf("vocabulary: %v", err)
	}
	return vocab, nil
}

// takesVocabulary refuses a vocabulary that cannot be read before the tool runs.
func takesVocabulary(run mcpRun) mcpRun {
	return func(s *Server, r *http.Request, args map[string]any) (any, error) {
		if _, err := vocabularyOf(args); err != nil {
			return nil, err
		}
		return run(s, r, args)
	}
}

func plainWords(args map[string]any) (*plain.Table, *plain.Words, error) {
	table, err := plainTable()
	if err != nil {
		return nil, nil, err
	}
	vocab, err := vocabularyOf(args)
	if err != nil {
		return nil, nil, err
	}
	raw, _, err := netBytes(args)
	if err != nil {
		return nil, nil, err
	}
	words, err := table.WordsOf(raw, vocab)
	return table, words, err
}

// namesFor gives a read-back the names a vocabulary has for the net's parts.
func namesFor(args map[string]any, opt *notation.ReadBackOptions) error {
	if args["vocabulary"] == nil {
		return nil
	}
	_, words, err := plainWords(args)
	if err != nil {
		return err
	}
	opt.Places, opt.Steps = words.Names()
	return nil
}

// plainAnswers is an answer's sentences, or nil for a tool that has none.
func plainAnswers(tool string, table *plain.Table, words *plain.Words, answer map[string]any) []string {
	raw, err := json.Marshal(answer)
	if err != nil {
		return nil
	}
	ask := plain.Ask{Words: words}
	switch tool {
	case "pflow_verify":
		var report struct {
			Verdicts   []plain.Verdict `json:"verdicts"`
			StateCount int             `json:"state_count"`
		}
		if json.Unmarshal(raw, &report) != nil {
			return nil
		}
		ask.States = report.StateCount
		out := make([]string, len(report.Verdicts)) // one per verdict, in order
		for i, v := range report.Verdicts {
			if a := table.Verdict(&v, ask); a != nil {
				out[i] = table.Text(a)
			} else {
				out[i] = v.Detail // a kind the table does not know: the engine's own line, never a guess
			}
		}
		return out
	case "pflow_reachability":
		var search struct {
			States   int      `json:"states"`
			Complete bool     `json:"complete"`
			Bounded  any      `json:"bounded"`
			Stops    int      `json:"deadlocks"`
			Never    []string `json:"dead_transitions"`
		}
		if json.Unmarshal(raw, &search) != nil {
			return nil
		}
		return []string{table.Text(table.Searched(plain.Search{
			States: search.States, Complete: search.Complete, Endless: search.Bounded == false, Stops: search.Stops, Never: search.Never,
		}, ask))}
	case "pflow_invariants":
		var found struct {
			Laws      []plain.Law `json:"p_invariants"`
			Truncated *bool       `json:"p_truncated"`
		}
		if json.Unmarshal(raw, &found) != nil || found.Truncated == nil {
			return nil // kind t: runs that come back to where they began, which no sentence here is about
		}
		return []string{table.Text(table.Totals(found.Laws, *found.Truncated, ask))}
	}
	return nil
}

// withPlainWords adds the sentences to an answer when they fit in what a tool's
// own answer may take. They are never the reason an answer is cut, and never
// the reason a call fails.
func withPlainWords(tool string, args map[string]any, out any) any {
	switch tool {
	case "pflow_verify", "pflow_reachability", "pflow_invariants":
	default:
		return out
	}
	m, ok := answerObject(out)
	if !ok || m[plainField] != nil {
		return out
	}
	table, words, err := plainWords(args)
	if err != nil {
		return out
	}
	answers := plainAnswers(tool, table, words, m)
	if len(answers) == 0 {
		return out
	}
	with := withField(m, plainField, map[string]any{"answers": answers, "about": table.ModelNote})
	if encodedLen(with) > mcpAnswerBytes {
		return out
	}
	return with
}
