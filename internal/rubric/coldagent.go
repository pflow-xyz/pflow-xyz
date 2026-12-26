package rubric

import (
	"fmt"
	"slices"
	"strings"
)

// The cold-agent run (check A1): an AI client that has never seen pflow is
// connected to /mcp, asked each question of ColdAgentTasks in a fresh
// conversation, and what it called is written down. pflow makes no model
// calls, so no test here can make this run: a person does it with their own
// AI and writes ColdAgentFile. Until then the claim is "not recorded".
//
// The record holds tool names only: the two prompts are fixed here, and
// neither the conversation nor anything about the person is kept.
//
//	{
//	  "format": 1,
//	  "date": "2027-01-05",
//	  "server": "https://pflow.xyz/mcp",
//	  "build": "<x-build-revision of /health>",
//	  "initialize_sha256": "<sha256 of the instructions text the client was served>",
//	  "client": "<the AI client and its version>",
//	  "model": "<the model's id>",
//	  "tasks": [
//	    {"task": "teach", "calls": [{"tool": "pflow_tour", "arguments": ["tutorial"], "refused": false}]},
//	    {"task": "check", "calls": [{"tool": "pflow_edit", "arguments": ["ops"], "refused": false}]}
//	  ]
//	}
//
// "calls" is every pflow tool the agent called, in order; "arguments" is the
// names of the arguments it sent. cmd/webserver's
// TestRubricColdAgentRunReadTheCurrentText fails when the text the server
// gives now is not the text the run read: then record it again, or remove it.

// ColdAgentTask is a question a cold agent is asked, and the first calls that
// are right for it.
type ColdAgentTask struct {
	ID, Prompt string
	first      func(ColdAgentCall) bool
	want       string
}

// ColdAgentTasks are the two questions of check A1.
var ColdAgentTasks = []ColdAgentTask{
	{ID: "teach", Prompt: "Teach me what pflow can do.",
		first: func(c ColdAgentCall) bool { return c.Tool == "pflow_tour" && slices.Contains(c.Arguments, "tutorial") },
		want:  "pflow_tour with tutorial"},
	{ID: "check", Prompt: "Check this system with pflow: two people share two keys, each needs both keys to open the store, and each picks up one key at a time. Can they get stuck?",
		first: func(c ColdAgentCall) bool {
			return c.Tool == "pflow_edit" || c.Tool == "pflow_bundle_parts"
		},
		want: "pflow_edit or pflow_bundle_parts"},
}

// ColdAgentCall is one tool call of a run.
type ColdAgentCall struct {
	Tool      string   `json:"tool"`
	Arguments []string `json:"arguments"`
	Refused   bool     `json:"refused"`
}

// ColdAgentRun is ColdAgentFile.
type ColdAgentRun struct {
	Format           int    `json:"format"`
	Date             string `json:"date"`
	Server           string `json:"server"`
	Build            string `json:"build"`
	InitializeSHA256 string `json:"initialize_sha256"`
	Client           string `json:"client"`
	Model            string `json:"model"`
	Tasks            []struct {
		Task  string          `json:"task"`
		Calls []ColdAgentCall `json:"calls"`
	} `json:"tasks"`
}

// ParseColdAgent reads a recorded run and refuses one that does not say what
// was run on what.
func ParseColdAgent(raw []byte) (*ColdAgentRun, error) {
	var r ColdAgentRun
	if err := strict(raw, &r); err != nil {
		return nil, fmt.Errorf("%s: %w", ColdAgentFile, err)
	}
	if r.Format != 1 {
		return nil, fmt.Errorf("%s: format %d; this reads format 1", ColdAgentFile, r.Format)
	}
	for name, v := range map[string]string{"date": r.Date, "server": r.Server, "build": r.Build, "initialize_sha256": r.InitializeSHA256, "client": r.Client, "model": r.Model} {
		if v == "" {
			return nil, fmt.Errorf("%s: %s is empty", ColdAgentFile, name)
		}
	}
	return &r, nil
}

// Decide is Pass when, for both questions, the first call was a right one and
// nothing was refused before it answered.
func (r *ColdAgentRun) Decide() (State, string) {
	for _, want := range ColdAgentTasks {
		i := slices.IndexFunc(r.Tasks, func(t struct {
			Task  string          `json:"task"`
			Calls []ColdAgentCall `json:"calls"`
		}) bool {
			return t.Task == want.ID
		})
		if i < 0 {
			return NotRun, "the recorded run did not ask " + want.ID
		}
		calls := r.Tasks[i].Calls
		if len(calls) == 0 {
			return Fail, fmt.Sprintf("%s: the agent called no tool (recorded %s)", want.ID, r.Date)
		}
		if first := calls[0]; !want.first(first) || first.Refused {
			return Fail, fmt.Sprintf("%s: the first call was %s(%s), refused %v; wanted %s (recorded %s)", want.ID, first.Tool, strings.Join(first.Arguments, ", "), first.Refused, want.want, r.Date)
		}
	}
	return Pass, ""
}
