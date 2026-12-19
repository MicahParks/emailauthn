//go:build integration

package app_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/structpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/app"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type outbox struct {
	settle   func()
	mu       sync.Mutex
	messages []mail.Message
}

func (o *outbox) Send(_ context.Context, m mail.Message) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.messages = append(o.messages, m)
	return "system-" + m.ID, nil
}

func (o *outbox) to(address string) []mail.Message {
	if o.settle != nil {
		o.settle()
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	var out []mail.Message
	for _, m := range o.messages {
		if m.To == address {
			out = append(out, m)
		}
	}
	return out
}

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logBuffer) lines(containing string) []map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	var found []map[string]any
	for line := range strings.Lines(l.buf.String()) {
		if !strings.Contains(line, containing) {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err == nil {
			found = append(found, record)
		}
	}
	return found
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type harness struct {
	t        *testing.T
	ctx      context.Context
	db       *postgres.DB
	dbURL    string
	app      *app.App
	cfg      *config.Config
	handler  atomic.Pointer[http.Handler]
	server   *httptest.Server
	outbox   *outbox
	log      *logBuffer
	clock    *clock
	api      string
	postmark *fakePostmark
	zone     *fakeZone
	agents   *httptest.Server
	floor    time.Duration
}

var testKey = secret.Key{ID: "test", Bytes: []byte("test-only-key-test-only-key-32b!")}

type reroute map[string]string

func (r reroute) RoundTrip(req *http.Request) (*http.Response, error) {
	if target, ok := r[req.URL.Host]; ok {
		req = req.Clone(req.Context())
		parsed, err := url.Parse(target)
		if err != nil {
			return nil, err
		}
		req.URL.Scheme, req.URL.Host = parsed.Scheme, parsed.Host
	}
	return http.DefaultTransport.RoundTrip(req)
}

func newHarness(t *testing.T, mutate func(*config.Config)) *harness {
	t.Helper()
	ctx := context.Background()
	h := &harness{t: t, ctx: ctx, log: &logBuffer{}, clock: &clock{now: time.Now()}, zone: &fakeZone{}}
	h.outbox = &outbox{settle: h.settle}
	h.db, h.dbURL = postgrestest.EmptyAt(t)
	h.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*h.handler.Load()).ServeHTTP(w, r) }))
	t.Cleanup(h.server.Close)
	h.postmark = newFakePostmark(t, h.settle)
	h.agents = newFakeAgentHost(t)
	h.api = h.server.URL + "/api"
	if err := h.boot(mutate); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *harness) boot(mutate func(*config.Config)) error {
	cfg := &config.Config{
		PublicURL:      h.server.URL,
		Admins:         []string{"owner@example.com"},
		AdminMFA:       "optional",
		Database:       config.Database{URL: h.dbURL, MaxConns: 2},
		EncryptionKeys: []secret.Key{testKey},
		Captcha:        config.Captcha{Provider: "none"},
		License:        config.License{Key: testLicenseKey(h.t, "Acme Test", time.Now().AddDate(1, 0, 0))},
	}
	if mutate != nil {
		mutate(cfg)
	}
	h.settle()
	application, err := app.New(h.ctx, app.Options{
		Config:           cfg,
		Logger:           slog.New(slog.NewJSONHandler(h.log, nil)),
		Version:          "test",
		Commit:           "test",
		DB:               h.db,
		SystemSender:     h.outbox,
		HTTPClient:       &http.Client{Transport: reroute{"api.postmarkapp.com": h.postmark.server.URL}},
		Now:              h.clock.Now,
		Resolver:         h.zone,
		ClientMetadata:   &http.Client{Transport: reroute{agentHost: h.agents.URL}, CheckRedirect: noRedirect},
		LicensePublicKey: licensePublic,
		Released:         h.clock.Now(),
		PasswordFloor:    &h.floor,
	})
	if err != nil {
		return err
	}
	h.app, h.cfg = application, cfg
	h.handler.Store(&application.Handler)
	return nil
}

// settle waits until every email the app queued has reached its sender and been settled, so a test reads
// what a synchronous send would have left.
func (h *harness) settle() {
	if h.app == nil {
		return
	}
	ctx, cancel := context.WithTimeout(h.ctx, 30*time.Second)
	defer cancel()
	if left := h.app.Identities.DrainEmail(ctx); left > 0 {
		h.t.Errorf("%d queued emails were not sent within 30 s", left)
	}
}

func (h *harness) restart(mutate func(*config.Config)) {
	h.t.Helper()
	if err := h.boot(mutate); err != nil {
		h.t.Fatal(err)
	}
}

func localMode(cfg *config.Config) {
	cfg.Local, cfg.EncryptionKeys, cfg.License = true, []secret.Key{config.LocalKey()}, config.License{}
}

func (h *harness) emailLog(project uuid.UUID, to string) []sqlc.EmailMessage {
	h.t.Helper()
	h.settle()
	rows, err := h.db.ListEmailMessages(h.ctx, sqlc.ListEmailMessagesParams{ProjectID: project, ToContains: to, Statuses: []string{}, RowLimit: 100})
	if err != nil {
		h.t.Fatal(err)
	}
	messages := make([]sqlc.EmailMessage, len(rows))
	for i, row := range rows {
		messages[i], err = h.db.GetEmailMessage(h.ctx, sqlc.GetEmailMessageParams{ProjectID: project, ID: row.ID})
		if err != nil {
			h.t.Fatal(err)
		}
	}
	return messages
}

