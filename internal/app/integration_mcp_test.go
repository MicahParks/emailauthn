//go:build integration

package app_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/resource"
)

const (
	agentHost     = "agent.example"
	agentClient   = "https://agent.example/client.json"
	agentRedirect = "http://127.0.0.1:53124/callback"
	agentName     = "Test Agent"
)

var (
	read      = dashboardv1.ConnectionScope_CONNECTION_SCOPE_READ
	write     = dashboardv1.ConnectionScope_CONNECTION_SCOPE_WRITE
	readWrite = []dashboardv1.ConnectionScope{read, write}
)

func noRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

func newFakeAgentHost(t *testing.T) *httptest.Server {
	document := func(id, name, method string) []byte {
		body, err := json.Marshal(map[string]any{
			"client_id":                  id,
			"client_name":                name,
			"client_uri":                 "https://" + agentHost,
			"redirect_uris":              []string{"http://127.0.0.1/callback", "https://" + agentHost + "/callback"},
			"grant_types":                []string{"authorization_code", "refresh_token"},
			"token_endpoint_auth_method": method,
		})
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	keyed := func(path string, keys map[string]any) []byte {
		fields := map[string]any{
			"client_id":                  "https://" + agentHost + path,
			"client_name":                agentName,
			"redirect_uris":              []string{"http://127.0.0.1/callback"},
			"token_endpoint_auth_method": "private_key_jwt",
		}
		maps.Copy(fields, keys)
		body, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	keySet, err := json.Marshal(agentKeySet())
	if err != nil {
		t.Fatal(err)
	}
	documents := map[string][]byte{
		"/keyed.json":        keyed("/keyed.json", map[string]any{"jwks": agentKeySet()}),
		"/keyed-uri.json":    keyed("/keyed-uri.json", map[string]any{"jwks_uri": "https://" + agentHost + "/jwks.json"}),
		"/jwks.json":         keySet,
		"/client.json":       document(agentClient, agentName, "none"),
		"/other.json":        document(agentClient, agentName, "none"),
		"/nameless.json":     document("https://"+agentHost+"/nameless.json", " ", "none"),
		"/confidential.json": document("https://"+agentHost+"/confidential.json", agentName, "private_key_jwt"),
		"/huge.json":         document("https://"+agentHost+"/huge.json", strings.Repeat("a", 20<<10), "none"),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved.json" {
			http.Redirect(w, r, "/client.json", http.StatusFound)
			return
		}
		body, ok := documents[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	return server
}

type agent struct {
	h         *harness
	id        string
	client    *http.Client
	verifier  string
	challenge string
}

var agentKey = sync.OnceValue(func() *ecdsa.PrivateKey {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	return key
})

func agentKeySet() map[string]any {
	point, err := agentKey().PublicKey.Bytes()
	if err != nil {
		panic(err)
	}
	return map[string]any{"keys": []map[string]string{{
		"kty": "EC", "crv": "P-256", "kid": "agent-1", "use": "sig", "alg": "ES256",
		"x": base64.RawURLEncoding.EncodeToString(point[1:33]), "y": base64.RawURLEncoding.EncodeToString(point[33:]),
	}}}
}

func (a *agent) assertion(key *ecdsa.PrivateKey, change func(jwt.MapClaims)) string {
	a.h.t.Helper()
	now := a.h.clock.Now()
	claims := jwt.MapClaims{
		"iss": a.id, "sub": a.id, "aud": a.h.api + "/oauth/token",
		"iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "jti": rand.Text(),
	}
	if change != nil {
		change(claims)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = "agent-1"
	signed, err := token.SignedString(key)
	if err != nil {
		a.h.t.Fatal(err)
	}
	return signed
}

func withAssertion(form url.Values, assertion string) url.Values {
	form = maps.Clone(form)
	form.Del("client_id")
	form.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
	form.Set("client_assertion", assertion)
	return form
}

func (h *harness) agent() *agent {
	verifier := strings.Repeat("verifier", 6)
	sum := sha256.Sum256([]byte(verifier))
	return &agent{
		h:         h,
		id:        agentClient,
		client:    &http.Client{CheckRedirect: noRedirect},
		verifier:  verifier,
		challenge: base64.RawURLEncoding.EncodeToString(sum[:]),
	}
}

func (a *agent) params() url.Values {
	return url.Values{
		"response_type":         {"code"},
		"client_id":             {a.id},
		"redirect_uri":          {agentRedirect},
		"code_challenge":        {a.challenge},
		"code_challenge_method": {"S256"},
		"state":                 {"st4te"},
		"scope":                 {"read write"},
		"resource":              {a.h.server.URL + "/mcp"},
	}
}

func (a *agent) authorize(params url.Values) (*http.Response, string) {
	a.h.t.Helper()
	resp, err := a.client.Get(a.h.api + "/oauth/authorize?" + params.Encode())
	if err != nil {
		a.h.t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, string(body)
}

func consentRequest(resp *http.Response) (string, bool) {
	location, err := url.Parse(resp.Header.Get("Location"))
	if resp.StatusCode != http.StatusFound || err != nil || location.Path != "/dashboard/connect" || location.Query().Get("request") == "" {
		return "", false
	}
	return "authorizations/" + location.Query().Get("request"), true
}

func (a *agent) begin(params url.Values) string {
	a.h.t.Helper()
	resp, body := a.authorize(params)
	name, ok := consentRequest(resp)
	if !ok {
		a.h.t.Fatalf("authorize answered %d %q: %s", resp.StatusCode, resp.Header.Get("Location"), body)
	}
	return name
}

func (a *agent) approve(b *browser, scopes ...dashboardv1.ConnectionScope) url.Values {
	a.h.t.Helper()
	approved, err := b.console().connections.ApproveAuthorization(a.h.ctx, dashboardv1.ApproveAuthorizationRequest_builder{
		Name:   proto.String(a.begin(a.params())),
		Scopes: scopes,
	}.Build())
	if err != nil {
		a.h.t.Fatal(err)
	}
	target, err := url.Parse(approved.GetRedirectUri())
	if err != nil || !strings.HasPrefix(approved.GetRedirectUri(), agentRedirect+"?") {
		a.h.t.Fatalf("approval redirects to %q (%v)", approved.GetRedirectUri(), err)
	}
	return target.Query()
}

func (a *agent) token(form url.Values) (int, map[string]any) {
	a.h.t.Helper()
	resp, err := http.PostForm(a.h.api+"/oauth/token", form)
	if err != nil {
		a.h.t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		a.h.t.Fatalf("token endpoint answered %d with no JSON: %v", resp.StatusCode, err)
	}
	wantChallenge(a.h.t, resp)
	return resp.StatusCode, body
}

func wantChallenge(t *testing.T, resp *http.Response) {
	t.Helper()
	challenge := resp.Header.Get("WWW-Authenticate")
	if (resp.StatusCode == http.StatusUnauthorized) != (challenge != "") || (challenge != "" && challenge != `Basic realm="MCP"`) {
		t.Fatalf("a %d answered with WWW-Authenticate %q", resp.StatusCode, challenge)
	}
}

func (a *agent) exchange(code string) url.Values {
	return url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {a.id},
		"code":          {code},
		"code_verifier": {a.verifier},
		"redirect_uri":  {agentRedirect},
		"resource":      {a.h.server.URL + "/mcp"},
	}
}

func (a *agent) refresh(token string) (int, map[string]any) {
	return a.token(url.Values{"grant_type": {"refresh_token"}, "client_id": {a.id}, "refresh_token": {token}})
}

func (a *agent) connect(b *browser, scopes ...dashboardv1.ConnectionScope) (access, refresh string) {
	a.h.t.Helper()
	status, body := a.token(a.exchange(a.approve(b, scopes...).Get("code")))
	if status != http.StatusOK {
		a.h.t.Fatalf("token exchange answered %d %v", status, body)
	}
	return body["access_token"].(string), body["refresh_token"].(string)
}

func (h *harness) mcpPost(token string, headers map[string]string, body string) (*http.Response, string) {
	h.t.Helper()
	req, err := http.NewRequest(http.MethodPost, h.server.URL+"/mcp", strings.NewReader(body))
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, string(raw)
}

func (h *harness) legacy(token, method, params string) (*http.Response, string) {
	return h.mcpPost(token, map[string]string{"MCP-Protocol-Version": "2025-06-18"}, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":%q,"params":%s}`, method, params))
}

func (h *harness) accepted(token string) bool {
	h.t.Helper()
	resp, _ := h.legacy(token, "tools/list", "{}")
	return resp.StatusCode != http.StatusUnauthorized
}

func (h *harness) session(token string) *mcp.ClientSession {
	h.t.Helper()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "harness", Version: "1"}, nil).Connect(h.ctx, &mcp.StreamableClientTransport{
		Endpoint:             h.server.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: keyTransport{key: token}},
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() { _ = session.Close() })
	return session
}

func call(ctx context.Context, session *mcp.ClientSession, name string, arguments map[string]any) (string, error) {
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		return "", err
	}
	text := ""
	for _, content := range result.Content {
		if part, ok := content.(*mcp.TextContent); ok {
			text += part.Text
		}
	}
	if result.IsError {
		return "", fmt.Errorf("tool error: %s", text)
	}
	return text, nil
}

func wantToolError(t *testing.T, err error, fragment string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), fragment) {
		t.Fatalf("error = %v, want one containing %q", err, fragment)
	}
}

