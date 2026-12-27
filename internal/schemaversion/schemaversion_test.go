package schemaversion

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"testing"

	"github.com/piprate/json-gold/ld"

	"github.com/pflow-xyz/pflow-xyz/internal/seal"
)

func readPublic(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "public", name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// The golden. Every version's bytes are the ones versions.json pins, and each
// names its own number and sealing contract. A frozen version's pin never
// changes: if this fails for one, restore the file, do not re-pin it.
//
// PFLOW_SCHEMA_VERSION=draft (make schema-version) rewrites the draft from
// public/schema first; PFLOW_SCHEMA_VERSION=freeze also freezes it.
func TestVersionsKeepTheirBytes(t *testing.T) {
	vs := All()
	if mode := os.Getenv("PFLOW_SCHEMA_VERSION"); mode != "" {
		if mode != "draft" && mode != "freeze" {
			t.Fatalf("PFLOW_SCHEMA_VERSION=%q, want draft or freeze", mode)
		}
		next, doc, err := Refresh(vs, readPublic(t, "schema"), seal.SealVersion, mode == "freeze")
		if err != nil {
			t.Fatal(err)
		}
		index, err := json.MarshalIndent(next, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		last := next[len(next)-1]
		if err := os.WriteFile(last.File(), doc, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("versions.json", append(index, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s: seal version %d, sha256 %s, frozen %v", last.File(), last.Seal, last.SHA256, last.Frozen)
		return
	}
	if len(vs) == 0 {
		t.Fatal("no versions")
	}
	for i, v := range vs {
		if v.Number != i+1 {
			t.Errorf("entry %d of versions.json is version %d; numbers run 1, 2, 3", i, v.Number)
		}
		if !v.Frozen && i != len(vs)-1 {
			t.Errorf("version %d is a draft with a later version after it", v.Number)
		}
		doc, err := v.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		if got := Sum(doc); got != v.SHA256 {
			t.Errorf("%s has sha256 %s, versions.json pins %s", v.File(), got, v.SHA256)
		}
		var says struct {
			SchemaVersion int `json:"schemaVersion"`
			SealVersion   int `json:"sealVersion"`
		}
		if err := json.Unmarshal(doc, &says); err != nil {
			t.Fatal(err)
		}
		if says.SchemaVersion != v.Number || says.SealVersion != v.Seal {
			t.Errorf("%s says version %d, seal version %d; versions.json says %d and %d",
				v.File(), says.SchemaVersion, says.SealVersion, v.Number, v.Seal)
		}
	}
}

// /schema is the latest version: public/schema plus the two version lines is
// the last version, byte for byte, under the sealing contract both sealers run.
func TestPublishedContextIsTheLatestVersion(t *testing.T) {
	vs := All()
	last := vs[len(vs)-1]
	want, err := Derive(readPublic(t, "schema"), last.Number, seal.SealVersion)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := last.Bytes(); string(got) != string(want) {
		if last.Frozen {
			t.Errorf("public/schema or the sealing contract moved on from version %d, which is frozen: run `make schema-version` to start version %d", last.Number, last.Number+1)
		} else {
			t.Errorf("the draft %s is behind public/schema or the sealing contract: run `make schema-version`", last.File())
		}
	}
	m := regexp.MustCompile(`export const SEAL_VERSION = (\d+);`).FindSubmatch(readPublic(t, "seal-cid.mjs"))
	if m == nil {
		t.Fatal("public/seal-cid.mjs has no SEAL_VERSION")
	}
	if js, _ := strconv.Atoi(string(m[1])); js != last.Seal {
		t.Errorf("the browser seals under contract %d, version %d names %d", js, last.Number, last.Seal)
	}
}

// Reading a net with the latest version gives what reading it with /schema
// gives: the version lines change nothing for a JSON-LD processor.
func TestVersionReadsAsThePublishedContext(t *testing.T) {
	last := all[len(all)-1]
	doc, err := last.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	nets, err := filepath.Glob(filepath.Join("..", "..", "public", "catalog", "nets", "*.jsonld"))
	if err != nil || len(nets) == 0 {
		t.Fatalf("no catalog nets: %v", err)
	}
	expand := func(context, net []byte) any {
		var c, n any
		if err := json.Unmarshal(context, &c); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(net, &n); err != nil {
			t.Fatal(err)
		}
		loader := ld.NewCachingDocumentLoader(ld.NewDefaultDocumentLoader(nil))
		loader.AddDocument("https://pflow.xyz/schema", c)
		opts := ld.NewJsonLdOptions("")
		opts.DocumentLoader = loader
		out, err := ld.NewJsonLdProcessor().Expand(n, opts)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	published := readPublic(t, "schema")
	for _, path := range nets {
		net, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(expand(doc, net), expand(published, net)) {
			t.Errorf("%s reads differently under %s and /schema", filepath.Base(path), last.File())
		}
	}
}

// Refresh follows the context while a version is a draft, and leaves a frozen
// one alone.
func TestRefreshNeverRewritesAFrozenVersion(t *testing.T) {
	one, two := []byte("{\n  \"@context\": {}\n}\n"), []byte("{\n  \"@context\": {\"a\": \"b\"}\n}\n")

	draft, _, err := Refresh(nil, one, 2, false)
	if err != nil || len(draft) != 1 || draft[0].Frozen {
		t.Fatalf("first draft: %+v, %v", draft, err)
	}
	moved, _, _ := Refresh(draft, two, 2, false)
	if len(moved) != 1 || moved[0].SHA256 == draft[0].SHA256 {
		t.Errorf("a draft did not follow the context: %+v", moved)
	}
	frozen, _, _ := Refresh(moved, two, 2, true)
	if len(frozen) != 1 || !frozen[0].Frozen {
		t.Fatalf("not frozen: %+v", frozen)
	}
	if same, _, _ := Refresh(frozen, two, 2, false); !reflect.DeepEqual(same, frozen) {
		t.Errorf("refreshing an unchanged frozen version changed it: %+v", same)
	}
	for name, next := range map[string]struct {
		context []byte
		seal    int
	}{"a new context": {one, 2}, "a new sealing contract": {two, 3}} {
		got, _, _ := Refresh(frozen, next.context, next.seal, false)
		if len(got) != 2 || got[0] != frozen[0] || got[1].Number != 2 || got[1].Frozen || got[1].Seal != next.seal {
			t.Errorf("%s after a freeze: %+v, want version 1 as it was and a draft 2", name, got)
		}
	}
}
