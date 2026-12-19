//go:build integration

package app_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

const (
	socialClientID = "emailauthn-test"
	socialSecret   = "the client secret"
	socialReturn   = "https://app.example.com/auth/callback"
)

type issuerAccount struct {
	subject  string
	email    string
	verified bool
}

type issuedCode struct {
	challenge string
	nonce     string
	redirect  string
	account   issuerAccount
}

type fakeIssuer struct {
	t      *testing.T
	server *httptest.Server
	key    *rsa.PrivateKey

	mu      sync.Mutex
	account issuerAccount
	refuse  string
	codes   map[string]issuedCode
}

func newFakeIssuer(t *testing.T) *fakeIssuer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeIssuer{t: t, key: key, codes: map[string]issuedCode{}}
	f.server = httptest.NewServer(f)
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeIssuer) as(account issuerAccount) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.account, f.refuse = account, ""
}

func (f *fakeIssuer) refuseWith(code string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refuse = code
}

func issuerJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (f *fakeIssuer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	base := f.server.URL
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		issuerJSON(w, 200, map[string]any{
			"issuer":                                base,
			"authorization_endpoint":                base + "/authorize",
			"token_endpoint":                        base + "/token",
			"jwks_uri":                              base + "/jwks",
			"token_endpoint_auth_methods_supported": []string{"client_secret_basic"},
		})
	case "/jwks":
		issuerJSON(w, 200, map[string]any{"keys": []any{map[string]any{
			"kty": "RSA",
			"kid": "fake",
			"alg": "RS256",
			"use": "sig",
			"n":   base64.RawURLEncoding.EncodeToString(f.key.N.Bytes()),
			"e":   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(f.key.E)).Bytes()),
		}}})
	case "/authorize":
		q := r.URL.Query()
		redirect, err := url.Parse(q.Get("redirect_uri"))
		if err != nil || q.Get("client_id") != socialClientID || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" {
			http.Error(w, "bad authorization request", http.StatusBadRequest)
			return
		}
		back := url.Values{"state": {q.Get("state")}}
		if f.refuse != "" {
			back.Set("error", f.refuse)
			back.Set("error_description", "the person said no")
		} else {
			code := rand.Text()
			f.codes[code] = issuedCode{challenge: q.Get("code_challenge"), nonce: q.Get("nonce"), redirect: redirect.String(), account: f.account}
			back.Set("code", code)
		}
		redirect.RawQuery = back.Encode()
		http.Redirect(w, r, redirect.String(), http.StatusFound)
	case "/token":
		id, secret, ok := r.BasicAuth()
		if !ok || id != url.QueryEscape(socialClientID) || secret != url.QueryEscape(socialSecret) {
			issuerJSON(w, 401, map[string]any{"error": "invalid_client"})
			return
		}
		if err := r.ParseForm(); err != nil {
			issuerJSON(w, 400, map[string]any{"error": "invalid_request"})
			return
		}
		issued, found := f.codes[r.PostForm.Get("code")]
		delete(f.codes, r.PostForm.Get("code"))
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if !found || base64.RawURLEncoding.EncodeToString(sum[:]) != issued.challenge || r.PostForm.Get("redirect_uri") != issued.redirect {
			issuerJSON(w, 400, map[string]any{"error": "invalid_grant"})
			return
		}
		now := time.Now()
		claims := jwt.MapClaims{
			"iss":   base,
			"aud":   socialClientID,
			"sub":   issued.account.subject,
			"iat":   now.Unix(),
			"exp":   now.Add(time.Hour).Unix(),
			"nonce": issued.nonce,
		}
		if issued.account.email != "" {
			claims["email"] = issued.account.email
			claims["email_verified"] = issued.account.verified
		}
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		token.Header["kid"] = "fake"
		signed, err := token.SignedString(f.key)
		if err != nil {
			f.t.Error(err)
		}
		issuerJSON(w, 200, map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": signed})
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeIssuer) callback(t *testing.T, authorizationURI string) *http.Response {
	t.Helper()
	issuer, err := url.Parse(f.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{CheckRedirect: func(req *http.Request, _ []*http.Request) error {
		if req.URL.Host == issuer.Host || strings.Contains(req.URL.Path, "/social/") {
			return nil
		}
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(authorizationURI)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp
}

func (f *fakeIssuer) follow(t *testing.T, authorizationURI string) *url.URL {
	t.Helper()
	resp := f.callback(t, authorizationURI)
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("the callback answered %d, want 303", resp.StatusCode)
	}
	back, err := resp.Location()
	if err != nil {
		t.Fatal(err)
	}
	return back
}

type socialWorld struct {
	*flowWorld
	issuer    *fakeIssuer
	providers adminv1connect.SocialProviderServiceClient
	tests     dashboardv1connect.SocialProviderTestServiceClient
	project   string
}

func newSocialWorld(t *testing.T) *socialWorld {
	t.Helper()
	issuer := newFakeIssuer(t)
	h := newHarness(t, func(cfg *config.Config) { cfg.Social.AllowPrivateIssuers = true })
	w := h.workspace()
	if _, err := w.owner.projects.UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
		Project:    adminv1.Project_builder{Name: proto.String(w.project), RedirectUris: []string{socialReturn}}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"redirect_uris"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	return &socialWorld{
		flowWorld: &flowWorld{
			h:           h,
			w:           w,
			secret:      h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), ""),
			publishable: h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE), ""),
		},
		issuer:    issuer,
		providers: adminv1connect.NewSocialProviderServiceClient(rpcClient(w.owner.client, h.api)),
		tests:     dashboardv1connect.NewSocialProviderTestServiceClient(rpcClient(w.owner.client, h.api)),
		project:   w.project,
	}
}

