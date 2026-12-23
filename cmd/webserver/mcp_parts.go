package main

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/pflow-xyz/go-pflow/composite"
	"github.com/pflow-xyz/pflow-xyz/internal/ontology"
)

// pflow_bundle_parts joined to the ontology (docs/roadmap-rubric.md, item 1.3).
// go-pflow's composite package builds every part; what a part is called in
// everyday words, the book chapters that cover it and the term that names it
// come from the vendored ontology release (internal/ontology). Its law and the
// CID of its net are in both, and mcp_parts_test.go refuses a difference, so
// the connector and https://ontology.pflow.xyz cannot disagree about a part.

const partsNames = "`term` is the part's page in the pflow ontology, `names` what people call it in everyday words (judgment, not an engine's answer), `net_cid` the content ID of the net it is at its defaults (pflow_get reads it) and `chapters` the chapters of https://book.pflow.xyz that work through it. A part with no `laws` conserves nothing the catalog states."

func partTerm(id string) (ontology.Part, error) {
	cat, err := ontology.Load()
	if err != nil {
		return ontology.Part{}, err
	}
	p, ok := cat.Part(id)
	if !ok {
		return ontology.Part{}, fmt.Errorf("the part %q has no term in the vendored ontology (internal/ontology)", id)
	}
	return p, nil
}

// joinTerm adds what the ontology says about a part to what go-pflow does.
func joinTerm(entry map[string]any, p ontology.Part) {
	entry["term"], entry["names"], entry["net_cid"] = p.IRI, p.Names, p.CID
	if len(p.Chapters) > 0 {
		entry["chapters"] = p.Chapters
	}
}

// partsCatalog is composite.PartsCatalog with every part joined to its term.
func partsCatalog() (map[string]any, map[string]map[string]any, error) {
	out := composite.PartsCatalog()
	byID := map[string]map[string]any{}
	list, _ := out["parts"].([]any)
	for _, raw := range list {
		entry, _ := raw.(map[string]any)
		id, _ := entry["part"].(string)
		p, err := partTerm(id)
		if err != nil {
			return nil, nil, err
		}
		joinTerm(entry, p)
		byID[id] = entry
	}
	note, _ := out["note"].(string)
	out["note"] = strings.TrimSpace(note + " " + partsNames)
	return out, byID, nil
}

func mcpFindParts(find string) (any, error) {
	const tool = "pflow_bundle_parts"
	if strings.TrimSpace(find) == "" || len(find) > 200 {
		return nil, fmt.Errorf("%s: `find` should be 1 to 200 characters of plain words, such as \"approval desk\"; with no arguments the tool returns the whole catalog", tool)
	}
	cat, err := ontology.Load()
	if err != nil {
		return nil, err
	}
	_, byID, err := partsCatalog()
	if err != nil {
		return nil, err
	}
	found := []any{}
	for _, m := range cat.Find(find) {
		entry, ok := byID[m.Part.ID]
		if !ok {
			continue // a term with no part; the tests refuse one
		}
		entry["matched"] = map[string]any{"label": m.Label, "exact": m.Exact, "words": m.Words, "words_not_matched": m.Missing}
		title, _ := entry["title"].(string)
		if entry["net"], err = partNet(m.Part.ID, title); err != nil {
			return nil, err
		}
		found = append(found, entry)
	}
	note := "Found by the words of `find` in each part's title and everyday names, not by meaning: `matched` says which label had them and which words no label had. `net` is the part at its defaults and seals to `net_cid`; `instances` [{part}] puts it in a composition. " + partsNames
	if len(found) == 0 {
		note = "No part's title or everyday names has these words, which does not mean the catalog has nothing like it. It has " + strings.Join(composite.PartIDs(), ", ") + "; with no arguments the tool returns each with its everyday names."
	}
	return map[string]any{"find": find, "parts": found, "note": note}, nil
}

func mcpBundleParts(_ *Server, _ *http.Request, args map[string]any) (any, error) {
	const tool = "pflow_bundle_parts"
	if err := checkArgs(tool, args, bundlePartsKinds); err != nil {
		return nil, err
	}
	if find, ok := args["find"].(string); ok {
		if args["instances"] != nil || args["links"] != nil {
			return nil, fmt.Errorf("%s: `find` looks a part up and `instances` builds a composition; they are two calls. The part ids `find` returns go in `instances`", tool)
		}
		return mcpFindParts(find)
	}
	out, err := composite.Call(tool, map[string]any{"instances": args["instances"], "links": args["links"]})
	if err != nil {
		return nil, err
	}
	answer, _ := out.(map[string]any)
	if answer["parts"] != nil {
		joined, _, err := partsCatalog()
		return joined, err
	}
	insts, _ := args["instances"].([]any)
	return joinInstances(answer, insts)
}

// joinInstances says which term each instance is. The CID and the law are the
// part's at its defaults, so an instance with its own parameters gets neither:
// its laws are the constraints in its subnet.
func joinInstances(answer map[string]any, insts []any) (any, error) {
	terms := []any{}
	for _, raw := range insts {
		inst, _ := raw.(map[string]any)
		id, _ := inst["part"].(string)
		p, err := partTerm(id)
		if err != nil {
			return nil, err
		}
		name, ok := inst["id"].(string)
		if !ok {
			name = id
		}
		row := map[string]any{"id": name, "part": id, "term": p.IRI}
		if params, _ := inst["params"].(map[string]any); len(params) == 0 {
			row["net_cid"], row["laws"] = p.CID, p.Laws
		}
		if len(p.Chapters) > 0 {
			row["chapters"] = p.Chapters
		}
		terms = append(terms, row)
	}
	answer["terms"] = terms
	return answer, nil
}
