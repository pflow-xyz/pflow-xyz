package main

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pflow-xyz/pflow-xyz/internal/notation"
)

// The read-back (docs/roadmap-rubric.md item 2.1): what a net says, in plain
// words written by code (internal/notation/readback.go), which steps can ever
// happen, and one replayed run. pflow_info returns it when asked, pflow_edit
// with every edit, and POST /api/notation to a page; all three call readBack,
// so the same net has the same words everywhere.

// readBack is a net's read-back. scenario is the run to replay, nil for one the
// engine picks.
func readBack(net any, scenario []string) (*notation.ReadBack, error) {
	return readBackWith(net, notation.ReadBackOptions{Scenario: scenario})
}

// readBackWith is the same with every choice a caller has.
func readBackWith(net any, opt notation.ReadBackOptions) (*notation.ReadBack, error) {
	raw, err := json.Marshal(net)
	if err != nil {
		return nil, err
	}
	rb, err := notation.Read(raw, opt)
	var unknown *notation.UnknownStepError
	if errors.As(err, &unknown) {
		var doc struct {
			Transitions map[string]any `json:"transitions"`
		}
		json.Unmarshal(raw, &doc)
		return nil, fmt.Errorf("scenario: %v; %s", err, transitionList(doc.Transitions))
	}
	if err != nil {
		return nil, fmt.Errorf("scenario: %v", err)
	}
	return rb, nil
}

// readBackArgs reads pflow_info's read_back and scenario arguments. Giving a
// scenario asks for the read-back.
func readBackArgs(args map[string]any) (want bool, scenario []string, err error) {
	if v, ok := args["read_back"]; ok {
		if want, ok = v.(bool); !ok {
			return false, nil, errors.New("read_back: true or false")
		}
	}
	if v, ok := args["scenario"]; ok {
		if scenario, err = stringList(v, "scenario"); err != nil {
			return false, nil, err
		}
		want = true
	}
	return want, scenario, nil
}

// addReadBack puts rb on an answer as far as the answer budget allows: whole,
// or without the run and the lists, or its words alone, or only a line saying
// it was left out. It never makes an answer that fitted too big, so it never
// causes the answer's own net to be cut.
func addReadBack(out map[string]any, rb *notation.ReadBack) {
	for _, v := range []any{
		rb,
		map[string]any{"text": rb.Text, "note": rb.Note, "left_out": map[string]any{"scenario": 1, "can_happen": 1}},
	} {
		out["read_back"] = v
		if encodedLen(out) <= mcpAnswerBytes {
			return
		}
	}
	delete(out, "read_back")
	out["read_back_omitted"] = "the net fills this answer; pflow_info with read_back returns the words"
	if encodedLen(out) > mcpAnswerBytes {
		delete(out, "read_back_omitted")
	}
}
