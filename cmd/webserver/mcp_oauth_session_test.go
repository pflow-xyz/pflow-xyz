package main

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Connecting needs no sign-in; signing in again is one tap; a sign-in lasts.
// (mcp_oauth.go, the header comment.)

const sessionRedirect = "https://claude.ai/api/mcp/auth_callback"

// TestMCPOAuthAnonymousConnect: initialize, tools/list and an open tool work
// with no token at all; only the account tools answer 401 with the challenge
// that sends the client to discovery.
func TestMCPOAuthAnonymousConnect(t *testing.T) {
	s := scopeServer(t)
	rec := mcpPost(t, s, "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"protocolVersion"`) {
		t.Fatalf("initialize: %d %s", rec.Code, rec.Body)
	}
	rec = mcpPost(t, s, "", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	for _, name := range []string{"pflow_info", "pflow_save", "pflow_tabs"} {
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"`+name+`"`) {
			t.Fatalf("tools/list without a token should list %s: %d", name, rec.Code)
		}
	}
	rec = mcpPost(t, s, "", toolCall("pflow_info", `{"net":`+mcpNet+`}`))
	if rec.Code != 200 || strings.Contains(rec.Body.String(), `"isError":true`) {
		t.Fatalf("pflow_info without a token: %d %s", rec.Code, rec.Body)
	}
	// an expired token on an open tool is ignored, not a sign-in prompt
	expired := s.mcpOAuth.sign("pfa", accessClaims{mcpIdentity: mcpIdentity{Provider: "github", ID: "1"}, Aud: testOrigin + "/mcp", Exp: time.Now().Add(-time.Hour).Unix()})
	if rec := mcpPost(t, s, expired, toolCall("pflow_info", `{"net":`+mcpNet+`}`)); rec.Code != 200 {
		t.Fatalf("open tool with an expired token: %d", rec.Code)
	}
	for tool, scope := range map[string]string{"pflow_save": "pflow:save", "pflow_tabs": "pflow:tabs", "pflow_show": "pflow:tabs"} {
		rec := mcpPost(t, s, "", toolCall(tool, `{}`))
		h := rec.Header().Get("WWW-Authenticate")
		if rec.Code != 401 || !strings.Contains(h, `resource_metadata="`+testOrigin+protectedMetaPath+`/mcp"`) || !strings.Contains(h, `scope="`+scope+`"`) {
			t.Fatalf("%s without a token: %d %q", tool, rec.Code, h)
		}
	}
}

// authorizeFlow is the client's half of a sign-in: a registered client and
// an authorize request, answered with the consent page.
type authorizeFlow struct {
	clientID, verifier string
	consent            *httptest.ResponseRecorder
	nonce              *http.Cookie
}

func startAuthorize(t *testing.T, s *Server, scope string, cookies ...*http.Cookie) authorizeFlow {
	t.Helper()
	clientID := s.mcpOAuth.sign("pfd", registeredClient{Redirects: []string{sessionRedirect}})
	verifier, challenge := pkce()
	q := url.Values{"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {sessionRedirect}, "code_challenge": {challenge},
		"code_challenge_method": {"S256"}, "state": {"st"}, "scope": {scope}, "resource": {testOrigin + "/mcp"}}
	req := httptest.NewRequest("GET", mcpAuthorizePath+"?"+q.Encode(), nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := serve(t, s, req)
	if rec.Code != 200 {
		t.Fatalf("authorize: %d %s", rec.Code, rec.Body)
	}
	f := authorizeFlow{clientID: clientID, verifier: verifier, consent: rec}
	for _, c := range rec.Result().Cookies() {
		if c.Name == mcpAuthCookie {
			f.nonce = c
		}
	}
	if f.nonce == nil {
		t.Fatal("authorize set no nonce cookie")
	}
	return f
}

// link finds a consent-page button by its path.
func (f authorizeFlow) link(path string) string {
	m := regexp.MustCompile(`href="(` + regexp.QuoteMeta(path) + `\?req=[^"]+)"`).FindStringSubmatch(f.consent.Body.String())
	if m == nil {
		return ""
	}
	return html.UnescapeString(m[1])
}

