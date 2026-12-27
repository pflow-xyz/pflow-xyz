package main

// /mcp: pflow.xyz as an MCP server (ROADMAP phase 8), so Claude or any MCP
// client can check, seal, simulate, explore, fetch and save nets without a
// browser.
//
// Transport: MCP's Streamable HTTP, in its simplest stateless form. Every
// POST carries one JSON-RPC message (or a batch) and gets a JSON reply; there
// is no session and no server-sent stream, so GET answers 405. Methods:
// initialize, ping, tools/list, tools/call; notifications get 202.
//
// The tools run on the server's own engines, the ones that already back
// /api/save and the SVG renderer: go-pflow's parser, Tsit5 solver and
// reachability analyzer, and internal/seal. The browser's richer registry
// (petri-commands.js, the pflow-native wasm) stays in the browser; an agent
// that wants it drives the editor. Every tool is bounded (body size, horizon,
// states) so one call cannot tie up the server.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/pflow-xyz/go-pflow/parser"
	"github.com/pflow-xyz/go-pflow/reachability"
	"github.com/pflow-xyz/go-pflow/solver"
	"github.com/pflow-xyz/pflow-xyz/internal/model"
	"github.com/pflow-xyz/pflow-xyz/internal/netschema"
	"github.com/pflow-xyz/pflow-xyz/internal/record"
	"github.com/pflow-xyz/pflow-xyz/internal/seal"
)

const (
	mcpProtocolVersion = "2025-06-18"
	maxMCPBody         = 512 << 10
	maxMCPStates       = 20000
	maxMCPTEnd         = 10000.0
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// mcpTool is one tool: its MCP declaration and its handler.
type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	meta        map[string]any // the descriptor's _meta (an MCP App's ui link); most tools have none
	run         func(s *Server, r *http.Request, args map[string]any) (any, error)
}

// netArg is the `net` argument most tools take. Its type comes from the net
// JSON Schema (internal/netschema): the top-level type of places, transitions
// and arcs, enough for a client to catch a net written in the wrong shape
// before the call. The whole schema is not inlined (about 3,000 tokens a
// tool); the description names its URL. Nothing is required here: some tools
// also take a composition or a cid in its place, and say so.
var netArg = netArgSchema("a pflow.xyz net (JSON-LD, the editor's format)")

func netArgSchema(description string) map[string]any {
	var schema struct {
		Properties struct {
			Places, Transitions, Arcs struct {
				Type string `json:"type"`
			}
		} `json:"properties"`
	}
	if err := json.Unmarshal(netschema.Bytes(), &schema); err != nil {
		panic("netschema: " + err.Error())
	}
	props := map[string]any{}
	for k, t := range map[string]string{
		"places":      schema.Properties.Places.Type,
		"transitions": schema.Properties.Transitions.Type,
		"arcs":        schema.Properties.Arcs.Type,
	} {
		if t == "" {
			panic("netschema: no type for " + k)
		}
		props[k] = map[string]any{"type": t}
	}
	return map[string]any{
		"type":        "object",
		"description": description + "; JSON Schema: " + netschema.URL,
		"properties":  props,
	}
}

