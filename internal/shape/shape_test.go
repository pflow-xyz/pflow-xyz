package shape

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// testdata/ is a byte-identical copy of pflow-rs
// crates/pflow-canon/tests/fixtures (corpus/, edge/, goldens.json) at the
// commit named in testdata/README.md. goldens.json is what pflow-rs checks
// natively and under WASM; this port is held to it.

type golden struct {
	ShapeCID string `json:"shape_cid,omitempty"`
	Error    string `json:"error,omitempty"`
}

func corpus(t *testing.T) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, dir := range []string{"corpus", "edge"} {
		entries, err := os.ReadDir(filepath.Join("testdata", dir))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".jsonld") && !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			b, err := os.ReadFile(filepath.Join("testdata", dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			out[dir+"/"+e.Name()] = b
		}
	}
	return out
}

func TestMatchesPflowRsGoldens(t *testing.T) {
	raw, err := os.ReadFile("testdata/goldens.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		ShapeVersion int               `json:"shape_version"`
		Nets         map[string]golden `json:"nets"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.ShapeVersion != Version {
		t.Fatalf("goldens are shape version %d, this is %d", doc.ShapeVersion, Version)
	}
	files := corpus(t)
	if len(files) != len(doc.Nets) {
		t.Fatalf("corpus has %d files, goldens %d", len(files), len(doc.Nets))
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		want, ok := doc.Nets[name]
		if !ok {
			t.Errorf("%s: not in goldens", name)
			continue
		}
		start := time.Now()
		c, err := Of(files[name])
		got := golden{ShapeCID: c.ShapeCID}
		if err != nil {
			got = golden{Error: err.Error()}
		}
		if got != want {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
		if d := time.Since(start); d > 200*time.Millisecond {
			t.Logf("%s: %v", name, d)
		}
	}
}

// Renaming places and transitions, reordering arcs and keys, and moving
// nodes does not change shape_cid; changing a token does.
func TestInvariantUnderRenaming(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for name, raw := range corpus(t) {
		want, err := CID(raw)
		if err != nil {
			continue
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		for round := 0; round < 3; round++ {
			d := rename(doc, rng)
			b, _ := json.Marshal(d)
			got, err := CID(b)
			if err != nil || got != want {
				t.Fatalf("%s round %d: %v %s != %s", name, round, err, got, want)
			}
		}
	}
}

func rename(doc map[string]any, rng *rand.Rand) map[string]any {
	names := map[string]string{}
	fresh := func(id string) string {
		if n, ok := names[id]; ok {
			return n
		}
		n := "n" + strings.Repeat("x", rng.Intn(3)) + itoa(rng.Intn(1_000_000)) + "_" + itoa(len(names))
		names[id] = n
		return n
	}
	out := map[string]any{}
	for k, v := range doc {
		out[k] = v
	}
	for _, sec := range []string{"places", "transitions"} {
		m, ok := doc[sec].(map[string]any)
		if !ok {
			continue
		}
		nm := map[string]any{}
		for id, v := range m {
			o, _ := v.(map[string]any)
			c := map[string]any{}
			for k, x := range o {
				c[k] = x
			}
			c["x"], c["y"] = rng.Intn(900), rng.Intn(900)
			c["label"] = "renamed"
			nm[fresh(id)] = c
		}
		out[sec] = nm
	}
	// Guards name places: rewrite whole identifiers.
	if ts, ok := out["transitions"].(map[string]any); ok {
		for _, v := range ts {
			o := v.(map[string]any)
			if g, ok := o["guard"].(string); ok {
				o["guard"] = renameIdents(g, names)
			}
		}
	}
	if arcs, ok := doc["arcs"].([]any); ok {
		na := make([]any, len(arcs))
		for i, a := range arcs {
			o, _ := a.(map[string]any)
			c := map[string]any{}
			for k, x := range o {
				c[k] = x
			}
			if s, ok := c["source"].(string); ok {
				c["source"] = fresh(s)
			}
			if s, ok := c["target"].(string); ok {
				c["target"] = fresh(s)
			}
			na[i] = c
		}
		rng.Shuffle(len(na), func(i, j int) { na[i], na[j] = na[j], na[i] })
		out["arcs"] = na
	}
	return out
}

func renameIdents(g string, names map[string]string) string {
	var b strings.Builder
	r := []rune(g)
	for i := 0; i < len(r); {
		c := r[i]
		if c == '\'' || c == '"' {
			b.WriteRune(c)
			i++
			for i < len(r) {
				d := r[i]
				b.WriteRune(d)
				i++
				if d == '\\' && i < len(r) {
					b.WriteRune(r[i])
					i++
				} else if d == c {
					break
				}
			}
			continue
		}
		if isAlpha(c) || c == '_' {
			s := i
			for i < len(r) && (isAlpha(r[i]) || (r[i] >= '0' && r[i] <= '9') || r[i] == '_') {
				i++
			}
			id := string(r[s:i])
			if n, ok := names[id]; ok {
				id = n
			}
			b.WriteString(id)
			continue
		}
		b.WriteRune(c)
		i++
	}
	return b.String()
}

func cycleNet(n int) []byte {
	// n places in a cycle through n transitions.
	places, trans := map[string]any{}, map[string]any{}
	var arcs []any
	for i := 0; i < n; i++ {
		places["p"+itoa(i)] = map[string]any{}
		trans["t"+itoa(i)] = map[string]any{}
		arcs = append(arcs, map[string]any{"source": "p" + itoa(i), "target": "t" + itoa(i)})
		arcs = append(arcs, map[string]any{"source": "t" + itoa(i), "target": "p" + itoa((i+1)%n)})
	}
	b, _ := json.Marshal(map[string]any{"places": places, "transitions": trans, "arcs": arcs})
	return b
}

func TestSixCycleIsNotTwoTriangles(t *testing.T) {
	c6, _ := CID(cycleNet(6))
	var doc map[string]any
	json.Unmarshal(cycleNet(3), &doc)
	// two disjoint triangles: a second copy with primed names
	two := map[string]any{"places": map[string]any{}, "transitions": map[string]any{}}
	var arcs []any
	for _, suffix := range []string{"", "'"} {
		for k, v := range doc["places"].(map[string]any) {
			two["places"].(map[string]any)[k+suffix] = v
		}
		for k, v := range doc["transitions"].(map[string]any) {
			two["transitions"].(map[string]any)[k+suffix] = v
		}
		for _, a := range doc["arcs"].([]any) {
			o := a.(map[string]any)
			arcs = append(arcs, map[string]any{"source": o["source"].(string) + suffix, "target": o["target"].(string) + suffix})
		}
	}
	two["arcs"] = arcs
	b, _ := json.Marshal(two)
	tt, _ := CID(b)
	if c6 == tt {
		t.Fatal("C6 and two triangles share a shape_cid")
	}
}

func TestBase58AndNumbers(t *testing.T) {
	if base58([]byte{0, 0, 1}) != "112" || base58([]byte("hello world")) != "StV1DL6CwTryKyV" {
		t.Fatal("base58")
	}
	for x, want := range map[float64]string{2: "2", 0.25: "0.25", 1e-7: "0.0000001", 1e21: "1000000000000000000000"} {
		if num(x) != want {
			t.Errorf("num(%v) = %s", x, num(x))
		}
	}
	tmpl, refs := guardTemplate("b > a && b < 3 && x == '$a' && c$", map[string]int{"a": 0, "b": 1})
	if tmpl != "${0} > ${1} && ${0} < 3 && x == '$$a' && c$$" || len(refs) != 2 || refs[0] != 1 || refs[1] != 0 {
		t.Fatalf("guard template %q %v", tmpl, refs)
	}
}
