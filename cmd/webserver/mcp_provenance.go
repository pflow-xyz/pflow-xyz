package main

import (
	"bytes"
	"encoding/json"
	"runtime/debug"
	"sync"

	"github.com/pflow-xyz/pflow-xyz/internal/model"
	"github.com/pflow-xyz/pflow-xyz/internal/seal"
)

// Answers that carry their own provenance (docs/roadmap-rubric.md item 1.6;
// rubric checks V4, A2, D4). Every tool answer gains one `provenance` object,
// added here and nowhere else, so a verdict can be told from an assistant's
// summary of it and a stranger can run the same call on the same build:
//
//	"provenance": {
//	  "call":   {"name": "pflow_verify", "arguments": {"net": {"cid": "z…"}, "properties": […]}},
//	  "engine": {"registry": "go-pflow v0.36.1-…", "app": "pflow.xyz 1a2b3c4", "seal_version": 2}
//	}
//
// It is the record the page keeps (public/petri-provenance.js): `call` is the
// tools/call params its "Copy MCP call" writes, and `engine` has ViewSpec's
// registry and app. The tools' handlers do not know about it: the parity
// goldens (parity/native) compare what a handler returns, which is unchanged.
//
// The arguments are the call's own, as sent: a default a tool chose is in its
// answer where the tool reports one. An argument too big to repeat is named
// instead of copied: a net by the CID pflow_cid gives it, anything else over
// provenanceArgBytes by its size.

const (
	goPflowModule = "github.com/pflow-xyz/go-pflow"
	// goPflowPinned is go.mod's go-pflow version, for a build that carries no
	// module list (Bazel). TestProvenanceEngineIsGoMods holds it to go.mod.
	goPflowPinned = "v0.36.1-0.20261216144722-4f514a243d43"

	// provenanceArgBytes is the largest argument provenance copies.
	provenanceArgBytes = 512
	// provenanceKeyBytes is what carrying the record costs beyond its own
	// bytes: `,"provenance":` on the answer.
	provenanceKeyBytes = 16
	// provenanceSealBytes is the largest net provenance seals to name it: a
	// bigger one is named by its size, so no call pays for a slow seal.
	provenanceSealBytes = 256 << 10
)

// goPflowVersion is the go-pflow this binary was built with.
var goPflowVersion = sync.OnceValue(func() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, d := range bi.Deps {
			if d.Path != goPflowModule {
				continue
			}
			if d.Replace != nil && d.Replace.Version != "" {
				return d.Replace.Version
			}
			if d.Replace != nil {
				return d.Version + " (replaced)"
			}
			return d.Version
		}
	}
	return goPflowPinned
})

// mcpEngine is who computed an answer: the engine library and this server's
// build, and the sealing contract every CID in the answer was made under.
func mcpEngine() map[string]any {
	return map[string]any{
		"registry":     "go-pflow " + goPflowVersion(),
		"app":          "pflow.xyz " + skillVersion(),
		"seal_version": seal.SealVersion,
	}
}

// provenanceArgs is the call's arguments with the big ones named, not copied.
func provenanceArgs(args map[string]any) map[string]any {
	out := make(map[string]any, len(args))
	for k, v := range args {
		raw, err := json.Marshal(v)
		if err != nil {
			continue
		}
		if _, isNet := v.(map[string]any); isNet && k == "net" {
			if len(raw) <= provenanceSealBytes {
				if id, err := model.Identify(raw); err == nil {
					out[k] = map[string]any{"cid": id.CID}
					continue
				}
			}
			out[k] = map[string]any{"omitted": true, "bytes": len(raw)}
			continue
		}
		if len(raw) > provenanceArgBytes {
			out[k] = map[string]any{"omitted": true, "bytes": len(raw)}
			continue
		}
		out[k] = v
	}
	return out
}

// mcpProvenance is the provenance of one answered call. It is never larger
// than mcpProvenanceReserve: a call with so many arguments that the record
// would be has them named by their size together.
func mcpProvenance(tool string, args map[string]any) map[string]any {
	prov := map[string]any{
		"call":   map[string]any{"name": tool, "arguments": provenanceArgs(args)},
		"engine": mcpEngine(),
	}
	if encodedLen(prov) > mcpProvenanceReserve-provenanceKeyBytes {
		raw, _ := json.Marshal(args)
		prov["call"] = map[string]any{"name": tool, "arguments": map[string]any{"omitted": true, "bytes": len(raw)}}
	}
	return prov
}

// answerObject is an answer as the JSON object a client reads. Anything else (no
// tool answers one today) is ok false.
func answerObject(out any) (map[string]any, bool) {
	m, ok := out.(map[string]any)
	if !ok {
		// A struct or a typed map: read it the way a client would. UseNumber
		// keeps every number's digits.
		text, err := json.Marshal(out)
		if err != nil {
			return nil, false
		}
		dec := json.NewDecoder(bytes.NewReader(text))
		dec.UseNumber()
		if err := dec.Decode(&m); err != nil || m == nil {
			return nil, false
		}
	}
	return m, true
}

// withField is a copy of an answer with one more field.
func withField(m map[string]any, key string, value any) map[string]any {
	with := make(map[string]any, len(m)+1)
	for k, v := range m {
		with[k] = v
	}
	with[key] = value
	return with
}

// withProvenance adds prov to an answer that is a JSON object. Anything else
// is returned as it is, with ok false.
func withProvenance(out any, prov map[string]any) (any, bool) {
	m, ok := answerObject(out)
	if !ok {
		return out, false
	}
	return withField(m, "provenance", prov), true
}

// artifactWithProvenance adds prov to pflow_artifact's summary.
func artifactWithProvenance(page artifactResult, prov map[string]any) artifactResult {
	return page.withSummary(func(summary map[string]any) { summary["provenance"] = prov })
}

// withSummary is the answer with its summary changed: the first block of
// pflow_artifact's answer (the page is the second and is not touched).
func (page artifactResult) withSummary(change func(map[string]any)) artifactResult {
	blocks, ok := page["content"].([]map[string]any)
	if !ok || len(blocks) == 0 {
		return page
	}
	text, _ := blocks[0]["text"].(string)
	var summary map[string]any
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.UseNumber()
	if dec.Decode(&summary) != nil || summary == nil {
		return page
	}
	change(summary)
	sj, err := json.Marshal(summary)
	if err != nil {
		return page
	}
	out := artifactResult{}
	for k, v := range page {
		out[k] = v
	}
	first := map[string]any{}
	for k, v := range blocks[0] {
		first[k] = v
	}
	first["text"] = string(sj)
	out["content"] = append([]map[string]any{first}, blocks[1:]...)
	return out
}