func obj(props map[string]any, required ...string) map[string]any {
	o := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

func mcpTools() []mcpTool {
	return []mcpTool{
		{
			Name:        "pflow_check",
			Description: "Parse a net with go-pflow (the engines' reader) and report its size, colours and anything it refuses. The editor's Check net is the full strict check (what normalisation would repair, with paths).",
			InputSchema: obj(map[string]any{"net": netArg}, "net"),
			run:         mcpCheck,
		},
		{
			Name:        "pflow_cid",
			Description: "The CID a net seals to: URDNA2015 canonical N-Quads, sha256, CIDv1 base58btc. The same as /api/save, the editor and pflow-native (top-level @id ignored).",
			InputSchema: obj(map[string]any{"net": netArg}, "net"),
			run:         mcpCID,
		},
		{
			Name:        "pflow_get",
			Description: "A stored model by its CID, the stable content address to cite it by: a net, or a composition or plan exactly as stored.",
			InputSchema: obj(map[string]any{"cid": map[string]any{"type": "string"}}, "cid"),
			run:         mcpGet,
		},
		{
			Name:        "pflow_simulate",
			Description: "Integrate the mass-action ODE (go-pflow Tsit5) from the net's initial marking, with each transition's rate (default 1.0) unless rates overrides it. Returns every place's final value and a sampled trajectory. Mean-field: wrong at small token counts. A net with inhibitor/read arcs or capacities, which a continuous solver cannot test, runs instead on go-pflow's discrete SSA (mean of 20 seeded paths), the engine the page uses; engine and gates say so.",
			InputSchema: obj(map[string]any{
				"net":    netArg,
				"t_end":  map[string]any{"type": "number", "description": "end time (default 10, ≤ 10000)"},
				"rates":  map[string]any{"type": "object", "description": "{transition: rate} overrides"},
				"points": map[string]any{"type": "integer", "description": "samples returned (default 21, ≤ 200)"},
			}, "net"),
			run: mcpSimulate,
		},
		{
			Name:        "pflow_reachability",
			Description: "Explore the reachable markings (go-pflow reachability, untimed: rates play no part): state count, bounded or not, dead markings with the first, transitions that never fire, and three verdicts, each true, false or \"unknown\": deadlock_free (no reachable marking has nothing enabled, an empty one included), live (L4: from every reachable marking, every transition can still fire) and quasi_live (L1: every transition fires in some reachable marking, which a net with a deadlock can pass). witness is a firing sequence that replays to the dead marking, or into a closed region shutting transitions out, with never_fires naming them. When complete is false the search stopped at bound: no verdict is true, and only a witness makes one false. " + plainDescription,
			InputSchema: obj(map[string]any{
				"net":        netArg,
				"max_states": map[string]any{"type": "integer", "description": "budget (default 2000, ≤ 20000)"},
				"vocabulary": vocabularyArg,
			}, "net"),
			run: takesVocabulary(mcpReachability),
		},
		{
			Name:        "pflow_links",
			Description: "Where a person can see a model: the editor (with the net loaded), its SVG and its JSON-LD. Give a cid of a stored model (a composition's or plan's opens on the composition page), or a net (the editor link then carries it in the URL; a composition has no inline link, only one by cid).",
			InputSchema: obj(map[string]any{"cid": map[string]any{"type": "string"}, "net": netArg}),
			run:         mcpLinks,
		},
		{
			Name:        "pflow_save",
			Description: "Store a net on pflow.xyz and return its CID, recorded as yours. Stored nets are public and Creative Commons: CC0 1.0 unless license says CC-BY-4.0; a private or all-rights-reserved model is refused (keep it local). Record where it came from with derivedFrom (parent CIDs, each with kind fork, cross, graft or refine) and how it was made with madeWith (default \"mcp\"); the record sits beside the net and does not change its CID (https://pflow.xyz/licence.html). Needs you signed in to pflow.xyz (with GitHub or Google); the first call asks you to sign in.",
			InputSchema: obj(map[string]any{
				"net":         netArg,
				"license":     map[string]any{"type": "string", "enum": []string{"CC0-1.0", "CC-BY-4.0"}, "description": "the licence it is shared under (default CC0-1.0)"},
				"derivedFrom": map[string]any{"type": "array", "description": "the models it grew from", "items": obj(map[string]any{"cid": map[string]any{"type": "string"}, "kind": map[string]any{"type": "string", "enum": []string{"fork", "cross", "graft", "refine"}}, "note": map[string]any{"type": "string"}}, "cid", "kind")},
				"madeWith":    map[string]any{"type": "string", "description": "how it was made: \"hand\", \"mcp\" (the default) or a tool's name"},
			}, "net"),
			run: mcpSave,
		},
		{
			Name:        "pflow_lineage",
			Description: "A stored model's family tree, from the model records kept beside the nets (never in their CIDs): its parents with the kind of each edge (fork, cross, graft, refine; via parents when only the net's own sealed parents list names it), its children, forks, sibling forks and ancestors (nearest first), its licence (CC0 1.0 or CC BY 4.0, or none recorded), how it was made, the curator's verdict (keep, drop or star) and the marks pinned to its places and transitions. JSON-LD with prov:wasDerivedFrom and the pflow ontology's lineage terms (ns:forkOf, ns:graftOf, ns:refinementOf, ns:Root, ns:Cross). A signature is a claim by a key, not proof of authorship. A person can browse the same tree at https://pflow.xyz/o/<CID>/lineage.",
			InputSchema: obj(map[string]any{"cid": map[string]any{"type": "string", "description": "a stored model's CID"}}, "cid"),
			run:         mcpLineage,
		},
	}
}

// netBytes takes the net argument and returns its JSON.
func netBytes(args map[string]any) ([]byte, map[string]any, error) {
	n, ok := args["net"].(map[string]any)
	if !ok {
		return nil, nil, errors.New("net: a JSON object (the editor's format) is required")
	}
	if err := netShape(n); err != nil {
		return nil, nil, err
	}
	raw, err := json.Marshal(n)
	return raw, n, err
}

// netShape refuses a net whose places, transitions or arcs are not in the
// editor's shape. go-pflow's reader skips what it does not recognise, so the
// flat net pflow_bundle_flatten returns (places and transitions as lists, arcs
// with from/to) read as a net with no places, and every tool answered about an
// empty net instead of refusing. A part that is absent is left to the tool (a
// composition has none).
func netShape(doc map[string]any) error {
	flat := false
	for _, k := range []string{"places", "transitions"} {
		if _, ok := doc[k].([]any); ok {
			flat = true
		}
	}
	arcs, arcsOK := doc["arcs"].([]any)
	for _, a := range arcs {
		if m, ok := a.(map[string]any); ok && (m["from"] != nil || m["to"] != nil) {
			flat = true
		}
	}
	hint := ""
	if flat {
		hint = " (this looks like the flat net pflow_bundle_flatten returns, which the net tools cannot read: fire it with pflow_bundle_run)"
	}
	for _, k := range []string{"places", "transitions"} {
		if v, ok := doc[k]; ok && v != nil {
			if _, ok := v.(map[string]any); !ok {
				return fmt.Errorf("net.%s: an object keyed by %s id%s", k, strings.TrimSuffix(k, "s"), hint)
			}
		}
	}
	if v, ok := doc["arcs"]; ok && v != nil {
		if !arcsOK {
			return errors.New("net.arcs: a list of {source, target, weight}")
		}
		for i, a := range arcs {
			m, ok := a.(map[string]any)
			if !ok {
				return fmt.Errorf("net.arcs[%d]: an object {source, target, weight}", i)
			}
			if _, ok := m["source"].(string); !ok {
				return fmt.Errorf("net.arcs[%d]: source, the id of a place or transition%s", i, hint)
			}
			if _, ok := m["target"].(string); !ok {
				return fmt.Errorf("net.arcs[%d]: target, the id of a place or transition%s", i, hint)
			}
		}
	}
	return nil
}

func mcpCheck(_ *Server, _ *http.Request, args map[string]any) (any, error) {
	raw, doc, err := netBytes(args)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"ok": true}
	if err := validateJSONLD(doc); err != nil {
		out["ok"] = false
		out["jsonld"] = err.Error()
	}
	net, err := parser.FromJSON(raw)
	if err != nil {
		out["ok"] = false
		out["parse"] = err.Error()
		return out, nil
	}
	out["places"] = len(net.Places)
	out["transitions"] = len(net.Transitions)
	out["arcs"] = len(net.Arcs)
	return out, nil
}

