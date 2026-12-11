// SPDX-License-Identifier: MIT

// Package record reads, checks and writes the model record: a small JSON-LD
// object beside a net that says where the net came from (derivedFrom, with the
// kind of each edge), how it was made, under which licence and visibility, the
// curator's verdict and the marks a person pinned to its places and
// transitions, and optionally a signature over those facts.
//
// The record names the net by its CID and never sits inside it, so the net's
// CID, its shape_cid and the sealing contract are unchanged by anything here
// (docs/lineage.md). go-pflow's lineage package and pflow-rs's pflow-lineage
// crate implement the same contract; testdata/record-vectors.json is the
// conformance file all three pass.
package record

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Context and Type are written into every normalised record.
const (
	Context = "https://pflow.xyz/schema"
	Type    = "ModelRecord"
)

// Licence ids. These three, spelled exactly, are the only values a record may hold.
const (
	CC0               = "CC0-1.0"
	CCBY              = "CC-BY-4.0"
	AllRightsReserved = "all-rights-reserved"
)

// Visibility values. Visibility is not a licence.
const (
	Public  = "public"
	Private = "private"
)

// Edge kinds, verdicts and mark target kinds.
const (
	KindFork   = "fork"
	KindCross  = "cross"
	KindGraft  = "graft"
	KindRefine = "refine"

	VerdictKeep = "keep"
	VerdictDrop = "drop"
	VerdictStar = "star"

	TargetPlace      = "place"
	TargetTransition = "transition"
)

// DefaultSignedFields is what a signature covers when it names no fields.
// verdict, judgedBy and marks are left out, so a judgement can change
// without breaking a signature.
var DefaultSignedFields = []string{"modelCID", "derivedFrom", "madeWith", "license", "visibility", "author"}

var (
	cidPattern  = regexp.MustCompile(`^z[1-9A-HJ-NP-Za-km-z]{20,100}$`)
	kindAliases = map[string]string{"merge": KindCross, "compose": KindGraft}
	kinds       = map[string]bool{KindFork: true, KindCross: true, KindGraft: true, KindRefine: true}
	licences    = map[string]bool{CC0: true, CCBY: true, AllRightsReserved: true}
	visibles    = map[string]bool{Public: true, Private: true}
	verdicts    = map[string]bool{VerdictKeep: true, VerdictDrop: true, VerdictStar: true}
	targetKinds = map[string]bool{TargetPlace: true, TargetTransition: true}
)

const (
	maxMadeWith = 200
	maxNote     = 2000
)

// FieldError is a refusal; Field names the field at fault.
type FieldError struct {
	Field string
	Msg   string
}

func (e *FieldError) Error() string { return e.Field + ": " + e.Msg }

func refuse(field, format string, a ...any) error {
	return &FieldError{Field: field, Msg: fmt.Sprintf(format, a...)}
}

// IsCID reports whether s has the shape of a pflow CID.
func IsCID(s string) bool { return cidPattern.MatchString(s) }

// Derivation is one parent of the model and the kind of edge from it.
type Derivation struct {
	CID   string
	Kind  string
	Note  string
	Extra map[string]json.RawMessage // keys this version does not know, kept
}

// Mark is a note pinned to one place or transition.
type Mark struct {
	Target     string
	TargetKind string
	Note       string
	Extra      map[string]json.RawMessage // keys this version does not know, kept
}

// MarshalJSON writes a mark with its unknown keys.
func (k Mark) MarshalJSON() ([]byte, error) { return json.Marshal(k.Map()) }

// Map is the mark as a JSON object.
func (k Mark) Map() map[string]any {
	m := withExtra(k.Extra)
	m["target"], m["targetKind"], m["note"] = k.Target, k.TargetKind, k.Note
	return m
}

func withExtra(extra map[string]json.RawMessage) map[string]any {
	m := map[string]any{}
	for key, v := range extra {
		var x any
		_ = json.Unmarshal(v, &x)
		m[key] = x
	}
	return m
}

