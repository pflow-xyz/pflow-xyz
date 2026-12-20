// Package netschema holds the JSON Schema for a pflow net document, the
// format the editor, go-pflow and pflow-rs read and write, and that pflow.xyz
// serves at https://pflow.xyz/schema/net.json (cmd/webserver/net_schema.go).
//
// The schema document, net.schema.json, is dedicated to the public domain
// under CC0 1.0; this Go code is MIT like the rest of the repository.
// docs/net-schema.md says what each choice in it follows.
package netschema

import _ "embed"

// URL is the schema's $id and the address pflow.xyz serves it at.
const URL = "https://pflow.xyz/schema/net.json"

// ContentType is the media type the schema is served with.
const ContentType = "application/schema+json"

//go:embed net.schema.json
var schema []byte

// Bytes returns the schema document. The slice is shared: do not modify it.
func Bytes() []byte { return schema }
