package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	licensev1 "github.com/MicahParks/emailauthn/gen/emailauthn/license/v1"
	setupv1 "github.com/MicahParks/emailauthn/gen/emailauthn/setup/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/setup/v1/setupv1connect"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/license"
	setuprpc "github.com/MicahParks/emailauthn/internal/rpc/setup"
	"github.com/MicahParks/emailauthn/internal/setup"
)

var setupNow = time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC)

const setupToken = "dGVzdC1zZXR1cC10b2tlbg"

type tokenTransport string

func (t tokenTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(t))
	return http.DefaultTransport.RoundTrip(r)
}

func withToken() *http.Client {
	return &http.Client{Transport: tokenTransport(setupToken)}
}

type setupWorld struct {
	t      *testing.T
	server *httptest.Server
	rpc    setupv1connect.SetupServiceClient
	sign   func(updateEnd time.Time) string
}

func newSetupWorld(t *testing.T, web fstest.MapFS, loaded *setup.Loaded, hosts ...string) *setupWorld {
	t.Helper()
	seed := bytes.Repeat([]byte{9}, ed25519.SeedSize)
	signer, err := license.NewSigner(base64.StdEncoding.EncodeToString(seed))
	if err != nil {
		t.Fatal(err)
	}
	service := setup.New(setup.Options{
		Loaded:           loaded,
		LicensePublicKey: ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey),
		Released:         setupNow.AddDate(0, -1, 0),
		Revoked:          []string{},
		Now:              func() time.Time { return setupNow },
	})
	var webFS fs.FS
	if web != nil {
		webFS = web
	}
	handler, err := setuprpc.Handler(slog.New(slog.DiscardHandler), service, setuprpc.Options{Version: version, Commit: commit, Web: webFS, Hosts: hosts, Token: setupToken})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &setupWorld{
		t:      t,
		server: server,
		rpc:    setupv1connect.NewSetupServiceClient(connect.NewClient(connecthttp.NewTransport(withToken(), server.URL+"/api"))),
		sign: func(updateEnd time.Time) string {
			key, err := signer.Sign(licensev1.License_builder{
				Id:            proto.String("019b1a2c-0000-7000-8000-000000000001"),
				Licensee:      proto.String("Acme, Inc."),
				IssueTime:     timestamppb.New(setupNow.AddDate(-1, 0, 0)),
				UpdateEndTime: timestamppb.New(updateEnd),
			}.Build())
			if err != nil {
				t.Fatal(err)
			}
			return key
		},
	}
}

func shell() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                 {Data: []byte("shell")},
		"setup/review/index.html":    {Data: []byte("prerendered review")},
		"assets/app.js":              {Data: []byte("js")},
		"favicon.svg":                {Data: []byte("icon")},
		"docs/index.html":            {Data: []byte("docs")},
		"docs.md":                    {Data: []byte("# docs")},
		"llms.txt":                   {Data: []byte("# EmailAuthn")},
		"selfhost/compose.yaml":      {Data: []byte("services: {}")},
		"skills/emailauthn/SKILL.md": {Data: []byte("skill")},
	}
}

func (w *setupWorld) get(host, path string) (int, string, http.Header) {
	w.t.Helper()
	req, err := http.NewRequest(http.MethodGet, w.server.URL+path, nil)
	if err != nil {
		w.t.Fatal(err)
	}
	if host != "" {
		req.Host = host
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body), resp.Header
}

func TestSetupRoutes(t *testing.T) {
	w := newSetupWorld(t, shell(), nil)
	tests := map[string]struct {
		path     string
		status   int
		body     string
		location string
	}{
		"the root":               {path: "/", status: http.StatusFound, location: "/setup"},
		"setup":                  {path: "/setup", status: http.StatusOK, body: "shell"},
		"setup by its link":      {path: "/setup?token=" + setupToken, status: http.StatusOK, body: "shell"},
		"a setup page":           {path: "/setup/license", status: http.StatusOK, body: "shell"},
		"a prerendered page":     {path: "/setup/review", status: http.StatusOK, body: "prerendered review"},
		"an asset":               {path: "/assets/app.js", status: http.StatusOK, body: "js"},
		"the icon":               {path: "/favicon.svg", status: http.StatusOK, body: "icon"},
		"liveness":               {path: "/api/healthz", status: http.StatusOK, body: "ok dev unknown\n"},
		"readiness":              {path: "/api/readyz", status: http.StatusOK, body: "ready\n"},
		"the dashboard":          {path: "/dashboard", status: http.StatusNotFound},
		"the docs":               {path: "/docs", status: http.StatusNotFound},
		"a docs twin":            {path: "/docs.md", status: http.StatusNotFound},
		"llms.txt":               {path: "/llms.txt", status: http.StatusNotFound},
		"a deployment file":      {path: "/selfhost/compose.yaml", status: http.StatusNotFound},
		"the skill":              {path: "/skills/emailauthn/SKILL.md", status: http.StatusNotFound},
		"discovery":              {path: "/.well-known/oauth-authorization-server", status: http.StatusNotFound},
		"the product API":        {path: "/api/emailauthn.v1.FlowService/CreateFlow", status: http.StatusNotFound},
		"metrics":                {path: "/api/metrics", status: http.StatusNotFound},
		"a JWKS":                 {path: "/api/projects/x/.well-known/jwks.json", status: http.StatusNotFound},
		"a path beside setup":    {path: "/setupx", status: http.StatusNotFound},
		"the MCP server by GET":  {path: "/mcp", status: http.StatusUnauthorized},
		"the OpenAPI document":   {path: "/api/openapi.json", status: http.StatusNotFound},
		"the hosted login page":  {path: "/auth/login", status: http.StatusNotFound},
		"an index.html directly": {path: "/index.html", status: http.StatusNotFound},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			status, body, header := w.get("", tc.path)
			if status != tc.status {
				t.Fatalf("GET %s: %d %q, want %d", tc.path, status, body, tc.status)
			}
			if tc.body != "" && body != tc.body {
				t.Errorf("GET %s: %q, want %q", tc.path, body, tc.body)
			}
			if location := header.Get("Location"); location != tc.location {
				t.Errorf("GET %s: Location %q, want %q", tc.path, location, tc.location)
			}
		})
	}
}

