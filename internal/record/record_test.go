// SPDX-License-Identifier: MIT

package record

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

type vector struct {
	Name           string          `json:"name"`
	Input          json.RawMessage `json:"input"`
	Normalized     json.RawMessage `json:"normalized"`
	SigningPayload string          `json:"signingPayload"`
	Error          string          `json:"error"`
}

// TestVectors holds this package to the shared conformance file, the one
// go-pflow's lineage package and pflow-rs's pflow-lineage pass too.
func TestVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/record-vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		DefaultSignedFields []string `json:"defaultSignedFields"`
		Vectors             []vector `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(file.DefaultSignedFields, DefaultSignedFields) {
		t.Fatalf("default signed fields %v, vectors say %v", DefaultSignedFields, file.DefaultSignedFields)
	}
	if len(file.Vectors) < 10 {
		t.Fatalf("only %d vectors", len(file.Vectors))
	}
	for _, v := range file.Vectors {
		t.Run(v.Name, func(t *testing.T) {
			r, err := Parse(v.Input)
			if v.Error != "" {
				var fe *FieldError
				if !errors.As(err, &fe) {
					t.Fatalf("want a refusal of %s, got %v", v.Error, err)
				}
				if fe.Field != v.Error {
					t.Fatalf("refused %s (%v), want %s", fe.Field, fe, v.Error)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got, _ := json.Marshal(r)
			var g, w any
			json.Unmarshal(got, &g)
			json.Unmarshal(v.Normalized, &w)
			if !reflect.DeepEqual(g, w) {
				t.Fatalf("normalized\n got %s\nwant %s", got, v.Normalized)
			}
			p, err := SigningPayload(r)
			if err != nil {
				t.Fatal(err)
			}
			if string(p) != v.SigningPayload {
				t.Fatalf("payload\n got %s\nwant %s", p, v.SigningPayload)
			}
			// Normalising is idempotent.
			r2, err := Parse(got)
			if err != nil {
				t.Fatal(err)
			}
			again, _ := json.Marshal(r2)
			var a any
			json.Unmarshal(again, &a)
			if !reflect.DeepEqual(a, g) {
				t.Fatalf("not idempotent: %s", again)
			}
		})
	}
}

const m = "zb2rhkZx5wMs1MYjM4VfBLYW3JNtmrR8BqrAHcG9RxgPTyQSc"
const p = "zb2rhe5P4gXftAwvA4eXQ5HJwsER2owDyS9sKaQRRVQPn93bA"

func TestUnknownKeysRoundTripAndAreNotSigned(t *testing.T) {
	r, err := Parse([]byte(`{"modelCID":"` + m + `","x-later":{"a":[1,2]}}`))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(r)
	if !strings.Contains(string(out), `"x-later":{"a":[1,2]}`) {
		t.Fatalf("unknown key lost: %s", out)
	}
	pl, _ := SigningPayload(r)
	if strings.Contains(string(pl), "x-later") {
		t.Fatalf("unknown key signed by default: %s", pl)
	}
}

func TestJCS(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{map[string]any{"b": 1.0, "a": "x"}, `{"a":"x","b":1}`},
		// U+1F600 is a surrogate pair (0xD83D…), which sorts before U+FB01 in UTF-16
		// although its code point is higher.
		{map[string]any{"ﬁ": 1.0, "\U0001F600": 2.0}, `{"😀":2,"ﬁ":1}`},
		{"<a&b>", `"<a&b>"`},
		{"tab\tnl\nctl\x01é", `"tab\tnl\nctl\u0001é"`},
		{[]any{true, nil, 1.5, "q\"\\"}, `[true,null,1.5,"q\"\\"]`},
	}
	for _, c := range cases {
		var b bytes.Buffer
		if err := jcs(&b, c.in); err != nil {
			t.Fatal(err)
		}
		if b.String() != c.want {
			t.Errorf("jcs(%v) = %s, want %s", c.in, b.String(), c.want)
		}
	}
}

func TestForkInheritsAndWarns(t *testing.T) {
	parent, err := Parse([]byte(`{"modelCID":"` + p + `","license":"CC-BY-4.0","author":"did:key:zAlice"}`))
	if err != nil {
		t.Fatal(err)
	}
	f := Fork(p, parent, "hand", "did:key:zBob")
	if f.License != CCBY || f.Visibility != Public || len(f.DerivedFrom) != 1 || f.DerivedFrom[0].CID != p || f.DerivedFrom[0].Kind != KindFork {
		t.Fatalf("fork %+v", f)
	}
	if w := ForkWarnings(parent); len(w) != 1 || !strings.Contains(w[0], "credit") {
		t.Fatalf("warnings %v", w)
	}
	arr, _ := Parse([]byte(`{"modelCID":"` + p + `","license":"all-rights-reserved"}`))
	if w := ForkWarnings(arr); len(w) != 1 || !strings.Contains(w[0], "permission") {
		t.Fatalf("warnings %v", w)
	}
	if f := Fork(p, nil, "", ""); f.License != CC0 || f.Visibility != Public {
		t.Fatalf("fork of nothing %+v", f)
	}
}

func TestStorableAndEmbed(t *testing.T) {
	for in, field := range map[string]string{
		`{"modelCID":"` + m + `","visibility":"private"}`:          "visibility",
		`{"modelCID":"` + m + `","license":"all-rights-reserved"}`: "license",
		`{"modelCID":"` + m + `"}`:                                 "",
		`{"modelCID":"` + m + `","license":"CC-BY-4.0"}`:           "",
	} {
		r, err := Parse([]byte(in))
		if err != nil {
			t.Fatal(err)
		}
		err = r.StorableOnServer()
		var fe *FieldError
		if field == "" && err != nil || field != "" && (!errors.As(err, &fe) || fe.Field != field) {
			t.Errorf("%s: %v", in, err)
		}
	}
	r, _ := Parse([]byte(`{"modelCID":"` + m + `","derivedFrom":[{"cid":"` + p + `","kind":"fork"}]}`))
	e := ProvEmbed(r, "https://pflow.xyz/")
	got, _ := json.Marshal(e)
	want := `{"license":"https://creativecommons.org/publicdomain/zero/1.0/","prov:wasDerivedFrom":[{"@id":"https://pflow.xyz/o/` + p + `"}]}`
	if string(got) != want {
		t.Fatalf("embed %s", got)
	}
	if LicenseURL(AllRightsReserved) != "" || LicenseName("unlicensed") == "unlicensed" {
		t.Fatal("licence names")
	}
}