func extraOf(m map[string]json.RawMessage, known ...string) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for k, v := range m {
		if !contains(known, k) {
			out[k] = v
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Record is a normalised model record. Fields the record does not know are
// kept in Extra and written back unchanged.
type Record struct {
	Context     json.RawMessage // the record's own @context; https://pflow.xyz/schema when it has none
	ModelCID    string
	Model       json.RawMessage
	DerivedFrom []Derivation
	MadeWith    string
	License     string
	Visibility  string
	Author      string
	Verdict     string
	JudgedBy    string
	Marks       []Mark
	Signature   map[string]any
	Extra       map[string]json.RawMessage
}

var known = map[string]bool{
	"@context": true, "@type": true, "modelCID": true, "model": true, "derivedFrom": true,
	"madeWith": true, "license": true, "visibility": true, "author": true, "verdict": true,
	"judgedBy": true, "marks": true, "signature": true,
}

// Parse reads a record, rewrites kind aliases, applies the defaults and
// checks it. A refusal is a *FieldError.
func Parse(data []byte) (*Record, error) {
	var m map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&m); err != nil || m == nil {
		return nil, refuse("record", "a record is a JSON object")
	}
	return fromMap(m)
}

func str(m map[string]json.RawMessage, k string) (string, bool, error) {
	raw, ok := m[k]
	if !ok {
		return "", false, nil
	}
	var s string
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return "", true, refuse(k, "is null")
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", true, refuse(k, "must be a string")
	}
	return s, true, nil
}

func fromMap(m map[string]json.RawMessage) (*Record, error) {
	r := &Record{Extra: map[string]json.RawMessage{}}
	for k, v := range m {
		if !known[k] {
			r.Extra[k] = v
		}
	}
	if c, ok := m["@context"]; ok {
		r.Context = c
	}
	if t, ok, err := str(m, "@type"); err != nil {
		return nil, err
	} else if ok && t != Type {
		return nil, refuse("@type", "is %q, not %q", t, Type)
	}
	var err error
	var ok bool
	if r.ModelCID, ok, err = str(m, "modelCID"); err != nil {
		return nil, err
	} else if !ok || !IsCID(r.ModelCID) {
		return nil, refuse("modelCID", "must be the model's CID (z…)")
	}
	if raw, ok := m["model"]; ok {
		if t := bytes.TrimSpace(raw); len(t) == 0 || t[0] != '{' {
			return nil, refuse("model", "must be a net (a JSON object)")
		}
		r.Model = raw
	}
	if raw, ok := m["derivedFrom"]; ok {
		var ds []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &ds); err != nil {
			return nil, refuse("derivedFrom", "must be a list of {cid, kind, note?}")
		}
		forks := 0
		for _, d := range ds {
			e := Derivation{Extra: extraOf(d, "cid", "kind", "note")}
			if e.CID, _, err = str(d, "cid"); err != nil {
				return nil, refuse("derivedFrom", "cid must be a string")
			}
			if !IsCID(e.CID) {
				return nil, refuse("derivedFrom", "%q is not a CID", e.CID)
			}
			if e.CID == r.ModelCID {
				return nil, refuse("derivedFrom", "a model cannot grow from itself")
			}
			kind, _, err := str(d, "kind")
			if err != nil {
				return nil, refuse("kind", "must be a string")
			}
			if a, ok := kindAliases[kind]; ok {
				kind = a
			}
			if !kinds[kind] {
				return nil, refuse("kind", "is %q: fork, cross, graft or refine", kind)
			}
			e.Kind = kind
			if kind == KindFork {
				forks++
			}
			if e.Note, _, err = str(d, "note"); err != nil {
				return nil, refuse("derivedFrom", "note must be a string")
			}
			r.DerivedFrom = append(r.DerivedFrom, e)
		}
		if forks > 1 {
			return nil, refuse("derivedFrom", "a model is a fork of one model, not %d", forks)
		}
	}
	if r.MadeWith, _, err = str(m, "madeWith"); err != nil {
		return nil, err
	} else if utf8.RuneCountInString(r.MadeWith) > maxMadeWith {
		return nil, refuse("madeWith", "at most %d characters", maxMadeWith)
	}
	if r.License, ok, err = str(m, "license"); err != nil {
		return nil, err
	} else if !ok {
		r.License = CC0
	} else if !licences[r.License] {
		return nil, refuse("license", "is %q: CC0-1.0, CC-BY-4.0 or all-rights-reserved, spelled exactly", r.License)
	}
	if r.Visibility, ok, err = str(m, "visibility"); err != nil {
		return nil, err
	} else if !ok {
		r.Visibility = Public
	} else if !visibles[r.Visibility] {
		return nil, refuse("visibility", "is %q: public or private", r.Visibility)
	}
	if r.Author, _, err = str(m, "author"); err != nil {
		return nil, err
	}
	if r.Verdict, ok, err = str(m, "verdict"); err != nil {
		return nil, err
	} else if ok && !verdicts[r.Verdict] {
		return nil, refuse("verdict", "is %q: keep, drop or star", r.Verdict)
	}
	if r.JudgedBy, _, err = str(m, "judgedBy"); err != nil {
		return nil, err
	}
	if raw, ok := m["marks"]; ok {
		var ms []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &ms); err != nil {
			return nil, refuse("marks", "must be a list of {target, targetKind, note}")
		}
		for _, mm := range ms {
			k := Mark{Extra: extraOf(mm, "target", "targetKind", "note")}
			if _, ok := mm["targetKind"]; !ok {
				return nil, refuse("targetKind", "is missing: place or transition")
			}
			if k.TargetKind, _, err = str(mm, "targetKind"); err != nil || !targetKinds[k.TargetKind] {
				return nil, refuse("targetKind", "is %q: place or transition", k.TargetKind)
			}
			if k.Target, _, err = str(mm, "target"); err != nil || k.Target == "" {
				return nil, refuse("target", "must name a place or transition")
			}
			if k.Note, _, err = str(mm, "note"); err != nil || k.Note == "" {
				return nil, refuse("note", "a mark says something")
			} else if utf8.RuneCountInString(k.Note) > maxNote {
				return nil, refuse("note", "at most %d characters", maxNote)
			}
			r.Marks = append(r.Marks, k)
		}
	}
	if raw, ok := m["signature"]; ok {
		if err := json.Unmarshal(raw, &r.Signature); err != nil || r.Signature == nil {
			return nil, refuse("signature", "must be a Signature object")
		}
		if f, ok := r.Signature["signedFields"]; ok {
			list, ok := f.([]any)
			if !ok {
				return nil, refuse("signature", "signedFields must be a list of field names")
			}
			if len(list) == 0 {
				return nil, refuse("signature", "signedFields names no field: a signature over nothing proves nothing")
			}
			for _, x := range list {
				if _, ok := x.(string); !ok {
					return nil, refuse("signature", "signedFields must be a list of field names")
				}
			}
		}
	}
	return r, nil
}

