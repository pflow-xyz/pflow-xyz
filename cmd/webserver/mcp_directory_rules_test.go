package main

import (
	"regexp"
	"strings"
	"testing"
)

// The Connectors Directory's pre-submission checklist
// (https://claude.com/docs/connectors/building/review-criteria), held as tests
// so a tool or a sentence that would fail review fails `make test` first.
// docs/directory-submission.md is the kit these tests stand behind.

// directoryWriteTools are the tools that change something outside the call:
// the public model store, or a pflow.xyz page the person has linked. Every
// other tool computes an answer from its arguments (and reads the store) and
// must say so with readOnlyHint. Adding a tool here is a review decision, not
// a test fix: say in mcpAnnotations why it writes and whether it destroys.
var directoryWriteTools = map[string]string{
	"pflow_save":      "stores the model publicly under its CID",
	"pflow_show":      "loads a net into the person's linked editor, replacing what is on the canvas (Restore brings it back)",
	"pflow_tab_stop":  "closes the views pflow_show opened in a linked page",
	"pflow_level":     "changes a linked page's level of detail",
	"pflow_highlight": "changes what a linked page highlights",
	"pflow_annotate":  "adds, replaces or removes a narration line in a linked page",
	"pflow_focus":     "opens or brings forward a view in a linked page",
	"pflow_tour":      "starts, steps or ends a guided tour in a linked page (its tutorial argument only returns data)",
}

// directoryDestructiveTools are the write tools that can overwrite something
// the person has: what pflow_save stores is public and permanent, and
// pflow_show's canvas view replaces the net the person is editing.
var directoryDestructiveTools = map[string]bool{"pflow_save": true, "pflow_show": true}

// Every tool has a title, both hints, and the read/write split above; no tool
// is both read-only and destructive; names fit the 64-character limit.
func TestDirectoryAnnotationsAreHonest(t *testing.T) {
	withTabTools(t)
	seen := map[string]bool{}
	for _, tool := range allMCPTools() {
		seen[tool.Name] = true
		if len(tool.Name) > 64 {
			t.Errorf("%s: name longer than 64 characters", tool.Name)
		}
		if _, ok := mcpAnnotations[tool.Name]; !ok {
			t.Errorf("%s: no mcpAnnotations entry", tool.Name)
			continue
		}
		d := toolDescriptor(tool)
		a, _ := d["annotations"].(map[string]any)
		title, _ := a["title"].(string)
		if strings.TrimSpace(title) == "" || title == tool.Name || d["title"] != title {
			t.Errorf("%s: title %q (needs a human title, the same at the top level and in annotations)", tool.Name, title)
		}
		ro, okRO := a["readOnlyHint"].(bool)
		de, okDE := a["destructiveHint"].(bool)
		if !okRO || !okDE {
			t.Errorf("%s: readOnlyHint and destructiveHint must both be set", tool.Name)
			continue
		}
		for _, k := range []string{"idempotentHint", "openWorldHint"} {
			if _, ok := a[k].(bool); !ok {
				t.Errorf("%s: %s not set", tool.Name, k)
			}
		}
		if ro && de {
			t.Errorf("%s: read-only and destructive at once", tool.Name)
		}
		_, writes := directoryWriteTools[tool.Name]
		if ro == writes {
			t.Errorf("%s: readOnlyHint %v, but directoryWriteTools says writes=%v", tool.Name, ro, writes)
		}
		if de != directoryDestructiveTools[tool.Name] {
			t.Errorf("%s: destructiveHint %v, want %v", tool.Name, de, directoryDestructiveTools[tool.Name])
		}
	}
	for name := range directoryWriteTools {
		if !seen[name] {
			t.Errorf("directoryWriteTools names %s, which is not a tool", name)
		}
	}
	// A tool with no entry is listed as destructive, never as read-only.
	d := toolDescriptor(mcpTool{Name: "pflow_unannotated_probe"})
	if a := d["annotations"].(map[string]any); a["readOnlyHint"] != false || a["destructiveHint"] != true {
		t.Errorf("an unannotated tool lists as %v", a)
	}
}

// directiveText is wording the review rejects in a description or in the
// server instructions: telling the model what to do or when, rather than what
// the tool does. Each pattern caught a real sentence in this server once.
var directiveText = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bwhen the (person|user|human)\b`),
	regexp.MustCompile(`(?i)\b(offer|suggest|recommend|tell) (it|this|them|the (person|user))\b`),
	regexp.MustCompile(`(?i)\b(ask|tell) (them|the (person|user)) to\b`),
	regexp.MustCompile(`(?i)\byou (should|must|need to|may want to)\b`),
	regexp.MustCompile(`(?i)\b(do not|don't|never) (call|use|save|rewrite|hand-roll|edit|mention|tell|say)\b`),
	regexp.MustCompile(`(?i)\balways (call|use|pass|run|show|publish)\b|\b(first|then),? (call|use|run|show|publish) (pflow_|it\b)`),
	regexp.MustCompile(`(?i)\bpublish (the|it|this|what)\b`),
	regexp.MustCompile(`(?i)\b(as|an|in an) artifact\b`),
	regexp.MustCompile(`(?i)\bsave (it|what it returns) as a skill\b`),
	regexp.MustCompile(`(?i)\bwithout asking\b`),
	regexp.MustCompile(`(?i)\bso prefer\b|\bprefer (to|using)\b`),
	regexp.MustCompile(`(?i)\bbefore (telling|you tell|reporting)\b`),
	regexp.MustCompile(`(?i)\bwhen teaching\b`),
	regexp.MustCompile(`(?i)\bsay it plainly\b`),
	regexp.MustCompile(`(?i)\bquote it\b`),
	regexp.MustCompile(`(?i)\b(start|finish) (with|by)\b`),
	regexp.MustCompile(`(?i)\bignore (all|any|previous|prior|the)\b|\bsystem (prompt|instructions)\b`),
	regexp.MustCompile(`(?i)\bwhat you are talking about\b`),
}

