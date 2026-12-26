package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/pflow-xyz/pflow-xyz/internal/leancert"
)

func leanCase(t *testing.T, name string) (map[string]any, []any) {
	t.Helper()
	raw, err := os.ReadFile("../../internal/leancert/testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cs []struct {
		Name       string         `json:"name"`
		Net        map[string]any `json:"net"`
		Properties []any          `json:"properties"`
	}
	if err := json.Unmarshal(raw, &cs); err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		if c.Name == name {
			return c.Net, c.Properties
		}
	}
	t.Fatalf("no case %s", name)
	return nil, nil
}

func TestMCPLean(t *testing.T) {
	net, props := leanCase(t, "mutex-nolock")
	out, err := mcpLean(nil, httptest.NewRequest("POST", "/mcp", nil), map[string]any{"net": net, "properties": props, "check": false})
	if err != nil {
		t.Fatal(err)
	}
	m := out.(map[string]any)
	if m["checked"] != leancert.CheckSkipped || m["lean_source"] == "" {
		t.Fatalf("checked=%v, source empty=%v", m["checked"], m["lean_source"] == "")
	}
	ps := m["properties"].([]leancert.PropResult)
	if ps[0].Status != leancert.Unchecked || ps[0].IfPasses != leancert.Refuted || ps[0].Certificate != leancert.CertWitness || len(ps[0].Trace) != 2 {
		t.Fatalf("mutual exclusion without a lock: %+v", ps[0])
	}
}

func TestMCPLeanMathlib(t *testing.T) {
	net, props := leanCase(t, "mutex")
	for _, mathlib := range []bool{false, true} {
		out, err := mcpLean(nil, httptest.NewRequest("POST", "/mcp", nil), map[string]any{"net": net, "properties": props, "check": false, "mathlib": mathlib})
		if err != nil {
			t.Fatal(err)
		}
		m := out.(map[string]any)
		src := m["lean_source"].(string)
		want, wantImport := leancert.RequiresCore, "import PflowLean.Core\n"
		if mathlib {
			want, wantImport = leancert.RequiresVerify, "import PflowLeanVerify\n"
		}
		if m["requires"] != want || !strings.Contains(src, wantImport) {
			t.Errorf("mathlib=%v: requires %v, imports %q missing", mathlib, m["requires"], wantImport)
		}
	}
}

func TestMCPLeanRefusesGuards(t *testing.T) {
	net := map[string]any{
		"places":      map[string]any{"a": map[string]any{"initial": []any{1.0}}},
		"transitions": map[string]any{"t": map[string]any{"guard": "a > 0"}},
		"arcs":        []any{map[string]any{"source": "a", "target": "t", "weight": []any{1.0}}},
	}
	out, err := mcpLean(nil, httptest.NewRequest("POST", "/mcp", nil), map[string]any{"net": net, "properties": []any{map[string]any{"kind": "bounded"}}})
	if err != nil {
		t.Fatal(err)
	}
	if m := out.(map[string]any); m["ok"] != false || m["unrepresentable"] == nil {
		t.Fatalf("a guard was not refused: %v", m)
	}
}

func TestMCPLeanArgs(t *testing.T) {
	net, _ := leanCase(t, "mutex")
	for _, args := range []map[string]any{
		{"net": net},
		{"net": net, "properties": []any{}},
		{"net": net, "properties": []any{map[string]any{"kind": "bounded"}}, "check": "yes"},
		{"net": net, "properties": []any{map[string]any{"kind": "bounded"}}, "mathlib": 1},
	} {
		if _, err := mcpLean(nil, httptest.NewRequest("POST", "/mcp", nil), args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}