func (s *socialWorld) oidcProvider(id string) *adminv1.SocialProvider {
	return adminv1.SocialProvider_builder{
		Id:           proto.String(id),
		Kind:         emailauthnv1.SocialProviderKind_SOCIAL_PROVIDER_KIND_OIDC.Enum(),
		ClientId:     proto.String(socialClientID),
		ClientSecret: proto.String(socialSecret),
		Oidc:         adminv1.OidcSettings_builder{Issuer: proto.String(s.issuer.server.URL)}.Build(),
	}.Build()
}

func (s *socialWorld) createProvider(id string) *adminv1.SocialProvider {
	s.h.t.Helper()
	created, err := s.providers.CreateSocialProvider(s.h.ctx, adminv1.CreateSocialProviderRequest_builder{Parent: proto.String(s.project), SocialProvider: s.oidcProvider(id)}.Build())
	if err != nil {
		s.h.t.Fatal(err)
	}
	return created.GetSocialProvider()
}

func (s *socialWorld) startSocial(caller sdk, created *emailauthnv1.CreateFlowResponse, provider string) string {
	s.h.t.Helper()
	started, err := s.advance(caller, created, emailauthnv1.FlowInput_builder{
		StartSocial: emailauthnv1.StartSocialInput_builder{Provider: proto.String(provider), ReturnUri: proto.String(socialReturn)}.Build(),
	}.Build())
	if err != nil {
		s.h.t.Fatal(err)
	}
	if started.GetAuthorizationUri() == "" {
		s.h.t.Fatalf("start_social returned no authorization URI: flow %v", started.GetFlow())
	}
	return started.GetAuthorizationUri()
}

func (s *socialWorld) roundTrip(caller sdk, created *emailauthnv1.CreateFlowResponse, provider string) string {
	s.h.t.Helper()
	back := s.issuer.follow(s.h.t, s.startSocial(caller, created, provider))
	if got := back.Scheme + "://" + back.Host + back.Path; got != socialReturn || back.Query().Get("flow_result") == "" {
		s.h.t.Fatalf("returned to %s", back)
	}
	return back.Query().Get("flow_result")
}

func socialResult(result string) *emailauthnv1.FlowInput {
	return emailauthnv1.FlowInput_builder{SocialResult: proto.String(result)}.Build()
}