func TestSetupWithoutWeb(t *testing.T) {
	w := newSetupWorld(t, nil, nil)
	for _, path := range []string{"/setup", "/setup/license"} {
		status, body, _ := w.get("", path)
		if status != http.StatusNotFound || !strings.Contains(body, "without its web interface") || !strings.Contains(body, "/mcp") {
			t.Errorf("GET %s: %d %q", path, status, body)
		}
	}
	if status, _, _ := w.get("", "/api/healthz"); status != http.StatusOK {
		t.Errorf("healthz: %d", status)
	}
}

func TestSetupHost(t *testing.T) {
	w := newSetupWorld(t, shell(), nil, "setup.internal:9000", "Other.Example")
	tests := map[string]struct {
		host    string
		allowed bool
	}{
		"127.0.0.1":                {host: "127.0.0.1:8080", allowed: true},
		"127.0.0.1 without a port": {host: "127.0.0.1", allowed: true},
		"another loopback address": {host: "127.1.2.3:8080", allowed: true},
		"localhost":                {host: "localhost:8080", allowed: true},
		"LOCALHOST":                {host: "LOCALHOST:8080", allowed: true},
		"a .localhost name":        {host: "setup.localhost:8080", allowed: true},
		"IPv6 loopback":            {host: "[::1]:8080", allowed: true},
		"IPv6 loopback, no port":   {host: "[::1]", allowed: true},
		"IPv4-mapped loopback":     {host: "[::ffff:127.0.0.1]:8080", allowed: true},
		"a host the flag names":    {host: "setup.internal:8080", allowed: true},
		"a host in another case":   {host: "other.example", allowed: true},
		"a rebinding name":         {host: "rebind.attacker.example:8080", allowed: false},
		"localhost as a suffix":    {host: "localhost.attacker.example", allowed: false},
		"a name ending localhost":  {host: "evillocalhost:8080", allowed: false},
		"a private address":        {host: "10.0.0.5:8080", allowed: false},
		"the unspecified address":  {host: "0.0.0.0:8080", allowed: false},
		"a public address":         {host: "203.0.113.7", allowed: false},
		"IPv6, not loopback":       {host: "[2001:db8::1]:8080", allowed: false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			for _, path := range []string{"/api/healthz", "/setup", "/mcp"} {
				status, body, _ := w.get(tc.host, path)
				refused := status == http.StatusForbidden && strings.Contains(body, "answers only for localhost")
				if refused == tc.allowed {
					t.Errorf("Host %s, GET %s: %d %q", tc.host, path, status, body)
				}
			}
		})
	}
}

func TestSetupRefusesCrossOriginWrites(t *testing.T) {
	w := newSetupWorld(t, shell(), nil)
	for _, path := range []string{"/api/emailauthn.setup.v1.SetupService/ValidateDraft", "/mcp"} {
		req, err := http.NewRequest(http.MethodPost, w.server.URL+path, strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		req.Header.Set("Origin", "https://attacker.example")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("a cross-site POST to %s: %d", path, resp.StatusCode)
		}
	}
}