func mcpOn(cfg *config.Config) {
	cfg.MCP.Enabled = true
}

func TestMCPFromConfiguration(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	enabled := func() bool {
		t.Helper()
		resp, err := h.browser().instance.GetInstance(h.ctx, &dashboardv1.GetInstanceRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetInstance().GetMcp().GetEnabled()
	}
	endpoints := map[string]func() int{
		"/mcp": func() int {
			resp, _ := h.mcpPost("", nil, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
			return resp.StatusCode
		},
		"authorization server metadata": func() int {
			resp, err := http.Get(h.server.URL + "/.well-known/oauth-authorization-server")
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			return resp.StatusCode
		},
		"protected resource metadata": func() int {
			resp, err := http.Get(h.server.URL + "/.well-known/oauth-protected-resource/mcp")
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			return resp.StatusCode
		},
		"authorize": func() int {
			resp, _ := h.agent().authorize(h.agent().params())
			return resp.StatusCode
		},
		"token": func() int {
			resp, err := http.PostForm(h.api+"/oauth/token", url.Values{"grant_type": {"refresh_token"}})
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			return resp.StatusCode
		},
	}
	wantOff := func(when string) {
		t.Helper()
		for name, answer := range endpoints {
			if got := answer(); got != http.StatusNotFound {
				t.Errorf("%s: %s answered %d, want 404", when, name, got)
			}
		}
	}

	if enabled() {
		t.Fatal("an instance without EMAILAUTHN_MCP_ENABLED reports the MCP server on")
	}
	wantOff("by default")

	h.restart(mcpOn)
	if !enabled() {
		t.Fatal("an instance with EMAILAUTHN_MCP_ENABLED reports the MCP server off")
	}
	for name, answer := range endpoints {
		if got := answer(); got == http.StatusNotFound {
			t.Errorf("on: %s answered 404", name)
		}
	}
	agent := h.agent()
	access, _ := agent.connect(w.owner, dashboardv1.ConnectionScope_CONNECTION_SCOPE_WRITE)
	if !h.accepted(access) {
		t.Fatal("a fresh connection's token was refused")
	}
	pending := agent.begin(agent.params())

	h.restart(nil)
	wantOff("turned off")
	if resp, _ := h.legacy(access, "tools/list", "{}"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("a connection's token reached /mcp while it was off: %d", resp.StatusCode)
	}
	_, err := w.console.connections.ApproveAuthorization(h.ctx, dashboardv1.ApproveAuthorizationRequest_builder{Name: proto.String(pending)}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	listed, err := w.console.connections.ListConnections(h.ctx, &dashboardv1.ListConnectionsRequest{})
	if err != nil || len(listed.GetConnections()) != 1 {
		t.Fatalf("turning it off lost the connection: %v %v", listed, err)
	}

	h.restart(mcpOn)
	if !h.accepted(access) {
		t.Fatal("the connection did not work again once turned back on")
	}
}

func TestMCPDiscovery(t *testing.T) {
	h := newHarness(t, mcpOn)
	w := h.workspace()
	base := h.server.URL
	getJSON := func(path string) map[string]any {
		t.Helper()
		resp, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var body map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || resp.StatusCode != http.StatusOK || resp.Header.Get("Access-Control-Allow-Origin") != "*" {
			t.Fatalf("%s answered %d (%v)", path, resp.StatusCode, err)
		}
		return body
	}

	metadataURL := base + "/.well-known/oauth-protected-resource/mcp"
	for name, token := range map[string]string{
		"no token":           "",
		"garbage":            "ea_at_garbage",
		"a secret key":       w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET),
		"the session cookie": cookie(t, w.owner, h.api, "ea_access"),
	} {
		t.Run(name, func(t *testing.T) {
			resp, _ := h.legacy(token, "tools/list", "{}")
			if challenge := resp.Header.Get("WWW-Authenticate"); resp.StatusCode != http.StatusUnauthorized || !strings.Contains(challenge, `resource_metadata="`+metadataURL+`"`) {
				t.Fatalf("answered %d with challenge %q", resp.StatusCode, challenge)
			}
		})
	}

	for _, path := range []string{"/.well-known/oauth-protected-resource/mcp", "/.well-known/oauth-protected-resource"} {
		resource := getJSON(path)
		if resource["resource"] != base+"/mcp" || fmt.Sprint(resource["authorization_servers"]) != "["+base+"]" || fmt.Sprint(resource["scopes_supported"]) != "[read write]" {
			t.Fatalf("%s is %v", path, resource)
		}
	}
	server := getJSON("/.well-known/oauth-authorization-server")
	for key, want := range map[string]any{
		"issuer":                                         base,
		"authorization_endpoint":                         h.api + "/oauth/authorize",
		"token_endpoint":                                 h.api + "/oauth/token",
		"revocation_endpoint":                            h.api + "/oauth/revoke",
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	} {
		if server[key] != want {
			t.Fatalf("authorization server metadata %s = %v, want %v", key, server[key], want)
		}
	}
	if fmt.Sprint(server["code_challenge_methods_supported"]) != "[S256]" || fmt.Sprint(server["token_endpoint_auth_methods_supported"]) != "[none private_key_jwt]" || server["registration_endpoint"] != nil {
		t.Fatalf("authorization server metadata is %v", server)
	}
	if resp, err := http.Get(base + "/.well-known/unknown"); err != nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("an unknown well-known path answered %v (%v)", resp.StatusCode, err)
	}

	resp, body := h.legacy(func() string { access, _ := h.agent().connect(w.owner, read); return access }(), "initialize",
		`{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"old","version":"1"}}`)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"name":"emailauthn"`) || !strings.Contains(body, "official SDK") {
		t.Fatalf("an initialize-era client got %d %s", resp.StatusCode, body)
	}
}

func cookie(t *testing.T, b *browser, api, name string) string {
	t.Helper()
	target, err := url.Parse(api)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range b.client.Jar.Cookies(target) {
		if c.Name == name {
			return c.Value
		}
	}
	t.Fatalf("the browser holds no %s cookie", name)
	return ""
}

func TestMCPAuthorize(t *testing.T) {
	h := newHarness(t, mcpOn)
	a := h.agent()
	set := func(key, value string) func(url.Values) {
		return func(v url.Values) { v.Set(key, value) }
	}
	tests := map[string]struct {
		change  func(url.Values)
		refused string
	}{
		"as the client sends it":        {change: func(url.Values) {}},
		"loopback on another port":      {change: set("redirect_uri", "http://127.0.0.1:9/callback")},
		"the https redirect":            {change: set("redirect_uri", "https://agent.example/callback")},
		"no resource":                   {change: func(v url.Values) { v.Del("resource") }},
		"a resource with a slash":       {change: func(v url.Values) { v.Set("resource", v.Get("resource")+"/") }},
		"an unknown scope":              {change: set("scope", "offline_access profile")},
		"a redirect not listed":         {change: set("redirect_uri", "https://evil.example/callback"), refused: "not listed"},
		"loopback on another path":      {change: set("redirect_uri", "http://127.0.0.1:53124/other"), refused: "not listed"},
		"localhost for 127.0.0.1":       {change: set("redirect_uri", "http://localhost:53124/callback"), refused: "not listed"},
		"client_id over http":           {change: set("client_id", "http://agent.example/client.json"), refused: "https URL"},
		"client_id without a path":      {change: set("client_id", "https://agent.example"), refused: "with a path"},
		"client_id with dot segments":   {change: set("client_id", "https://agent.example/a/../client.json"), refused: "dot segments"},
		"client_id that is not a URL":   {change: set("client_id", "test-agent"), refused: "https URL"},
		"a document for another id":     {change: set("client_id", "https://agent.example/other.json"), refused: "different client_id"},
		"a document without a name":     {change: set("client_id", "https://agent.example/nameless.json"), refused: "no client_name"},
		"a keyless confidential client": {change: set("client_id", "https://agent.example/confidential.json"), refused: "exactly one of jwks and jwks_uri"},
		"a document that is too large":  {change: set("client_id", "https://agent.example/huge.json"), refused: "larger than"},
		"a document behind a redirect":  {change: set("client_id", "https://agent.example/moved.json"), refused: "could not be fetched"},
		"a document that is missing":    {change: set("client_id", "https://agent.example/missing.json"), refused: "could not be fetched"},
		"a repeated parameter":          {change: func(v url.Values) { v.Add("state", "again") }, refused: "repeated"},
		"a state of 512 characters":     {change: set("state", strings.Repeat("s", 512))},
		"a state over 512 characters":   {change: set("state", strings.Repeat("s", 513)), refused: "too long"},
		"no PKCE":                       {change: func(v url.Values) { v.Del("code_challenge") }, refused: "(invalid_request)"},
		"plain PKCE":                    {change: set("code_challenge_method", "plain"), refused: "(invalid_request)"},
		"the implicit flow":             {change: set("response_type", "token"), refused: "(unsupported_response_type)"},
		"another resource":              {change: set("resource", "https://other.example/mcp"), refused: "(invalid_target)"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			params := a.params()
			tc.change(params)
			resp, body := a.authorize(params)
			switch {
			case tc.refused != "":
				if resp.StatusCode != http.StatusBadRequest || !strings.Contains(body, tc.refused) || resp.Header.Get("Location") != "" {
					t.Fatalf("answered %d %q, want a 400 containing %q", resp.StatusCode, body, tc.refused)
				}
			default:
				if _, ok := consentRequest(resp); !ok {
					t.Fatalf("answered %d %q: %s", resp.StatusCode, resp.Header.Get("Location"), body)
				}
			}
		})
	}
}

func TestMCPConnection(t *testing.T) {
	h := newHarness(t, mcpOn)
	w := h.workspace()
	connections := w.console.connections
	a := h.agent()
	list := func() []*dashboardv1.Connection {
		t.Helper()
		resp, err := connections.ListConnections(h.ctx, &dashboardv1.ListConnectionsRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetConnections()
	}
	wantGrant := func(form url.Values, description string) {
		t.Helper()
		if status, body := a.token(form); status != http.StatusBadRequest || body["error"] != "invalid_grant" || !strings.Contains(fmt.Sprint(body["error_description"]), description) {
			t.Fatalf("token endpoint answered %d %v, want invalid_grant: %s", status, body, description)
		}
	}

	pending := a.begin(a.params())
	get := dashboardv1.GetAuthorizationRequest_builder{Name: proto.String(pending)}.Build()
	_, err := h.browser().console().connections.GetAuthorization(h.ctx, get)
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_UNAUTHENTICATED)
	shown, err := connections.GetAuthorization(h.ctx, get)
	if err != nil {
		t.Fatal(err)
	}
	if got := shown.GetAuthorization(); got.GetClientId() != agentClient || got.GetClientName() != agentName || got.GetRedirectUri() != agentRedirect || !slices.Equal(got.GetScopes(), readWrite) {
		t.Fatalf("the consent page is shown %v", got)
	}
	denied, err := connections.DenyAuthorization(h.ctx, dashboardv1.DenyAuthorizationRequest_builder{Name: proto.String(pending)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if target, _ := url.Parse(denied.GetRedirectUri()); target.Query().Get("error") != "access_denied" || target.Query().Get("state") != "st4te" || target.Query().Get("iss") != h.server.URL {
		t.Fatalf("denial redirects to %s", denied.GetRedirectUri())
	}
	_, err = connections.GetAuthorization(h.ctx, get)
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = connections.ApproveAuthorization(h.ctx, dashboardv1.ApproveAuthorizationRequest_builder{Name: proto.String(pending), Scopes: readWrite}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	stale := a.begin(a.params())
	h.clock.Advance(11 * time.Minute)
	_, err = connections.ApproveAuthorization(h.ctx, dashboardv1.ApproveAuthorizationRequest_builder{Name: proto.String(stale)}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	waiting := dashboardv1.ApproveAuthorizationRequest_builder{Name: proto.String(a.begin(a.params())), Scopes: readWrite}.Build()
	_, err = connections.ApproveAuthorization(h.ctx, waiting)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)
	if len(list()) != 0 {
		t.Fatal("a sign-in older than the reauthentication window connected a client")
	}
	w.owner.signIn("owner@example.com")
	if _, err := connections.ApproveAuthorization(h.ctx, waiting); err != nil {
		t.Fatalf("a request refused for an old sign-in was not approved after a new one: %v", err)
	}

	answer := a.approve(w.owner, read)
	if answer.Get("state") != "st4te" || answer.Get("iss") != h.server.URL || answer.Get("code") == "" {
		t.Fatalf("approval answered %v", answer)
	}
	wrongVerifier := a.exchange(answer.Get("code"))
	wrongVerifier.Set("code_verifier", strings.Repeat("x", 48))
	wantGrant(wrongVerifier, "code_verifier")
	wantGrant(a.exchange(answer.Get("code")), "already used")
	otherClient := a.exchange(a.approve(w.owner, read).Get("code"))
	otherClient.Set("client_id", "https://agent.example/other.json")
	wantGrant(otherClient, "another client")
	anonymous := a.exchange(a.approve(w.owner, read).Get("code"))
	anonymous.Del("client_id")
	if status, body := a.token(anonymous); status != http.StatusUnauthorized || body["error"] != "invalid_client" {
		t.Fatalf("an exchange naming no client answered %d %v", status, body)
	}
	repeated := a.exchange(a.approve(w.owner, read).Get("code"))
	repeated.Add("code_verifier", a.verifier)
	if status, body := a.token(repeated); status != http.StatusBadRequest || body["error"] != "invalid_request" || !strings.Contains(fmt.Sprint(body["error_description"]), "code_verifier is repeated") {
		t.Fatalf("an exchange repeating a parameter answered %d %v", status, body)
	}
	otherRedirect := a.exchange(a.approve(w.owner, read).Get("code"))
	otherRedirect.Set("redirect_uri", "http://127.0.0.1:1/callback")
	wantGrant(otherRedirect, "redirect_uri")
	late := a.approve(w.owner, read).Get("code")
	h.clock.Advance(61 * time.Second)
	wantGrant(a.exchange(late), "expired")
	if len(list()) != 0 {
		t.Fatalf("%d connections exist before any code was redeemed", len(list()))
	}

	status, issued := a.token(a.exchange(a.approve(w.owner, readWrite...).Get("code")))
	access, refresh := fmt.Sprint(issued["access_token"]), fmt.Sprint(issued["refresh_token"])
	if status != http.StatusOK || issued["token_type"] != "Bearer" || issued["expires_in"] != float64(3600) || issued["scope"] != "read write" ||
		!strings.HasPrefix(access, "ea_at_") || !strings.HasPrefix(refresh, "ea_ort_") {
		t.Fatalf("token endpoint answered %d %v", status, issued)
	}
	if got := list(); len(got) != 1 || got[0].GetClientName() != agentName || got[0].GetClientId() != agentClient || !slices.Equal(got[0].GetScopes(), readWrite) || got[0].HasLastUseTime() {
		t.Fatalf("connections = %v", got)
	}
	if !h.accepted(access) || !list()[0].HasLastUseTime() {
		t.Fatal("a fresh access token was refused, or its use was not recorded")
	}

	status, rotated := a.refresh(refresh)
	if status != http.StatusOK || rotated["refresh_token"] == refresh || rotated["scope"] != "read write" {
		t.Fatalf("refresh answered %d %v", status, rotated)
	}
	if status, again := a.refresh(refresh); status != http.StatusOK || again["refresh_token"] != rotated["refresh_token"] {
		t.Fatalf("the previous refresh token inside the grace answered %d %v", status, again)
	}
	if status, body := a.token(url.Values{"grant_type": {"refresh_token"}, "client_id": {"https://agent.example/other.json"}, "refresh_token": {fmt.Sprint(rotated["refresh_token"])}}); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Fatalf("another client's refresh answered %d %v", status, body)
	}
	if status, body := a.token(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {fmt.Sprint(rotated["refresh_token"])}}); status != http.StatusUnauthorized || body["error"] != "invalid_client" {
		t.Fatalf("a refresh naming no client answered %d %v", status, body)
	}
	if !h.accepted(access) || !h.accepted(fmt.Sprint(rotated["access_token"])) {
		t.Fatal("an unexpired access token stopped working when its connection refreshed")
	}
	h.clock.Advance(11 * time.Second)
	wantGrant(url.Values{"grant_type": {"refresh_token"}, "client_id": {agentClient}, "refresh_token": {refresh}}, "already used")
	if h.accepted(fmt.Sprint(rotated["access_token"])) || len(list()) != 0 {
		t.Fatal("a reused refresh token did not remove the connection")
	}

	access, refresh = a.connect(w.owner, read)
	h.clock.Advance(61 * time.Minute)
	if h.accepted(access) {
		t.Fatal("an access token outlived its hour")
	}
	status, renewed := a.refresh(refresh)
	if status != http.StatusOK || !h.accepted(fmt.Sprint(renewed["access_token"])) {
		t.Fatalf("refresh after the access token expired answered %d %v", status, renewed)
	}
	if _, err := connections.DeleteConnection(h.ctx, dashboardv1.DeleteConnectionRequest_builder{Name: proto.String(list()[0].GetName())}.Build()); err != nil {
		t.Fatal(err)
	}

	w.owner.signIn("owner@example.com")
	access, _ = a.connect(w.owner, read)
	name := list()[0].GetName()
	stranger := h.signedIn("stranger@example.com")
	_, err = stranger.console().connections.DeleteConnection(h.ctx, dashboardv1.DeleteConnectionRequest_builder{Name: proto.String(name)}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	if theirs, err := stranger.console().connections.ListConnections(h.ctx, &dashboardv1.ListConnectionsRequest{}); err != nil || len(theirs.GetConnections()) != 0 {
		t.Fatalf("an account sees another account's connections (%v)", err)
	}
	if _, err := connections.DeleteConnection(h.ctx, dashboardv1.DeleteConnectionRequest_builder{Name: proto.String(name)}.Build()); err != nil || h.accepted(access) {
		t.Fatalf("a disconnected client's token still works (%v)", err)
	}

	revoke := func(token string) {
		t.Helper()
		resp, err := http.PostForm(h.api+"/oauth/revoke", url.Values{"token": {token}})
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("revoking answered %v (%v)", resp.StatusCode, err)
		}
	}
	byAccess, _ := a.connect(w.owner, read)
	revoke("ea_ort_garbage")
	revoke(byAccess[:len(byAccess)-2] + "AA")
	if !h.accepted(byAccess) {
		t.Fatal("revoking a token that is not this server's removed a connection")
	}
	revoke(byAccess)
	keptAccess, byRefresh := a.connect(w.owner, read)
	revoke(byRefresh)
	if h.accepted(byAccess) || h.accepted(keptAccess) || len(list()) != 0 {
		t.Fatal("revoking a token left its connection working")
	}

	account, err := w.owner.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{})
	if err != nil {
		t.Fatal(err)
	}
	ids, err := resource.Parse(resource.Account, account.GetAccount().GetName())
	if err != nil {
		t.Fatal(err)
	}
	stored := func() int {
		t.Helper()
		rows, err := h.db.ListOauthConnections(h.ctx, sqlc.ListOauthConnectionsParams{AccountID: ids[0].UUID})
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	_, idle := a.connect(w.owner, read)
	h.clock.Advance(31 * 24 * time.Hour)
	wantGrant(url.Values{"grant_type": {"refresh_token"}, "client_id": {agentClient}, "refresh_token": {idle}}, "expired")
	if stored() != 1 {
		t.Fatalf("%d connections stored before the janitor ran", stored())
	}
	h.app.Janitor.Sweep(h.ctx)
	if stored() != 0 {
		t.Fatalf("%d expired connections survived the janitor", stored())
	}
}

func TestMCPTools(t *testing.T) {
	h := newHarness(t, mcpOn)
	w := h.workspace()
	backOffice := w.owner.createProject("Back office")
	member := h.signedIn("member@example.com")
	h.join(member, w.project, adminv1.MemberRole_MEMBER_ROLE_DEVELOPER)
	stranger := h.signedIn("stranger@example.com")

	open := func(b *browser, scopes ...dashboardv1.ConnectionScope) *mcp.ClientSession {
		access, _ := h.agent().connect(b, scopes...)
		return h.session(access)
	}
	reader, writer := open(w.owner, read), open(w.owner, readWrite...)
	memberWriter, outsider := open(member, readWrite...), open(stranger, readWrite...)

	listed, err := reader.ListTools(h.ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names, writes []string
	for _, tool := range listed.Tools {
		if tool.Description == "" || tool.Title == "" || tool.Annotations == nil || tool.Annotations.DestructiveHint == nil || *tool.Annotations.DestructiveHint {
			t.Fatalf("tool %s lacks a title, a description, or its annotations", tool.Name)
		}
		names = append(names, tool.Name)
		if !tool.Annotations.ReadOnlyHint {
			writes = append(writes, tool.Name)
		}
	}
	slices.Sort(names)
	slices.Sort(writes)
	wantNames := []string{
		"create_api_key", "get_domain_check", "get_email", "get_project", "get_user", "list_emails", "list_events", "list_projects",
		"list_user_sessions", "list_users", "list_webhook_deliveries", "list_webhook_endpoints", "read_doc", "run_domain_check", "search_docs", "send_test_email",
	}
	if !slices.Equal(names, wantNames) || !slices.Equal(writes, []string{"create_api_key", "run_domain_check", "send_test_email"}) {
		t.Fatalf("tools %v, writing ones %v", names, writes)
	}

	arguments := map[string]map[string]any{
		"create_api_key":   {"project": w.project, "kind": "secret", "display_name": "from an agent"},
		"run_domain_check": {"project": w.project},
		"send_test_email":  {"project": w.project},
	}
	for _, name := range writes {
		_, err := call(h.ctx, open(w.owner, read), name, arguments[name])
		wantToolError(t, err, "Forbidden")
		payload, _ := json.Marshal(map[string]any{"name": name, "arguments": arguments[name]})
		resp, body := h.legacy(func() string { access, _ := h.agent().connect(w.owner, read); return access }(), "tools/call", string(payload))
		if resp.StatusCode != http.StatusOK || !strings.Contains(body, "may only read") || !strings.Contains(body, `"isError":true`) {
			t.Fatalf("%s for an initialize-era client with a reading connection answered %d %s", name, resp.StatusCode, body)
		}
	}
	resp, _ := h.mcpPost(func() string { access, _ := h.agent().connect(w.owner, read); return access }(),
		map[string]string{"MCP-Protocol-Version": "2026-07-28", "Mcp-Method": "tools/call", "Mcp-Name": "create_api_key"}, `{}`)
	if challenge := resp.Header.Get("WWW-Authenticate"); resp.StatusCode != http.StatusForbidden || !strings.Contains(challenge, `error="insufficient_scope"`) ||
		!strings.Contains(challenge, `scope="read write"`) || !strings.Contains(challenge, "/.well-known/oauth-protected-resource/mcp") {
		t.Fatalf("a writing tool on a reading connection answered %d with challenge %q", resp.StatusCode, challenge)
	}

	created, err := call(h.ctx, writer, "create_api_key", arguments["create_api_key"])
	if err != nil || !strings.Contains(created, `"secret":"ea_sk_`) {
		t.Fatalf("create_api_key answered %s (%v)", created, err)
	}
	var key struct {
		APIKey struct {
			Secret string `json:"secret"`
		} `json:"apiKey"`
	}
	if err := json.Unmarshal([]byte(created), &key); err != nil {
		t.Fatal(err)
	}
	entries, err := listEvents(t, w.owner, w.project, adminv1.SecurityEventFilter_builder{Types: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_API_KEY_CREATED}}.Build())
	if err != nil || len(entries) != 1 {
		t.Fatalf("%d events for the key (%v)", len(entries), err)
	}
	if e := entries[0]; e.GetActor().GetAgent() != agentName || e.GetActor().GetLabel() != "owner@example.com" || e.GetSource() != emailauthnv1.EventSource_EVENT_SOURCE_MCP {
		t.Fatalf("the event is %v", e)
	}
	_, err = call(h.ctx, memberWriter, "send_test_email", arguments["send_test_email"])
	wantToolError(t, err, "permission_denied")
	if _, err := call(h.ctx, memberWriter, "create_api_key", arguments["create_api_key"]); err != nil {
		t.Fatalf("a developer could not create a key: %v", err)
	}
	_, err = call(h.ctx, writer, "run_domain_check", arguments["run_domain_check"])
	wantToolError(t, err, "add an email provider first")
	_, err = call(h.ctx, writer, "create_api_key", map[string]any{"project": w.project, "kind": "root", "display_name": "x"})
	wantToolError(t, err, "invalid_argument")

	for name, args := range map[string]map[string]any{
		"get_project": {"project": w.project},
		"list_users":  {"project": w.project},
		"list_events": {"project": w.project},
		"list_emails": {"project": w.project},
	} {
		_, err := call(h.ctx, outsider, name, args)
		wantToolError(t, err, "not_found")
	}
	for name, tc := range map[string]struct {
		session *mcp.ClientSession
		want    []string
		absent  []string
	}{
		"the instance admin": {session: reader, want: []string{`"displayName":"Storefront"`, `"displayName":"Back office"`, "MEMBER_ROLE_OWNER"}},
		"a developer":        {session: memberWriter, want: []string{`"displayName":"Storefront"`, "MEMBER_ROLE_DEVELOPER"}, absent: []string{backOffice}},
		"a stranger":         {session: outsider, absent: []string{w.project, backOffice}},
	} {
		t.Run("list_projects for "+name, func(t *testing.T) {
			projects, err := call(h.ctx, tc.session, "list_projects", nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(projects, want) {
					t.Errorf("list_projects answered %s, want it to contain %s", projects, want)
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(projects, absent) {
					t.Errorf("list_projects answered %s, which names %s", projects, absent)
				}
			}
		})
	}

	backend := h.sdk(key.APIKey.Secret, "")
	if _, err := backend.flows.CreateFlow(h.ctx, signInFlowRequest("user@example.com")); err != nil {
		t.Fatalf("the key an agent created does not work: %v", err)
	}
	for name, tc := range map[string]struct {
		args map[string]any
		want string
	}{
		"get_project":            {args: map[string]any{"project": w.project}, want: `"jwksUri":"` + h.api + "/projects/" + mustID(t, w.project).String() + `/.well-known/jwks.json"`},
		"list_events":            {args: map[string]any{"project": w.project, "types": []string{"challenge.created"}, "start_time": "2020-01-01T00:00:00Z"}, want: "EVENT_TYPE_CHALLENGE_CREATED"},
		"list_emails":            {args: map[string]any{"project": w.project, "statuses": []string{"captured"}}, want: "EMAIL_STATUS_CAPTURED"},
		"list_webhook_endpoints": {args: map[string]any{"project": w.project}, want: "{}"},
	} {
		if got, err := call(h.ctx, reader, name, tc.args); err != nil || !strings.Contains(got, tc.want) {
			t.Fatalf("%s answered %s (%v), want it to contain %s", name, got, err, tc.want)
		}
	}
	_, err = call(h.ctx, reader, "get_domain_check", map[string]any{"project": w.project})
	wantToolError(t, err, "has not been checked yet")
	_, err = call(h.ctx, reader, "list_events", map[string]any{"project": w.project, "types": []string{"challenge.imagined"}})
	wantToolError(t, err, "is not an event type")
	_, err = call(h.ctx, reader, "list_events", map[string]any{"project": w.project, "start_time": "yesterday"})
	wantToolError(t, err, "RFC 3339")
	_, err = call(h.ctx, reader, "list_emails", map[string]any{"project": w.project, "statuses": []string{"lost"}})
	wantToolError(t, err, "is not an email status")

	inbox, err := w.console.emails.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil || len(inbox.GetEmailMessages()) != 1 {
		t.Fatalf("%d captured emails (%v)", len(inbox.GetEmailMessages()), err)
	}
	email, err := call(h.ctx, reader, "get_email", map[string]any{"email": inbox.GetEmailMessages()[0].GetName()})
	if err != nil || !strings.Contains(email, `"code":"`) || !strings.Contains(email, `"link":`) || strings.Contains(email, `"html"`) {
		t.Fatalf("get_email answered %s (%v)", email, err)
	}
	users, err := w.console.users.ListProjectUsers(h.ctx, adminv1.ListProjectUsersRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if len(users.GetUsers()) != 0 {
		t.Fatalf("an unverified challenge created %d users", len(users.GetUsers()))
	}

	if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(w.project+"/emailProvider", "pm-server-token")}.Build()); err != nil {
		t.Fatal(err)
	}
	_, err = call(h.ctx, writer, "create_api_key", arguments["create_api_key"])
	wantToolError(t, err, "failed_precondition")
	if _, err := call(h.ctx, writer, "create_api_key", map[string]any{"project": backOffice, "kind": "publishable", "display_name": "elsewhere"}); err != nil {
		t.Fatalf("a project with no email provider refused create_api_key because another has one: %v", err)
	}

	resources, err := reader.ListResources(h.ctx, nil)
	if err != nil || len(resources.Resources) < 30 {
		t.Fatalf("%d docs resources (%v)", len(resources.Resources), err)
	}
	page, err := reader.ReadResource(h.ctx, &mcp.ReadResourceParams{URI: "emailauthn://docs/quickstart.md"})
	if err != nil || len(page.Contents) != 1 || page.Contents[0].MIMEType != "text/markdown" || !strings.HasPrefix(page.Contents[0].Text, "# Quickstart") {
		t.Fatalf("the quickstart resource is %v (%v)", page, err)
	}
	if _, err := reader.ReadResource(h.ctx, &mcp.ReadResourceParams{URI: "emailauthn://docs/nothing.md"}); err == nil {
		t.Fatal("a page that does not exist was read")
	}
	found, err := call(h.ctx, reader, "search_docs", map[string]any{"query": "verify access token"})
	if err != nil || !strings.Contains(found, `"uri":"emailauthn://docs/concepts/access-tokens.md"`) {
		t.Fatalf("search_docs answered %.200s (%v)", found, err)
	}
	_, err = call(h.ctx, reader, "search_docs", map[string]any{"query": "zqxvjk"})
	wantToolError(t, err, "no page matches")
	text, err := call(h.ctx, reader, "read_doc", map[string]any{"path": "emailauthn://docs/quickstart.md"})
	if err != nil || text != page.Contents[0].Text {
		t.Fatalf("read_doc and the resource disagree (%v)", err)
	}
	_, err = call(h.ctx, reader, "read_doc", map[string]any{"path": "nothing.md"})
	wantToolError(t, err, "no page")
}