func mcpCID(_ *Server, _ *http.Request, args map[string]any) (any, error) {
	raw, _, err := netBytes(args)
	if err != nil {
		return nil, err
	}
	// The model CID: a net's CID as ever; a composition's own, or, for a bare
	// wrapper around a net, that net's (internal/model).
	id, err := model.Identify(raw)
	if err != nil {
		return nil, fmt.Errorf("does not seal: %v", err)
	}
	out := map[string]any{"cid": id.CID}
	if id.Kind != model.KindNet || id.Reduced {
		out["kind"] = id.Kind
		out["reduced"] = id.Reduced
	}
	return out, nil
}

func mcpGet(s *Server, _ *http.Request, args map[string]any) (any, error) {
	cid, _ := args["cid"].(string)
	if cid == "" || strings.ContainsAny(cid, "/\\.") {
		return nil, errors.New("cid: a stored net's CID")
	}
	raw, err := s.storage.GetObject(cid)
	if err != nil {
		return nil, fmt.Errorf("no net %s is stored here: pflow_save stores one, and pflow_cid gives a net's CID without storing it", cid)
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("stored object is not JSON")
	}
	out := map[string]any{"cid": cid, "net": doc}
	if k := model.KindOf(raw); k != model.KindNet {
		out["kind"] = k // "net" is a net; a composition or plan is returned as stored
	}
	return out, nil
}

// ratesOf reads each transition's `rate` from the editor's format.
func ratesOf(doc map[string]any) map[string]float64 {
	out := map[string]float64{}
	ts, _ := doc["transitions"].(map[string]any)
	for id, t := range ts {
		if m, ok := t.(map[string]any); ok {
			if r, ok := m["rate"].(float64); ok && r >= 0 && !math.IsInf(r, 0) {
				out[id] = r
			}
		}
	}
	return out
}