func TestSetupToken(t *testing.T) {
	const password = "hunter2-of-the-loaded-env"
	w := newSetupWorld(t, shell(), setup.Load(".env", "EMAILAUTHN_DATABASE_URL=postgres://u:"+password+"@db.acme.test/e\n"))
	requests := map[string]struct {
		path string
		body string
	}{
		"the API": {path: "/api/emailauthn.setup.v1.SetupService/GetSetup", body: "{}"},
		"the MCP": {path: "/mcp", body: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_setup","arguments":{}}}`},
	}
	tests := map[string]struct {
		authorization string
		query         string
		host          string
		status        int
	}{
		"no token":                       {status: http.StatusUnauthorized},
		"no token, as localhost":         {host: "localhost", status: http.StatusUnauthorized},
		"another run's token":            {authorization: "Bearer " + setupToken + "x", status: http.StatusUnauthorized},
		"the start of the token":         {authorization: "Bearer " + setupToken[:len(setupToken)-1], status: http.StatusUnauthorized},
		"an empty token":                 {authorization: "Bearer ", status: http.StatusUnauthorized},
		"the token without a scheme":     {authorization: setupToken, status: http.StatusUnauthorized},
		"the token under another scheme": {authorization: "Basic " + setupToken, status: http.StatusUnauthorized},
		"the token in the address":       {query: "?token=" + setupToken, status: http.StatusUnauthorized},
		"the token":                      {authorization: "Bearer " + setupToken, status: http.StatusOK},
		"the token, as localhost":        {authorization: "Bearer " + setupToken, host: "localhost", status: http.StatusOK},
		"the token, under another name":  {authorization: "Bearer " + setupToken, host: "setup.example.com", status: http.StatusForbidden},
	}
	for name, tc := range tests {
		for target, request := range requests {
			t.Run(name+", "+target, func(t *testing.T) {
				req, err := http.NewRequest(http.MethodPost, w.server.URL+request.path+tc.query, strings.NewReader(request.body))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Accept", "application/json, text/event-stream")
				req.Header.Set("MCP-Protocol-Version", "2025-06-18")
				if tc.authorization != "" {
					req.Header.Set("Authorization", tc.authorization)
				}
				if tc.host != "" {
					req.Host = tc.host
				}
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				raw, _ := io.ReadAll(resp.Body)
				body := string(raw)
				if resp.StatusCode != tc.status {
					t.Fatalf("%d %.200s, want %d", resp.StatusCode, body, tc.status)
				}
				if answered := strings.Contains(body, password); answered != (tc.status == http.StatusOK) {
					t.Fatalf("the loaded draft in the answer: %t (%d %.200s)", answered, resp.StatusCode, body)
				}
				if tc.status != http.StatusUnauthorized {
					return
				}
				if !strings.Contains(body, "this run's token") {
					t.Errorf("the refusal does not say why: %.200s", body)
				}
				if target == "the MCP" && !strings.HasPrefix(resp.Header.Get("WWW-Authenticate"), "Bearer") {
					t.Errorf("WWW-Authenticate %q", resp.Header.Get("WWW-Authenticate"))
				}
			})
		}
	}

	anonymous := setupv1connect.NewSetupServiceClient(connect.NewClient(connecthttp.NewTransport(w.server.Client(), w.server.URL+"/api")))
	ctx := context.Background()
	draft := setupv1.Draft_builder{Mode: setupv1.Mode_MODE_LOCAL.Enum()}.Build()
	calls := map[string]func() error{
		"GetSetup": func() error {
			_, err := anonymous.GetSetup(ctx, &setupv1.GetSetupRequest{})
			return err
		},
		"ValidateDraft": func() error {
			_, err := anonymous.ValidateDraft(ctx, setupv1.ValidateDraftRequest_builder{Draft: draft}.Build())
			return err
		},
		"VerifyLicenseKey": func() error {
			_, err := anonymous.VerifyLicenseKey(ctx, setupv1.VerifyLicenseKeyRequest_builder{LicenseKey: proto.String("EMAILAUTHN-1.a.b")}.Build())
			return err
		},
		"BuildFiles": func() error {
			_, err := anonymous.BuildFiles(ctx, setupv1.BuildFilesRequest_builder{Draft: draft}.Build())
			return err
		},
	}
	for name, call := range calls {
		err := call()
		if connect.CodeOf(err) != connect.CodeUnauthenticated || apierr.ReasonString(apierr.ReasonOf(err)) != "UNAUTHENTICATED" {
			t.Errorf("%s without the token: %v", name, err)
		}
	}

	for _, path := range []string{"/api/healthz", "/api/readyz", "/setup", "/assets/app.js"} {
		if status, body, _ := w.get("", path); status != http.StatusOK {
			t.Errorf("GET %s without the token: %d %q", path, status, body)
		}
	}
	req, err := http.NewRequest(http.MethodGet, w.server.URL+"/mcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := withToken().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("GET /mcp with the token: %d", resp.StatusCode)
	}

	if _, err := setuprpc.Handler(slog.New(slog.DiscardHandler), setup.New(setup.Options{}), setuprpc.Options{Version: version, Commit: commit}); err == nil {
		t.Error("setup was assembled without a token")
	}
}

func production(variables map[string]string) map[string]string {
	all := map[string]string{
		"EMAILAUTHN_PUBLIC_URL":                  "https://auth.acme.test",
		"EMAILAUTHN_ADMINS":                      "admin@acme.test",
		"EMAILAUTHN_LICENSE_FREE":                "community",
		"EMAILAUTHN_SYSTEM_EMAIL_KIND":           "resend",
		"EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS":   "auth@acme.test",
		"EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY": "re_secret_5d0a",
	}
	for name, value := range variables {
		all[name] = value
	}
	return all
}

func TestSetupGetSetup(t *testing.T) {
	loaded := setup.Load("standard input", "EMAILAUTHN_PUBLIC_URL=https://auth.acme.test\nEMAILAUTHN_DATABASE_URL=postgres://u:p@db.acme.test/e\nTZ=UTC\n")
	w := newSetupWorld(t, nil, loaded)
	resp, err := w.rpc.GetSetup(context.Background(), &setupv1.GetSetupRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.GetVersion() == "" || resp.GetImage() != "micahparks/emailauthn:"+resp.GetVersion() || resp.GetToday() != "2026-12-13" || resp.GetTrialLastDay() != "2027-01-12" {
		t.Errorf("version %q, image %q, today %q, a Free Trial through %q", resp.GetVersion(), resp.GetImage(), resp.GetToday(), resp.GetTrialLastDay())
	}
	if len(resp.GetSettings()) != len(config.Variables) {
		t.Fatalf("%d settings for %d variables", len(resp.GetSettings()), len(config.Variables))
	}
	for i, setting := range resp.GetSettings() {
		v := config.Variables[i]
		if setting.GetName() != v.Name || setting.GetSecret() != v.Secret || setting.GetSection() == setupv1.Section_SECTION_UNSPECIFIED || setting.GetNeed() == setupv1.Need_NEED_UNSPECIFIED || setting.GetMeaning() == "" || setting.GetDefaultValue() != v.Default {
			t.Errorf("setting %d: %v", i, setting)
		}
	}
	var licenses []setupv1.License
	for _, option := range resp.GetLicenses() {
		licenses = append(licenses, option.GetLicense())
		if option.GetKeyRequired() != (option.GetLicense() == setupv1.License_LICENSE_COMMERCIAL) || option.GetTextId() == "" || len(option.GetPoints()) == 0 {
			t.Errorf("license %v", option)
		}
	}
	if !slices.Equal(licenses, []setupv1.License{setupv1.License_LICENSE_COMMERCIAL, setupv1.License_LICENSE_COMMUNITY, setupv1.License_LICENSE_FREE_TRIAL}) {
		t.Errorf("licenses %v", licenses)
	}
	if len(resp.GetTargets()) != 7 || resp.GetTargets()[6].GetKind() != setupv1.TargetKind_TARGET_KIND_CLOUD_RUN {
		t.Errorf("targets %v", resp.GetTargets())
	}
	draft := resp.GetDraft()
	if draft.GetMode() != setupv1.Mode_MODE_PRODUCTION || draft.GetDatabase() != setupv1.DatabaseChoice_DATABASE_CHOICE_EXTERNAL || draft.GetPath() != setupv1.Path_PATH_MANUAL || draft.GetVariables()["EMAILAUTHN_DATABASE_URL"] != "postgres://u:p@db.acme.test/e" {
		t.Errorf("the loaded draft: %v", draft)
	}
	if resp.GetLoadedFrom() != "standard input" || !slices.Equal(resp.GetIgnored(), []string{"TZ"}) {
		t.Errorf("loaded from %q, ignored %v", resp.GetLoadedFrom(), resp.GetIgnored())
	}

	fresh := newSetupWorld(t, nil, nil)
	empty, err := fresh.rpc.GetSetup(context.Background(), &setupv1.GetSetupRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if empty.GetDraft().HasMode() || empty.GetLoadedFrom() != "" || len(empty.GetDraft().GetVariables()) != 0 {
		t.Errorf("the draft to start from: %v", empty.GetDraft())
	}
}

func TestSetupValidateDraft(t *testing.T) {
	w := newSetupWorld(t, nil, nil)
	tests := map[string]struct {
		draft  *setupv1.Draft
		fields []string
	}{
		"no draft": {fields: []string{"mode"}},
		"local":    {draft: setupv1.Draft_builder{Mode: setupv1.Mode_MODE_LOCAL.Enum()}.Build()},
		"production, nothing": {
			draft:  setupv1.Draft_builder{Mode: setupv1.Mode_MODE_PRODUCTION.Enum()}.Build(),
			fields: []string{"EMAILAUTHN_PUBLIC_URL", "EMAILAUTHN_ADMINS", "EMAILAUTHN_LICENSE_FREE", "EMAILAUTHN_SYSTEM_EMAIL_KIND"},
		},
		"production": {draft: setupv1.Draft_builder{Mode: setupv1.Mode_MODE_PRODUCTION.Enum(), Variables: production(nil)}.Build()},
		"IaC on every target": {
			draft: setupv1.Draft_builder{
				Mode:      setupv1.Mode_MODE_PRODUCTION.Enum(),
				Path:      setupv1.Path_PATH_IAC.Enum(),
				Targets:   []setupv1.TargetKind{setupv1.TargetKind_TARGET_KIND_HELM, setupv1.TargetKind_TARGET_KIND_CLOUD_RUN},
				Variables: production(nil),
			}.Build(),
		},
		"an unknown path": {
			draft:  setupv1.Draft_builder{Mode: setupv1.Mode_MODE_PRODUCTION.Enum(), Path: setupv1.Path(9).Enum(), Variables: production(nil)}.Build(),
			fields: []string{"path"},
		},
		"an unknown target": {
			draft:  setupv1.Draft_builder{Mode: setupv1.Mode_MODE_PRODUCTION.Enum(), Path: setupv1.Path_PATH_IAC.Enum(), Targets: []setupv1.TargetKind{42}, Variables: production(nil)}.Build(),
			fields: []string{"targets"},
		},
		"Caddy for systemd and Compose's database": {
			draft: setupv1.Draft_builder{
				Mode:      setupv1.Mode_MODE_PRODUCTION.Enum(),
				Runtime:   setupv1.Runtime_RUNTIME_SYSTEMD.Enum(),
				Tls:       setupv1.Tls_TLS_CADDY.Enum(),
				Database:  setupv1.DatabaseChoice_DATABASE_CHOICE_COMPOSE.Enum(),
				Variables: production(nil),
			}.Build(),
			fields: []string{"database"},
		},
		"an unknown variable": {
			draft:  setupv1.Draft_builder{Mode: setupv1.Mode_MODE_LOCAL.Enum(), Variables: map[string]string{"EMAILAUTHN_NOPE": "1"}}.Build(),
			fields: []string{"EMAILAUTHN_NOPE"},
		},
		"a key that does not verify": {
			draft:  setupv1.Draft_builder{Mode: setupv1.Mode_MODE_PRODUCTION.Enum(), Variables: production(map[string]string{"EMAILAUTHN_LICENSE_FREE": "", "EMAILAUTHN_LICENSE_KEY": "EMAILAUTHN-1.a.b"})}.Build(),
			fields: []string{"EMAILAUTHN_LICENSE_KEY"},
		},
		"a bad Compose password": {
			draft:  setupv1.Draft_builder{Mode: setupv1.Mode_MODE_PRODUCTION.Enum(), PostgresPassword: proto.String("a/b"), Variables: production(nil)}.Build(),
			fields: []string{"postgres_password"},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			resp, err := w.rpc.ValidateDraft(context.Background(), setupv1.ValidateDraftRequest_builder{Draft: tc.draft}.Build())
			if err != nil {
				t.Fatal(err)
			}
			var fields []string
			for _, problem := range resp.GetProblems() {
				if problem.GetText() == "" {
					t.Errorf("a problem without text: %v", problem)
				}
				if !slices.Contains(fields, problem.GetField()) {
					fields = append(fields, problem.GetField())
				}
			}
			for _, field := range tc.fields {
				if !slices.Contains(fields, field) {
					t.Errorf("no problem for %s among %v", field, resp.GetProblems())
				}
			}
			if len(tc.fields) == 0 && len(fields) > 0 {
				t.Errorf("problems: %v", resp.GetProblems())
			}
		})
	}
}

func TestSetupVerifyLicenseKey(t *testing.T) {
	w := newSetupWorld(t, nil, nil)
	tests := map[string]struct {
		key      string
		state    setupv1.LicenseKeyState
		licensed bool
		reason   bool
	}{
		"valid":         {key: w.sign(setupNow.AddDate(1, 0, 0)), state: setupv1.LicenseKeyState_LICENSE_KEY_STATE_VALID, licensed: true},
		"spaces around": {key: "  " + w.sign(setupNow.AddDate(1, 0, 0)) + "\n", state: setupv1.LicenseKeyState_LICENSE_KEY_STATE_VALID, licensed: true},
		"updates ended": {key: w.sign(setupNow.AddDate(0, -2, 0)), state: setupv1.LicenseKeyState_LICENSE_KEY_STATE_UPDATES_ENDED, licensed: true},
		"not a key":     {key: "EMAILAUTHN-1.abc.def", state: setupv1.LicenseKeyState_LICENSE_KEY_STATE_INVALID},
		"empty":         {reason: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			resp, err := w.rpc.VerifyLicenseKey(context.Background(), setupv1.VerifyLicenseKeyRequest_builder{LicenseKey: proto.String(tc.key)}.Build())
			if tc.reason {
				if connect.CodeOf(err) != connect.CodeInvalidArgument || apierr.ReasonString(apierr.ReasonOf(err)) != "INVALID_ARGUMENT" {
					t.Fatalf("an empty key: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if resp.GetState() != tc.state || resp.HasLicense() != tc.licensed || resp.HasProblem() == (tc.state == setupv1.LicenseKeyState_LICENSE_KEY_STATE_VALID) {
				t.Fatalf("state %v, license %v, problem %q", resp.GetState(), resp.GetLicense(), resp.GetProblem())
			}
			if tc.licensed && resp.GetLicense().GetLicensee() != "Acme, Inc." {
				t.Errorf("licensee %q", resp.GetLicense().GetLicensee())
			}
		})
	}
}

func TestSetupBuildFiles(t *testing.T) {
	w := newSetupWorld(t, nil, nil)
	ctx := context.Background()
	refused, err := w.rpc.BuildFiles(ctx, setupv1.BuildFilesRequest_builder{Draft: setupv1.Draft_builder{Mode: setupv1.Mode_MODE_PRODUCTION.Enum()}.Build()}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if len(refused.GetProblems()) == 0 || len(refused.GetFiles()) > 0 || len(refused.GetArchive()) > 0 {
		t.Errorf("a draft with problems built: %v", refused)
	}

	resp, err := w.rpc.BuildFiles(ctx, setupv1.BuildFilesRequest_builder{Draft: setupv1.Draft_builder{
		Mode:           setupv1.Mode_MODE_PRODUCTION.Enum(),
		Tls:            setupv1.Tls_TLS_CADDY.Enum(),
		Variables:      production(nil),
		BootstrapToken: proto.Bool(true),
	}.Build()}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetProblems()) > 0 {
		t.Fatalf("problems: %v", resp.GetProblems())
	}
	files := map[string]*setupv1.File{}
	for _, file := range resp.GetFiles() {
		files[file.GetPath()] = file
	}
	for path, secret := range map[string]bool{"compose.yaml": false, ".env": true, "Caddyfile": false, "terraform/main.tf": false, "terraform/provider.env": true, "README.md": false} {
		file, ok := files[path]
		if !ok || file.GetSecret() != secret || file.GetContent() == "" || file.GetDescription() == "" {
			t.Errorf("%s: %v", path, file)
		}
	}
	token := resp.GetBootstrapToken()
	if !strings.HasPrefix(token, "ea_bt_") || !strings.Contains(files["terraform/provider.env"].GetContent(), token) {
		t.Errorf("the bootstrap token %q", token)
	}
	generated := map[string]bool{}
	for _, value := range resp.GetVariables() {
		if value.GetGenerated() {
			generated[value.GetName()] = true
		}
		if value.GetSecret() && !value.GetGenerated() && value.GetName() == "EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY" && value.GetValue() != "re_secret_5d0a" {
			t.Errorf("the given secret came back as %q", value.GetValue())
		}
	}
	for _, name := range []string{"EMAILAUTHN_ENCRYPTION_KEYS", "POSTGRES_PASSWORD", "EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256"} {
		if !generated[name] {
			t.Errorf("%s was not generated: %v", name, resp.GetVariables())
		}
	}
	if len(resp.GetSteps()) < 3 || resp.GetSteps()[0].GetTitle() == "" {
		t.Errorf("steps %v", resp.GetSteps())
	}
	reader, err := zip.NewReader(bytes.NewReader(resp.GetArchive()), int64(len(resp.GetArchive())))
	if err != nil || len(reader.File) != len(resp.GetFiles()) || !strings.HasSuffix(resp.GetArchiveName(), "-production.zip") {
		t.Fatalf("the archive %q: %v", resp.GetArchiveName(), err)
	}

	again, err := w.rpc.BuildFiles(ctx, setupv1.BuildFilesRequest_builder{Draft: setupv1.Draft_builder{
		Mode:           setupv1.Mode_MODE_PRODUCTION.Enum(),
		Variables:      production(nil),
		BootstrapToken: proto.Bool(true),
	}.Build()}.Build())
	if err != nil || again.GetBootstrapToken() == token {
		t.Errorf("a second build kept the first's secrets: %v", err)
	}
}

func (w *setupWorld) mcp() *mcp.ClientSession {
	w.t.Helper()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:             w.server.URL + "/mcp",
		HTTPClient:           withToken(),
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { _ = session.Close() })
	return session
}

func callTool(t *testing.T, session *mcp.ClientSession, name string, arguments any) (string, bool) {
	t.Helper()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var text strings.Builder
	for _, content := range result.Content {
		if part, ok := content.(*mcp.TextContent); ok {
			text.WriteString(part.Text)
		}
	}
	return text.String(), result.IsError
}

func TestSetupMCPTools(t *testing.T) {
	w := newSetupWorld(t, nil, setup.Load(".env", "EMAILAUTHN_PUBLIC_URL=https://auth.acme.test\n"))
	session := w.mcp()
	if got := session.InitializeResult().ServerInfo.Name; got != "emailauthn-setup" {
		t.Errorf("server %q", got)
	}
	if !strings.Contains(session.InitializeResult().Instructions, "Never choose for them") {
		t.Error("the instructions do not say to let the user choose the license")
	}
	listed, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	tools := map[string]*mcp.Tool{}
	for _, tool := range listed.Tools {
		tools[tool.Name] = tool
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint || tool.Description == "" {
			t.Errorf("%s: %+v", tool.Name, tool.Annotations)
		}
	}
	if names := slices.Sorted(func(yield func(string) bool) {
		for name := range tools {
			if !yield(name) {
				return
			}
		}
	}); !slices.Equal(names, []string{"build_files", "choose_license", "get_setup", "read_license", "validate_draft"}) {
		t.Fatalf("tools %v", names)
	}
	if !strings.HasPrefix(tools["choose_license"].Description, "Ask the user first.") {
		t.Errorf("choose_license does not open by asking the user: %q", tools["choose_license"].Description)
	}
	for _, name := range []string{"validate_draft", "build_files"} {
		schema, err := json.Marshal(tools[name].InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var parsed struct {
			Properties struct {
				Variables struct {
					Properties map[string]struct {
						Description string `json:"description"`
					} `json:"properties"`
				} `json:"variables"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(schema, &parsed); err != nil {
			t.Fatal(err)
		}
		for _, s := range setup.Settings() {
			description := parsed.Properties.Variables.Properties[s.Name].Description
			if s.Name != "EMAILAUTHN_MODE" && !strings.Contains(description, s.Meaning) {
				t.Errorf("%s: %s is described as %q, not by its meaning at this version", name, s.Name, description)
			}
		}
	}

	t.Run("get_setup", func(t *testing.T) {
		text, failed := callTool(t, session, "get_setup", map[string]any{})
		var d setup.Description
		if err := json.Unmarshal([]byte(text), &d); failed || err != nil {
			t.Fatalf("%v: %s", err, text)
		}
		if len(d.Settings) != len(config.Variables) || len(d.Licenses) != 3 || d.LoadedFrom != ".env" || d.Draft.Variables["EMAILAUTHN_PUBLIC_URL"] != "https://auth.acme.test" || d.Today != "2026-12-13" {
			t.Errorf("described %+v", d)
		}
	})
	t.Run("choose_license", func(t *testing.T) {
		tests := map[string]struct {
			arguments map[string]any
			want      map[string]string
			fragments []string
			failure   string
		}{
			"Community": {
				arguments: map[string]any{"license": "community"},
				want:      map[string]string{"EMAILAUTHN_LICENSE_FREE": "community", "EMAILAUTHN_LICENSE_KEY": "", "EMAILAUTHN_LICENSE_TRIAL_START": ""},
			},
			"Free Trial from today": {
				arguments: map[string]any{"license": "free-trial"},
				want:      map[string]string{"EMAILAUTHN_LICENSE_FREE": "free-trial", "EMAILAUTHN_LICENSE_TRIAL_START": "2026-12-13", "EMAILAUTHN_LICENSE_KEY": ""},
				fragments: []string{`"trial_last_day":"2027-01-12"`},
			},
			"Free Trial from a day": {
				arguments: map[string]any{"license": "free-trial", "trial_start": "2026-12-01"},
				want:      map[string]string{"EMAILAUTHN_LICENSE_TRIAL_START": "2026-12-01"},
			},
			"Commercial with its key": {
				arguments: map[string]any{"license": "commercial", "license_key": w.sign(setupNow.AddDate(1, 0, 0))},
				want:      map[string]string{"EMAILAUTHN_LICENSE_FREE": "", "EMAILAUTHN_LICENSE_TRIAL_START": ""},
				fragments: []string{`"licensee":"Acme, Inc."`, `"update_end":"2027-12-13"`},
			},
			"Commercial without a key":   {arguments: map[string]any{"license": "commercial"}, failure: "needs its license key"},
			"a key that does not verify": {arguments: map[string]any{"license": "commercial", "license_key": "EMAILAUTHN-1.a.b"}, failure: "does not verify"},
			"a key whose updates ended":  {arguments: map[string]any{"license": "commercial", "license_key": w.sign(setupNow.AddDate(0, -2, 0))}, failure: "Acme, Inc."},
			"a key for Community":        {arguments: map[string]any{"license": "community", "license_key": w.sign(setupNow.AddDate(1, 0, 0))}, failure: "grants the Commercial license"},
			"a Free Trial that ended":    {arguments: map[string]any{"license": "free-trial", "trial_start": "2026-11-01"}, failure: "ended after 2026-12-01"},
			"a start that is no date":    {arguments: map[string]any{"license": "free-trial", "trial_start": "December"}, failure: "is not a date"},
			"a start for Community":      {arguments: map[string]any{"license": "community", "trial_start": "2026-12-01"}, failure: "Free Trial alone"},
			"no such license":            {arguments: map[string]any{"license": "mit"}, failure: "is not a license"},
		}
		for name, tc := range tests {
			t.Run(name, func(t *testing.T) {
				text, failed := callTool(t, session, "choose_license", tc.arguments)
				if tc.failure != "" {
					if !failed || !strings.Contains(text, tc.failure) {
						t.Fatalf("%v %q, want a failure containing %q", failed, text, tc.failure)
					}
					return
				}
				var choice setup.LicenseChoice
				if err := json.Unmarshal([]byte(text), &choice); failed || err != nil {
					t.Fatalf("%v: %s", err, text)
				}
				for name, value := range tc.want {
					if got, ok := choice.Variables[name]; !ok || got != value {
						t.Errorf("%s = %q, want %q", name, got, value)
					}
				}
				for _, fragment := range tc.fragments {
					if !strings.Contains(text, fragment) {
						t.Errorf("%s lacks %s", text, fragment)
					}
				}
			})
		}
	})
	t.Run("read_license", func(t *testing.T) {
		for license, title := range map[string]string{"community": "Hypoxia Community License", "free-trial": "PolyForm Free Trial License", "commercial": "Hypoxia Commercial License"} {
			text, failed := callTool(t, session, "read_license", map[string]any{"license": license})
			if failed || !strings.HasPrefix(text, "# "+title) {
				t.Errorf("%s: %.80q", license, text)
			}
		}
		if text, failed := callTool(t, session, "read_license", map[string]any{"license": "mit"}); !failed || !strings.Contains(text, "is not a license") {
			t.Errorf("an unknown license: %q", text)
		}
	})
	t.Run("validate_draft", func(t *testing.T) {
		text, failed := callTool(t, session, "validate_draft", map[string]any{"mode": "local"})
		if failed || text != `{"valid":true,"problems":[]}` {
			t.Errorf("local: %s", text)
		}
		text, failed = callTool(t, session, "validate_draft", map[string]any{"mode": "production", "variables": map[string]string{"EMAILAUTHN_PUBLIC_URL": "https://auth.acme.test"}})
		var v struct {
			Valid    bool            `json:"valid"`
			Problems []setup.Problem `json:"problems"`
		}
		if err := json.Unmarshal([]byte(text), &v); failed || err != nil || v.Valid || !slices.ContainsFunc(v.Problems, func(p setup.Problem) bool { return p.Field == "EMAILAUTHN_ADMINS" }) {
			t.Errorf("production without admins: %s", text)
		}
	})
	t.Run("build_files", func(t *testing.T) {
		text, failed := callTool(t, session, "build_files", map[string]any{"mode": "production"})
		if failed || !strings.Contains(text, `"problems":[`) || strings.Contains(text, `"files"`) {
			t.Errorf("a draft with problems: %s", text)
		}
		text, failed = callTool(t, session, "build_files", map[string]any{
			"mode":            "production",
			"path":            "iac",
			"targets":         []string{"helm"},
			"variables":       production(map[string]string{"EMAILAUTHN_DATABASE_URL": "postgres://u:p@db.acme.test/e"}),
			"bootstrap_token": true,
		})
		var build setup.Build
		if err := json.Unmarshal([]byte(text), &build); failed || err != nil {
			t.Fatalf("%v: %.300s", err, text)
		}
		paths := map[string]bool{}
		for _, file := range build.Files {
			paths[file.Path] = file.Secret
		}
		if secret, ok := paths["secrets.env"]; !ok || !secret || !slices.ContainsFunc(build.Files, func(f setup.File) bool { return f.Path == "helm/values.yaml" }) || !strings.HasPrefix(build.BootstrapToken, "ea_bt_") || len(build.Steps) == 0 {
			t.Errorf("built %v, token %q", paths, build.BootstrapToken)
		}
		if strings.Contains(text, `"archive`) {
			t.Error("the MCP answer carries the zip")
		}
		text, failed = callTool(t, session, "build_files", map[string]any{"mode": "local", "variables": map[string]any{"EMAILAUTHN_LOG_LEVEL": 3}})
		if !failed || !strings.Contains(text, "variables") {
			t.Errorf("a variable that is not a string: %v %s", failed, text)
		}
	})
}

func TestSetupServerBoundsEveryRead(t *testing.T) {
	server := setupServer(http.NotFoundHandler())
	limits := map[string]time.Duration{
		"ReadHeaderTimeout": server.ReadHeaderTimeout,
		"ReadTimeout":       server.ReadTimeout,
		"IdleTimeout":       server.IdleTimeout,
	}
	for name, limit := range limits {
		if limit <= 0 || limit > 5*time.Minute {
			t.Errorf("%s = %v, want a limit a stalled connection reaches", name, limit)
		}
	}
}

func TestSetupBanner(t *testing.T) {
	loaded := setup.Load(stdinSource, "EMAILAUTHN_PUBLIC_URL=https://auth.acme.test\nEMAILAUTHN_LICENSE_FREE=community\nTZ=UTC\nEMAILAUTHN_OLD=1\n")
	tests := map[string]struct {
		address string
		loaded  *setup.Loaded
		web     bool
		want    []string
		not     []string
	}{
		"in the image": {
			address: "[::]:8080",
			web:     true,
			want: []string{
				"Open this link to build your configuration:\n  http://127.0.0.1:8080/setup?token=" + setupToken + "\n",
				"claude mcp add --transport http emailauthn-setup http://127.0.0.1:8080/mcp --header \"Authorization: Bearer " + setupToken + "\"\n",
				"The link and the command carry this run's token",
				"ssh -L 8080:127.0.0.1:8080 <server>\n",
				"writes nothing and keeps nothing",
			},
			not: []string{"Loaded", "without the web interface"},
		},
		"on another port": {
			address: "127.0.0.1:9090",
			web:     true,
			want:    []string{"http://127.0.0.1:9090/setup?token=", "http://127.0.0.1:9090/mcp --header", "ssh -L 9090:127.0.0.1:9090 <server>"},
		},
		"on IPv6 loopback": {
			address: "[::1]:8080",
			web:     true,
			want:    []string{"http://[::1]:8080/setup?token="},
		},
		"from a file, without the web interface": {
			address: "0.0.0.0:8080",
			loaded:  loaded,
			want: []string{
				"Loaded 2 settings from standard input.\nNot settings of this version, and left out: TZ, EMAILAUTHN_OLD.\n",
				"without the web interface",
				"http://127.0.0.1:8080/mcp --header \"Authorization: Bearer " + setupToken + "\"\n",
				"The command carries this run's token",
			},
			not: []string{"/setup", "https://auth.acme.test", "community"},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := banner("1.0.0-rc.1", tc.address, setupToken, tc.loaded, tc.web)
			if !strings.HasPrefix(got, "emailauthn setup 1.0.0-rc.1\n") {
				t.Errorf("the first line: %q", got)
			}
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("lacks %q:\n%s", want, got)
				}
			}
			for _, not := range tc.not {
				if strings.Contains(got, not) {
					t.Errorf("holds %q:\n%s", not, got)
				}
			}
		})
	}
}

func TestSetupFlags(t *testing.T) {
	t.Setenv(config.ImageVariable, "")
	if got := defaultSetupListen(); got != "127.0.0.1:8080" {
		t.Errorf("outside the image, setup listens on %q", got)
	}
	t.Setenv(config.ImageVariable, "micahparks/emailauthn")
	if got := defaultSetupListen(); got != ":8080" {
		t.Errorf("in the image, setup listens on %q", got)
	}
	var hosts hostList
	for _, value := range []string{"a.internal", " b.internal, c.internal ,", ""} {
		if err := hosts.Set(value); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(hosts, hostList{"a.internal", "b.internal", "c.internal"}) {
		t.Errorf("hosts %v", hosts)
	}
	loaded, err := loadFrom(fromStdin, strings.NewReader("EMAILAUTHN_MODE=local\n"))
	if err != nil || loaded.From != stdinSource || loaded.Draft.Mode != setup.ModeLocal {
		t.Errorf("from standard input: %+v, %v", loaded, err)
	}
	path := t.TempDir() + "/.env"
	if err := os.WriteFile(path, []byte("EMAILAUTHN_PUBLIC_URL=https://auth.acme.test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err = loadFrom(path, nil)
	if err != nil || loaded.From != path || loaded.Draft.Variables["EMAILAUTHN_PUBLIC_URL"] != "https://auth.acme.test" {
		t.Errorf("from a file: %+v, %v", loaded, err)
	}
	if _, err := loadFrom(path+".missing", nil); err == nil || !strings.HasPrefix(err.Error(), "--from: ") {
		t.Errorf("a missing file: %v", err)
	}
	for _, args := range [][]string{{"extra"}, {"--nope"}} {
		if err := runSetup(args, nil, io.Discard); err == nil {
			t.Errorf("setup %q ran", args)
		}
	}
}
