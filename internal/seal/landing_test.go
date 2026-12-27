package seal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// The landing page's example nets (examples/landing, public/examples.json) are
// stored under the CID in their @id. Sealing one as served gives another CID,
// which looks like a wrong record and is not: what was sealed is not quite what
// /o/<cid> serves. The server adds `author` when it serves a net, and until
// 2764bb0 (2026-06-12) the sealer hashed the top-level @id too. This seals each
// net the way it was sealed when it was stored, and gets its recorded CID, so
// neither the nets nor the CIDs have moved. (producer-consumer moved once, on
// purpose, on 2026-12-26: its weight-0 arc was deleted.)
func TestLandingExamplesSealToTheirRecordedCIDs(t *testing.T) {
	dir := filepath.Join("..", "..", "examples", "landing")
	cases := map[string]struct {
		author bool // the sealed document carried `author` (it was saved again from a served copy)
		withID bool // sealed before 2764bb0 with an @id in it
	}{
		"coffee-shop.jsonld":       {author: true, withID: true},
		"enzyme-kinetics.jsonld":   {},
		"predator-prey.jsonld":     {},
		"producer-consumer.jsonld": {},
		"tic-tac-toe.jsonld":       {},
		"usdc-bridge.jsonld":       {withID: true},
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.jsonld"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(cases) {
		t.Errorf("%d nets in %s, want the %d listed here", len(files), dir, len(cases))
	}
	for _, path := range files {
		name := filepath.Base(path)
		how, ok := cases[name]
		if !ok {
			t.Errorf("%s: not listed here; say how it was sealed", name)
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var net map[string]any
		if err := json.Unmarshal(raw, &net); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		recorded := net["@id"]
		if !how.author {
			delete(net, "author")
		}
		var doc any = net
		if how.withID {
			// The sealer strips @id at the top level only, so a net inside a
			// @graph keeps its own, and seals as it did before 2764bb0.
			doc = map[string]any{"@context": net["@context"], "@graph": []any{net}}
		}
		raw, err = json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		got, _, err := SealJSONLDV1(raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != recorded {
			t.Errorf("%s seals to %s, recorded %v", name, got, recorded)
		}
	}
}
