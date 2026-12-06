package main

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/pflow-xyz/pflow-xyz/internal/auth"
)

// stubVerifier stands in for GitHub's token check: "good" and "other" are two users.
type stubVerifier struct{ down bool }

func (v stubVerifier) Verify(_ context.Context, token string) (*auth.GitHubUserInfo, error) {
	if v.down {
		return nil, auth.ErrVerifierUnavailable
	}
	switch token {
	case "good":
		return &auth.GitHubUserInfo{ID: "42", UserName: "Octo"}, nil
	case "other":
		return &auth.GitHubUserInfo{ID: "43", UserName: "someone"}, nil
	}
	return nil, auth.ErrInvalidToken
}

// do sends one request through the server's router.
func do(t *testing.T, s *Server, method, path, token, body string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

// The server makes no model calls (removed 2026-12-06): people bring their own AI
// over /mcp. The old /api/llm/* routes are gone, not merely switched off.
func TestNoModelRoutes(t *testing.T) {
	s := &Server{}
	for _, p := range []string{"/api/llm/status", "/api/llm/draft", "/api/llm/turn"} {
		for _, m := range []string{"GET", "POST"} {
			rec := do(t, s, m, p, "", "{}")
			if rec.Code == 200 || strings.Contains(rec.Body.String(), "enabled") {
				t.Errorf("%s %s answered %d %q: the route should be gone", m, p, rec.Code, rec.Body.String())
			}
		}
	}
}

// No served code, Go or browser, names a model provider's endpoint or the old proxy.
func TestNoModelEndpointsInSource(t *testing.T) {
	bad := regexp.MustCompile(`(?i)generativelanguage\.googleapis|api\.openai\.com|api\.anthropic\.com|/api/llm/`)
	for _, root := range []string{".", "../../public", "../../internal"} {
		filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if strings.Contains(p, "vendor") || strings.HasSuffix(p, "internal/static/public") || d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if ext := filepath.Ext(p); ext != ".go" && ext != ".js" && ext != ".mjs" && ext != ".html" {
				return nil
			}
			if strings.HasSuffix(p, "no_llm_test.go") {
				return nil
			}
			b, _ := os.ReadFile(p)
			if loc := bad.FindIndex(b); loc != nil {
				t.Errorf("%s names a model endpoint: %q", p, b[loc[0]:loc[1]])
			}
			return nil
		})
	}
}