func (h *harness) systemEmail(to string) []sqlc.EmailMessage {
	h.t.Helper()
	system, err := h.app.Dashboard.System(h.ctx)
	if err != nil {
		h.t.Fatal(err)
	}
	return h.emailLog(system.ID, to)
}

func (h *harness) admit(address string) {
	h.t.Helper()
	system, err := h.app.Dashboard.System(h.ctx)
	if err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.db.GetEndUserByAddress(h.ctx, sqlc.GetEndUserByAddressParams{ProjectID: system.ID, Address: address}); err == nil {
		return
	}
	if _, err := h.app.Identities.CreateUser(h.ctx, identity.Caller{Project: system, Trusted: true}, identity.UserFields{}, address, true); err != nil {
		h.t.Fatal(err)
	}
}

type browser struct {
	h           *harness
	client      *http.Client
	accounts    dashboardv1connect.AccountServiceClient
	signIns     dashboardv1connect.SignInServiceClient
	invites     dashboardv1connect.InvitationServiceClient
	creates     dashboardv1connect.ProjectServiceClient
	projects    adminv1connect.ProjectServiceClient
	members     adminv1connect.MemberServiceClient
	apiKeys     adminv1connect.ApiKeyServiceClient
	signingKeys adminv1connect.SigningKeyServiceClient
	instance    dashboardv1connect.InstanceServiceClient
}

func (h *harness) browser() *browser {
	jar, err := cookiejar.New(nil)
	if err != nil {
		h.t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	return &browser{
		h:           h,
		client:      client,
		accounts:    dashboardv1connect.NewAccountServiceClient(rpcClient(client, h.api)),
		signIns:     dashboardv1connect.NewSignInServiceClient(rpcClient(client, h.api)),
		invites:     dashboardv1connect.NewInvitationServiceClient(rpcClient(client, h.api)),
		creates:     dashboardv1connect.NewProjectServiceClient(rpcClient(client, h.api)),
		projects:    adminv1connect.NewProjectServiceClient(rpcClient(client, h.api)),
		members:     adminv1connect.NewMemberServiceClient(rpcClient(client, h.api)),
		apiKeys:     adminv1connect.NewApiKeyServiceClient(rpcClient(client, h.api)),
		signingKeys: adminv1connect.NewSigningKeyServiceClient(rpcClient(client, h.api)),
		instance:    dashboardv1connect.NewInstanceServiceClient(rpcClient(client, h.api)),
	}
}

var codePattern = regexp.MustCompile(`\b(\d{6})\b`)

type sentMark struct {
	sent, logged int
}

func (h *harness) mark(address string) sentMark {
	email := strings.ToLower(address)
	return sentMark{sent: len(h.outbox.to(email)), logged: len(h.systemEmail(email))}
}

func (h *harness) lastCode(address string, before sentMark) string {
	h.t.Helper()
	email := strings.ToLower(address)
	var text string
	if h.cfg.Local {
		logged := h.systemEmail(email)
		if len(logged) != before.logged+1 || len(h.outbox.to(email)) != before.sent {
			h.t.Fatalf("local mode logged %d emails to %s and sent %d, want 1 and 0", len(logged)-before.logged, email, len(h.outbox.to(email))-before.sent)
		}
		text = *logged[0].TextBody
	} else {
		messages := h.outbox.to(email)
		if len(messages) != before.sent+1 {
			h.t.Fatalf("%d emails went to %s, want 1", len(messages)-before.sent, email)
		}
		text = messages[len(messages)-1].Text
	}
	code := codePattern.FindString(text)
	if code == "" {
		h.t.Fatalf("no code in the email:\n%s", text)
	}
	return code
}

func (b *browser) startSignIn(address string) *dashboardv1.SignIn {
	b.h.t.Helper()
	started, err := b.signIns.CreateSignIn(b.h.ctx, dashboardv1.CreateSignInRequest_builder{Email: proto.String(address)}.Build())
	if err != nil {
		b.h.t.Fatal(err)
	}
	return started.GetSignIn()
}

func (b *browser) signIn(address string) *dashboardv1.GetAccountResponse {
	b.h.t.Helper()
	before := b.h.mark(address)
	started := b.startSignIn(address)
	code := b.h.lastCode(address, before)
	advanced, err := b.signIns.AdvanceSignIn(b.h.ctx, dashboardv1.AdvanceSignInRequest_builder{
		Name:  proto.String(started.GetName()),
		Input: emailauthnv1.FlowInput_builder{EmailCode: proto.String(code)}.Build(),
	}.Build())
	if err != nil {
		b.h.t.Fatal(err)
	}
	if state := advanced.GetSignIn().GetFlow().GetState(); state != emailauthnv1.FlowState_FLOW_STATE_COMPLETED {
		b.h.t.Fatalf("sign-in flow state = %v, want COMPLETED", state)
	}
	account, err := b.accounts.GetAccount(b.h.ctx, &dashboardv1.GetAccountRequest{})
	if err != nil {
		b.h.t.Fatal(err)
	}
	return account
}

type keyTransport struct {
	key    string
	origin string
}

func (k keyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+k.key)
	if k.origin != "" {
		r.Header.Set("Origin", k.origin)
	}
	return http.DefaultTransport.RoundTrip(r)
}