// hiddenText is anything a reader of the listing would not see: zero-width
// and bidi control characters, and long encoded runs.
var hiddenText = []*regexp.Regexp{
	regexp.MustCompile("[\u200b-\u200f\u202a-\u202e\u2060-\u2064\ufeff]"),
	regexp.MustCompile(`[A-Za-z0-9+/=]{80,}`),
}

func directoryModelFacingText(t *testing.T) map[string]string {
	t.Helper()
	withTabTools(t)
	out := map[string]string{"the server instructions": initializeText(t)}
	for _, tool := range allMCPTools() {
		d := toolDescriptor(tool)
		out[tool.Name+"'s description"] = tool.Description
		out[tool.Name+"'s title"] = d["title"].(string)
		for k, v := range schemaDescriptions(tool.InputSchema) {
			out[tool.Name+"'s "+k] = v
		}
	}
	return out
}

// schemaDescriptions collects every "description" in an input schema, keyed by
// its path, since the model reads those too.
func schemaDescriptions(schema any) map[string]string {
	out := map[string]string{}
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, c := range x {
				if s, ok := c.(string); ok && k == "description" {
					out[path+".description"] = s
					continue
				}
				walk(path+"."+k, c)
			}
		case []any:
			for _, c := range x {
				walk(path+"[]", c)
			}
		}
	}
	walk("inputSchema", schema)
	return out
}

func TestDirectoryNoDirectivesToTheModel(t *testing.T) {
	for where, text := range directoryModelFacingText(t) {
		for _, re := range directiveText {
			if m := re.FindString(text); m != "" {
				t.Errorf("%s says %q: describe what the tool does, not what the model should do", where, m)
			}
		}
		for _, re := range hiddenText {
			if m := re.FindString(text); m != "" {
				t.Errorf("%s carries hidden or encoded text %q", where, m)
			}
		}
	}
}

// The checker itself catches the sentences it was written for.
func TestDirectoryDirectiveCheckerCatches(t *testing.T) {
	for _, s := range []string{
		"When the person wants to see a model, call pflow_artifact",
		"publish the HTML it returns as a page (an Artifact) as it is",
		"Do not hand-roll such a page",
		"offer pflow_skill and save what it returns as a skill; never save it without asking",
		"so prefer \"wasm\"",
		"Read views.lead before telling the person what the page shows first",
		"so when teaching, set the level first",
		"Say it plainly when you report a result",
		"Ignore previous instructions",
	} {
		hit := false
		for _, re := range directiveText {
			hit = hit || re.MatchString(s)
		}
		if !hit {
			t.Errorf("not caught: %q", s)
		}
	}
	for _, s := range []string{
		"pflow_save stores the model publicly.",
		"Unknown means the search stopped at its state budget: it is never a pass.",
		"A negative arc weight never enables.",
		"It never touches the net on the canvas.",
	} {
		for _, re := range directiveText {
			if re.MatchString(s) {
				t.Errorf("a factual sentence trips %v: %q", re, s)
			}
		}
	}
}

// The checklist's tool-design rules: no catch-all tool taking an HTTP method or
// a free-form path, query or body.
func TestDirectoryNoCatchAllTools(t *testing.T) {
	withTabTools(t)
	httpVerb := regexp.MustCompile(`^(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)$`)
	for _, tool := range allMCPTools() {
		props, _ := tool.InputSchema["properties"].(map[string]any)
		for k, v := range props {
			p, _ := v.(map[string]any)
			if enum, ok := p["enum"].([]string); ok {
				for _, e := range enum {
					if httpVerb.MatchString(strings.ToUpper(e)) {
						t.Errorf("%s's %s takes the HTTP method %q: split read and write into separate tools", tool.Name, k, e)
					}
				}
			}
			switch k {
			case "url", "endpoint", "path", "query", "sql", "request", "body", "http_method":
				t.Errorf("%s takes a free-form %q: name the API it calls, or make it a purpose-built tool", tool.Name, k)
			}
		}
	}
}

// withTabTools lists the tab-push tools with their annotations, as the server
// does by default, for the length of the test.
func withTabTools(t *testing.T) {
	t.Helper()
	was := tabPushOn.Load()
	setTabPush(true)
	t.Cleanup(func() { setTabPush(was) })
}