// Map is the normalised record as a JSON object.
func (r *Record) Map() map[string]any {
	out := map[string]any{"@context": Context, "@type": Type, "modelCID": r.ModelCID,
		"license": r.License, "visibility": r.Visibility}
	if len(r.Context) > 0 {
		var c any
		_ = json.Unmarshal(r.Context, &c)
		out["@context"] = c
	}
	for k, v := range r.Extra {
		var x any
		_ = json.Unmarshal(v, &x)
		out[k] = x
	}
	if len(r.Model) > 0 {
		var x any
		_ = json.Unmarshal(r.Model, &x)
		out["model"] = x
	}
	if len(r.DerivedFrom) > 0 {
		ds := make([]any, len(r.DerivedFrom))
		for i, d := range r.DerivedFrom {
			e := withExtra(d.Extra)
			e["cid"], e["kind"] = d.CID, d.Kind
			if d.Note != "" {
				e["note"] = d.Note
			}
			ds[i] = e
		}
		out["derivedFrom"] = ds
	}
	for k, v := range map[string]string{"madeWith": r.MadeWith, "author": r.Author, "verdict": r.Verdict, "judgedBy": r.JudgedBy} {
		if v != "" {
			out[k] = v
		}
	}
	if len(r.Marks) > 0 {
		ms := make([]any, len(r.Marks))
		for i, k := range r.Marks {
			ms[i] = k.Map()
		}
		out["marks"] = ms
	}
	if r.Signature != nil {
		out["signature"] = r.Signature
	}
	return out
}

// MarshalJSON writes the normalised record.
func (r *Record) MarshalJSON() ([]byte, error) { return json.Marshal(r.Map()) }

// SignedFields is the list a signature on r covers.
func (r *Record) SignedFields() []string {
	if r.Signature != nil {
		if list, ok := r.Signature["signedFields"].([]any); ok {
			out := make([]string, 0, len(list))
			for _, x := range list {
				out = append(out, x.(string))
			}
			return out
		}
	}
	return DefaultSignedFields
}