type sdk struct {
	flows      emailauthnv1connect.FlowServiceClient
	sessions   emailauthnv1connect.SessionServiceClient
	users      emailauthnv1connect.UserServiceClient
	userEmails emailauthnv1connect.UserEmailServiceClient
	config     emailauthnv1connect.ProjectConfigServiceClient
}

func (h *harness) sdk(key, origin string) sdk {
	client := &http.Client{Transport: keyTransport{key: key, origin: origin}}
	return sdk{
		flows:      emailauthnv1connect.NewFlowServiceClient(rpcClient(client, h.api)),
		sessions:   emailauthnv1connect.NewSessionServiceClient(rpcClient(client, h.api)),
		users:      emailauthnv1connect.NewUserServiceClient(rpcClient(client, h.api)),
		userEmails: emailauthnv1connect.NewUserEmailServiceClient(rpcClient(client, h.api)),
		config:     emailauthnv1connect.NewProjectConfigServiceClient(rpcClient(client, h.api)),
	}
}

func signInFlowRequest(email string) *emailauthnv1.CreateFlowRequest {
	return emailauthnv1.CreateFlowRequest_builder{
		Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
		Email:  proto.String(email),
	}.Build()
}

func returnedFlowRequest(email string) *emailauthnv1.CreateFlowRequest {
	req := signInFlowRequest(email)
	req.SetSendEmail(emailauthnv1.SendEmailInput_builder{Delivery: emailauthnv1.EmailDelivery_EMAIL_DELIVERY_RETURNED.Enum()}.Build())
	return req
}

func emailCodeRequest(created *emailauthnv1.CreateFlowResponse, code string) *emailauthnv1.AdvanceFlowRequest {
	return emailauthnv1.AdvanceFlowRequest_builder{
		Name:      proto.String(created.GetFlow().GetName()),
		FlowToken: proto.String(created.GetFlowToken()),
		Input:     emailauthnv1.FlowInput_builder{EmailCode: proto.String(code)}.Build(),
	}.Build()
}

func (h *harness) returnedFlow(s sdk, email string) *emailauthnv1.CreateFlowResponse {
	h.t.Helper()
	created, err := s.flows.CreateFlow(h.ctx, returnedFlowRequest(email))
	if err != nil {
		h.t.Fatal(err)
	}
	if len(created.GetCode()) != 6 {
		h.t.Fatalf("a returned flow for %s carried code %q", email, created.GetCode())
	}
	return created
}

func (h *harness) flowSignIn(s sdk, email string) *emailauthnv1.SignInResult {
	h.t.Helper()
	created := h.returnedFlow(s, email)
	advanced, err := s.flows.AdvanceFlow(h.ctx, emailCodeRequest(created, created.GetCode()))
	if err != nil {
		h.t.Fatal(err)
	}
	if !advanced.HasResult() {
		h.t.Fatalf("the code completed no sign-in: flow %v", advanced.GetFlow())
	}
	return advanced.GetResult()
}

func wantReason(t *testing.T, err error, code connect.Code, want emailauthnv1.ErrorReason) {
	t.Helper()
	if err == nil {
		t.Fatalf("succeeded; want %v", want)
	}
	if connect.CodeOf(err) != code || apierr.ReasonOf(err) != want {
		t.Fatalf("error = %v %v (%v), want %v %v", connect.CodeOf(err), apierr.ReasonOf(err), err, code, want)
	}
}

