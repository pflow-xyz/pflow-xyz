// Package schemaversion holds the numbered, immutable copies of the JSON-LD
// context pflow.xyz serves at /schema.
//
// /schema is the latest context and its bytes are public/schema. Version N is
// those bytes with two lines added after the opening brace, which JSON-LD
// ignores (it reads only @context):
//
//	"schemaVersion": N,
//	"sealVersion": M,
//
// M is the sealing contract (internal/seal) that gives a net its CID under
// that version, so a saved copy of the file says how its CIDs are computed.
//
// A version is a draft until it is frozen. A draft follows public/schema and is
// not served. A frozen one never changes again: versions.json pins its sha256
// and Refresh refuses to rewrite it. See docs/COMPATIBILITY.md.
package schemaversion

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
)

//go:embed versions.json v*.jsonld
var files embed.FS

// Version is one numbered context.
type Version struct {
	Number int    `json:"version"`
	Seal   int    `json:"seal_version"`
	SHA256 string `json:"sha256"`
	Frozen bool   `json:"frozen"`
}

// File is the version's file name in this package.
func (v Version) File() string { return fmt.Sprintf("v%d.jsonld", v.Number) }

// Path is where the server serves the version once it is frozen.
func (v Version) Path() string { return fmt.Sprintf("/schema/v%d", v.Number) }

// Bytes returns the version's document.
func (v Version) Bytes() ([]byte, error) { return files.ReadFile(v.File()) }

var all = func() []Version {
	raw, err := files.ReadFile("versions.json")
	if err != nil {
		panic(err)
	}
	var vs []Version
	if err := json.Unmarshal(raw, &vs); err != nil {
		panic("internal/schemaversion/versions.json: " + err.Error())
	}
	return vs
}()

// All returns every version, oldest first.
func All() []Version { return append([]Version(nil), all...) }

// Derive makes version number's document from the published context's bytes.
func Derive(published []byte, number, seal int) ([]byte, error) {
	open := []byte("{\n")
	if !bytes.HasPrefix(published, open) || !json.Valid(published) {
		return nil, errors.New("the published context is not a JSON object that starts with \"{\" on a line of its own")
	}
	head := fmt.Sprintf("{\n  \"schemaVersion\": %d,\n  \"sealVersion\": %d,\n", number, seal)
	return append([]byte(head), published[len(open):]...), nil
}

// Sum is the hex sha256 versions.json pins.
func Sum(doc []byte) string {
	s := sha256.Sum256(doc)
	return hex.EncodeToString(s[:])
}

// Refresh brings the last version up to the published context and the sealing
// contract in force, and freezes it when freeze is set. A frozen version is
// never rewritten: when the context or the contract has moved on from it, the
// next number is started as a draft. It returns the new list and the last
// version's document.
func Refresh(vs []Version, published []byte, seal int, freeze bool) ([]Version, []byte, error) {
	vs = append([]Version(nil), vs...)
	if len(vs) == 0 {
		vs = []Version{{Number: 1}}
	}
	last := &vs[len(vs)-1]
	if last.Frozen {
		doc, err := Derive(published, last.Number, seal)
		if err != nil {
			return nil, nil, err
		}
		if Sum(doc) == last.SHA256 {
			return vs, doc, nil
		}
		vs = append(vs, Version{Number: last.Number + 1})
		last = &vs[len(vs)-1]
	}
	doc, err := Derive(published, last.Number, seal)
	if err != nil {
		return nil, nil, err
	}
	last.Seal, last.SHA256, last.Frozen = seal, Sum(doc), freeze
	return vs, doc, nil
}
