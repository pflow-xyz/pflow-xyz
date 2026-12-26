package main

// pflow_lean: the net as a Lean 4 specification, and each property it can
// certify as a theorem the Lean kernel checks against pflow-lean's Core
// (https://github.com/pflow-xyz/pflow-lean). internal/leancert writes the file
// from templates (deterministic codegen, no model calls). The server keeps one
// prebuilt copy of Core (PFLOW_LEAN_DIR) and one of the Mathlib verification
// package (PFLOW_LEAN_VERIFY_DIR), checks a file in the copy its imports
// need, and says "skipped" when that copy is missing.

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
	mcpAnnotations["pflow_lean_status"] = mcpAnnotation{"Lean check status", true, false, true}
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
			"Returns {lean_source, checked: pass|fail|skipped|pending, job, check_note, properties: [{status, if_lean_passes, engine, certificate, theorem, statement, trace, marking, note}]}: status is proved or refuted only when the Lean kernel accepted the file (checked: pass). While the check is pending, or when it was skipped, status is unchecked and if_lean_passes is what the file states; unknown means the file certifies nothing about the property. engine is pflow_verify's verdict, not Lean's. live, l4-live and terminating are unknown here. " +
			"Read arcs, inhibitor arcs and capacities are stated in the Lean net (pflow-lean's ANet): they only restrict enabling, so a P-invariant still certifies with no enumeration, and the enumeration and firing-sequence certificates use the extended enabling rule. Refused: more than one colour, guards, data places. Deterministic; no model calls. check:false returns the file without running Lean (status unchecked). The kernel runs on a separate worker machine: a check that takes longer than the call answers checked: pending with a job to pass to pflow_lean_status (a fail there voids every certificate in the file). " +
			"The file imports pflow-lean's Core alone (no Mathlib); mathlib:true also restates each proved result over Mathlib's Set (and the reachable set as Set.Finite), so the file imports the verification package instead (requires: verify).",
		InputSchema: obj(map[string]any{
			"net":        netArg,
			"properties": map[string]any{"type": "array", "maxItems": 50, "items": map[string]any{"type": "object", "properties": map[string]any{"kind": map[string]any{"type": "string"}}, "required": []any{"kind"}}},
			"max_states": maxStArg,
			"check":      map[string]any{"type": "boolean", "description": "run the Lean kernel on the file (default true)"},
			"mathlib":    map[string]any{"type": "boolean", "description": "also state the results in Mathlib's vocabulary; the file then needs pflow-lean's verification package (default false)"},
		}, "net", "properties"),
		run: mcpLean,
	}, {
		Name: "pflow_lean_status",
		Description: "The result of a pflow_lean check that answered checked: pending (the server queues Lean checks for a worker machine when one takes longer than the call). " +
			"Pass the job pflow_lean returned. Returns {job, state: pending|running|done|unknown, checked: pass|fail|skipped|pending, check_output, worker, wall_ms, note}. " +
			"Only a pass makes the file's certificates hold. A fail means the kernel rejected the file, so none of its certificates hold.",
		InputSchema: obj(map[string]any{
			"job": map[string]any{"type": "string", "description": "the job pflow_lean returned (a sha256 of the Lean file)"},
		}, "job"),
		run: mcpLeanStatus,
	}}
}

