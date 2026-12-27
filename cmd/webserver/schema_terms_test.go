package main

import (
	"encoding/json"
	"io/fs"
	"strings"
	"testing"

	"github.com/piprate/json-gold/ld"

	"github.com/pflow-xyz/pflow-xyz/internal/seal"
)

// publishedOptions reads a document with the context served at /schema, after
// change, when there is one, has edited the terms.
func publishedOptions(t *testing.T, change func(terms map[string]any)) *ld.JsonLdOptions {
	t.Helper()
	raw, err := fs.ReadFile(newTestServer(t).publicFS, "schema")
	if err != nil {
		t.Fatal(err)
	}
	var published map[string]any
	if err := json.Unmarshal(raw, &published); err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change(published["@context"].(map[string]any))
	}
	loader := ld.NewCachingDocumentLoader(ld.NewDefaultDocumentLoader(nil))
	loader.AddDocument("https://pflow.xyz/schema", published)
	opts := ld.NewJsonLdOptions("")
	opts.DocumentLoader = loader
	opts.Format, opts.Algorithm = "application/n-quads", "URDNA2015"
	return opts
}

func publishedQuads(t *testing.T, doc string, change func(terms map[string]any)) string {
	t.Helper()
	var in map[string]any
	if err := json.Unmarshal([]byte(doc), &in); err != nil {
		t.Fatal(err)
	}
	out, err := ld.NewJsonLdProcessor().Normalize(in, publishedOptions(t, change))
	if err != nil {
		t.Fatal(err)
	}
	return out.(string)
}

// A document read with the context served at /schema has the graph the sealer
// hashes: a net with every kind of key a net can carry, and a composition. One
// thing differs: a token colour is an IRI there and text here. So a key someone
// chose (a place called name or alice) means the same under both, and so does a
// fractional amount or position.
func TestPublishedContextReadsANetAsTheSealerDoes(t *testing.T) {
	const net = `{"@context":"https://pflow.xyz/schema","@type":"PetriNet","@version":"1.1","name":"n","author":{"@type":"Person","id":"github:1","name":"A"},"puzzle":"p",
		"goals":[{"label":"done","to":{"b":1,"name":0}}],"views":[{"id":"v","role":"board","title":"T","prompt":"P","places":["name","b"],"transitions":["t"],"links":["l"]}],
		"token":["https://pflow.xyz/tokens/red","https://pflow.xyz/tokens/blue"],
		"places":{"a":{"@type":"Place","initial":[1,0],"capacity":[2,3],"offset":0,"x":10,"y":20},"name":{"@type":"Place","initial":[0,1]},"b":{"@type":"Place","initial":[0,0.5],"x":30.5,"y":-20.25}},
		"transitions":{"t":{"@type":"Transition","x":20,"y":20},"u":{"@type":"Transition","x":20,"y":40}},
		"arcs":[{"@type":"Arrow","source":"a","target":"t","weight":[1,0],"inhibitTransition":false},{"@type":"Arrow","source":"t","target":"b","weight":[1,2],"inhibitTransition":false},
			{"@type":"Arrow","source":"b","target":"u","weight":[1,0],"inhibitTransition":true}]}`
	for name, doc := range map[string]string{"net": net, "composition": bundleExample} {
		_, sealed, err := seal.SealJSONLD([]byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		if published := publishedQuads(t, doc, nil); strings.Contains(published, "schema.org") {
			t.Errorf("%s: /schema reads a key as schema.org's:\n%s", name, published)
		}
		aligned := publishedQuads(t, doc, func(terms map[string]any) { delete(terms["token"].(map[string]any), "@type") })
		if aligned != string(sealed) {
			t.Errorf("%s is another graph under /schema:\n%s\nsealed:\n%s", name, aligned, sealed)
		}
	}
}

// places is also a list of names, in an invariant claim. It keeps that reading
// there, whether the claim says its type or only stands under invariants.
func TestInvariantClaimKeepsItsListOfPlaces(t *testing.T) {
	for name, doc := range map[string]string{
		"by type":     `{"@context":"https://pflow.xyz/schema","@type":"InvariantClaim","places":["b","a"],"bound":3}`,
		"by property": `{"@context":"https://pflow.xyz/schema","@type":"PetriNetSeal","invariants":[{"places":["b","a"],"bound":3}]}`,
	} {
		quads := publishedQuads(t, doc, nil)
		if strings.Count(quads, "#first>") != 2 || !strings.Contains(quads, `"b"`) || strings.Contains(quads, "schema.org/a") {
			t.Errorf("%s: places is not an ordered list of names:\n%s", name, quads)
		}
	}
}
