package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"github.com/pflow-xyz/pflow-xyz/internal/static"
)

// public/status.json is the one statement of what pflow.xyz does and which
// parts are live (docs/roadmap-rubric.md, item 1.1). The text an MCP client
// reads first (initialize) and pflow_skill's loop are generated from it here;
// status_test.go holds every other surface to it. The file is served as it is
// at /status.json.

const (
	statusLive     = "live"
	statusBuilding = "building"
	statusClosed   = "closed"
	statusOpen     = "open"
)

type statusStep struct {
	ID            string   `json:"id"`
	Step          string   `json:"step"`
	Status        string   `json:"status"`
	Text          string   `json:"text"`  // what a person reads, the same words on every page
	Agent         string   `json:"agent"` // what the person's AI does at this step
	EvidenceTools []string `json:"evidence_tools"`
}

type statusPath struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Text   string `json:"text"`
}

type statusGate struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	EvidenceTool string `json:"evidence_tool"`
	Text         string `json:"text"`
}

type pflowStatusFile struct {
	Updated string `json:"updated"`
	Pitch   string `json:"pitch"`
	Promise string `json:"promise"`
	// Provenance says what every answer carries (mcp_provenance.go).
	Provenance string       `json:"provenance"`
	Loop       []statusStep `json:"loop"`
	Start      struct {
		Check                 string `json:"check"`
		Teach                 string `json:"teach"`
		TeachWhenTutorialOpen string `json:"teach_when_tutorial_open"`
	} `json:"start"`
	SignIn struct {
		Text   string              `json:"text"`
		Scopes map[string][]string `json:"scopes"`
	} `json:"sign_in"`
	Paths []statusPath `json:"paths"`
	Gates []statusGate `json:"gates"`
}

func (f pflowStatusFile) gate(id string) (statusGate, bool) {
	for _, g := range f.Gates {
		if g.ID == id {
			return g, true
		}
	}
	return statusGate{}, false
}

func (f pflowStatusFile) step(id string) (statusStep, bool) {
	for _, s := range f.Loop {
		if s.ID == id {
			return s, true
		}
	}
	return statusStep{}, false
}

func parseStatus(raw []byte) (pflowStatusFile, error) {
	var f pflowStatusFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return f, fmt.Errorf("status.json: %w", err)
	}
	if len(f.Loop) == 0 || f.Pitch == "" {
		return f, fmt.Errorf("status.json: no loop or no pitch")
	}
	return f, nil
}

var loadStatus = sync.OnceValues(func() (pflowStatusFile, error) {
	publicFS, err := static.Public()
	if err != nil {
		return pflowStatusFile{}, err
	}
	raw, err := fs.ReadFile(publicFS, "status.json")
	if err != nil {
		return pflowStatusFile{}, err
	}
	return parseStatus(raw)
})

// loopForAgent is the loop as the person's AI should run it: one line a step,
// with the canonical sentence for a step whose claim has limits (Prove).
func (f pflowStatusFile) loopForAgent() string {
	var b strings.Builder
	for i, s := range f.Loop {
		if s.Status != statusLive {
			fmt.Fprintf(&b, "%d. %s (not live yet). ", i+1, s.Step)
			continue
		}
		fmt.Fprintf(&b, "%d. %s. %s ", i+1, s.Step, s.Agent)
		if s.ID == "prove" {
			b.WriteString(s.Text + " ")
		}
	}
	return strings.TrimSpace(b.String())
}

// teachStart is where "teach me" starts: the tutorial once its gate is open,
// a small worked example until then.
func (f pflowStatusFile) teachStart() string {
	if g, ok := f.gate("tutorial"); ok && g.Status == statusOpen {
		return f.Start.TeachWhenTutorialOpen
	}
	return f.Start.Teach
}

// mcpInstructionsTail is the detail an agent needs after it knows the loop:
// compositions, the page a person can open, and the skill.
const mcpInstructionsTail = "Ready-made parts: pflow_bundle_example gives a catalog of parts and a composition of them (a PetriNetBundle: subnets, " +
	"the ports on their boundaries and the typed links between them); pflow_bundle_validate, _candidates and _add_link check and extend it, _flatten makes one net of it, " +
	"_run fires a script on that net and _incidence gives its matrix (that net is not a pflow.xyz net: pflow_simulate and the " +
	"other net tools cannot read it; pflow_bundle_net writes the flat net as one they can). pflow_bundle_prove judges what each link does to " +
	"the parts it joins and pflow_bundle_check_proof re-checks its record; pflow_bundle_parts is a 13-part catalog. pflow_canvas opens a composition for the person to join parts by hand. A single model is a Petri net in the pflow.xyz JSON-LD format: check, simulate and explore " +
	"one on the server's go-pflow engines, and pflow_links opens it in the editor. pflow_cid gives a model's stable content ID " +
	"and pflow_get the stored model. " +
	"When the person wants to see, play or share a model, call pflow_artifact and publish the HTML it returns as a page " +
	"(an Artifact) as it is: it draws the net, plays the token game, shows the verdicts and invariants the engines computed " +
	"and links the editor. Do not hand-roll such a page, whose verdicts would be your own rather than the engine's. " +
	"For a stored net pass its cid rather than the net. engine \"wasm\" lets the person re-analyze an edited marking in the page " +
	"and stays about the size of the default; avoid \"wasm-inline\", which most chat clients truncate. " +
	"When the person wants to keep pflow's workflow across sessions, offer pflow_skill and save what it returns as a skill; never save it without asking."

// mcpInstructions is the text a client reads first. It opens with the loop and
// where to start, from status.json, so it cannot say a step is live that the
// file does not.
func mcpInstructions() string {
	f, err := loadStatus()
	if err != nil {
		// The embed is checked by tests; a server built without it still answers.
		return "pflow.xyz: describe a system, build a model with pflow_edit, check it with pflow_verify. " + mcpInstructionsTail
	}
	return strings.Join([]string{
		"pflow.xyz: " + f.Pitch,
		"The loop, in order: " + f.loopForAgent(),
		"Say it plainly when you report a result: " + f.Promise,
		f.Provenance + " Quote it with a result, so anyone can run the same call on the same build; a sentence of yours about the model is yours, not the engine's.",
		f.Start.Check,
		f.teachStart(),
		f.SignIn.Text + " pflow_save stores the model publicly.",
		mcpInstructionsTail,
	}, " ")
}
