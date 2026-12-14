package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/pflow-xyz/go-pflow/composite"
	"github.com/pflow-xyz/pflow-xyz/internal/seal"
	"github.com/pflow-xyz/pflow-xyz/internal/static"
)

// The catalog (catalog.go, docs/roadmap-rubric.md item 1.2): the committed
// files are what the builder makes, every net seals to the CID listed for it,
// every part has a net, and a catalog CID reads like a stored net.

const catalogPublic = "../../public"

// teachingNets are the teaching nets as committed: they are sources.
func teachingNets(t *testing.T) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	files, err := filepath.Glob(filepath.Join(catalogPublic, catalogDir, "nets", "teach-*.jsonld"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no teaching nets under public/%s/nets: %v", catalogDir, err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(f)] = raw
	}
	return out
}

func readCatalog(t *testing.T) catalogFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(catalogPublic, catalogIndex))
	if err != nil {
		t.Fatalf("%v (run `make catalog`)", err)
	}
	var c catalogFile
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

// PFLOW_UPDATE_CATALOG=1 (make catalog) rewrites the generated files instead
// of comparing them.
func TestCatalogIsCurrent(t *testing.T) {
	files, err := buildCatalog(teachingNets(t))
	if err != nil {
		t.Fatal(err)
	}
	update := os.Getenv("PFLOW_UPDATE_CATALOG") == "1"
	for name, want := range files {
		path := filepath.Join(catalogPublic, name)
		got, err := os.ReadFile(path)
		if err == nil && bytes.Equal(got, want) {
			continue
		}
		if update {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, want, 0o644); err != nil {
				t.Fatal(err)
			}
			t.Logf("wrote public/%s", name)
			continue
		}
		t.Errorf("public/%s is not what the builder makes (run `make catalog`): %v", name, err)
	}
	// Nothing under the catalog that the builder did not make.
	onDisk, _ := filepath.Glob(filepath.Join(catalogPublic, catalogDir, "nets", "*"))
	for _, f := range onDisk {
		name := filepath.ToSlash(strings.TrimPrefix(f, catalogPublic+string(filepath.Separator)))
		if _, ok := files[name]; !ok {
			t.Errorf("public/%s is not in the catalog: a part that is gone, or a teaching net not named teach-*.jsonld", name)
		}
	}
	// Bazel serves what public/files.bzl lists.
	listed := readRepoFile(t, "public/files.bzl")
	for name := range files {
		if !strings.Contains(listed, `"`+name+`"`) {
			t.Errorf("public/files.bzl does not list %q", name)
		}
	}
}

func TestCatalogNetsSealToTheirCIDs(t *testing.T) {
	c := readCatalog(t)
	if c.SealVersion != seal.SealVersion {
		t.Errorf("the catalog was sealed under contract %d, this build seals under %d: run `make catalog`", c.SealVersion, seal.SealVersion)
	}
	if c.GoPflow != goPflowPinned {
		t.Errorf("the catalog names go-pflow %s, go.mod pins %s: run `make catalog`", c.GoPflow, goPflowPinned)
	}
	// every part of pflow_bundle_parts has a net, in the tool's order
	var parts []string
	for _, p := range c.Parts {
		id, _ := p.Part["part"].(string)
		parts = append(parts, id)
		if p.Part["available"] != true {
			t.Errorf("part %s is not available", id)
		}
	}
	if want := composite.PartIDs(); strings.Join(parts, ",") != strings.Join(want, ",") {
		t.Errorf("the catalog's parts are %v, pflow_bundle_parts has %v", parts, want)
	}
	if len(c.Teaching) < 3 {
		t.Errorf("%d teaching nets, want the three of path A (vending machine, coffee recipe, two philosophers)", len(c.Teaching))
	}
	seen := map[string]bool{}
	s := &Server{}
	for _, n := range c.nets() {
		raw, err := os.ReadFile(filepath.Join(catalogPublic, n.File))
		if err != nil {
			t.Errorf("%v", err)
			continue
		}
		// the server's own pflow_cid, which is what a stranger would call
		var net map[string]any
		if err := json.Unmarshal(raw, &net); err != nil {
			t.Errorf("%s: %v", n.File, err)
			continue
		}
		args, _ := json.Marshal(map[string]any{"net": net})
		_, out := mcpCall(t, s, toolCall("pflow_cid", string(args)))
		if got := structured(t, out)["cid"]; got != n.CID {
			t.Errorf("%s seals to %v, the catalog says %s", n.File, got, n.CID)
		}
		if seen[n.CID] {
			t.Errorf("%s: two catalog nets share the CID %s", n.File, n.CID)
		}
		seen[n.CID] = true
		// and it is a net the tools read: it checks, and it has what the index counts
		_, out = mcpCall(t, s, toolCall("pflow_check", string(args)))
		checked := structured(t, out)
		if checked["ok"] != true || int(checked["places"].(float64)) != n.Places || int(checked["transitions"].(float64)) != n.Transitions {
			t.Errorf("%s: pflow_check says ok=%v places=%v transitions=%v, the catalog says %d and %d", n.File, checked["ok"], checked["places"], checked["transitions"], n.Places, n.Transitions)
		}
		if name, _ := net["name"].(string); name == "" || name == "composition" {
			t.Errorf("%s: a catalog net is named for what it is, not %q", n.File, name)
		}
	}
}

