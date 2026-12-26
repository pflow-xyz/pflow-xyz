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
	Tools         string   `json:"tools"` // what the tools do at this step, for the MCP initialize text: a description, never a directive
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

// loopForAgent is the loop as the tools serve it: one line a step, with the
// canonical sentence for a step whose claim has limits (Prove).
func (f pflowStatusFile) loopForAgent() string {
	var b strings.Builder
	for i, s := range f.Loop {
		if s.Status != statusLive {
			fmt.Fprintf(&b, "%d. %s (not live yet). ", i+1, s.Step)
			continue
		}
		fmt.Fprintf(&b, "%d. %s. %s ", i+1, s.Step, s.Tools)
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

// mcpInstructionsTail is the detail after the loop: compositions, single
// models, the page pflow_artifact makes and the skill. Like everything in the
// initialize text it says what the tools do and return; the Connectors
// Directory rejects text that tells the model how to behave
// (mcp_directory_rules_test.go holds it to that).
const mcpInstructionsTail = "Compositions: pflow_bundle_example returns a catalog of parts and a composition of them (a PetriNetBundle: subnets, " +
	"the ports on their boundaries and the typed links between them); pflow_bundle_validate, _candidates and _add_link check and extend it, _flatten makes one net of it, " +
	"_run fires a script on that net and _incidence gives its matrix. That flat net is not a pflow.xyz net, so pflow_simulate and the " +
	"other net tools cannot read it; pflow_bundle_net writes it as one they can. pflow_bundle_prove judges what each link does to " +
	"the parts it joins and pflow_bundle_check_proof re-checks its record; pflow_bundle_parts is a 13-part catalog, searched by everyday name with its find argument; pflow_canvas opens a composition on a canvas where parts are joined by hand. " +
	"Single models: a model is a Petri net in the pflow.xyz JSON-LD format, checked, simulated and explored on the server's go-pflow engines; " +
	"pflow_links gives links that open it in the editor, pflow_cid its stable content ID and pflow_get a stored model by that ID. " +
	"pflow_artifact returns one net as a self-contained HTML page that draws it, plays the token game and shows the verdicts and invariants the engines computed, " +
	"and links the editor; the page is complete as returned, and a rewritten copy no longer shows the engines' output. It takes a stored net by cid as well as inline. " +
	"Its engine \"wasm\" (the default) lets the page re-analyze an edited marking and is about the size of \"baked\"; \"wasm-inline\" is about 450 KB, more than many chat clients accept in one tool result. " +
	"pflow_skill returns a SKILL.md that describes a pflow workflow with this server's tool list, and where a client installs it; it writes nothing itself."

// mcpInstructions is the text a client reads first. It opens with the loop and
// the tools for each step, from status.json, so it cannot say a step is live
// that the file does not.
func mcpInstructions() string {
	f, err := loadStatus()
	if err != nil {
		// The embed is checked by tests; a server built without it still answers.
		return "pflow.xyz: pflow_edit builds a model, pflow_verify checks it and pflow_lean proves what holds. " + mcpInstructionsTail
	}
	return strings.Join([]string{
		"pflow.xyz: " + f.Pitch,
		"The tools follow four steps: " + f.loopForAgent(),
		"What a result means: " + f.Promise,
		f.Provenance + " The same call on the same build gives the same answer, and anything else said about the model is not the engine's output.",
		f.Start.Check,
		f.teachStart(),
		f.SignIn.Text + " pflow_save (OAuth scope pflow:save) stores the model publicly; the linked-page tools need the scope pflow:tabs.",
		mcpInstructionsTail,
	}, " ")
}