func numArg(args map[string]any, k string, def, lo, hi float64) (float64, error) {
	v, ok := args[k]
	if !ok {
		return def, nil
	}
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || f < lo || f > hi {
		return 0, fmt.Errorf("%s: a number in [%g, %g]", k, lo, hi)
	}
	return f, nil
}

func mcpSimulate(_ *Server, _ *http.Request, args map[string]any) (any, error) {
	raw, doc, err := netBytes(args)
	if err != nil {
		return nil, err
	}
	tEnd, err := numArg(args, "t_end", 10, 1e-9, maxMCPTEnd)
	if err != nil {
		return nil, err
	}
	pts, err := numArg(args, "points", 21, 2, 200)
	if err != nil {
		return nil, err
	}
	net, err := parser.FromJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("go-pflow cannot read the net: %v", err)
	}
	rates := ratesOf(doc)
	if over, ok := args["rates"].(map[string]any); ok {
		for k, v := range over {
			f, ok := v.(float64)
			if !ok || f < 0 {
				return nil, fmt.Errorf("rates.%s: a number ≥ 0", k)
			}
			rates[k] = f
		}
	}
	n := int(pts)
	if gm := gatedModel(doc, rates); len(gm.Gating()) > 0 {
		return simulateGated(rates, tEnd, n, gm.Gating(), gm)
	}
	sol := solver.Solve(solver.NewProblem(net, net.SetState(nil), [2]float64{0, tEnd}, net.SetRates(rates)), solver.Tsit5(), solver.DefaultOptions())
	final := sol.GetFinalState()
	places := make([]string, 0, len(final))
	for p := range final {
		places = append(places, p)
	}
	sort.Strings(places)
	times := make([]float64, n)
	series := map[string][]float64{}
	for i := 0; i < n; i++ {
		times[i] = tEnd * float64(i) / float64(n-1)
	}
	for _, p := range places {
		ys := sol.GetVariable(p)
		vals := make([]float64, n)
		for i, t := range times {
			vals[i] = interpolate(sol.T, ys, t)
		}
		series[p] = vals
	}
	return map[string]any{"engine": "ode (go-pflow Tsit5)", "t_end": tEnd, "rates": rates, "final": final, "t": times, "series": series, "truncated": sol.Truncated}, nil
}

func interpolate(ts, ys []float64, t float64) float64 {
	if len(ts) == 0 || len(ys) == 0 {
		return 0
	}
	j := sort.SearchFloat64s(ts, t)
	if j <= 0 {
		return ys[0]
	}
	if j >= len(ts) {
		return ys[len(ys)-1]
	}
	t0, t1 := ts[j-1], ts[j]
	if t1 == t0 {
		return ys[j]
	}
	return ys[j-1] + (ys[j]-ys[j-1])*(t-t0)/(t1-t0)
}

func mcpReachability(_ *Server, _ *http.Request, args map[string]any) (any, error) {
	raw, _, err := netBytes(args)
	if err != nil {
		return nil, err
	}
	max, err := numArg(args, "max_states", 2000, 1, maxMCPStates)
	if err != nil {
		return nil, err
	}
	net, err := parser.FromJSON(raw)
	if err != nil {
		return nil, fmt.Errorf("go-pflow cannot read the net: %v", err)
	}
	res := reachability.NewAnalyzer(net).WithMaxStates(int(max)).Analyze()
	l := res.Liveness
	sort.Strings(res.DeadTrans) // go-pflow collects them from a map; the same call gives the same answer
	out := map[string]any{
		"states": res.StateCount, "edges": res.EdgeCount, "complete": res.IsComplete, "bounded": res.Bounded,
		"max_tokens": res.MaxTokens, "deadlocks": len(res.DeadMarkings),
		"deadlock_free": verdictValue(l.DeadlockFree), "live": verdictValue(l.Live), "quasi_live": verdictValue(l.QuasiLive),
		"witness": l.Witness, "not_live": l.NotLive, "dead_transitions": res.DeadTrans,
		"note": "untimed: rates play no part; a claim about every state holds only when complete is true",
	}
	if res.Truncated {
		out["truncated"] = res.TruncateMsg
		out["bound"] = map[string]any{"max_states": res.ExplorationStats.StatesLimit, "max_tokens": res.ExplorationStats.TokensLimit}
	}
	if !res.IsComplete {
		// go-pflow reports bounded over the states it saw; a search that stopped
		// at its budget has not seen them all, so say so instead.
		out["bounded"] = "unknown: the search stopped at max_states"
		out["state_budget_note"] = stateBudgetNote(int(max))
	}
	if len(res.DeadMarkings) > 0 {
		out["first_deadlock"] = res.DeadMarkings[0].Marking
	}
	return out, nil
}