func mcpLeanStatus(_ *Server, _ *http.Request, args map[string]any) (any, error) {
	key, _ := args["job"].(string)
	if !leancert.ValidKey(key) {
		return nil, errors.New("job: the 64-hex job pflow_lean returned")
	}
	if leanQueue == nil {
		return map[string]any{"ok": true, "job": key, "state": leancert.JobUnknown,
			"note": "this server checks Lean in the call itself; there are no queued jobs"}, nil
	}
	state, res := leanQueue.Status(key)
	reply := map[string]any{"ok": true, "job": key, "state": state, "checked": leancert.CheckPending}
	switch {
	case res != nil:
		reply["checked"] = res.Checked
		if res.Output != "" {
			reply["check_output"] = res.Output
		}
		reply["worker"] = res.Worker
		reply["wall_ms"] = res.WallMS
		reply["library"] = library(res.Requires)
		switch res.Checked {
		case leancert.CheckPass:
			reply["note"] = "Lean accepted the file: its certificates hold, and the same pflow_lean call now answers with them as proved or refuted"
		case leancert.CheckFail:
			reply["note"] = "Lean rejected the file: none of its certificates hold"
		default:
			reply["note"] = "Lean did not check the file, so nothing in it is proved; the same pflow_lean call queues the check again"
		}
	case state == leancert.JobUnknown:
		delete(reply, "checked")
		reply["note"] = "no such job here: run pflow_lean again"
	default:
		reply["note"] = "Lean has not finished checking the file, so nothing in it is proved yet"
	}
	return reply, nil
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
		return nil, errors.New("properties: a list of 1 to 50 {kind, …}; the kinds are " + verifyKindList())
	}
	if err := checkPropertyKinds(props); err != nil {
		return nil, err
	}
	check := true
	if v, ok := args["check"]; ok {
		b, isBool := v.(bool)
		if !isBool {
			return nil, errors.New("check: true or false")
		}
		check = b
	}
	mathlib := false
	if v, ok := args["mathlib"]; ok {
		b, isBool := v.(bool)
		if !isBool {
			return nil, errors.New("mathlib: true or false")
		}
		mathlib = b
	}
	res, err := leancert.Generate(doc, props, leancert.Options{MaxStates: int(max), Mathlib: mathlib})
	if err != nil {
		var ref *leancert.Refusal
		if errors.As(err, &ref) {
			return map[string]any{"ok": false, "unrepresentable": ref.Why,
				"error": fmt.Sprintf("pflow_lean: %v", err), "next": leanRefusalNext(ref.Why)}, nil
		}
		return nil, fmt.Errorf("pflow_lean: %v", err)
	}
	out := leancert.Outcome{Checked: leancert.CheckSkipped, Output: "check:false"}
	job := ""
	if check && leanQueue != nil {
		spec, err := leancert.NewJobSpec(doc, props, leancert.Options{MaxStates: int(max), Mathlib: mathlib}, res)
		if err != nil {
			out = leancert.Outcome{Checked: leancert.CheckSkipped, Output: err.Error()}
		} else {
			out, job, _ = remoteLeanCheck(r, leanQueue, spec)
		}
	} else if check {
		leanCheckerOnce.Do(func() { leanChecker = leancert.CheckerFromEnv() })
		select {
		case leanSlots <- struct{}{}:
			out = leanChecker.Check(r.Context(), res.LeanSource)
			<-leanSlots
		case <-r.Context().Done():
			out = leancert.Outcome{Checked: leancert.CheckSkipped, Output: "cancelled while waiting for a Lean slot"}
		}
	}
	unchecked := res.Settle(out.Checked)
	reply := map[string]any{
		"ok":          true,
		"lean_source": res.LeanSource,
		"checked":     out.Checked,
		"properties":  res.Properties,
		"state_count": res.States,
		"finite":      res.Finite,
		"enumerated":  res.Enumerated,
		"requires":    res.Requires,
		"library":     library(res.Requires),
	}
	if out.Output != "" {
		reply["check_output"] = out.Output
	}
	if job != "" {
		reply["job"] = job
	}
	if unchecked {
		reply["check_note"] = leanUncheckedNote(out.Checked)
	}
	for _, p := range res.Properties {
		if p.Status == leancert.Unknown {
			if note := leanSizeNote(res, int(max)); note != "" {
				reply["state_budget_note"] = note
			}
			break
		}
	}
	return reply, nil
}

// leanUncheckedNote says in words what checked: pending or skipped means for
// the certificates in the file.
func leanUncheckedNote(checked string) string {
	if checked == leancert.CheckPending {
		return "Lean has not finished checking this file, so nothing in it is proved yet; pflow_lean_status gives the result for this job"
	}
	return "Lean did not check this file, so nothing in it is proved; check_output says why"
}

func library(req string) string {
	if req == leancert.RequiresVerify {
		return "pflow-lean " + leancert.LibraryVersion + " (PflowLeanVerify: Core + Mathlib)"
	}
	return "pflow-lean " + leancert.LibraryVersion + " (PflowLean.Core, no Mathlib)"
}
