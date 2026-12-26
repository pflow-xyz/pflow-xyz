package main

import (
	"encoding/json"
	"html"
	"os"
	"regexp"
	"strings"
	"testing"
)

// public/status.json is the one statement of what is live. These tests hold
// every surface that states the loop to it, and hold the file to the server,
// so no page can say a step is coming that the file calls live, and the file
// cannot call a step live that the server does not do
// (docs/roadmap-rubric.md, item 1.1; rubric checks V2, A1 and A4).

func readStatus(t *testing.T) pflowStatusFile {
	t.Helper()
	f, err := parseStatus([]byte(readPublicPage(t, "status.json")))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func readRepoFile(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("../../" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

var (
	quoteMark = regexp.MustCompile(`(?m)^> ?`)
	htmlTag   = regexp.MustCompile(`<[^>]+>`)
)

// plainText is a surface as a reader meets it: no markup, no quote marks at
// the line start, one space between words. A sentence from status.json must
// appear in it word for word.
func plainText(s string) string {
	s = quoteMark.ReplaceAllString(s, "")
	s = htmlTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = strings.NewReplacer("`", "", "**", "").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func withTabPush(t *testing.T) {
	t.Helper()
	was := tabPushOn.Load()
	tabPushOn.Store(true)
	t.Cleanup(func() { tabPushOn.Store(was) })
}

func initializeText(t *testing.T) string {
	t.Helper()
	_, out := mcpCall(t, &Server{}, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	return out["result"].(map[string]any)["instructions"].(string)
}

type statusSurface struct {
	name, text string
	list       bool // states the loop as a list: every step's sentence, word for word
	pitch      bool // opens on the pitch sentence, word for word
	promise    bool // states what a proof is about
	provenance bool // states what every answer carries
	signIn     bool // states which tools need an account
	paths      bool // states the paths that are not hosted (kept off the connector's own surfaces)
}

func statusSurfaces(t *testing.T) []statusSurface {
	t.Helper()
	withTabPush(t)
	listing := readDirectoryListing(t)
	skill := call(t, "pflow_skill", `{}`)["skill_md"].(string)
	return []statusSurface{
		{name: "public/mcp.html", text: readPublicPage(t, "mcp.html"), list: true, promise: true, signIn: true, provenance: true},
		{name: "public/index.html", text: readPublicPage(t, "index.html"), list: true, promise: true},
		{name: "public/petri-shell-guide.js (the Connect window)", text: readPublicPage(t, "petri-shell-guide.js"), list: true, pitch: true},
		{name: "public/llms.txt", text: readPublicPage(t, "llms.txt"), promise: true, signIn: true, paths: true},
		{name: "public/llms-full.txt", text: readPublicPage(t, "llms-full.txt"), promise: true, signIn: true},
		{name: "README.md", text: readRepoFile(t, "README.md"), promise: true, paths: true},
		{name: "docs/autoformalizer.md", text: readRepoFile(t, "docs/autoformalizer.md")},
		{name: "the connector listing", text: listing.publicText(), signIn: true},
		{name: "the server's initialize text", text: initializeText(t), promise: true, signIn: true, provenance: true},
		{name: "pflow_skill", text: skill, promise: true, signIn: true, provenance: true},
	}
}

func TestStatusFileIsWellFormed(t *testing.T) {
	f := readStatus(t)
	var steps []string
	for _, s := range f.Loop {
		steps = append(steps, s.Step)
		if s.Status != statusLive && s.Status != statusBuilding {
			t.Errorf("step %s has status %q; a step is live or building", s.ID, s.Status)
		}
		if s.Text == "" || s.Tools == "" {
			t.Errorf("step %s lacks its sentence for the person or for its tools", s.ID)
		}
		if strings.ContainsAny(s.Text, "'`<>") {
			t.Errorf("step %s: its sentence must read the same in HTML, JS and markdown, so no apostrophe, backtick or angle bracket", s.ID)
		}
		if strings.Contains(strings.ToLower(s.Text), "petri") {
			t.Errorf("step %s names the engine; the loop is outcome first", s.ID)
		}
	}
	if got := strings.Join(steps, " "); got != "Describe Build Check Prove" {
		t.Errorf("the loop is %q", got)
	}
	for _, g := range f.Gates {
		switch g.Status {
		case statusClosed, statusBuilding, statusOpen:
		default:
			t.Errorf("gate %s has status %q", g.ID, g.Status)
		}
		if g.Text == "" {
			t.Errorf("gate %s has no sentence", g.ID)
		}
	}
	if f.Pitch == "" || f.Promise == "" || f.Provenance == "" || f.SignIn.Text == "" || f.Start.Check == "" || f.Start.Teach == "" || f.Start.TeachWhenTutorialOpen == "" {
		t.Error("status.json lacks its pitch, its promise, its sign-in sentence or a start sentence")
	}
	if strings.Contains(strings.ToLower(f.Promise), "correct") || !strings.Contains(f.Promise, "not right ones") {
		t.Errorf("the promise is consistent results, not right ones: %q", f.Promise)
	}
}

// statusGoldenCalls is one small call per evidence tool, with what a working
// tool answers. A step is live only while its tools pass theirs.
var statusGoldenCalls = map[string]func(t *testing.T){
	"pflow_edit": func(t *testing.T) {
		got := call(t, "pflow_edit", `{"ops":[{"op":"add_place","id":"a","initial":1},{"op":"add_transition","id":"go"},{"op":"add_arc","source":"a","target":"go"}]}`)
		net, _ := got["net"].(map[string]any)
		if places, _ := net["places"].(map[string]any); places["a"] == nil {
			t.Errorf("pflow_edit built no place: %v", got)
		}
	},
	"pflow_verify": func(t *testing.T) {
		got := call(t, "pflow_verify", `{"net":`+ringNet+`,"properties":[{"kind":"deadlock-free"},{"kind":"conserves"}]}`)
		verdicts, _ := got["verdicts"].([]any)
		if len(verdicts) != 2 {
			t.Fatalf("pflow_verify: %v", got)
		}
		for _, v := range verdicts {
			if v.(map[string]any)["status"] != "proved" {
				t.Errorf("pflow_verify on a two-place ring: %v", v)
			}
		}
	},
	"pflow_reachability": func(t *testing.T) {
		got := call(t, "pflow_reachability", `{"net":`+ringNet+`}`)
		if got["deadlock_free"] != true {
			t.Errorf("pflow_reachability on a two-place ring: %v", got)
		}
	},
	"pflow_invariants": func(t *testing.T) {
		got := call(t, "pflow_invariants", `{"net":`+ringNet+`,"kind":"p"}`)
		if inv, _ := got["p_invariants"].([]any); len(inv) == 0 {
			t.Errorf("pflow_invariants found no conservation law on a ring: %v", got)
		}
	},
	"pflow_lean": func(t *testing.T) {
		net, props := leanCase(t, "mutex")
		args, _ := json.Marshal(map[string]any{"net": net, "properties": props, "check": false})
		got := call(t, "pflow_lean", string(args))
		src, _ := got["lean_source"].(string)
		if !strings.Contains(src, "theorem") {
			t.Fatalf("pflow_lean wrote no theorem")
		}
		// check:false runs no Lean, so what the file certifies is stated as unchecked.
		proved := 0
		for _, p := range got["properties"].([]any) {
			if m := p.(map[string]any); m["status"] == "unchecked" && m["if_lean_passes"] == "proved" {
				proved++
			}
		}
		if proved == 0 {
			t.Errorf("pflow_lean certified nothing on the mutex net: %v", got["properties"])
		}
	},
}

func TestStatusLiveStepsHaveEvidence(t *testing.T) {
	f := readStatus(t)
	tools := map[string]bool{}
	for _, tool := range allMCPTools() {
		tools[tool.Name] = true
	}
	for _, s := range f.Loop {
		if s.Status != statusLive {
			continue
		}
		if s.ID != "describe" && len(s.EvidenceTools) == 0 {
			t.Errorf("step %s is live but names no evidence tool", s.ID)
		}
		for _, name := range s.EvidenceTools {
			if !tools[name] {
				t.Errorf("step %s is live but %s is not a tool on this server", s.ID, name)
				continue
			}
			golden, ok := statusGoldenCalls[name]
			if !ok {
				t.Errorf("step %s is live on the strength of %s, which has no golden call here", s.ID, name)
				continue
			}
			t.Run(s.ID+"/"+name, golden)
		}
	}
}

// openGateGoldenCalls is one call per gate that is open, and what it must answer.
var openGateGoldenCalls = map[string]func(t *testing.T){
	"library": func(t *testing.T) { findPart(t, "approval desk", "approval") },
	"tutorial": func(t *testing.T) {
		// a guess with no account and no page: the engine answers and progress comes back
		out := tutor(t, `{"op":"predict","lesson":"tokens","prediction":"b"}`)
		if progress, _, _ := standing(t, out); out["outcome"] != "hit" || out["engine"] == nil || !strings.Contains(progress, "tokens") {
			t.Errorf("the first lesson: %v %s", out["outcome"], progress)
		}
	},
}

// A gate is open only while the tool it names does what the gate says.
func TestStatusOpenGatesHaveEvidence(t *testing.T) {
	for _, g := range readStatus(t).Gates {
		if g.Status != statusOpen {
			continue
		}
		golden, ok := openGateGoldenCalls[g.ID]
		if !ok || g.EvidenceTool == "" {
			t.Errorf("gate %s is open with no evidence tool or no golden call here", g.ID)
			continue
		}
		t.Run(g.ID+"/"+g.EvidenceTool, golden)
	}
}

// What needs an account is the server's scope table, and the file says the same.
func TestStatusSignInMatchesTheServer(t *testing.T) {
	withTabPush(t)
	f := readStatus(t)
	want := map[string]string{}
	for scope, names := range f.SignIn.Scopes {
		for _, name := range names {
			want[name] = scope
		}
	}
	seen := map[string]bool{}
	for _, tool := range allMCPTools() {
		seen[tool.Name] = true
		if got := mcpToolScope(tool.Name); got != want[tool.Name] {
			t.Errorf("%s needs scope %q on the server and %q in status.json", tool.Name, got, want[tool.Name])
		}
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("status.json names %s, which is not a tool", name)
		}
	}
}

var (
	proofWords  = regexp.MustCompile(`(?i)\b(lean|proofs?|prove[sd]?)\b`)
	staleWords  = regexp.MustCompile(`(?i)not live|being built|on the way|\bcoming\b|wired in|meant to come|not available yet|will come back`)
	sentenceGap = regexp.MustCompile(`[.!?;]\s+`)
	stepWords   = map[string]*regexp.Regexp{
		"describe": regexp.MustCompile(`(?i)\bdescrib`),
		"build":    regexp.MustCompile(`(?i)\bbuil[dt]|\bwrites? (the|a) model`),
		"check":    regexp.MustCompile(`(?i)\bcheck`),
		"prove":    regexp.MustCompile(`(?i)\bprov|\bproof`),
	}
)

func TestStatusSurfacesAgree(t *testing.T) {
	f := readStatus(t)
	prove, _ := f.step("prove")
	for _, s := range statusSurfaces(t) {
		text := plainText(s.text)
		at := 0
		for _, step := range f.Loop {
			// A list names the step; prose may use the verb ("describes", "built", "proof").
			loc := stepWords[step.ID].FindStringIndex(text[at:])
			if s.list {
				// "Describe." in a page's list, 'Describe' in the Connect window's table.
				loc = regexp.MustCompile(step.Step + `['.]`).FindStringIndex(text[at:])
			}
			if loc == nil {
				t.Errorf("%s does not give the loop in order: nothing for %s after the step before it", s.name, step.Step)
				break
			}
			at += loc[1]
			if s.list && !strings.Contains(text, step.Text) {
				t.Errorf("%s does not say the %s step in status.json's words: %q", s.name, step.Step, step.Text)
			}
		}
		if prove.Status == statusLive {
			if !strings.Contains(text, prove.Text) {
				t.Errorf("%s does not say the proof step in status.json's words: %q", s.name, prove.Text)
			}
			for _, sentence := range sentenceGap.Split(text, -1) {
				if proofWords.MatchString(sentence) && staleWords.MatchString(sentence) {
					t.Errorf("%s says the proof step is not live, and status.json says it is: %q", s.name, sentence)
				}
			}
		}
		if s.provenance && !strings.Contains(text, f.Provenance) {
			t.Errorf("%s does not say what every answer carries in status.json's words: %q", s.name, f.Provenance)
		}
		if s.pitch && !strings.Contains(text, f.Pitch) {
			t.Errorf("%s does not carry the pitch in status.json's words: %q", s.name, f.Pitch)
		}
		if s.promise && !strings.Contains(text, f.Promise) {
			t.Errorf("%s does not carry the promise in status.json's words: %q", s.name, f.Promise)
		}
		if s.signIn && !strings.Contains(text, f.SignIn.Text) {
			t.Errorf("%s does not say what needs an account in status.json's words: %q", s.name, f.SignIn.Text)
		}
		for _, p := range f.Paths {
			if s.paths && !strings.Contains(text, p.Text) {
				t.Errorf("%s does not say where %s stands in status.json's words: %q", s.name, p.ID, p.Text)
			}
		}
	}
}

// The text an agent reads first opens with the pitch and the loop, and says
// where to start for the two things people ask: check my system, teach me.
func TestStatusInitializeLeadsWithTheLoop(t *testing.T) {
	f := readStatus(t)
	text := initializeText(t)
	if !strings.HasPrefix(text, "pflow.xyz: "+f.Pitch) {
		t.Errorf("initialize does not open with the pitch: %.120q", text)
	}
	loop, detail := strings.Index(text, "The tools follow four steps:"), strings.Index(text, "PetriNetBundle")
	if loop < 0 || detail < 0 || loop > detail {
		t.Errorf("initialize must give the loop before the composition detail (loop at %d, detail at %d)", loop, detail)
	}
	for _, want := range []string{f.Start.Check, f.teachStart()} {
		if i := strings.Index(text, want); i < 0 || i > detail {
			t.Errorf("initialize does not say where to start before the detail: %q", want)
		}
	}
	for _, s := range f.Loop {
		if s.Status == statusLive && !strings.Contains(text, s.Tools) {
			t.Errorf("initialize does not say what the tools do at %s", s.Step)
		}
		for _, name := range s.EvidenceTools {
			if !strings.Contains(text, name) {
				t.Errorf("initialize does not name %s, the %s step's tool", name, s.Step)
			}
		}
	}
	tutorial, _ := f.gate("tutorial")
	if open := tutorial.Status == statusOpen; open != strings.Contains(text, f.Start.TeachWhenTutorialOpen) {
		t.Errorf("the tutorial gate is %s, and initialize disagrees about where teaching starts", tutorial.Status)
	}
}

// A thing that is not open yet is said once, in mcp.html's "On the way", in the
// file's words; an open one, and the live proof step, are not listed there.
func TestStatusOnTheWayIsTheClosedGates(t *testing.T) {
	f := readStatus(t)
	page := readPublicPage(t, "mcp.html")
	section := plainText(regexp.MustCompile(`(?s)<section id="on-the-way">.*?</section>`).FindString(page))
	if section == "" {
		t.Fatal(`public/mcp.html has no <section id="on-the-way">`)
	}
	for _, g := range f.Gates {
		if listed := strings.Contains(section, g.Text); listed != (g.Status != statusOpen) {
			t.Errorf("gate %s is %s; listed in On the way: %v", g.ID, g.Status, listed)
		}
	}
	for _, s := range f.Loop {
		if s.Status == statusLive && s.ID == "prove" && proofWords.MatchString(section) {
			t.Error("On the way still lists the proof step, which is live")
		}
	}
	waiting := 0
	for _, g := range f.Gates {
		if g.Status != statusOpen {
			waiting++
		}
	}
	if n := strings.Count(page, "<li data-gate="); n != waiting {
		t.Errorf("On the way has %d gate lines and status.json has %d gates that are not open", n, waiting)
	}
}

// The file is served as it is, so the ontology, the book and any agent can
// read the same statement the pages are held to.
func TestStatusFileIsServed(t *testing.T) {
	if !strings.Contains(readPublicPage(t, "llms.txt"), "https://pflow.xyz/status.json") {
		t.Error("public/llms.txt does not link the status file")
	}
	if !strings.Contains(readPublicPage(t, "mcp.html"), `href="/status.json"`) {
		t.Error("public/mcp.html does not link the status file")
	}
}