func TestMCPCreatesKeysInLocalMode(t *testing.T) {
	h := newHarness(t, func(cfg *config.Config) {
		localMode(cfg)
		mcpOn(cfg)
	})
	w := h.workspace()
	if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(w.project+"/emailProvider", "pm-server-token")}.Build()); err != nil {
		t.Fatal(err)
	}
	access, _ := h.agent().connect(w.owner, readWrite...)
	created, err := call(h.ctx, h.session(access), "create_api_key", map[string]any{"project": w.project, "kind": "secret", "display_name": "from an agent"})
	if err != nil {
		t.Fatalf("local mode refused create_api_key for a project with an email provider: %v", err)
	}
	var key struct {
		APIKey struct {
			Secret string `json:"secret"`
		} `json:"apiKey"`
	}
	if err := json.Unmarshal([]byte(created), &key); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sdk(key.APIKey.Secret, "").flows.CreateFlow(h.ctx, signInFlowRequest("user@example.com")); err != nil {
		t.Fatalf("the key an agent created does not work: %v", err)
	}
	logged := 0
	for _, line := range h.log.lines(loggedNotSent) {
		if line["to"] == "user@example.com" {
			logged++
		}
	}
	if sent := len(h.postmark.messages()); logged != 1 || sent != 0 {
		t.Fatalf("the key's sign-in email was logged %d times and sent %d times through the provider", logged, sent)
	}
}

