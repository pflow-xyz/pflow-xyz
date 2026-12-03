package main

// pflow_lean: the net as a Lean 4 specification, and each property it can
// certify as a theorem the Lean kernel checks against pflow-lean's Core
// (https://github.com/pflow-xyz/pflow-lean). internal/leancert writes the file
// (deterministic codegen, no model calls); this server runs the kernel when
// PFLOW_LEAN_DIR names a built pflow-lean checkout, and says "skipped"
// otherwise.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/pflow-xyz/go-pflow/verify"
	"github.com/pflow-xyz/pflow-xyz/internal/leancert"
)

func init() {
	mcpAnnotations["pflow_lean"] = mcpAnnotation{"Prove a net's properties in Lean", true, false, true}
}

var (
	leanCheckerOnce sync.Once
	leanChecker     *leancert.Checker
	leanSlots       = make(chan struct{}, 2) // Lean runs are heavy: two at a time
)

func leanTools() []mcpTool {
	return []mcpTool{{
		Name: "pflow_lean",
		Description: "Turn a net and properties (the same {kind, …} list as pflow_verify) into a Lean 4 file that imports pflow-lean's Core, defines the net as the specification, and states each property it can certify as a theorem; the server then runs the Lean kernel on it. " +
			"Certificates: an invariant, mutual-exclusion, conserves or bounded property from a P-invariant (y·C = 0 checked by decide, true on every reachable marking, no enumeration); deadlock-free, unreachable and the rest only when the reachable state space is finite and small enough for the kernel to enumerate (64 markings, states²×places ≤ 50000), else unknown with no Lean; a refuted property as a concrete firing-sequence theorem whose trace and marking are returned. " +
			"Returns {lean_source, checked: pass|fail|skipped, properties: [{status, engine, certificate, theorem, statement, trace, marking, note}]}: status is what the Lean file certifies (proved, refuted, unknown), engine is pflow_verify's verdict. live, l4-live and terminating are unknown here. " +
			"Refused: more than one colour, inhibitor or read arcs, guards, data places, and a capacity the file cannot show is never reached (the Lean net has none). Deterministic; no model calls. check:false returns the file without running Lean.",
		InputSchema: obj(map[string]any{
			"net":        netArg,
			"properties": map[string]any{"type": "array", "maxItems": 50, "items": map[string]any{"type": "object", "properties": map[string]any{"kind": map[string]any{"type": "string"}}, "required": []any{"kind"}}},
			"max_states": maxStArg,
			"check":      map[string]any{"type": "boolean", "description": "run the Lean kernel on the file (default true)"},
		}, "net", "properties"),
		run: mcpLean,
	}}
}

func mcpLean(_ *Server, r *http.Request, args map[string]any) (any, error) {
	_, doc, err := netBytes(args)
	if err != nil {
		return nil, err
	}
	max, err := numArg(args, "max_states", leancert.DefaultMaxStates, 1, maxMCPStates)
	if err != nil {
		return nil, err
	}
	rawProps, err := json.Marshal(args["properties"])
	if err != nil {
		return nil, errors.New("properties: a list of {kind, …}")
	}
	var props []verify.Property
	if err := json.Unmarshal(rawProps, &props); err != nil || len(props) == 0 || len(props) > 50 {
		return nil, errors.New("properties: a list of 1 to 50 {kind, …} (see pflow_verify)")
	}
	check := true
	if v, ok := args["check"]; ok {
		b, isBool := v.(bool)
		if !isBool {
			return nil, errors.New("check: true or false")
		}
		check = b
	}
	res, err := leancert.Generate(doc, props, leancert.Options{MaxStates: int(max)})
	if err != nil {
		var ref *leancert.Refusal
		if errors.As(err, &ref) {
			return map[string]any{"ok": false, "unrepresentable": ref.Why,
				"error": fmt.Sprintf("pflow_lean: %v", err)}, nil
		}
		return nil, fmt.Errorf("pflow_lean: %v", err)
	}
	out := leancert.Outcome{Checked: leancert.CheckSkipped, Output: "check:false"}
	if check {
		leanCheckerOnce.Do(func() { leanChecker = leancert.CheckerFromEnv() })
		select {
		case leanSlots <- struct{}{}:
			out = leanChecker.Check(r.Context(), res.LeanSource)
			<-leanSlots
		case <-r.Context().Done():
			out = leancert.Outcome{Checked: leancert.CheckSkipped, Output: "cancelled while waiting for a Lean slot"}
		}
	}
	if out.Checked == leancert.CheckFail {
		// A certificate the kernel rejected certifies nothing.
		for i := range res.Properties {
			if res.Properties[i].Certificate != "" {
				res.Properties[i].Status = leancert.Unknown
				res.Properties[i].Note = "the Lean kernel rejected the file"
			}
		}
	}
	reply := map[string]any{
		"ok":          true,
		"lean_source": res.LeanSource,
		"checked":     out.Checked,
		"properties":  res.Properties,
		"state_count": res.States,
		"finite":      res.Finite,
		"enumerated":  res.Enumerated,
		"library":     "pflow-lean " + leancert.LibraryVersion + " (PflowLean.Core)",
	}
	if out.Output != "" {
		reply["check_output"] = out.Output
	}
	return reply, nil
}
