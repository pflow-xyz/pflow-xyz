package leancert

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/pflow-xyz/go-pflow/verify"
)

// TestGoldenSupplyChecksInLean: the Lean file for a token net's supply law
// passes the kernel (check C1 of docs/personas.md). The net is the USDC bridge
// the landing opens; the law is that its places always hold the whole supply.
// CI runs it with the golden files (.github/workflows/lean.yml).
func TestGoldenSupplyChecksInLean(t *testing.T) {
	ch := CheckerFromEnv()
	if ch.Dir == "" {
		t.Skip("PFLOW_LEAN_DIR unset: no pflow-lean to check against")
	}
	ch.Timeout = 3 * time.Minute
	raw, err := os.ReadFile("../../examples/landing/usdc-bridge.jsonld")
	if err != nil {
		t.Fatal(err)
	}
	var net map[string]any
	if err := json.Unmarshal(raw, &net); err != nil {
		t.Fatal(err)
	}
	var places []string
	for id := range net["places"].(map[string]any) {
		places = append(places, id)
	}
	sort.Strings(places)
	res, err := Generate(net, []verify.Property{{Kind: "invariant", Expr: strings.Join(places, " + ") + " == 4000000"}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Properties) != 1 || !strings.Contains(res.LeanSource, "theorem") {
		t.Fatalf("no theorem for the supply law: %+v", res.Properties)
	}
	if out := ch.Check(context.Background(), res.LeanSource); out.Checked != CheckPass {
		t.Fatalf("%s\n%s", out.Checked, out.Output)
	}
}