func TestMCPClientAuthorizes(t *testing.T) {
	h := newHarness(t, mcpOn)
	w := h.workspace()
	browser := &http.Client{CheckRedirect: noRedirect}
	var asked []string
	handler, err := auth.NewAuthorizationCodeHandler(&auth.AuthorizationCodeHandlerConfig{
		ClientIDMetadataDocumentConfig: &auth.ClientIDMetadataDocumentConfig{URL: agentClient},
		RedirectURL:                    agentRedirect,
		AuthorizationCodeFetcher: func(ctx context.Context, args *auth.AuthorizationArgs) (*auth.AuthorizationResult, error) {
			resp, err := browser.Get(args.URL)
			if err != nil {
				return nil, err
			}
			resp.Body.Close()
			name, ok := consentRequest(resp)
			if !ok {
				return nil, fmt.Errorf("authorize answered %d %s", resp.StatusCode, resp.Header.Get("Location"))
			}
			scopes := []dashboardv1.ConnectionScope{read}
			if len(asked) > 0 {
				scopes = readWrite
			}
			requested, _ := url.Parse(args.URL)
			asked = append(asked, requested.Query().Get("scope"))
			approved, err := w.console.connections.ApproveAuthorization(ctx, dashboardv1.ApproveAuthorizationRequest_builder{Name: proto.String(name), Scopes: scopes}.Build())
			if err != nil {
				return nil, err
			}
			target, err := url.Parse(approved.GetRedirectUri())
			if err != nil {
				return nil, err
			}
			return &auth.AuthorizationResult{Code: target.Query().Get("code"), State: target.Query().Get("state"), Iss: target.Query().Get("iss")}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "harness", Version: "1"}, nil).Connect(h.ctx, &mcp.StreamableClientTransport{
		Endpoint:             h.server.URL + "/mcp",
		OAuthHandler:         handler,
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		t.Fatalf("the SDK's client could not connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })

	projects, err := call(h.ctx, session, "list_projects", nil)
	if err != nil || !strings.Contains(projects, "Storefront") || len(asked) != 1 {
		t.Fatalf("list_projects answered %s after %d authorizations (%v)", projects, len(asked), err)
	}
	created, err := call(h.ctx, session, "create_api_key", map[string]any{"project": w.project, "kind": "publishable", "display_name": "stepped up"})
	if err != nil || !strings.Contains(created, `"secret":"ea_pk_`) {
		t.Fatalf("create_api_key after stepping up answered %s (%v)", created, err)
	}
	if len(asked) != 2 || !strings.Contains(asked[0], "read") || !strings.Contains(asked[1], "write") {
		t.Fatalf("the client asked for scopes %q", asked)
	}
}

func TestMCPConfidentialClient(t *testing.T) {
	h := newHarness(t, mcpOn)
	w := h.workspace()

	for _, document := range []string{"keyed.json", "keyed-uri.json"} {
		t.Run(document, func(t *testing.T) {
			a := h.agent()
			a.id = "https://" + agentHost + "/" + document
			code := func() url.Values { return a.exchange(a.approve(w.owner, read).Get("code")) }
			wantClientError := func(status int, body map[string]any, fragment string) {
				t.Helper()
				if status != http.StatusUnauthorized || body["error"] != "invalid_client" || !strings.Contains(fmt.Sprint(body["error_description"]), fragment) {
					t.Fatalf("answered %d %v, want invalid_client with %q", status, body, fragment)
				}
			}
			status, body := a.token(code())
			wantClientError(status, body, "authenticates with private_key_jwt")

			stranger, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			refusals := map[string]struct {
				assertion string
				fragment  string
			}{
				"another key":          {assertion: a.assertion(stranger, nil), fragment: "signature is invalid"},
				"another audience":     {assertion: a.assertion(agentKey(), func(c jwt.MapClaims) { c["aud"] = "https://elsewhere.example/token" }), fragment: "aud"},
				"a long-lived one":     {assertion: a.assertion(agentKey(), func(c jwt.MapClaims) { c["exp"] = h.clock.Now().Add(time.Hour).Unix() }), fragment: "within 5 minutes"},
				"an expired one":       {assertion: a.assertion(agentKey(), func(c jwt.MapClaims) { c["exp"] = h.clock.Now().Add(-time.Hour).Unix() }), fragment: "expired"},
				"no jti":               {assertion: a.assertion(agentKey(), func(c jwt.MapClaims) { delete(c, "jti") }), fragment: "jti"},
				"another client's iss": {assertion: a.assertion(agentKey(), func(c jwt.MapClaims) { c["iss"] = agentClient }), fragment: "iss"},
			}
			for name, tc := range refusals {
				status, body := a.token(withAssertion(code(), tc.assertion))
				if status != http.StatusUnauthorized || body["error"] != "invalid_client" || !strings.Contains(fmt.Sprint(body["error_description"]), tc.fragment) {
					t.Fatalf("%s answered %d %v, want invalid_client with %q", name, status, body, tc.fragment)
				}
			}

			status, body = a.token(withAssertion(code(), a.assertion(agentKey(), nil)))
			if status != http.StatusOK {
				t.Fatalf("an exchange with a valid assertion answered %d %v", status, body)
			}
			access, refresh := body["access_token"].(string), body["refresh_token"].(string)
			if !h.accepted(access) {
				t.Fatal("the confidential connection's access token is refused")
			}

			status, body = a.refresh(refresh)
			wantClientError(status, body, "authenticates with private_key_jwt")
			used := a.assertion(agentKey(), nil)
			refreshForm := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}
			status, body = a.token(withAssertion(refreshForm, used))
			if status != http.StatusOK {
				t.Fatalf("a refresh with a valid assertion answered %d %v", status, body)
			}
			refresh = body["refresh_token"].(string)
			status, body = a.token(withAssertion(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}}, used))
			wantClientError(status, body, "already used")

			revoke := func(form url.Values) int {
				t.Helper()
				resp, err := http.PostForm(h.api+"/oauth/revoke", form)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				wantChallenge(t, resp)
				return resp.StatusCode
			}
			if status := revoke(url.Values{"token": {refresh}}); status != http.StatusUnauthorized || !h.accepted(access) {
				t.Fatalf("an unauthenticated revocation answered %d", status)
			}
			if status := revoke(withAssertion(url.Values{"token": {refresh}}, a.assertion(agentKey(), func(c jwt.MapClaims) { c["aud"] = h.server.URL }))); status != http.StatusOK || h.accepted(access) {
				t.Fatalf("an authenticated revocation answered %d", status)
			}
		})
	}

	public := h.agent()
	status, body := public.token(withAssertion(public.exchange(public.approve(w.owner, read).Get("code")), public.assertion(agentKey(), nil)))
	if status != http.StatusUnauthorized || body["error"] != "invalid_client" || !strings.Contains(fmt.Sprint(body["error_description"]), "public") {
		t.Fatalf("a public client's assertion answered %d %v", status, body)
	}
}