// SigningPayload is the exact text a signature on r covers: the RFC 8785
// (JCS) canonical JSON of the signed fields that r holds.
func SigningPayload(r *Record) ([]byte, error) {
	m := r.Map()
	sub := map[string]any{}
	for _, f := range r.SignedFields() {
		if v, ok := m[f]; ok {
			sub[f] = v
		}
	}
	var b bytes.Buffer
	if err := jcs(&b, sub); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func jcs(b *bytes.Buffer, v any) error {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case string:
		jcsString(b, x)
	case float64:
		if x != x || x > 1.7976931348623157e308 || x < -1.7976931348623157e308 {
			return fmt.Errorf("record: a number JSON cannot hold")
		}
		if x == float64(int64(x)) && x < 1e21 && x > -1e21 {
			b.WriteString(strconv.FormatInt(int64(x), 10))
		} else {
			b.WriteString(strconv.FormatFloat(x, 'g', -1, 64))
		}
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return err
		}
		return jcs(b, f)
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := jcs(b, e); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		// RFC 8785: keys in the order of their UTF-16 code units.
		sort.Slice(keys, func(i, j int) bool { return lessUTF16(keys[i], keys[j]) })
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			jcsString(b, k)
			b.WriteByte(':')
			if err := jcs(b, x[k]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	default:
		raw, err := json.Marshal(x)
		if err != nil {
			return err
		}
		var y any
		if err := json.Unmarshal(raw, &y); err != nil {
			return err
		}
		return jcs(b, y)
	}
	return nil
}

func lessUTF16(a, b string) bool {
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	for i := 0; i < len(ua) && i < len(ub); i++ {
		if ua[i] != ub[i] {
			return ua[i] < ub[i]
		}
	}
	return len(ua) < len(ub)
}

// jcsString escapes as ECMAScript's JSON.stringify does: ", \ and the
// control characters, nothing else.
func jcsString(b *bytes.Buffer, s string) {
	b.WriteByte('"')
	for _, c := range s {
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 {
				fmt.Fprintf(b, `\u%04x`, c)
			} else {
				b.WriteRune(c)
			}
		}
	}
	b.WriteByte('"')
}

// Fork is the record a fork of parentCID starts with: the parent's licence
// and visibility (CC0 and public with no parent record), one fork edge,
// and madeWith and author as given. ModelCID is left for the caller to
// fill once the new net is sealed.
func Fork(parentCID string, parent *Record, madeWith, author string) *Record {
	r := &Record{DerivedFrom: []Derivation{{CID: parentCID, Kind: KindFork}},
		MadeWith: madeWith, Author: author, License: CC0, Visibility: Public, Extra: map[string]json.RawMessage{}}
	if parent != nil {
		r.License, r.Visibility = parent.License, parent.Visibility
	}
	return r
}

// ForkWarnings says what a person forking parent should know.
func ForkWarnings(parent *Record) []string {
	if parent == nil {
		return nil
	}
	switch parent.License {
	case AllRightsReserved:
		return []string{"its author has not granted reuse, so this fork may not be shared or published without their permission"}
	case CCBY:
		return []string{"a fork of a CC BY 4.0 model must credit its author"}
	}
	return nil
}

// LicenseURL is the licence's deed, or "" for all rights reserved.
func LicenseURL(id string) string {
	switch id {
	case CC0:
		return "https://creativecommons.org/publicdomain/zero/1.0/"
	case CCBY:
		return "https://creativecommons.org/licenses/by/4.0/"
	}
	return ""
}

// LicenseName is the licence's short human name.
func LicenseName(id string) string {
	switch id {
	case CC0:
		return "CC0 1.0"
	case CCBY:
		return "CC BY 4.0"
	case AllRightsReserved:
		return "All rights reserved"
	}
	return "no licence recorded"
}

// StorableOnServer refuses what pflow.xyz does not store: a private model,
// and one whose licence is not Creative Commons.
func (r *Record) StorableOnServer() error {
	if r.Visibility == Private {
		return refuse("visibility", "it is private: private models are never stored or shared")
	}
	if r.License != CC0 && r.License != CCBY {
		return refuse("license", "pflow.xyz stores only Creative Commons models (CC0 1.0 or CC BY 4.0)")
	}
	return nil
}

// ProvEmbed is what a model page's JSON-LD gains from the record:
// prov:wasDerivedFrom for each parent and the licence's URL.
func ProvEmbed(r *Record, base string) map[string]any {
	out := map[string]any{}
	if len(r.DerivedFrom) > 0 {
		ps := make([]any, len(r.DerivedFrom))
		for i, d := range r.DerivedFrom {
			ps[i] = map[string]any{"@id": strings.TrimRight(base, "/") + "/o/" + d.CID}
		}
		out["prov:wasDerivedFrom"] = ps
	}
	if u := LicenseURL(r.License); u != "" {
		out["license"] = u
	}
	return out
}