// verdictValue is a verdict as a caller reads it: a JSON boolean, or "unknown".
func verdictValue(v reachability.Verdict) any {
	switch v {
	case reachability.VerdictTrue:
		return true
	case reachability.VerdictFalse:
		return false
	}
	return "unknown"
}

func mcpLinks(s *Server, r *http.Request, args map[string]any) (any, error) {
	base := s.getRequestScheme(r) + "://" + r.Host
	if cid, _ := args["cid"].(string); cid != "" {
		return map[string]any{"editor": base + "/?cid=" + url.QueryEscape(cid), "svg": base + "/img/" + cid + ".svg", "jsonld": base + "/o/" + cid}, nil
	}
	if args["net"] == nil {
		return nil, errors.New("give a cid or a net")
	}
	raw, _, err := netBytes(args)
	if err != nil {
		return nil, err
	}
	// The editor reads only nets, so a ?data= link to anything else opens empty.
	if k := model.KindOf(raw); k != model.KindNet {
		return nil, fmt.Errorf("a %s has no inline link: the editor reads only nets, and the composition page opens one by the cid it is stored under", k)
	}
	// The editor reads ?data= as URI-encoded JSON (petri-view.js permalinks).
	return map[string]any{"editor": base + "/?data=" + url.QueryEscape(url.QueryEscape(string(raw)))}, nil
}

func mcpSave(s *Server, r *http.Request, args map[string]any) (any, error) {
	// REVIEW: /api/save stores anonymously when no token is sent; over MCP a
	// sign-in is required, because an agent can loop where a person clicks.
	// With OAuth on, mcpAuthGate has already resolved the identity (or answered
	// 401); otherwise the bearer token is taken as a GitHub token.
	id := mcpIdentityOf(r)
	if id == nil {
		var err error
		id, err = s.mcpIdentityFor(r)
		switch {
		case errors.Is(err, errNoToken):
			return nil, errors.New("saving needs you signed in to pflow.xyz: connect with OAuth, or send Authorization: Bearer <GitHub token>")
		case errors.Is(err, errAuthUnavailable):
			return nil, err
		case err != nil:
			return nil, errors.New("that sign-in was not accepted (GitHub rejected the token, or it expired)")
		}
	}
	raw, doc, err := netBytes(args)
	if err != nil {
		return nil, err
	}
	if err := validateJSONLD(doc); err != nil {
		return nil, fmt.Errorf("invalid JSON-LD: %v", err)
	}
	if k := model.KindOf(raw); k != model.KindNet {
		return nil, fmt.Errorf("pflow_save stores nets; a %s is saved with POST /api/save, which checks that its parts are stored", k)
	}
	cid, canonical, err := seal.SealJSONLD(raw)
	if err != nil {
		return nil, fmt.Errorf("does not seal: %v", err)
	}
	recDoc := map[string]any{"madeWith": "mcp"}
	for _, k := range []string{"license", "derivedFrom", "madeWith"} {
		if v, ok := args[k]; ok {
			recDoc[k] = v
		}
	}
	rec, err := recordForSave(recDoc, cid)
	if err != nil {
		return nil, err
	}
	if id.Provider == "github" {
		err = s.storage.SaveObjectWithAuthor(cid, raw, canonical, id.Name, id.ID)
	} else {
		var stamped []byte
		if stamped, err = mcpOAuthAuthorDoc(doc, id); err == nil {
			err = s.storage.SaveObject(cid, stamped, canonical)
		}
	}
	if err != nil {
		return nil, errors.New("could not store it")
	}
	s.lineageIx().invalidate()
	out := map[string]any{"cid": cid, "signed_in_with": id.Provider}
	if id.Name != "" {
		out["author"] = id.Name
	}
	if saved, err := s.saveRecordFor(cid, rec); err == nil && saved != nil {
		out["license"] = saved.License
		out["lineage"] = schemeHost(r) + "/o/" + cid + "/lineage"
	}
	return out, nil
}

