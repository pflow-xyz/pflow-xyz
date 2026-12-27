package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pflow-xyz/pflow-xyz/internal/schemaversion"
)

func getSchemaPath(s *Server, method, path string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	return w
}

// useSchemaVersions serves every version as frozen or as a draft for one test.
func useSchemaVersions(t *testing.T, frozen bool) schemaversion.Version {
	t.Helper()
	saved := schemaVersions
	t.Cleanup(func() { schemaVersions = saved })
	schemaVersions = schemaversion.All()
	for i := range schemaVersions {
		schemaVersions[i].Frozen = frozen
	}
	return schemaVersions[0]
}

// A frozen version is served at /schema/v1 as pinned, for good, to any origin.
func TestFrozenSchemaVersionIsServedAsImmutable(t *testing.T) {
	v1 := useSchemaVersions(t, true)
	want, err := v1.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(t)
	for _, accept := range []string{"", "text/html"} { // one body, whoever asks
		w := getSchemaPath(s, "GET", "/schema/v1", "Accept", accept)
		if w.Code != http.StatusOK {
			t.Fatalf("Accept %q: status = %d, want 200", accept, w.Code)
		}
		if !bytes.Equal(w.Body.Bytes(), want) || schemaversion.Sum(w.Body.Bytes()) != v1.SHA256 {
			t.Errorf("Accept %q: the body is not the pinned version 1", accept)
		}
		for name, value := range map[string]string{
			"Content-Type":                "application/ld+json",
			"Cache-Control":               "public, max-age=31536000, immutable",
			"Access-Control-Allow-Origin": "*",
			"ETag":                        `"sha256-` + v1.SHA256 + `"`,
		} {
			if got := w.Header().Get(name); got != value {
				t.Errorf("Accept %q: %s = %q, want %q", accept, name, got, value)
			}
		}
	}
	if w := getSchemaPath(s, "GET", "/schema/v1", "If-None-Match", `"sha256-`+v1.SHA256+`"`); w.Code != http.StatusNotModified {
		t.Errorf("If-None-Match: status = %d, want 304", w.Code)
	}
	if w := getSchemaPath(s, "POST", "/schema/v1"); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: status = %d, want 405", w.Code)
	}
	if links := strings.Join(getSchemaPath(s, "GET", "/schema").Header().Values("Link"), ", "); !strings.Contains(links, `<https://pflow.xyz/schema/v1>; rel="latest-version"`) {
		t.Errorf("/schema does not link its frozen copy: %q", links)
	}
}

// A draft may still change, so nobody can fetch it and keep the wrong bytes.
func TestDraftAndUnknownSchemaVersionsAreNotServed(t *testing.T) {
	useSchemaVersions(t, false)
	s := newTestServer(t)
	for path, want := range map[string]string{"/schema/v1": "draft", "/schema/v99": "no such", "/schema/v1/": "no such", "/schema/v": "no such"} {
		w := getSchemaPath(s, "GET", path)
		if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s: %d %q, want a 404 that says %q", path, w.Code, w.Body.String(), want)
		}
		if cc := w.Header().Get("Cache-Control"); strings.Contains(cc, "immutable") {
			t.Errorf("%s: a refusal is cached as immutable", path)
		}
	}
	if links := strings.Join(getSchemaPath(s, "GET", "/schema").Header().Values("Link"), ", "); strings.Contains(links, "/schema/v") {
		t.Errorf("/schema links a draft: %q", links)
	}
}
