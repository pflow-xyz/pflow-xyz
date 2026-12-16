package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The nets in testdata/rewrite are go-pflow's rewrite/testdata/nets, and these
// CIDs are its rewrite/testdata/golden.json: the CID this server seals the
// rewritten net to (internal/seal, the general JSON-LD processor) must be the
// one go-pflow's own sealer and pflow-rs's pflow-rewrite give.
var rewriteGoldenCIDs = map[string]string{
	"priority_mutex_invariant": "z4EBG9j9DhfLoc9nwNgy6VVaJG6HELKRJ3ALdGfwRr33fj7aP1A",
	"priority_queue_capacity":  "z4EBG9j4Pv4pjfvCWbhA4gzGmexAbojjAWTNk1srg5h6wkt7kZL",
	"inhibitor_weight_two":     "z4EBG9j7NvVenh1jYygxHULNjzVts6Y9TEKBQD7Up4FdXS8iW9t",
	"read_merge":               "z4EBG9j5ykUXC5MCRdkkvt72PRbDGQhPGTexrBGg3hfA7jdgkSb",
	"tictactoe":                "z4EBG9j7wm6XN2gFTx5HDRmfDhJsjPbsT3PNum6bmVAmhr3guAx",
}

func rewriteNet(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "rewrite", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestMCPRewriteMatchesGoPflowAndPflowRs(t *testing.T) {
	s := &Server{}
	for name, want := range rewriteGoldenCIDs {
		_, out := mcpCall(t, s, toolCall("pflow_rewrite", `{"net":`+rewriteNet(t, name)+`,"max_states":20000}`))
		r := structured(t, out)
		if r["ok"] != true || r["cid"] != want {
			t.Errorf("%s: ok %v, cid %v; want %s", name, r["ok"], r["cid"], want)
			continue
		}
		check := r["check"].(map[string]any)
		if check["verdict"] != "bisimilar" {
			t.Errorf("%s: check %v", name, check)
		}
		// the rewritten net has ordinary arcs only, and the CID tool agrees
		net := r["net"].(map[string]any)
		for _, a := range net["arcs"].([]any) {
			if a.(map[string]any)["inhibitTransition"] == true {
				t.Errorf("%s: an arc with inhibitTransition is left: %v", name, a)
			}
		}
		_, cidOut := mcpCall(t, s, toolCall("pflow_cid", `{"net":`+mustJSON(t, net)+`}`))
		if got := structured(t, cidOut)["cid"]; got != want {
			t.Errorf("%s: pflow_cid of the returned net is %v; want %s", name, got, want)
		}
		if name == "tictactoe" && (check["original_states"] != float64(7144) || check["rewritten_states"] != float64(7144)) {
			t.Errorf("tic-tac-toe: %v and %v states; want 7144 on both sides", check["original_states"], check["rewritten_states"])
		}
	}
}

func TestMCPRewriteRefusesAnUnboundedInhibitor(t *testing.T) {
	s := &Server{}
	_, out := mcpCall(t, s, toolCall("pflow_rewrite", `{"net":`+rewriteNet(t, "unbounded_inhibitor")+`}`))
	r := structured(t, out)
	if r["ok"] != false || r["unbounded_place"] != "q" {
		t.Fatalf("answer: %v", r)
	}
	if e, _ := r["error"].(string); !strings.Contains(e, `"q"`) {
		t.Errorf("the refusal should name the place: %q", e)
	}
	if _, has := r["net"]; has {
		t.Error("a refused rewrite returned a net")
	}
}

func TestMCPRewriteInconclusiveAtTheBudget(t *testing.T) {
	s := &Server{}
	_, out := mcpCall(t, s, toolCall("pflow_rewrite", `{"net":`+rewriteNet(t, "tictactoe")+`,"max_states":100}`))
	r := structured(t, out)
	if v := r["check"].(map[string]any)["verdict"]; v != "inconclusive" {
		t.Errorf("verdict %v at 100 states; want inconclusive", v)
	}
}

func TestMCPRewriteLeavesAnOrdinaryNetAlone(t *testing.T) {
	s := &Server{}
	_, out := mcpCall(t, s, toolCall("pflow_rewrite", `{"net":`+refusalTestNet+`}`))
	r := structured(t, out)
	if r["cid"] != r["original_cid"] || r["report"].(map[string]any)["changed"] != false {
		t.Errorf("an ordinary net changed: %v", r)
	}
}