// githubSignIn completes the flow through GitHub and returns the remembered
// sign-in cookie the callback set.
func githubSignIn(t *testing.T, s *Server, f authorizeFlow) *http.Cookie {
	t.Helper()
	var login string
	for _, m := range regexp.MustCompile(`href="(/auth/mcp/login\?req=[^"]+)"`).FindAllStringSubmatch(f.consent.Body.String(), -1) {
		u, _ := url.Parse(html.UnescapeString(m[1]))
		var p pendingRequest
		if s.mcpOAuth.open("pfp", u.Query().Get("req"), &p) && p.Provider == "github" {
			login = u.String()
		}
	}
	rec := serve(t, s, httptest.NewRequest("GET", login, nil))
	to, _ := url.Parse(rec.Header().Get("Location"))
	cb := httptest.NewRequest("GET", githubCallbackPath+"?"+url.Values{"code": {"gh-code"}, "state": {to.Query().Get("state")}}.Encode(), nil)
	cb.AddCookie(f.nonce)
	rec = serve(t, s, cb)
	if rec.Code != 302 {
		t.Fatalf("callback: %d %s", rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == mcpRememberCookie {
			if !c.HttpOnly || c.Path != "/auth/mcp/" || c.MaxAge < 89*24*3600 || !c.Secure || c.SameSite != http.SameSiteLaxMode {
				t.Fatalf("remember cookie attributes: %+v", c)
			}
			return c
		}
	}
	t.Fatal("a provider sign-in should remember who signed in")
	return nil
}

func continueWith(t *testing.T, s *Server, link string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("GET", link, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	return serve(t, s, req)
}

// TestMCPOAuthRememberedSignInSkipsTheProvider: after one GitHub sign-in, a
// reconnect from the same browser is one tap, with no GitHub round trip, and
// its token is as good as the first (the step-up to pflow:tabs included).
func TestMCPOAuthRememberedSignInSkipsTheProvider(t *testing.T) {
	s := scopeServer(t)
	first := startAuthorize(t, s, mcpScopeSave)
	if first.link(mcpContinuePath) != "" {
		t.Fatal("a browser with no remembered sign-in gets no Continue-as button")
	}
	who := githubSignIn(t, s, first)

	again := startAuthorize(t, s, mcpScopeSave+" "+mcpScopeTabs, who)
	body := again.consent.Body.String()
	link := again.link(mcpContinuePath)
	if link == "" || !strings.Contains(body, "Continue as @octo (GitHub)") || !strings.Contains(body, "Continue with GitHub") {
		t.Fatalf("consent page with a remembered sign-in: %s", body)
	}
	rec := continueWith(t, s, link, again.nonce, who)
	back, _ := url.Parse(rec.Header().Get("Location"))
	if rec.Code != 302 || !strings.HasPrefix(back.String(), sessionRedirect) || back.Query().Get("state") != "st" || back.Query().Get("iss") != testOrigin || back.Query().Get("code") == "" {
		t.Fatalf("continue: %d %s", rec.Code, back)
	}
	renewed := false
	for _, c := range rec.Result().Cookies() {
		renewed = renewed || (c.Name == mcpRememberCookie && c.MaxAge > 0)
	}
	if !renewed {
		t.Fatal("using the remembered sign-in renews it")
	}
	tok := tokenCall(t, s, url.Values{"grant_type": {"authorization_code"}, "code": {back.Query().Get("code")}, "redirect_uri": {sessionRedirect},
		"client_id": {again.clientID}, "code_verifier": {again.verifier}})
	if scopeOf(tok) != "pflow:save pflow:tabs" {
		t.Fatalf("token from continue: %v", tok)
	}
	if res := saveWith(t, s, tok["access_token"].(string)); res["author"] != "octo" {
		t.Fatalf("save as the remembered person: %v", res)
	}
	if rec := mcpPost(t, s, tok["access_token"].(string), toolCall("pflow_tabs", `{}`)); rec.Code != 200 {
		t.Fatalf("tab tool after the one-tap step-up: %d %s", rec.Code, rec.Body)
	}
}

// TestMCPOAuthRememberedSignInRefuses: the Continue button is bound to the
// browser that asked, to the person it named, and to an unexpired cookie.
func TestMCPOAuthRememberedSignInRefuses(t *testing.T) {
	s := scopeServer(t)
	who := githubSignIn(t, s, startAuthorize(t, s, mcpScopeSave))
	f := startAuthorize(t, s, mcpScopeSave, who)
	link := f.link(mcpContinuePath)

	other := startAuthorize(t, s, mcpScopeSave, who) // another request's nonce
	someoneElse := &http.Cookie{Name: mcpRememberCookie, Value: s.mcpOAuth.sign("pfw", rememberClaims{mcpIdentity: mcpIdentity{Provider: "github", ID: "7", Name: "eve"}, Exp: time.Now().Add(time.Hour).Unix()})}
	forged := &http.Cookie{Name: mcpRememberCookie, Value: "pfw.e30.AAAA"}
	for name, cookies := range map[string][]*http.Cookie{
		"no nonce cookie (a link opened elsewhere)": {who},
		"another request's nonce":                   {other.nonce, who},
		"no remembered sign-in":                     {f.nonce},
		"a different person remembered":             {f.nonce, someoneElse},
		"a forged remembered sign-in":               {f.nonce, forged},
	} {
		if rec := continueWith(t, s, link, cookies...); rec.Code != 400 || rec.Header().Get("Location") != "" {
			t.Fatalf("%s: %d %s", name, rec.Code, rec.Header().Get("Location"))
		}
	}
	// a provider button's request is not a Continue request
	if rec := continueWith(t, s, strings.Replace(f.link(mcpLoginPath), mcpLoginPath, mcpContinuePath, 1), f.nonce, who); rec.Code != 400 {
		t.Fatalf("login request at continue: %d", rec.Code)
	}
	// an expired or forged cookie gets the ordinary page
	for _, c := range []*http.Cookie{forged, {Name: mcpRememberCookie, Value: s.mcpOAuth.sign("pfw", rememberClaims{mcpIdentity: mcpIdentity{Provider: "github", ID: "42"}, Exp: time.Now().Add(-time.Minute).Unix()})}} {
		if startAuthorize(t, s, mcpScopeSave, c).link(mcpContinuePath) != "" {
			t.Fatal("an expired or forged remembered sign-in offers no Continue button")
		}
	}
	// a provider that is no longer offered is not remembered
	google := &http.Cookie{Name: mcpRememberCookie, Value: s.mcpOAuth.sign("pfw", rememberClaims{mcpIdentity: mcpIdentity{Provider: "google", ID: "g-1"}, Exp: time.Now().Add(time.Hour).Unix()})}
	if !strings.Contains(startAuthorize(t, s, mcpScopeSave, google).consent.Body.String(), "Continue as your Google account") {
		t.Fatal("a remembered Google sign-in is named as such")
	}
	s.mcpOAuth.providers = s.mcpOAuth.providers[:1]
	if startAuthorize(t, s, mcpScopeSave, google).link(mcpContinuePath) != "" {
		t.Fatal("a remembered sign-in with a provider that is off offers no button")
	}
}

// TestMCPOAuthRefreshLastsAndSurvivesARestart: a refresh token works for 90
// days from its last use, through a restart, and a just-rotated one is
// accepted within the grace window (a racing retry), not taken as theft.
func TestMCPOAuthRefreshLastsAndSurvivesARestart(t *testing.T) {
	s, _ := oauthServer(t)
	tok := signIn(t, s, "github", "gh-code")
	clock := time.Now()
	s.mcpOAuth.now = func() time.Time { return clock }

	// 89 days idle: still good
	clock = clock.Add(89 * 24 * time.Hour)
	next := tokenCall(t, s, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tok["refresh_token"].(string)}})
	if next["access_token"] == nil {
		t.Fatalf("refresh after 89 days: %v", next)
	}
	// the same (now old) token again, a second later: a race, so it is honoured
	clock = clock.Add(time.Second)
	race := tokenCall(t, s, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tok["refresh_token"].(string)}})
	if race["access_token"] == nil {
		t.Fatalf("a racing refresh within the grace window: %v", race)
	}
	// both answers are the current generation, so either keeps the sign-in alive
	var a, b refreshClaims
	s.mcpOAuth.open("pfr", next["refresh_token"].(string), &a)
	s.mcpOAuth.open("pfr", race["refresh_token"].(string), &b)
	if a.Gen != 2 || b.Gen != 2 {
		t.Fatalf("generations %d %d, want 2 2", a.Gen, b.Gen)
	}

	// restart: a new server on the same data dir, same signing key and families
	env := map[string]string{"GITHUB_CLIENT_ID": "gh-id", "GITHUB_CLIENT_SECRET": "gh-secret", "MCP_PUBLIC_URL": testOrigin}
	dir := strings.TrimSuffix(s.mcpOAuth.stateFile, "/mcp-oauth/refresh.json")
	o2 := newMCPOAuth(func(k string) string { return env[k] }, dir)
	o2.now = func() time.Time { return clock }
	s2 := &Server{storage: s.storage, mcpOAuth: o2}
	after := tokenCall(t, s2, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {race["refresh_token"].(string)}})
	if after["access_token"] == nil {
		t.Fatalf("refresh after a restart: %v", after)
	}
	if rec := mcpPost(t, s2, after["access_token"].(string), toolCall("pflow_save", `{"net":`+mcpNet+`}`)); rec.Code != 200 {
		t.Fatalf("save after a restart: %d", rec.Code)
	}
	// the old generation, past the grace window, revokes the family
	clock = clock.Add(mcpRefreshGrace + time.Second)
	if got := tokenCall(t, s2, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {next["refresh_token"].(string)}}); got["error"] != "invalid_grant" {
		t.Fatalf("a stale replay past the grace window: %v", got)
	}
	if got := tokenCall(t, s2, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {after["refresh_token"].(string)}}); got["error"] != "invalid_grant" {
		t.Fatalf("the family should be revoked: %v", got)
	}

	// and 91 days idle is too long
	s3, _ := oauthServer(t)
	tok3 := signIn(t, s3, "github", "gh-code")
	late := time.Now().Add(91 * 24 * time.Hour)
	s3.mcpOAuth.now = func() time.Time { return late }
	if got := tokenCall(t, s3, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tok3["refresh_token"].(string)}}); got["error"] != "invalid_grant" {
		t.Fatalf("refresh after 91 days: %v", got)
	}
}