func TestDashboardToProduct(t *testing.T) {
	h := newHarness(t, nil)
	owner := h.browser()

	instance, err := owner.instance.GetInstance(h.ctx, &dashboardv1.GetInstanceRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if instance.GetInstance().GetLicense().GetState() != dashboardv1.LicenseState_LICENSE_STATE_LICENSED || instance.GetInstance().HasLocalMode() || instance.GetInstance().GetApiUri() != h.api {
		t.Fatalf("unexpected instance %v", instance.GetInstance())
	}
	_, err = owner.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{})
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_UNAUTHENTICATED)

	signedIn := owner.signIn("Owner@Example.com")
	if !signedIn.GetAccount().GetInstanceAdmin() || signedIn.GetAccount().GetEmail() != "owner@example.com" {
		t.Fatalf("unexpected account %v", signedIn.GetAccount())
	}

	created, err := owner.creates.CreateProject(h.ctx, dashboardv1.CreateProjectRequest_builder{
		Project: dashboardv1.Project_builder{DisplayName: proto.String("Storefront")}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	projectName := created.GetProject().GetName()
	projectID := mustID(t, projectName)
	issuer := h.api + "/projects/" + projectID.String()
	if got := created.GetProject(); got.GetIssuer() != issuer || got.GetJwksUri() != issuer+"/.well-known/jwks.json" || got.GetRole() != dashboardv1.MemberRole_MEMBER_ROLE_OWNER {
		t.Fatalf("unexpected project %v", got)
	}

	_, err = owner.projects.UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
		Project:    adminv1.Project_builder{Name: proto.String(projectName), RedirectUris: []string{"http://evil.example/cb"}}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"redirect_uris"}},
	}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	updated, err := owner.projects.UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
		Project: adminv1.Project_builder{
			Name:           proto.String(projectName),
			RedirectUris:   []string{"https://app.example.com/auth/callback", "http://localhost:3000/auth/callback"},
			AllowedOrigins: []string{"https://App.Example.com/"},
		}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"redirect_uris", "allowed_origins"}},
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if got := updated.GetProject().GetAllowedOrigins(); len(got) != 1 || got[0] != "https://app.example.com" {
		t.Fatalf("allowed origins = %v", got)
	}

	newKey := func(parent string, kind adminv1.ApiKeyKind) *adminv1.ApiKey {
		t.Helper()
		resp, err := owner.apiKeys.CreateApiKey(h.ctx, adminv1.CreateApiKeyRequest_builder{
			Parent: proto.String(parent),
			ApiKey: adminv1.ApiKey_builder{DisplayName: proto.String("ci"), Kind: kind.Enum()}.Build(),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetApiKey()
	}
	secretKey := newKey(projectName, adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	publishableKey := newKey(projectName, adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE)
	if !strings.HasPrefix(secretKey.GetSecret(), "ea_sk_") || !strings.HasPrefix(publishableKey.GetSecret(), "ea_pk_") ||
		strings.Count(secretKey.GetSecret(), "_") != 2 || strings.Count(publishableKey.GetSecret(), "_") != 2 {
		t.Fatalf("unexpected key shapes %q %q", secretKey.GetPrefix(), publishableKey.GetPrefix())
	}
	listed, err := owner.apiKeys.ListApiKeys(h.ctx, adminv1.ListApiKeysRequest_builder{Parent: proto.String(projectName)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range listed.GetApiKeys() {
		if key.GetKind() == adminv1.ApiKeyKind_API_KEY_KIND_SECRET && key.GetSecret() != "" {
			t.Fatal("a listed secret key still carried its secret")
		}
		if key.GetKind() == adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE && key.GetSecret() != publishableKey.GetSecret() {
			t.Fatal("a listed publishable key lost its value")
		}
	}

	backend := h.sdk(secretKey.GetSecret(), "")
	started := h.returnedFlow(backend, "user@example.com")
	if !strings.HasPrefix(started.GetLink(), "https://app.example.com/auth/callback?token=ea_lt_") || !strings.HasPrefix(started.GetFlowToken(), "ea_ft_") ||
		!strings.HasPrefix(started.GetFlow().GetName(), projectName+"/flows/") {
		t.Fatalf("unexpected returned flow: link %q, flow %q", started.GetLink(), started.GetFlow().GetName())
	}
	advanced, err := backend.flows.AdvanceFlow(h.ctx, emailCodeRequest(started, started.GetCode()))
	if err != nil {
		t.Fatal(err)
	}
	verified := advanced.GetResult()
	if advanced.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED || !verified.GetUserCreated() || verified.GetRefreshToken() == "" {
		t.Fatalf("the code did not complete the flow: %v", advanced.GetFlow())
	}
	if claims := tokenClaims(t, verified.GetAccessToken()); claims["iss"] != issuer || claims["aud"] != projectID.String() {
		t.Fatalf("the access token names issuer %v and audience %v, want %s and the project's ID", claims["iss"], claims["aud"], issuer)
	}
	authenticated, err := backend.sessions.AuthenticateSession(h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(verified.GetAccessToken())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if authenticated.GetUser().GetEmail() != "user@example.com" || authenticated.GetSession().GetName() != verified.GetSession().GetName() {
		t.Fatalf("authenticated as %v", authenticated.GetUser())
	}

	browserSDK := h.sdk(publishableKey.GetSecret(), "https://app.example.com")
	_, err = browserSDK.users.ListUsers(h.ctx, &emailauthnv1.ListUsersRequest{})
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
	_, err = h.sdk(publishableKey.GetSecret(), "https://evil.example").flows.CreateFlow(h.ctx, signInFlowRequest("user@example.com"))
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_ORIGIN_NOT_ALLOWED)
	_, err = browserSDK.flows.CreateFlow(h.ctx, returnedFlowRequest("user@example.com"))
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
	if emailed, err := browserSDK.flows.CreateFlow(h.ctx, signInFlowRequest("user@example.com")); err != nil || emailed.HasCode() || emailed.HasLink() || emailed.GetFlowToken() == "" {
		t.Fatalf("an emailed flow failed, carried its credentials, or carried no flow token (%v)", err)
	}
	if _, err := h.sdk(publishableKey.GetSecret(), "").flows.CreateFlow(h.ctx, signInFlowRequest("user@example.com")); err != nil {
		t.Fatalf("a native client with no Origin was refused: %v", err)
	}
	refreshed, err := browserSDK.sessions.RefreshSession(h.ctx, emailauthnv1.RefreshSessionRequest_builder{RefreshToken: proto.String(verified.GetRefreshToken())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.GetRefreshToken() == verified.GetRefreshToken() {
		t.Fatal("refresh did not rotate")
	}
	metadata, err := structpb.NewStruct(map[string]any{"tier": "gold"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backend.users.UpdateUser(h.ctx, emailauthnv1.UpdateUserRequest_builder{
		User:       emailauthnv1.User_builder{Name: proto.String(verified.GetUser().GetName()), Metadata: metadata}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"metadata"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	second := h.returnedFlow(backend, "user@example.com")
	tokenless := emailCodeRequest(second, second.GetCode())
	tokenless.ClearFlowToken()
	_, err = browserSDK.flows.AdvanceFlow(h.ctx, tokenless)
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID)
	inBrowser, err := browserSDK.flows.AdvanceFlow(h.ctx, emailCodeRequest(second, second.GetCode()))
	if err != nil || inBrowser.GetResult().GetUser().GetEmail() != "user@example.com" || inBrowser.GetResult().GetUser().HasMetadata() {
		t.Fatalf("a publishable key was handed the user's metadata: %v (%v)", inBrowser.GetResult().GetUser(), err)
	}
	onServer, err := backend.users.GetUser(h.ctx, emailauthnv1.GetUserRequest_builder{Name: proto.String(verified.GetUser().GetName())}.Build())
	if err != nil || onServer.GetUser().GetMetadata().GetFields()["tier"].GetStringValue() != "gold" {
		t.Fatalf("a secret key did not get the user's metadata back (%v)", err)
	}

	_, err = h.sdk("ea_sk_notarealkey", "").users.ListUsers(h.ctx, &emailauthnv1.ListUsersRequest{})
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_API_KEY_INVALID)
	otherKey := newKey(owner.createProject("Back office"), adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	other := h.sdk(otherKey.GetSecret(), "")
	users, err := other.users.ListUsers(h.ctx, &emailauthnv1.ListUsersRequest{})
	if err != nil || len(users.GetUsers()) != 0 {
		t.Fatalf("another project's key saw %d of this project's users (%v)", len(users.GetUsers()), err)
	}
	_, err = other.users.GetUser(h.ctx, emailauthnv1.GetUserRequest_builder{Name: proto.String(verified.GetUser().GetName())}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	if _, err := other.flows.CreateFlow(h.ctx, signInFlowRequest("user@example.com")); err != nil {
		t.Fatalf("a project with no email provider refused to capture a flow's email: %v", err)
	}

	rotated, err := owner.signingKeys.RotateSigningKey(h.ctx, adminv1.RotateSigningKeyRequest_builder{
		Parent:    proto.String(projectName),
		Algorithm: adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_EDDSA.Enum(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	jwks := h.get(updated.GetProject().GetJwksUri())
	var set struct {
		Keys []struct {
			Kid string `json:"kid"`
			Alg string `json:"alg"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(jwks, &set); err != nil || len(set.Keys) != 2 || set.Keys[0].Kid != rotated.GetSigningKey().GetKeyId() || set.Keys[0].Alg != "EdDSA" {
		t.Fatalf("unexpected JWKS after rotation: %s", jwks)
	}
	if _, err := backend.sessions.AuthenticateSession(h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(refreshed.GetAccessToken())}.Build()); err != nil {
		t.Fatalf("a token signed by the retiring key stopped verifying: %v", err)
	}

	if _, err := owner.apiKeys.RevokeApiKey(h.ctx, adminv1.RevokeApiKeyRequest_builder{Name: proto.String(secretKey.GetName())}.Build()); err != nil {
		t.Fatal(err)
	}
	_, err = backend.users.ListUsers(h.ctx, &emailauthnv1.ListUsersRequest{})
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_API_KEY_INVALID)

	audit, err := h.db.ListSecurityEvents(h.ctx, sqlc.ListSecurityEventsParams{ProjectIds: []uuid.UUID{projectID}, ActorKinds: []string{"account"}, RowLimit: 100})
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	for i := len(audit) - 1; i >= 0; i-- {
		actions = append(actions, audit[i].Type)
		if audit[i].ActorLabel != "owner@example.com" || audit[i].Source != "dashboard" {
			t.Fatalf("event %s names actor %q from %q", audit[i].Type, audit[i].ActorLabel, audit[i].Source)
		}
	}
	want := "project.created,project.updated,api_key.created,api_key.created,signing_key.rotated,api_key.revoked"
	if got := strings.Join(actions, ","); got != want {
		t.Fatalf("audit actions = %s\nwant          %s", got, want)
	}
}

func tokenClaims(t *testing.T, token string) map[string]any {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("%q is not a JWT", token)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	return claims
}

func (h *harness) get(url string) []byte {
	h.t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		h.t.Fatalf("GET %s: %d %v", url, resp.StatusCode, err)
	}
	return body
}

func (b *browser) invite(project, email string, role adminv1.MemberRole) *adminv1.Invitation {
	b.h.t.Helper()
	resp, err := b.members.CreateInvitation(b.h.ctx, adminv1.CreateInvitationRequest_builder{
		Parent:     proto.String(project),
		Invitation: adminv1.Invitation_builder{Email: proto.String(email), Role: role.Enum()}.Build(),
	}.Build())
	if err != nil {
		b.h.t.Fatal(err)
	}
	return resp.GetInvitation()
}

func (b *browser) invitations(project string) []string {
	b.h.t.Helper()
	resp, err := b.members.ListInvitations(b.h.ctx, adminv1.ListInvitationsRequest_builder{Parent: proto.String(project)}.Build())
	if err != nil {
		b.h.t.Fatal(err)
	}
	var emails []string
	for _, invitation := range resp.GetInvitations() {
		emails = append(emails, invitation.GetEmail()+":"+wire.EnumText(invitation.GetRole()))
	}
	return emails
}

func TestMembersAndInvitations(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	owner := w.owner
	project := func(b *browser) error {
		_, err := b.projects.GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(w.project)}.Build())
		return err
	}

	stranger := h.browser()
	if _, err := stranger.signIns.CreateSignIn(h.ctx, dashboardv1.CreateSignInRequest_builder{Email: proto.String("teammate@example.com")}.Build()); err != nil {
		t.Fatalf("an uninvited address learned it may not sign in: %v", err)
	}
	if got := len(h.outbox.to("teammate@example.com")); got != 0 {
		t.Fatalf("%d emails went to an uninvited address on an invite-only instance", got)
	}

	invited := owner.invite(w.project, "Teammate@example.com", adminv1.MemberRole_MEMBER_ROLE_DEVELOPER)
	if invited.GetEmail() != "teammate@example.com" || invited.GetProjectDisplayName() != "Storefront" || invited.GetInviterEmail() != "owner@example.com" {
		t.Fatalf("unexpected invitation %v", invited)
	}
	if mails := h.outbox.to("teammate@example.com"); len(mails) != 1 || !strings.Contains(mails[0].Subject, "invited you to Storefront") {
		t.Fatalf("invitation email missing: %d", len(mails))
	}
	owner.invite(w.project, "other@example.com", adminv1.MemberRole_MEMBER_ROLE_VIEWER)
	revoked := owner.invite(w.project, "revoked@example.com", adminv1.MemberRole_MEMBER_ROLE_ADMIN)
	if got := strings.Join(owner.invitations(w.project), ","); got != "teammate@example.com:developer,other@example.com:viewer,revoked@example.com:admin" {
		t.Fatalf("invitations = %s", got)
	}

	teammate := h.browser()
	signedIn := teammate.signIn("teammate@example.com")
	if signedIn.GetAccount().GetInstanceAdmin() || len(signedIn.GetInvitations()) != 1 || signedIn.GetInvitations()[0].GetName() != invited.GetName() {
		t.Fatalf("unexpected sign-in state: admin %v, invitations %v", signedIn.GetAccount().GetInstanceAdmin(), signedIn.GetInvitations())
	}
	wantReason(t, project(teammate), connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err := teammate.members.ListInvitations(h.ctx, adminv1.ListInvitationsRequest_builder{Parent: proto.String(w.project)}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	if again := owner.invite(w.project, "teammate@example.com", adminv1.MemberRole_MEMBER_ROLE_DEVELOPER); again.GetName() != invited.GetName() {
		t.Fatalf("re-inviting the same address made invitation %s beside %s", again.GetName(), invited.GetName())
	}

	other := h.browser()
	other.signIn("other@example.com")
	accept := func(b *browser, name string) (*dashboardv1.AcceptInvitationResponse, error) {
		return b.invites.AcceptInvitation(h.ctx, dashboardv1.AcceptInvitationRequest_builder{Name: proto.String(name)}.Build())
	}
	decline := func(b *browser, name string) error {
		_, err := b.members.DeleteInvitation(h.ctx, adminv1.DeleteInvitationRequest_builder{Name: proto.String(name)}.Build())
		return err
	}
	for name, b := range map[string]*browser{"another invitee": other, "the instance admin": owner} {
		t.Run(name, func(t *testing.T) {
			_, err := accept(b, invited.GetName())
			wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
		})
	}
	wantReason(t, decline(other, invited.GetName()), connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	account, err := other.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{})
	if err != nil || len(account.GetInvitations()) != 1 {
		t.Fatalf("the other invitee holds %d invitations (%v)", len(account.GetInvitations()), err)
	}
	if err := decline(other, account.GetInvitations()[0].GetName()); err != nil {
		t.Fatalf("an invitee could not decline: %v", err)
	}
	_, err = accept(other, account.GetInvitations()[0].GetName())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	wantReason(t, project(other), connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	if err := decline(owner, revoked.GetName()); err != nil {
		t.Fatalf("an admin could not revoke an invitation: %v", err)
	}
	if got := strings.Join(owner.invitations(w.project), ","); got != "teammate@example.com:developer" {
		t.Fatalf("invitations after a decline and a revoke = %s", got)
	}
	deleted, err := listEvents(t, owner, w.project, adminv1.SecurityEventFilter_builder{Types: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_INVITATION_DELETED}}.Build())
	if err != nil {
		t.Fatal(err)
	}
	want := "EVENT_TYPE_INVITATION_DELETED owner@example.com " + w.project + " revoked@example.com\nEVENT_TYPE_INVITATION_DELETED other@example.com " + w.project + " other@example.com"
	if got := describeEvents(deleted); got != want {
		t.Fatalf("the security events hold\n%s\nfor a decline and a revoke, want\n%s", got, want)
	}
	before := len(h.outbox.to("revoked@example.com"))
	if _, err := h.browser().signIns.CreateSignIn(h.ctx, dashboardv1.CreateSignInRequest_builder{Email: proto.String("revoked@example.com")}.Build()); err != nil {
		t.Fatal(err)
	}
	if len(h.outbox.to("revoked@example.com")) != before {
		t.Fatal("a revoked invitation still let its address sign in")
	}

	joined, err := accept(teammate, invited.GetName())
	if err != nil {
		t.Fatal(err)
	}
	if joined.GetProject().GetName() != w.project || joined.GetProject().GetRole() != dashboardv1.MemberRole_MEMBER_ROLE_DEVELOPER {
		t.Fatalf("accepting answered %v", joined.GetProject())
	}
	got, err := teammate.projects.GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(w.project)}.Build())
	if err != nil || got.GetProject().GetRole() != adminv1.MemberRole_MEMBER_ROLE_DEVELOPER {
		t.Fatalf("a developer could not read the project as a developer: %v (%v)", got.GetProject().GetRole(), err)
	}
	if len(owner.invitations(w.project)) != 0 {
		t.Fatal("an accepted invitation is still listed")
	}
	_, err = accept(teammate, invited.GetName())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	key := adminv1.ApiKey_builder{DisplayName: proto.String("mine"), Kind: adminv1.ApiKeyKind_API_KEY_KIND_SECRET.Enum()}.Build()
	if _, err := teammate.apiKeys.CreateApiKey(h.ctx, adminv1.CreateApiKeyRequest_builder{Parent: proto.String(w.project), ApiKey: key}.Build()); err != nil {
		t.Fatalf("a developer could not create a key: %v", err)
	}
	wantReason(t, decline(teammate, owner.invite(w.project, "later@example.com", adminv1.MemberRole_MEMBER_ROLE_VIEWER).GetName()),
		connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
	_, err = teammate.projects.DeleteProject(h.ctx, adminv1.DeleteProjectRequest_builder{Name: proto.String(w.project)}.Build())
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)

	members, err := owner.members.ListMembers(h.ctx, adminv1.ListMembersRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil || len(members.GetMembers()) != 1 {
		t.Fatalf("%d members (%v)", len(members.GetMembers()), err)
	}
	member := members.GetMembers()[0]
	if member.GetEmail() != "teammate@example.com" || member.GetRole() != adminv1.MemberRole_MEMBER_ROLE_DEVELOPER {
		t.Fatalf("unexpected member %v", member)
	}
	_, err = teammate.members.UpdateMember(h.ctx, adminv1.UpdateMemberRequest_builder{
		Member:     adminv1.Member_builder{Name: proto.String(member.GetName()), Role: adminv1.MemberRole_MEMBER_ROLE_OWNER.Enum()}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"role"}},
	}.Build())
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)

	if _, err := teammate.members.DeleteMember(h.ctx, adminv1.DeleteMemberRequest_builder{Name: proto.String(member.GetName())}.Build()); err != nil {
		t.Fatalf("a member could not leave: %v", err)
	}
	wantReason(t, project(teammate), connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
}

func TestAcceptLosesToARevoke(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	invitation := w.owner.invite(w.project, "teammate@example.com", adminv1.MemberRole_MEMBER_ROLE_ADMIN)
	teammate := h.browser()
	teammate.signIn("teammate@example.com")
	ids, err := resource.Parse(resource.Invitation, invitation.GetName())
	if err != nil {
		t.Fatal(err)
	}
	revoke := postgrestest.Hold(t, h.db, func(q *sqlc.Queries) error {
		_, err := q.DeleteInvitation(h.ctx, sqlc.DeleteInvitationParams{ProjectID: ids[0].UUID, ID: ids[1].UUID})
		return err
	})
	accepted := postgrestest.Blocked(t, h.db, func() error {
		_, err := teammate.invites.AcceptInvitation(h.ctx, dashboardv1.AcceptInvitationRequest_builder{Name: proto.String(invitation.GetName())}.Build())
		return err
	})
	revoke()
	wantReason(t, accepted(), connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = teammate.projects.GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(w.project)}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
}

func TestDashboardSession(t *testing.T) {
	h := newHarness(t, nil)
	owner := h.browser()
	owner.signIn("owner@example.com")

	h.clock.Advance(11 * time.Minute)
	if _, err := owner.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{}); err != nil {
		t.Fatalf("an expired access cookie was not refreshed: %v", err)
	}
	h.clock.Advance(11 * time.Minute)
	if _, err := owner.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{}); err != nil {
		t.Fatalf("the rotated refresh cookie did not work: %v", err)
	}

	req, _ := http.NewRequest(http.MethodPost, h.api+dashboardv1connect.AccountServiceGetAccountProcedure, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	resp, err := owner.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("a cross-origin dashboard request got %d", resp.StatusCode)
	}

	if _, err := owner.signIns.SignOut(h.ctx, &dashboardv1.SignOutRequest{}); err != nil {
		t.Fatal(err)
	}
	_, err = owner.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{})
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_UNAUTHENTICATED)
}

func TestInstanceAdmins(t *testing.T) {
	h := newHarness(t, func(cfg *config.Config) {
		cfg.Admins = []string{"owner@example.com", "second@example.com"}
	})
	admin := func(b *browser) bool {
		t.Helper()
		got, err := b.accounts.GetAccount(h.ctx, &dashboardv1.GetAccountRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return got.GetAccount().GetInstanceAdmin()
	}
	owner, second := h.browser(), h.browser()
	if !owner.signIn("owner@example.com").GetAccount().GetInstanceAdmin() || !second.signIn("second@example.com").GetAccount().GetInstanceAdmin() {
		t.Fatal("an address in EMAILAUTHN_ADMINS did not sign in as an instance admin")
	}

	stranger := h.browser()
	stranger.startSignIn("stranger@example.com")
	if len(h.outbox.to("stranger@example.com")) != 0 {
		t.Fatal("an address that is neither listed nor invited was sent a sign-in code")
	}
	project := owner.createProject("Storefront")
	if _, err := owner.members.CreateInvitation(h.ctx, adminv1.CreateInvitationRequest_builder{
		Parent:     proto.String(project),
		Invitation: adminv1.Invitation_builder{Email: proto.String("stranger@example.com"), Role: adminv1.MemberRole_MEMBER_ROLE_VIEWER.Enum()}.Build(),
	}.Build()); err != nil {
		t.Fatal(err)
	}
	if stranger.signIn("stranger@example.com").GetAccount().GetInstanceAdmin() {
		t.Fatal("an invited address signed in as an instance admin")
	}
	_, err := stranger.creates.CreateProject(h.ctx, dashboardv1.CreateProjectRequest_builder{
		Project: dashboardv1.Project_builder{DisplayName: proto.String("Mine")}.Build(),
	}.Build())
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)

	h.restart(func(cfg *config.Config) {
		cfg.Admins = []string{"owner@example.com", "stranger@example.com", "later@example.com"}
	})
	if !admin(owner) || admin(second) || !admin(stranger) {
		t.Fatalf("after a restart with another list: owner %v, second %v, stranger %v; want only those listed", admin(owner), admin(second), admin(stranger))
	}
	reconciled := map[string]any{}
	for _, e := range h.everyEvent() {
		if e.Type != "account.updated" {
			continue
		}
		var detail map[string]any
		if err := json.Unmarshal(e.Detail, &detail); err != nil {
			t.Fatal(err)
		}
		if e.Source != "system" || e.ActorKind != "system" || e.ProjectID != nil || e.TargetType != "account" || e.TargetID == nil || e.Email != e.TargetLabel {
			t.Fatalf("the reconcile event %+v is not the system's, instance-wide, on the account", e)
		}
		reconciled[e.TargetLabel] = detail["instance_admin"]
	}
	if want := map[string]any{"second@example.com": false, "stranger@example.com": true}; !maps.Equal(reconciled, want) {
		t.Fatalf("account.updated after the restart: %v, want %v", reconciled, want)
	}
	_, err = second.creates.CreateProject(h.ctx, dashboardv1.CreateProjectRequest_builder{
		Project: dashboardv1.Project_builder{DisplayName: proto.String("Theirs")}.Build(),
	}.Build())
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
	if h.browser().signIn("second@example.com").GetAccount().GetInstanceAdmin() {
		t.Fatal("an account dropped from the list signed in as an instance admin again")
	}
	if !h.browser().signIn("later@example.com").GetAccount().GetInstanceAdmin() {
		t.Fatal("an address added to the list did not sign in as an instance admin")
	}
	for _, name := range []string{"One", "Two", "Three"} {
		if _, err := stranger.creates.CreateProject(h.ctx, dashboardv1.CreateProjectRequest_builder{
			Project: dashboardv1.Project_builder{DisplayName: proto.String(name)}.Build(),
		}.Build()); err != nil {
			t.Fatalf("a self-hosted instance refused project %s: %v", name, err)
		}
	}
}

func TestMetricsCountRefusedCalls(t *testing.T) {
	h := newHarness(t, func(cfg *config.Config) { mcpOn(cfg); cfg.MetricsToken = "scrape" })
	_, err := h.sdk("ea_sk_notakey", "").users.ListUsers(h.ctx, &emailauthnv1.ListUsersRequest{})
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_API_KEY_INVALID)
	w := h.workspace()
	access, _ := h.agent().connect(w.owner, dashboardv1.ConnectionScope_CONNECTION_SCOPE_READ)
	if _, err := call(h.ctx, h.session(access), "list_projects", map[string]any{}); err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequestWithContext(h.ctx, http.MethodGet, h.api+"/metrics", nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("metrics without the token: %v (%v)", resp.StatusCode, err)
	}
	req.Header.Set("Authorization", "Bearer scrape")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`code="unauthenticated",procedure="emailauthn.v1.UserService/ListUsers"`,
		`emailauthn_http_requests_total{route="POST /oauth/token",status="200"} 1`,
		`emailauthn_http_requests_total{route="/mcp",status="200"}`,
		`emailauthn_mcp_tool_calls_total{code="ok",tool="list_projects"} 1`,
	} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("%s is not counted:\n%s", want, body)
		}
	}
	if strings.Contains(string(body), `route="/emailauthn.v1.UserService/"`) {
		t.Fatalf("an RPC is counted as an HTTP route too:\n%s", body)
	}
}
