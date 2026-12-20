package main

import (
	"net/http"

	"github.com/pflow-xyz/pflow-xyz/internal/netschema"
)

// netSchemaPath is where the JSON Schema for a net document is served. Its
// $id is netschema.URL, this path on https://pflow.xyz.
const netSchemaPath = "/schema/net.json"

// netSchemaLink is the Link header value that points a reader of the JSON-LD
// context, or of the reference page, at the JSON Schema for the documents that
// use it. The context itself is served unchanged.
const netSchemaLink = `<` + netschema.URL + `>; rel="describedby"; type="` + netschema.ContentType + `"`

// handleNetSchema serves the JSON Schema for a net (internal/netschema,
// docs/net-schema.md). The body is the same for every client, so it does not
// vary on Accept; it is short-cached, since the URL is stable and the document
// may gain descriptions between deploys.
func (s *Server) handleNetSchema(w http.ResponseWriter, r *http.Request) {
	if s.handleCORS(w, r) {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD, OPTIONS")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", netschema.ContentType)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write(netschema.Bytes())
}