func (s *socialWorld) signIn(account issuerAccount) (*emailauthnv1.CreateFlowResponse, *emailauthnv1.AdvanceFlowResponse, error) {
	s.h.t.Helper()
	s.issuer.as(account)
	created := s.start(s.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum()})
	result := s.roundTrip(s.publishable, created, "acme")
	advanced, err := s.advance(s.publishable, created, socialResult(result))
	return created, advanced, err
}

func (s *socialWorld) identities(user string) []*emailauthnv1.SocialIdentity {
	s.h.t.Helper()
	listed, err := emailauthnv1connect.NewSocialIdentityServiceClient(rpcClient(&http.Client{Transport: s.secretTransport()}, s.h.api)).
		ListSocialIdentities(s.h.ctx, emailauthnv1.ListSocialIdentitiesRequest_builder{Parent: proto.String(user)}.Build())
	if err != nil {
		s.h.t.Fatal(err)
	}
	return listed.GetSocialIdentities()
}

func (s *socialWorld) secretTransport() http.RoundTripper {
	return keyTransport{key: s.w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)}
}

func (s *socialWorld) lastProjectCode(address string) string {
	s.h.t.Helper()
	messages := s.h.emailLog(mustID(s.h.t, s.project), address)
	if len(messages) == 0 {
		s.h.t.Fatalf("no email to %s", address)
	}
	newest := slices.MaxFunc(messages, func(a, b sqlc.EmailMessage) int { return a.CreatedAt.Compare(b.CreatedAt) })
	code := codePattern.FindString(*newest.TextBody)
	if code == "" {
		s.h.t.Fatalf("no code in the email to %s", address)
	}
	return code
}

func errorMetadata(err error) map[string]string {
	connectErr, ok := errors.AsType[*connect.Error](err)
	if !ok {
		return nil
	}
	for _, d := range connectErr.Details() {
		msg, err := connectproto.UnmarshalErrorDetail(d)
		if err != nil {
			continue
		}
		if info, ok := msg.(*errdetails.ErrorInfo); ok {
			return info.GetMetadata()
		}
	}
	return nil
}

