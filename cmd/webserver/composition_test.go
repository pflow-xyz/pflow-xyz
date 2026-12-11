package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/pflow-xyz/pflow-xyz/internal/model"
	"github.com/pflow-xyz/pflow-xyz/internal/seal"
	"github.com/pflow-xyz/pflow-xyz/internal/svg"
)

const modelFixtures = "../../parity/model/fixtures"

func compFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(modelFixtures, name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func compositionServer(t *testing.T) *Server {
	t.Helper()
	return &Server{
		storage: NewFSStorage(t.TempDir()),
		publicFS: fstest.MapFS{
			"index.html":   {Data: []byte(`<!DOCTYPE html><html><head><title>pflow</title></head><body>editor</body></html>`)},
			"compose.html": {Data: []byte(`<!DOCTYPE html><html><head><title>Composition views</title></head><body>compose</body></html>`)},
		},
	}
}

// put stores raw under its sealed CID, as POST /api/save does for a net.
func compPut(t *testing.T, s *Server, raw []byte) string {
	t.Helper()
	cid, canonical, err := seal.SealJSONLD(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.storage.SaveObject(cid, raw, canonical); err != nil {
		t.Fatal(err)
	}
	return cid
}

func compGet(s *Server, method, target string, body []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, bytes.NewReader(body))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

// saved stores the two parts and the handoff composition and returns their CIDs.
func compSaved(t *testing.T, s *Server) (maker, taker, comp string) {
	t.Helper()
	maker = compPut(t, s, compFixture(t, "part-maker.jsonld"))
	taker = compPut(t, s, compFixture(t, "part-taker.jsonld"))
	comp = compPut(t, s, compFixture(t, "compose-handoff.jsonld"))
	return
}

// /?cid=<composition> must reach the composition page; a net keeps the editor.
func TestCompositionCIDRoutesToComposePage(t *testing.T) {
	s := compositionServer(t)
	maker, _, comp := compSaved(t, s)

	w := compGet(s, "GET", "/?cid="+comp, nil)
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/compose.html?cid="+comp {
		t.Fatalf("composition: %d Location=%q", w.Code, w.Header().Get("Location"))
	}
	w = compGet(s, "GET", "/?cid="+maker, nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "editor") {
		t.Fatalf("net: %d, want the editor", w.Code)
	}
	if w := compGet(s, "GET", "/?cid=zUnknownUnknownUnknownUnknown", nil); w.Code != http.StatusNotFound {
		t.Fatalf("unknown cid: %d", w.Code)
	}
	// A plan is not a net either: the page shows it.
	plan := compPut(t, s, compFixture(t, "plan-coffee-shop.jsonld"))
	if w := compGet(s, "GET", "/?cid="+plan, nil); w.Code != http.StatusFound || w.Header().Get("Location") != "/compose.html?cid="+plan {
		t.Fatalf("plan: %d Location=%q", w.Code, w.Header().Get("Location"))
	}
}

func TestComposePageCarriesShareCard(t *testing.T) {
	s := compositionServer(t)
	_, _, comp := compSaved(t, s)
	w := compGet(s, "GET", "/compose.html?cid="+comp, nil)
	body := w.Body.String()
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	for _, want := range []string{
		`/share-card/` + comp + `.png`,
		`<title>handoff · pflow.xyz</title>`,
		`A composition of 2 parts and 1 links`,
		`compose`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if w := compGet(s, "GET", "/compose.html?cid=garbage", nil); w.Code != http.StatusNotFound {
		t.Errorf("malformed cid: %d", w.Code)
	}
	if w := compGet(s, "GET", "/compose.html", nil); w.Code != http.StatusOK {
		t.Errorf("bare page: %d", w.Code)
	}
}

// A stored composition used to hand the net renderer a document with no
// places. It must draw its flat net, and never fail.
func TestCompositionImageAndShareCard(t *testing.T) {
	s := compositionServer(t)
	_, _, comp := compSaved(t, s)

	w := compGet(s, "GET", "/img/"+comp+".svg", nil)
	body := w.Body.String()
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/svg+xml" || !strings.Contains(body, "<svg") {
		t.Fatalf("img: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	// The flat net's namespaced places are on the drawing.
	for _, want := range []string{"maker/Idle", "taker/Got"} {
		if !strings.Contains(body, want) {
			t.Errorf("flat net drawing lacks %q", want)
		}
	}
	card := compGet(s, "GET", "/share-card/"+comp+".svg", nil)
	if card.Code != http.StatusOK || !strings.Contains(card.Body.String(), "handoff") {
		t.Fatalf("share-card svg: %d", card.Code)
	}
	png := compGet(s, "GET", "/share-card/"+comp+".png", nil)
	if png.Code != http.StatusOK || !bytes.HasPrefix(png.Body.Bytes(), []byte("\x89PNG")) {
		t.Fatalf("share-card png: %d", png.Code)
	}
	// Every sitemap entry resolves, compositions included.
	sm := compGet(s, "GET", "/sitemap.xml", nil).Body.String()
	if !strings.Contains(sm, "/img/"+comp+".svg") {
		t.Fatalf("sitemap does not list the composition's image")
	}
}

// A part that is not in the store leaves the parts diagram, not a 500.
func TestCompositionWithMissingPartsStillRenders(t *testing.T) {
	s := compositionServer(t)
	comp := compPut(t, s, compFixture(t, "compose-handoff.jsonld")) // parts never stored
	for _, path := range []string{"/img/" + comp + ".svg", "/share-card/" + comp + ".svg", "/share-card/" + comp + ".png"} {
		if w := compGet(s, "GET", path, nil); w.Code != http.StatusOK {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	body := compGet(s, "GET", "/img/"+comp+".svg", nil).Body.String()
	if !strings.Contains(body, "maker") || !strings.Contains(body, "taker") {
		t.Errorf("the parts diagram names its parts; got %.200s", body)
	}
	if w := compGet(s, "GET", "/?cid="+comp, nil); w.Code != http.StatusFound {
		t.Errorf("redirect: %d", w.Code)
	}
}

// Plans and unknown documents are objects too; none may 500 a thumbnail.
func TestPlanImageDoesNotFail(t *testing.T) {
	s := compositionServer(t)
	plan := compPut(t, s, compFixture(t, "plan-coffee-shop.jsonld"))
	for _, path := range []string{"/img/" + plan + ".svg", "/share-card/" + plan + ".svg", "/share-card/" + plan + ".png"} {
		if w := compGet(s, "GET", path, nil); w.Code != http.StatusOK {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

func compSaveResponse(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	return out
}

func TestSaveCompositionRequiresStoredParts(t *testing.T) {
	s := compositionServer(t)
	comp := compFixture(t, "compose-handoff.jsonld")

	w := compGet(s, "POST", "/api/save", comp)
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "E_PART_MISSING") {
		t.Fatalf("parts missing: %d %s", w.Code, w.Body.String())
	}
	maker := compSaveResponse(t, compGet(s, "POST", "/api/save", compFixture(t, "part-maker.jsonld")))
	taker := compSaveResponse(t, compGet(s, "POST", "/api/save", compFixture(t, "part-taker.jsonld")))
	// A net's response is what it always was, plus shape_cid (shape.go) and
	// its record's licence and lineage page (lineage.go).
	if len(maker) != 4 || maker["cid"] == nil || maker["shape_cid"] == nil || maker["license"] != "CC0-1.0" || maker["lineage"] == nil {
		t.Fatalf("net save response changed: %v", maker)
	}
	_ = taker

	w = compGet(s, "POST", "/api/save", comp)
	out := compSaveResponse(t, w)
	id, _ := model.Identify(comp)
	if w.Code != http.StatusOK || out["cid"] != id.CID || out["kind"] != "composition" {
		t.Fatalf("composition save: %d %v", w.Code, out)
	}
	if got := compGet(s, "GET", "/o/"+id.CID, nil); got.Code != http.StatusOK {
		t.Errorf("stored composition does not resolve: %d", got.Code)
	}
	// Saving it again is idempotent.
	if again := compSaveResponse(t, compGet(s, "POST", "/api/save", comp)); again["cid"] != id.CID {
		t.Errorf("re-save: %v", again)
	}
}

// A bare wrapper IS the net it names: no second object, no second CID.
func TestSaveBareWrapperReturnsTheNetsCID(t *testing.T) {
	s := compositionServer(t)
	coffee, err := os.ReadFile("../../parity/fixtures/coffee-shop.jsonld")
	if err != nil {
		t.Fatal(err)
	}
	wrap := compFixture(t, "wrap-coffee-shop.jsonld")

	// The net is not stored yet: refuse, as for any composition.
	if w := compGet(s, "POST", "/api/save", wrap); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("wrapper of an unstored net: %d", w.Code)
	}
	netCID := compPut(t, s, coffee)
	w := compGet(s, "POST", "/api/save", wrap)
	out := compSaveResponse(t, w)
	if w.Code != http.StatusOK || out["cid"] != netCID || out["reduced"] != true || out["kind"] != "net" {
		t.Fatalf("wrapper save: %d %v (net %s)", w.Code, out, netCID)
	}
	sealed, _, _ := seal.SealJSONLD(wrap)
	if _, err := s.storage.GetObject(sealed); !os.IsNotExist(err) {
		t.Errorf("the wrapper was stored under its own CID %s: that is a second identity for the net", sealed)
	}
}

// go-pflow decides link legality: a link to a transition the part does not
// have is refused at save, not stored to fail when someone draws it.
func TestSaveRefusesWhatFlattenRefuses(t *testing.T) {
	s := compositionServer(t)
	compSaved(t, s)
	var doc map[string]any
	if err := json.Unmarshal(compFixture(t, "compose-handoff.jsonld"), &doc); err != nil {
		t.Fatal(err)
	}
	doc["links"].([]any)[0].(map[string]any)["to"].(map[string]any)["transition"] = "NoSuchTransition"
	raw, _ := json.Marshal(doc)
	w := compGet(s, "POST", "/api/save", raw)
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "E_FLATTEN") {
		t.Fatalf("illegal link: %d %s", w.Code, w.Body.String())
	}
	// And an inline part that is not the metamodel shape (Shape A places are a map).
	bad := []byte(`{"@context":"https://pflow.xyz/schema","@type":"PetriNetBundle","subnets":[{"id":"a","model":{"places":{"p":{}}}}]}`)
	if w := compGet(s, "POST", "/api/save", bad); w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("inline Shape A part: %d %s", w.Code, w.Body.String())
	}
}

func TestSaveRefusals(t *testing.T) {
	s := compositionServer(t)
	cases := map[string]string{
		"no subnets":    `{"@context":"https://pflow.xyz/schema","@type":"PetriNetBundle","subnets":[]}`,
		"tokenmodel":    `{"@context":"https://pflow.xyz/schema","@type":"PetriNetBundle","subnets":[{"id":"a","model":{}},{"id":"b","model":{}}],"links":[{"kind":"token","from_subnet":"a","from_port":"x","to_subnet":"b","to_port":"y"}]}`,
		"params array":  `{"@context":"https://pflow.xyz/schema","@type":"PetriNetBundle","subnets":[{"id":"a","model":{},"pattern":"saga","params":{"steps":["a"]}}]}`,
		"plan no model": `{"@context":"https://pflow.xyz/schema","@type":"SearchPlan","plan":"{}"}`,
	}
	for name, doc := range cases {
		if w := compGet(s, "POST", "/api/save", []byte(doc)); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	// A plan may name a model the store does not hold.
	w := compGet(s, "POST", "/api/save", compFixture(t, "plan-coffee-shop.jsonld"))
	if out := compSaveResponse(t, w); w.Code != http.StatusOK || out["kind"] != "plan" {
		t.Errorf("plan save: %d %v", w.Code, out)
	}
}

func TestMCPCIDUsesTheModelRule(t *testing.T) {
	var wrap map[string]any
	if err := json.Unmarshal(compFixture(t, "wrap-coffee-shop.jsonld"), &wrap); err != nil {
		t.Fatal(err)
	}
	got, err := mcpCID(nil, nil, map[string]any{"net": wrap})
	if err != nil {
		t.Fatal(err)
	}
	out := got.(map[string]any)
	if out["cid"] != "z4EBG9jDsuUdvVN4bUXRHxoDG3p274FfhcJd8BiruRcE1jLCHi8" || out["reduced"] != true {
		t.Errorf("pflow_cid of a bare wrapper: %v", out)
	}
	// A net: the response is what it always was.
	coffee, _ := os.ReadFile("../../parity/fixtures/coffee-shop.jsonld")
	var net map[string]any
	_ = json.Unmarshal(coffee, &net)
	got, err = mcpCID(nil, nil, map[string]any{"net": net})
	if err != nil {
		t.Fatal(err)
	}
	if out := got.(map[string]any); len(out) != 1 || out["cid"] != "z4EBG9jDsuUdvVN4bUXRHxoDG3p274FfhcJd8BiruRcE1jLCHi8" {
		t.Errorf("pflow_cid of a net changed: %v", out)
	}
}

// The model's own page is counted and described like the page it is a view of
// (static_pages.go, share_page.go): the analytics tag once, and in the head one
// description of the model, not the shipped page's own JSON-LD as well.
func TestComposePageForAModelIsCountedAndDescribedOnce(t *testing.T) {
	s := composeServer(t, testGAID)
	_, _, comp := compSaved(t, s)

	ldBlocks := func(body string) []string {
		return regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`).FindAllString(body, -1)
	}
	shipped := servePage(s, "GET", "/compose.html", nil).Body.String()
	if n := len(ldBlocks(shipped)); n != 1 {
		t.Fatalf("the shipped page carries %d JSON-LD blocks; this test assumes its one @graph", n)
	}

	for _, target := range []string{"/compose.html?cid=" + comp, "/compose.html?cid=" + comp + "&title=googletagmanager.com/gtag/js"} {
		rec := servePage(s, "GET", target, nil)
		body := rec.Body.String()
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", target, rec.Code)
		}
		if n := strings.Count(body, gtagTagPrefix); n != 1 {
			t.Errorf("GET %s: %d analytics tags, want 1", target, n)
		}
		i, j := strings.Index(body, gtagTagPrefix), strings.Index(body, "</head>")
		if i < 0 || j < 0 || i > j {
			t.Errorf("GET %s: the tag is not inside <head> (tag at %d, </head> at %d)", target, i, j)
		}
		// The model's two blocks (a CreativeWork, then the stored document), and
		// none of the shipped page's WebPage / WebApplication.
		blocks := ldBlocks(body)
		if len(blocks) != 2 {
			t.Errorf("GET %s: %d JSON-LD blocks, want 2 (the model's own)", target, len(blocks))
		}
		for _, b := range blocks {
			if strings.Contains(b, "WebApplication") || strings.Contains(b, "https://pflow.xyz/compose.html#") {
				t.Errorf("GET %s: the shipped page's JSON-LD is still in the head: %.120s", target, b)
			}
		}
		if !strings.Contains(body, `"@type":"CreativeWork"`) || !strings.Contains(body, comp) {
			t.Errorf("GET %s: the model's own JSON-LD is missing", target)
		}
		if n := strings.Count(body, `rel="canonical"`); n != 1 {
			t.Errorf("GET %s: %d canonical links, want 1", target, n)
		}
	}

	// Unset, no tag; and the shipped page, with or without a ?cid= that names
	// nothing, is still the page.
	off := composeServer(t, "")
	_, _, comp = compSaved(t, off)
	if body := servePage(off, "GET", "/compose.html?cid="+comp, nil).Body.String(); strings.Contains(body, "googletagmanager.com") {
		t.Error("analytics tag written with GOOGLE_ANALYTICS_ID unset")
	}
}

// compositionLayoutMax: the routes are public and the layered layout is
// superlinear, so a flat net over the cap gets the cheap grid. nodes is the count
// of flat places and transitions (a chain, half and half; an odd count has one
// more place).
func TestCompositionLayoutCap(t *testing.T) {
	chain := func(nodes int) []byte {
		places, trans, arcs := []map[string]any{}, []map[string]any{}, []map[string]any{}
		for i := 0; i < (nodes+1)/2; i++ {
			places = append(places, map[string]any{"id": fmt.Sprintf("p%d", i), "initial": 1})
		}
		for i := 0; i < nodes/2; i++ {
			id := fmt.Sprintf("t%d", i)
			trans = append(trans, map[string]any{"id": id})
			arcs = append(arcs, map[string]any{"from": fmt.Sprintf("p%d", i), "to": id, "weight": 1})
			if i+1 < (nodes+1)/2 {
				arcs = append(arcs, map[string]any{"from": id, "to": fmt.Sprintf("p%d", i+1), "weight": 1})
			}
		}
		raw, err := json.Marshal(map[string]any{
			"@type": "PetriNetBundle", "name": "chain",
			"subnets": []any{map[string]any{
				"id": "a", "net_type": "WorkflowNet",
				"model": map[string]any{"name": "a", "places": places, "transitions": trans, "arcs": arcs},
			}},
			"links": []any{},
		})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	s := compositionServer(t)
	for _, c := range []struct {
		nodes  int
		layout string
	}{{compositionLayoutMax, compositionLayout}, {compositionLayoutMax + 1, "grid"}} {
		raw := chain(c.nodes)
		m, _, err := model.Flatten(raw, s.storage.GetObject)
		if err != nil {
			t.Fatalf("%d nodes: %v", c.nodes, err)
		}
		if n := len(m.Places) + len(m.Transitions); n != c.nodes {
			t.Fatalf("the fixture has %d nodes, not %d", n, c.nodes)
		}
		js, err := model.FlatNetJSON(m)
		if err != nil {
			t.Fatal(err)
		}
		want, err := svg.LayoutJSON(js, c.layout)
		if err != nil {
			t.Fatal(err)
		}
		other := "grid"
		if c.layout == "grid" {
			other = compositionLayout
		}
		notThis, err := svg.LayoutJSON(js, other)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(want, notThis) {
			t.Fatalf("%d nodes: %s and %s draw the same, so the test proves nothing", c.nodes, c.layout, other)
		}
		got, flat := compositionNet(s.storage, raw)
		if !flat {
			t.Fatalf("%d nodes: the flat net did not resolve", c.nodes)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%d nodes: not laid out by %s", c.nodes, c.layout)
		}
	}
}
