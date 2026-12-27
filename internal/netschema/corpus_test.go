package netschema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func compile(t *testing.T) *jsonschema.Schema {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(Bytes()))
	if err != nil {
		t.Fatalf("schema is not JSON: %v", err)
	}
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	if err := c.AddResource(URL, doc); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile(URL)
	if err != nil {
		t.Fatalf("schema does not compile: %v", err)
	}
	return s
}

// found is one net-shaped object in a file: the file and the JSON pointer to it.
type found struct {
	file, ptr string
	doc       any
}

// isNet: an object with places and transitions as objects and an arcs key.
func isNet(v any) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	_, p := m["places"].(map[string]any)
	_, tr := m["transitions"].(map[string]any)
	_, a := m["arcs"]
	return p && tr && a
}

func walk(file, ptr string, v any, out *[]found) {
	if isNet(v) {
		*out = append(*out, found{file, ptr, v})
		return
	}
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			walk(file, ptr+"/"+k, x[k], out)
		}
	case []any:
		for i, e := range x {
			walk(file, fmt.Sprintf("%s/%d", ptr, i), e, out)
		}
	}
}

// corpus finds every net in the repository's JSON and JSON-LD files.
func corpus(t *testing.T) []found {
	t.Helper()
	root := filepath.Join("..", "..")
	var out []found
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			switch {
			case strings.HasPrefix(d.Name(), ".") && rel != ".",
				rel == "node_modules", rel == "internal/static/public", rel == "bin", rel == "data",
				strings.HasPrefix(rel, "bazel-"):
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".json") && !strings.HasSuffix(rel, ".jsonld") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var v any
		if json.Unmarshal(raw, &v) != nil {
			return nil
		}
		walk(rel, "", v, &out)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// notDocument reports net-shaped objects that are not net documents: an engine's
// parsed form of one, or the schema's own properties.
func notDocument(f found) bool {
	switch {
	case f.file == "internal/netschema/net.schema.json":
		return true
	// The shared vectors, valid and invalid on purpose (cases_test.go).
	case f.file == "internal/netschema/testdata/cases.json":
		return true
	// A numbered copy of the JSON-LD context, which defines places, transitions and arcs.
	case strings.HasPrefix(f.file, "internal/schemaversion/v") && f.ptr == "/@context":
		return true
	// go-pflow's parsed (and colour-unfolded) form of the "input" net beside it,
	// with its own field names ("inhibit"); the input is checked.
	case strings.HasPrefix(f.file, "parity/editor-shape/") && (f.ptr == "/parsed" || f.ptr == "/expanded"):
		return true
	}
	return false
}

// expectInvalid are nets kept deliberately malformed, each to test how a reader
// copes with what the schema refuses. The test fails if one starts validating,
// so this list cannot outlive its reason.
var expectInvalid = map[string]string{
	"internal/shape/testdata/edge/bad-role.jsonld":          "a role that is a number, for shape_cid's refusal",
	"internal/shape/testdata/edge/colors-fractional.jsonld": "fractional, negative, null and string vector components, for shape_cid's number reading",
	"internal/shape/testdata/edge/guards.jsonld":            "a bare scalar weight (2), the legacy form readers still accept",
}

// TestEveryNetInTheRepositoryValidates holds the schema to the nets this
// repository serves, stores and tests with: examples, the catalog, the parity
// fixtures and goldens, the MCP goldens' nets.
func TestEveryNetInTheRepositoryValidates(t *testing.T) {
	if os.Getenv("TEST_SRCDIR") != "" {
		t.Skip("walks the whole source tree, which a Bazel sandbox does not hold; go test (make test, CI) runs it")
	}
	s := compile(t)
	checked := 0
	seenInvalid := map[string]bool{}
	for _, f := range corpus(t) {
		if notDocument(f) {
			continue
		}
		err := s.Validate(f.doc)
		if why, ok := expectInvalid[f.file]; ok {
			seenInvalid[f.file] = true
			if err == nil {
				t.Errorf("%s validates, but is listed as invalid (%s): take it off the list", f.file, why)
			}
			continue
		}
		checked++
		if err != nil {
			t.Errorf("%s#%s does not validate:\n%v", f.file, f.ptr, err)
		}
	}
	for file := range expectInvalid {
		if !seenInvalid[file] {
			t.Errorf("%s is listed as invalid but was not found", file)
		}
	}
	// The walk finding nothing must not pass: there are some 250 nets here.
	if checked < 200 {
		t.Errorf("checked only %d nets; the corpus walk is broken", checked)
	}
	t.Logf("%d nets validate", checked)
}