func mcpLineage(s *Server, r *http.Request, args map[string]any) (any, error) {
	cid, _ := args["cid"].(string)
	if !record.IsCID(cid) {
		return nil, errors.New("cid: a stored model's CID")
	}
	tree, err := s.lineageTree(cid, schemeHost(r))
	if err != nil {
		return nil, fmt.Errorf("no model %s is stored here, so it has no lineage: pflow_save stores a net with its record", cid)
	}
	return tree, nil
}

// ---- JSON-RPC ----

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html") {
		// Someone opened the connector URL in a browser: show the docs.
		http.Redirect(w, r, "/mcp.html", http.StatusFound)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "this MCP endpoint is stateless: POST JSON-RPC, no event stream", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMCPBody))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32600, "request too large"}})
		return
	}
	r, ok := s.mcpAuthGate(w, r, body)
	if !ok {
		return
	}
	trimmed := strings.TrimSpace(string(body))
	if strings.HasPrefix(trimmed, "[") {
		var batch []rpcRequest
		if err := json.Unmarshal(body, &batch); err != nil {
			writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
			return
		}
		var out []rpcResponse
		for _, req := range batch {
			if resp, ok := s.mcpDispatch(r, req); ok {
				out = append(out, resp)
			}
		}
		if len(out) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
		return
	}
	resp, ok := s.mcpDispatch(r, req)
	if !ok {
		w.WriteHeader(http.StatusAccepted) // a notification
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// mcpDispatch answers one request; ok is false for a notification (no id).
func (s *Server) mcpDispatch(r *http.Request, req rpcRequest) (rpcResponse, bool) {
	if len(req.ID) == 0 || string(req.ID) == "null" {
		return rpcResponse{}, false
	}
	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(req.Params, &p)
		resp.Result = map[string]any{
			"protocolVersion": negotiateProtocolVersion(p.ProtocolVersion),
			"capabilities": map[string]any{
				"tools":     map[string]any{},
				"resources": map[string]any{},
				"prompts":   map[string]any{},
				// The MCP Apps spec asks only the client to declare this; hosts have been
				// reported not to mount a server's UI unless the server declares it too.
				"extensions": map[string]any{mcpUIExtension: map[string]any{"mimeTypes": []string{mcpAppMIMEType}}},
			},
			"serverInfo": map[string]any{"name": "pflow.xyz", "version": "workbench-1"},
			// The loop and where to start come from public/status.json (status.go).
			"instructions": mcpInstructions(),
		}
	case "ping":
		resp.Result = map[string]any{}
	case "prompts/list":
		resp.Result = map[string]any{"prompts": []any{learnPrompt}}
	case "prompts/get":
		var p struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = &rpcError{-32602, "params: {name}"}
			break
		}
		result, rerr := mcpPrompt(p.Name)
		if rerr != nil {
			resp.Error = rerr
			break
		}
		resp.Result = result
	case "resources/list":
		resp.Result = map[string]any{"resources": []map[string]any{canvasResource()}}
	case "resources/templates/list":
		resp.Result = map[string]any{"resourceTemplates": []any{}}
	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = &rpcError{-32602, "params: {uri}"}
			break
		}
		result, rerr := mcpReadResource(p.URI)
		if rerr != nil {
			resp.Error = rerr
			break
		}
		resp.Result = result
	case "tools/list":
		tools := listedMCPTools(s, r)
		list := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			list = append(list, toolDescriptor(t))
		}
		resp.Result = map[string]any{"tools": list}
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = &rpcError{-32602, "params: {name, arguments}"}
			break
		}
		var tool *mcpTool
		for _, t := range allMCPTools() {
			if t.Name == p.Name || mcpAliases[p.Name] == t.Name {
				t := t
				tool = &t
			}
		}
		if tool == nil {
			resp.Error = &rpcError{-32602, fmt.Sprintf("unknown tool %q; tools/list gives the tools this server has", p.Name)}
			break
		}
		if p.Arguments == nil {
			p.Arguments = map[string]any{}
		}
		out, err := callMCPTool(s, r, tool, p.Arguments)
		if err != nil {
			resp.Result = map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": err.Error()}}}
			break
		}
		prov := mcpProvenance(tool.Name, p.Arguments)
		out = withPlainWords(tool.Name, p.Arguments, out)
		out = withGlossary(tool.Name, p.Arguments, out)
		if page, ok := out.(artifactResult); ok {
			resp.Result = map[string]any(artifactWithProvenance(page, prov)) // already an MCP result; its own size bound
			break
		}
		resp.Result = mcpResultWith(out, prov)
	default:
		resp.Error = &rpcError{-32601, fmt.Sprintf("method %q not found", req.Method)}
	}
	return resp, true
}
