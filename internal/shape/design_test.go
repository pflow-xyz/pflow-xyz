package shape

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestDesignMatchesPflowRsGoldens(t *testing.T) {
	raw, err := os.ReadFile("testdata/design-goldens.json")
	if err != nil {
		t.Fatal(err)
	}
	type golden struct {
		DesignCID string `json:"design_cid"`
		Error     string `json:"error"`
	}
	var doc struct {
		DesignVersion int               `json:"design_version"`
		Nets          map[string]golden `json:"nets"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.DesignVersion != DesignVersion {
		t.Fatalf("goldens are design version %d, this is %d", doc.DesignVersion, DesignVersion)
	}
	files := corpus(t)
	if len(files) != len(doc.Nets) {
		t.Fatalf("corpus has %d files, goldens %d", len(files), len(doc.Nets))
	}
	for name, b := range files {
		want, ok := doc.Nets[name]
		if !ok {
			t.Errorf("%s: not in goldens", name)
			continue
		}
		d, err := DesignOf(b)
		got := golden{DesignCID: d.DesignCID}
		if err != nil {
			got.Error = err.Error()
		}
		if got != want {
			t.Errorf("%s: got %+v, want %+v", name, got, want)
		}
	}
}

// tickets is the net of pflow-rs tests/design.rs.
const tickets = `{"token":["https://pflow.xyz/tokens/black"],
"places":{"available":{"initial":[3],"capacity":[0],"x":100},"reserved":{"initial":[0]},"sold":{"initial":[0],"x":500}},
"transitions":{"reserve":{},"release":{},"sell":{}},
"arcs":[{"source":"available","target":"reserve","weight":[1]},{"source":"reserve","target":"reserved"},
{"source":"reserved","target":"release"},{"source":"release","target":"available","weight":[1]},
{"source":"reserved","target":"sell"},{"source":"sell","target":"sold"}]}`

func TestDesignKeepsNamesAndDropsLayout(t *testing.T) {
	id := func(doc string) string {
		t.Helper()
		c, err := DesignCID([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	edit := func(pairs ...string) string {
		t.Helper()
		out := strings.NewReplacer(pairs...).Replace(tickets)
		if out == tickets {
			t.Fatalf("%q changes nothing", pairs)
		}
		return out
	}
	// The value pflow-rs gives.
	const want = "z4EBG9j4Evy855v7j55D4psgrv5KL58EBtR4FN8aBMQhXRgeuPX"
	if got := id(tickets); got != want {
		t.Fatalf("tickets: %s, want %s", got, want)
	}
	first, last := `{"source":"available","target":"reserve","weight":[1]}`, `{"source":"sell","target":"sold"}`
	for what, doc := range map[string]string{
		"box moved":      edit(`"x":500`, `"x":510`),
		"arcs reordered": edit(first, last, last, first),
	} {
		if got := id(doc); got != want {
			t.Errorf("%s changed design_cid", what)
		}
	}
	swapped := edit(`"sell"`, `"release"`, `"release"`, `"sell"`)
	for what, doc := range map[string]string{
		"names swapped": swapped,
		"weight":        edit(`"target":"available","weight":[1]`, `"target":"available","weight":[2]`),
		"rate":          edit(`"sell":{}`, `"sell":{"rate":2}`),
		"label":         edit(`"sell":{}`, `"sell":{"label":"Sell"}`),
	} {
		if id(doc) == want {
			t.Errorf("%s kept design_cid", what)
		}
	}
	a, _ := CID([]byte(tickets))
	b, _ := CID([]byte(swapped))
	if a != b {
		t.Error("names swapped changed shape_cid")
	}
}

func TestDesignIgnoresColourOrder(t *testing.T) {
	red := `{"token":["red","blue"],"places":{"p":{"initial":[2,5],"capacity":[0,9]}},"transitions":{"t":{}},"arcs":[{"source":"p","target":"t","weight":[0,3]}]}`
	blue := `{"token":["blue","red"],"places":{"p":{"initial":[5,2],"capacity":[9]}},"transitions":{"t":{}},"arcs":[{"source":"p","target":"t","weight":[3]}]}`
	a, err := DesignOf([]byte(red))
	if err != nil {
		t.Fatal(err)
	}
	if b, err := DesignOf([]byte(blue)); err != nil || a != b {
		t.Errorf("%v\n%s\n%s", err, a.Design, b.Design)
	}
}