func TestSocialProviderAdmin(t *testing.T) {
	s := newSocialWorld(t)
	created := s.createProvider("acme")
	if created.GetName() != s.project+"/socialProviders/acme" || created.GetDisplayName() != "acme" || !created.GetEnabled() || !created.GetAllowSignUp() ||
		!created.GetClientSecretSet() || created.GetClientSecret() != "" || created.GetCallbackUri() != s.h.api+"/projects/"+mustID(t, s.project).String()+"/social/acme/callback" {
		t.Fatalf("created %v", created)
	}

	tests := map[string]struct {
		provider  *adminv1.SocialProvider
		requestID string
		code      connect.Code
		reason    emailauthnv1.ErrorReason
	}{
		"duplicate id":     {provider: s.oidcProvider("acme"), code: connect.CodeAlreadyExists, reason: emailauthnv1.ErrorReason_ERROR_REASON_ALREADY_EXISTS},
		"a new request ID": {provider: s.oidcProvider("acme"), requestID: "r1", code: connect.CodeAlreadyExists, reason: emailauthnv1.ErrorReason_ERROR_REASON_ALREADY_EXISTS},
		"bad id":           {provider: s.oidcProvider("Acme"), code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"settings of another kind": {
			provider: adminv1.SocialProvider_builder{Id: proto.String("google"), Kind: emailauthnv1.SocialProviderKind_SOCIAL_PROVIDER_KIND_GOOGLE.Enum(), ClientId: proto.String("c"), ClientSecret: proto.String("s"),
				Oidc: adminv1.OidcSettings_builder{Issuer: proto.String("https://id.example.com")}.Build()}.Build(),
			code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT,
		},
		"issuer without discovery": {
			provider: adminv1.SocialProvider_builder{Id: proto.String("nowhere"), Kind: emailauthnv1.SocialProviderKind_SOCIAL_PROVIDER_KIND_OIDC.Enum(), ClientId: proto.String("c"), ClientSecret: proto.String("s"),
				Oidc: adminv1.OidcSettings_builder{Issuer: proto.String(s.issuer.server.URL + "/missing")}.Build()}.Build(),
			code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_ISSUER_INVALID,
		},
		"no secret": {
			provider: adminv1.SocialProvider_builder{Id: proto.String("github"), Kind: emailauthnv1.SocialProviderKind_SOCIAL_PROVIDER_KIND_GITHUB.Enum(), ClientId: proto.String("c")}.Build(),
			code:     connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := s.providers.CreateSocialProvider(s.h.ctx, adminv1.CreateSocialProviderRequest_builder{Parent: proto.String(s.project), SocialProvider: tc.provider, RequestId: proto.String(tc.requestID)}.Build())
			wantReason(t, err, tc.code, tc.reason)
		})
	}

	retry := adminv1.CreateSocialProviderRequest_builder{Parent: proto.String(s.project), SocialProvider: s.oidcProvider("retried"), RequestId: proto.String("r2")}.Build()
	first, err := s.providers.CreateSocialProvider(s.h.ctx, retry)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.providers.CreateSocialProvider(s.h.ctx, retry)
	if err != nil || !proto.Equal(first, second) {
		t.Fatalf("a retried create returned %v (%v), want %v", second, err, first)
	}
	if _, err := s.providers.DeleteSocialProvider(s.h.ctx, adminv1.DeleteSocialProviderRequest_builder{Name: proto.String(first.GetSocialProvider().GetName())}.Build()); err != nil {
		t.Fatal(err)
	}

	updated, err := s.providers.UpdateSocialProvider(s.h.ctx, adminv1.UpdateSocialProviderRequest_builder{
		SocialProvider: adminv1.SocialProvider_builder{Name: proto.String(created.GetName()), DisplayName: proto.String("Acme SSO"), AllowSignUp: proto.Bool(false)}.Build(),
		UpdateMask:     &fieldmaskpb.FieldMask{Paths: []string{"display_name", "allow_sign_up"}},
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if updated.GetSocialProvider().GetDisplayName() != "Acme SSO" || updated.GetSocialProvider().GetAllowSignUp() || !updated.GetSocialProvider().GetClientSecretSet() {
		t.Fatalf("updated %v", updated.GetSocialProvider())
	}
	_, err = s.providers.UpdateSocialProvider(s.h.ctx, adminv1.UpdateSocialProviderRequest_builder{
		SocialProvider: adminv1.SocialProvider_builder{Name: proto.String(created.GetName())}.Build(),
		UpdateMask:     &fieldmaskpb.FieldMask{Paths: []string{"kind"}},
	}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)

	listed, err := s.providers.ListSocialProviders(s.h.ctx, adminv1.ListSocialProvidersRequest_builder{Parent: proto.String(s.project)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.GetSocialProviders()) != 1 {
		t.Fatalf("listed %d providers, want 1", len(listed.GetSocialProviders()))
	}
	started, err := s.tests.StartSocialProviderTest(s.h.ctx, dashboardv1.StartSocialProviderTestRequest_builder{Name: proto.String(created.GetName())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	s.issuer.as(issuerAccount{subject: "tester", email: "tester@example.com", verified: true})
	back := s.issuer.follow(t, started.GetAuthorizationUri())
	if back.Query().Get("test") != started.GetTest() || !strings.HasPrefix(back.String(), s.h.server.URL+"/dashboard/projects/") {
		t.Fatalf("the test returned to %s", back)
	}
	result, err := s.tests.GetSocialProviderTestResult(s.h.ctx, dashboardv1.GetSocialProviderTestResultRequest_builder{Name: proto.String(started.GetTest())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if got := result.GetTest(); got.GetSubject() != "tester" || got.GetEmail() != "tester@example.com" || !got.GetEmailVerified() || got.GetClaims().GetFields()["sub"].GetStringValue() != "tester" || !got.HasCompleteTime() {
		t.Fatalf("test result %v", got)
	}
	if s.userCount() != 0 {
		t.Fatal("a provider test created a user")
	}

	refused, err := s.tests.StartSocialProviderTest(s.h.ctx, dashboardv1.StartSocialProviderTestRequest_builder{Name: proto.String(created.GetName())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	s.issuer.refuseWith("access_denied")
	s.issuer.follow(t, refused.GetAuthorizationUri())
	result, err = s.tests.GetSocialProviderTestResult(s.h.ctx, dashboardv1.GetSocialProviderTestResultRequest_builder{Name: proto.String(refused.GetTest())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if got := result.GetTest().GetProviderError(); got != "access_denied: the person said no" {
		t.Fatalf("provider_error = %q", got)
	}

	resp, err := http.Get(created.GetCallbackUri() + "?state=forged&code=x")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("a forged state answered %d, want 400", resp.StatusCode)
	}
}

func TestSocialSignIn(t *testing.T) {
	s := newSocialWorld(t)
	s.createProvider("acme")
	member := s.createUser("member@example.com", false)
	confirmable := s.createUser("confirm@example.com", false)

	config, err := s.publishable.config.GetProjectConfig(s.h.ctx, &emailauthnv1.GetProjectConfigRequest{})
	if err != nil {
		t.Fatal(err)
	}
	listed := config.GetProjectConfig().GetSocialProviders()
	if !slices.Contains(config.GetProjectConfig().GetFirstFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_SOCIAL) || len(listed) != 1 ||
		listed[0].GetId() != "acme" || listed[0].GetKind() != emailauthnv1.SocialProviderKind_SOCIAL_PROVIDER_KIND_OIDC || listed[0].GetDisplayName() == "" {
		t.Fatalf("project config: first factors %v, social providers %v", config.GetProjectConfig().GetFirstFactors(), listed)
	}

	created := s.start(s.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum()})
	if !slices.Contains(created.GetFlow().GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_SOCIAL) {
		t.Fatalf("social is not offered: %v", created.GetFlow().GetFactors())
	}

	tests := []struct {
		name    string
		account issuerAccount
		user    string
		created bool
		confirm string
		code    connect.Code
		reason  emailauthnv1.ErrorReason
	}{
		{name: "new verified account signs up", account: issuerAccount{subject: "new-1", email: "new@example.com", verified: true}, created: true},
		{name: "linked account signs in", account: issuerAccount{subject: "new-1", email: "changed@example.com", verified: true}},
		{name: "verified address links", account: issuerAccount{subject: "member-1", email: "member@example.com", verified: true}, user: member.GetName()},
		{name: "unverified address confirms", account: issuerAccount{subject: "confirm-1", email: "confirm@example.com"}, user: confirmable.GetName(), confirm: "confirm@example.com"},
		{name: "no address", account: issuerAccount{subject: "anon-1"}, code: connect.CodeFailedPrecondition, reason: emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_EMAIL_MISSING},
	}
	users := map[string]string{}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			flow, advanced, err := s.signIn(tc.account)
			if tc.reason != emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
				wantReason(t, err, tc.code, tc.reason)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.confirm != "" {
				if advanced.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_CONFIRM_EMAIL || advanced.GetFlow().GetPendingSocialProvider() != "acme" || advanced.HasResult() {
					t.Fatalf("flow %v, want CONFIRM_EMAIL for acme", advanced.GetFlow())
				}
				if advanced, err = s.advance(s.publishable, flow, code(s.lastProjectCode(tc.confirm))); err != nil {
					t.Fatal(err)
				}
			}
			result := advanced.GetResult()
			if result == nil {
				t.Fatalf("no result: flow %v", advanced.GetFlow())
			}
			if result.GetUserCreated() != tc.created || (tc.user != "" && result.GetUser().GetName() != tc.user) {
				t.Fatalf("signed in %s (created %v), want %s (created %v)", result.GetUser().GetName(), result.GetUserCreated(), tc.user, tc.created)
			}
			amr := result.GetSession().GetAmr()
			if !slices.Contains(amr, "fed") || (tc.confirm != "") != slices.Contains(amr, "email") || slices.Contains(amr, "mfa") {
				t.Fatalf("amr %v", amr)
			}
			users[tc.account.subject] = result.GetUser().GetName()
			linked := s.identities(result.GetUser().GetName())
			if !slices.ContainsFunc(linked, func(i *emailauthnv1.SocialIdentity) bool {
				return i.GetSubject() == tc.account.subject && i.GetProvider() == "acme"
			}) {
				t.Fatalf("identities %v lack %s", linked, tc.account.subject)
			}
		})
	}
	if users["new-1"] == "" || users["new-1"] == member.GetName() {
		t.Fatalf("the linked account signed in as %q", users["new-1"])
	}

	t.Run("provider refusal", func(t *testing.T) {
		created := s.start(s.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum()})
		s.issuer.refuseWith("access_denied")
		result := s.roundTrip(s.publishable, created, "acme")
		_, err := s.advance(s.publishable, created, socialResult(result))
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_PROVIDER_ERROR)
		if meta := errorMetadata(err); meta["provider"] != "acme" || meta["provider_error"] != "access_denied" {
			t.Fatalf("metadata %v", meta)
		}
	})

	t.Run("result spent once", func(t *testing.T) {
		s.issuer.as(issuerAccount{subject: "new-1", email: "new@example.com", verified: true})
		created := s.start(s.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum()})
		result := s.roundTrip(s.publishable, created, "acme")
		_, err := s.advance(s.publishable, created, socialResult(result+"x"))
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_RESULT_INVALID)
		if _, err := s.advance(s.publishable, created, socialResult(result)); err != nil {
			t.Fatal(err)
		}
		_, err = s.advance(s.publishable, created, socialResult(result))
		if err == nil {
			t.Fatal("a spent flow_result was accepted twice")
		}
	})

	t.Run("unregistered return uri", func(t *testing.T) {
		created := s.start(s.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum()})
		_, err := s.advance(s.publishable, created, emailauthnv1.FlowInput_builder{
			StartSocial: emailauthnv1.StartSocialInput_builder{Provider: proto.String("acme"), ReturnUri: proto.String("https://evil.example.com/cb")}.Build(),
		}.Build())
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REDIRECT_URI_NOT_ALLOWED)
	})

	t.Run("sign-ups off at the provider", func(t *testing.T) {
		if _, err := s.providers.UpdateSocialProvider(s.h.ctx, adminv1.UpdateSocialProviderRequest_builder{
			SocialProvider: adminv1.SocialProvider_builder{Name: proto.String(s.project + "/socialProviders/acme"), AllowSignUp: proto.Bool(false)}.Build(),
			UpdateMask:     &fieldmaskpb.FieldMask{Paths: []string{"allow_sign_up"}},
		}.Build()); err != nil {
			t.Fatal(err)
		}
		before := s.userCount()
		_, _, err := s.signIn(issuerAccount{subject: "late-1", email: "late@example.com", verified: true})
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_SIGN_UPS_DISABLED)
		if s.userCount() != before {
			t.Fatal("a refused sign-up created a user")
		}
	})

	t.Run("a link with one email per user adds no address", func(t *testing.T) {
		signedIn := s.h.flowSignIn(s.secret, "single@example.com")
		user, userName := s.h.sdk(signedIn.GetAccessToken(), ""), signedIn.GetUser().GetName()
		s.issuer.as(issuerAccount{subject: "single-1", email: "single-alt@example.com", verified: true})
		created := s.start(user, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_LINK_IDENTITY.Enum()})
		if _, err := s.advance(user, created, socialResult(s.roundTrip(user, created, "acme"))); err != nil {
			t.Fatal(err)
		}
		if got := s.addressesOf(userName); len(s.identities(userName)) != 1 || !slices.Equal(got, []string{"single@example.com"}) {
			t.Fatalf("%d identities and addresses %v, want the link and no new address", len(s.identities(userName)), got)
		}
		if _, err := s.secret.users.DeleteUser(s.h.ctx, emailauthnv1.DeleteUserRequest_builder{Name: proto.String(userName)}.Build()); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("link and unlink", func(t *testing.T) {
		s.w.allowSeveralEmails()
		signedIn := s.h.flowSignIn(s.secret, "linker@example.com")
		user := s.h.sdk(signedIn.GetAccessToken(), "")
		userName := signedIn.GetUser().GetName()

		link := func(account issuerAccount) (*emailauthnv1.AdvanceFlowResponse, error) {
			s.issuer.as(account)
			created := s.start(user, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_LINK_IDENTITY.Enum()})
			result := s.roundTrip(user, created, "acme")
			return s.advance(user, created, socialResult(result))
		}
		_, err := link(issuerAccount{subject: "member-1", email: "member@example.com", verified: true})
		wantReason(t, err, connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_IDENTITY_IN_USE)

		linked, err := link(issuerAccount{subject: "linker-1", email: "linker-alt@example.com", verified: true})
		if err != nil {
			t.Fatal(err)
		}
		if linked.GetFlow().GetState() != emailauthnv1.FlowState_FLOW_STATE_COMPLETED || linked.GetResult().GetUser().GetName() != userName || linked.GetResult().HasSession() {
			t.Fatalf("link flow %v", linked.GetFlow())
		}
		identities := s.identities(userName)
		if len(identities) != 1 || identities[0].GetSubject() != "linker-1" {
			t.Fatalf("identities %v", identities)
		}
		emails, err := user.userEmails.ListUserEmails(s.h.ctx, emailauthnv1.ListUserEmailsRequest_builder{Parent: proto.String(userName)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(emails.GetUserEmails(), func(e *emailauthnv1.UserEmail) bool {
			return e.GetAddress() == "linker-alt@example.com" && !e.GetPrimary() && e.HasVerifyTime()
		}) {
			t.Fatalf("the provider's address was not added: %v", emails.GetUserEmails())
		}

		identities2 := emailauthnv1connect.NewSocialIdentityServiceClient(rpcClient(&http.Client{Transport: keyTransport{key: signedIn.GetAccessToken()}}, s.h.api))
		if _, err := identities2.DeleteSocialIdentity(s.h.ctx, emailauthnv1.DeleteSocialIdentityRequest_builder{Name: proto.String(identities[0].GetName())}.Build()); err != nil {
			t.Fatal(err)
		}
		if got := s.identities(userName); len(got) != 0 {
			t.Fatalf("identities after unlink %v", got)
		}
	})

	t.Run("a link names no address", func(t *testing.T) {
		signedIn := s.h.flowSignIn(s.secret, "prober@example.com")
		_, err := s.h.sdk(signedIn.GetAccessToken(), "").flows.CreateFlow(s.h.ctx, emailauthnv1.CreateFlowRequest_builder{
			Intent: emailauthnv1.FlowIntent_FLOW_INTENT_LINK_IDENTITY.Enum(),
			Email:  proto.String("member@example.com"),
		}.Build())
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	})

	t.Run("delete needs force", func(t *testing.T) {
		name := s.project + "/socialProviders/acme"
		_, err := s.providers.DeleteSocialProvider(s.h.ctx, adminv1.DeleteSocialProviderRequest_builder{Name: proto.String(name)}.Build())
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_IDENTITY_IN_USE)
		if errorMetadata(err)["linked_identity_count"] != "3" {
			t.Fatalf("metadata %v", errorMetadata(err))
		}
		deleted, err := s.providers.DeleteSocialProvider(s.h.ctx, adminv1.DeleteSocialProviderRequest_builder{Name: proto.String(name), Force: proto.Bool(true)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if deleted.GetDeletedIdentityCount() != 3 {
			t.Fatalf("deleted %d identities, want 3", deleted.GetDeletedIdentityCount())
		}
		created := s.start(s.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum()})
		if slices.Contains(created.GetFlow().GetFactors(), emailauthnv1.AuthFactor_AUTH_FACTOR_SOCIAL) {
			t.Fatal("social is offered with no provider")
		}
	})
}

func TestSocialResultAfterAnotherFirstFactor(t *testing.T) {
	s := newSocialWorld(t)
	s.createProvider("acme")
	project := mustID(t, s.project)
	if err := postgres.Exec(s.h.ctx, s.h.db, `UPDATE sign_in_policy SET mfa = 'optional', mfa_totp = TRUE, passkey_enabled = TRUE, passkey_rp_id = 'example.com' WHERE project_id = $1`, project); err != nil {
		t.Fatal(err)
	}
	w := &totpWorld{flowWorld: s.flowWorld, project: project, totps: totpClient(s.h, s.w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET))}
	target := s.createUser("target@example.com", false)
	w.enroll(w.totps, target.GetName())
	s.issuer.as(issuerAccount{subject: "target-1", email: "target@example.com", verified: true})

	tests := map[string]struct {
		attacker   string
		heldResult bool
	}{
		"a result held from before the first factor":     {attacker: "held@example.com", heldResult: true},
		"a provider that answers after the first factor": {attacker: "late@example.com"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			attacker := s.createUser(tc.attacker, false)
			key, _ := w.enroll(w.totps, attacker.GetName())
			created := s.start(s.secret, emailauthnv1.CreateFlowRequest_builder{
				Intent:          emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
				Email:           proto.String(tc.attacker),
				SendEmail:       returned(),
				OfferEnrollment: proto.Bool(true),
			})
			authorization := s.startSocial(s.secret, created, "acme")
			result := ""
			if tc.heldResult {
				result = s.issuer.follow(t, authorization).Query().Get("flow_result")
			}
			if _, err := s.advance(s.secret, created, code(created.GetCode())); err != nil {
				t.Fatal(err)
			}
			offered, err := s.advance(s.secret, created, totpInput(authenticatorCode(s.h, key, 0)))
			if err != nil {
				t.Fatal(err)
			}
			if offered.HasResult() || offered.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_ENROLL {
				t.Fatalf("after the attacker's second factor: %v", offered.GetFlow())
			}
			if tc.heldResult {
				_, err = s.advance(s.secret, created, socialResult(result))
				wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID)
			} else if got := s.issuer.callback(t, authorization).StatusCode; got != http.StatusBadRequest {
				t.Fatalf("the callback of a round trip a first factor superseded answered %d, want 400", got)
			}
			done, err := s.advance(s.secret, created, emailauthnv1.FlowInput_builder{Skip: &emptypb.Empty{}}.Build())
			if err != nil {
				t.Fatal(err)
			}
			if done.GetResult().GetUser().GetName() != attacker.GetName() {
				t.Fatalf("the flow completed as %s", done.GetResult().GetUser().GetName())
			}
			if linked := s.identities(target.GetName()); len(linked) != 0 {
				t.Fatalf("the target gained identities %v", linked)
			}
		})
	}
}