// A catalog CID reads like a stored net: nothing was saved to this store.
func TestCatalogNetsReadByCID(t *testing.T) {
	s := &Server{storage: NewFSStorage(filepath.Join(t.TempDir(), "store"))}
	c := readCatalog(t)
	for _, n := range c.nets() {
		_, out := mcpCall(t, s, toolCall("pflow_get", `{"cid":"`+n.CID+`"}`))
		got := structured(t, out)
		raw, _ := os.ReadFile(filepath.Join(catalogPublic, n.File))
		var want map[string]any
		json.Unmarshal(raw, &want)
		net, _ := got["net"].(map[string]any)
		if net == nil || net["name"] != want["name"] {
			t.Errorf("pflow_get %s (%s): %v", n.CID, n.File, keysOf(got))
		}
	}
	// a CID that is in neither is still refused, with its next step
	_, out := mcpCall(t, s, toolCall("pflow_get", `{"cid":"zNotInTheCatalog"}`))
	if res := out["result"].(map[string]any); res["isError"] != true {
		t.Errorf("an unknown CID should be refused: %v", res)
	}
	// a catalog net is not listed as stored
	if cids, err := s.storage.ListCIDs(); err != nil || len(cids) != 0 {
		t.Errorf("the store lists %v (%v): a catalog net is not a stored object", cids, err)
	}
}

// The teaching nets teach what their lessons say (ONBOARDING-DESIGN 6.8). The
// engine answers; nothing here is a judgment.
func TestCatalogTeachingNetsTeachTheirFact(t *testing.T) {
	nets := teachingNets(t)
	arg := func(name string) string {
		raw, ok := nets["teach-"+name+".jsonld"]
		if !ok {
			var have []string
			for k := range nets {
				have = append(have, k)
			}
			sort.Strings(have)
			t.Fatalf("no teaching net %s; have %v", name, have)
		}
		return string(raw)
	}
	// tokens: after insert_coin fires once, credit holds one token.
	fired := call(t, "pflow_fire", `{"net":`+arg("vending-machine")+`,"sequence":["insert_coin"]}`)
	if got := markingOf(t, fired)["credit"]; got != float64(1) {
		t.Errorf("vending machine: after insert_coin, credit holds %v, want 1: %v", got, fired)
	}
	// weights: one bean is not enough for a recipe that takes two.
	info := call(t, "pflow_info", `{"net":`+arg("coffee-recipe")+`}`)
	enabled, _ := json.Marshal(info["enabled"])
	if strings.Contains(string(enabled), `"brew"`) || !strings.Contains(string(enabled), `"open_bag"`) {
		t.Errorf("coffee recipe: with one bean brew is not enabled and open_bag is: %s", enabled)
	}
	brewed := call(t, "pflow_fire", `{"net":`+arg("coffee-recipe")+`,"sequence":["open_bag","brew","brew"]}`)
	if got := markingOf(t, brewed)["cups"]; got != float64(2) {
		t.Errorf("coffee recipe: after open_bag, brew, brew there are %v cups, want 2: %v", got, brewed)
	}
	// stuck: both take their left fork and nobody can move.
	reach := call(t, "pflow_reachability", `{"net":`+arg("two-philosophers")+`}`)
	if reach["deadlock_free"] != false || reach["complete"] != true {
		t.Errorf("two philosophers: the engine should find the deadlock: deadlock_free=%v complete=%v", reach["deadlock_free"], reach["complete"])
	}
	stuck := call(t, "pflow_fire", `{"net":`+arg("two-philosophers")+`,"sequence":["a_takes_left","b_takes_left"]}`)
	after := call(t, "pflow_info", mustArgs(t, map[string]any{"net": netWithMarking(t, arg("two-philosophers"), markingOf(t, stuck))}))
	if left, _ := json.Marshal(after["enabled"]); string(left) != "[]" && string(left) != "null" {
		t.Errorf("two philosophers: after both take left, %s can still fire", left)
	}
}

// markingOf reads the marking a pflow_fire answer ends in.
func markingOf(t *testing.T, fired map[string]any) map[string]any {
	t.Helper()
	for _, k := range []string{"marking", "final", "final_marking"} {
		if m, ok := fired[k].(map[string]any); ok {
			return m
		}
	}
	t.Fatalf("no marking in a pflow_fire answer: %v", keysOf(fired))
	return nil
}

// netWithMarking is the net with its places' initial tokens set to a marking.
func netWithMarking(t *testing.T, netJSON string, marking map[string]any) map[string]any {
	t.Helper()
	var net map[string]any
	if err := json.Unmarshal([]byte(netJSON), &net); err != nil {
		t.Fatal(err)
	}
	for id, p := range net["places"].(map[string]any) {
		p.(map[string]any)["initial"] = []any{marking[id]}
	}
	return net
}

func mustArgs(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The catalog is served as files, so the ontology's extractor, a crawler and
// a person can read what the connector reads.
func TestCatalogIsServed(t *testing.T) {
	publicFS, err := static.Public()
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{publicFS: publicFS, storage: NewFSStorage(filepath.Join(t.TempDir(), "store"))}
	c := readCatalog(t)
	paths := []string{"/" + catalogIndex}
	for _, n := range c.nets() {
		paths = append(paths, "/"+n.File)
	}
	for _, p := range paths {
		rec := serve(t, s, httptest.NewRequest("GET", p, nil))
		want, _ := os.ReadFile(filepath.Join(catalogPublic, p))
		if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), want) {
			t.Errorf("GET %s: %d, %d bytes (the file has %d)", p, rec.Code, rec.Body.Len(), len(want))
		}
	}
	// and a catalog net opens by its CID like a stored one
	rec := serve(t, s, httptest.NewRequest("GET", "/o/"+c.Teaching[0].Net.CID, nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), c.Teaching[0].Title) {
		t.Errorf("GET /o/%s: %d %.120s", c.Teaching[0].Net.CID, rec.Code, rec.Body)
	}
}
