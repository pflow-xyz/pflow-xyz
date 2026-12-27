package main

import (
	"bytes"
	"fmt"
	"net/http"
	"time"

	"github.com/pflow-xyz/pflow-xyz/internal/schemaversion"
)

// schemaVersionPrefix starts the path of every numbered context: /schema/v1.
const schemaVersionPrefix = "/schema/v"

// schemaVersions are the numbered contexts this server knows. A test replaces
// it to serve a version as it will be once frozen.
var schemaVersions = schemaversion.All()

// handleSchemaVersion serves a frozen context, /schema/v1, with headers that
// let a client keep it for good. A draft may still change, so it is not served:
// a copy taken from here has to stay right.
func (s *Server) handleSchemaVersion(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions && s.handleCORS(w, r) {
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD, OPTIONS")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	for _, v := range schemaVersions {
		if v.Path() != r.URL.Path {
			continue
		}
		if !v.Frozen {
			http.Error(w, fmt.Sprintf("schema version %d is a draft and is not published yet; the current context is https://pflow.xyz/schema", v.Number), http.StatusNotFound)
			return
		}
		doc, err := v.Bytes()
		if err != nil {
			http.Error(w, fmt.Sprintf("schema version unavailable: %v", err), http.StatusInternalServerError)
			return
		}
		// The same answer for every origin, so a cached copy serves them all.
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "application/ld+json")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("ETag", `"sha256-`+v.SHA256+`"`)
		w.Header().Add("Link", `<https://pflow.xyz/schema>; rel="latest-version"`)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(doc))
		return
	}
	http.Error(w, "no such schema version; the current context is https://pflow.xyz/schema", http.StatusNotFound)
}