func TestSocialConfirmationDenied(t *testing.T) {
	s := newSocialWorld(t)
	s.createProvider("acme")
	s.createUser("victim@example.com", false)
	if _, _, err := s.signIn(issuerAccount{subject: "victim-1", email: "victim@example.com", verified: true}); err != nil {
		t.Fatal(err)
	}
	if err := postgres.Exec(s.h.ctx, s.h.db, `UPDATE sign_in_policy SET email_enabled = FALSE, password_enabled = FALSE WHERE project_id = $1`, mustID(t, s.project)); err != nil {
		t.Fatal(err)
	}

	created, confirming, err := s.signIn(issuerAccount{subject: "attacker-1", email: "victim@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if confirming.GetFlow().GetStep() != emailauthnv1.FlowStep_FLOW_STEP_CONFIRM_EMAIL {
		t.Fatalf("flow %v, want CONFIRM_EMAIL", confirming.GetFlow())
	}
	_, err = s.advance(s.publishable, created, code(s.lastProjectCode("victim@example.com")))
	wantReason(t, err, connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_IDENTITY_IN_USE)

	s.h.clock.Advance(time.Minute)
	denied, err := s.publishable.flows.GetFlow(s.h.ctx, emailauthnv1.GetFlowRequest_builder{
		Name:      proto.String(created.GetFlow().GetName()),
		FlowToken: proto.String(created.GetFlowToken()),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if factors := denied.GetFlow().GetFactors(); len(factors) != 0 {
		t.Fatalf("a denied confirmation offers %v", factors)
	}
	_, err = s.advance(s.publishable, created, emailauthnv1.FlowInput_builder{SendEmail: &emailauthnv1.SendEmailInput{}}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID)
	_, err = s.advance(s.publishable, created, code(s.lastProjectCode("victim@example.com")))
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID)
}
