//go:build integration

package app_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/config"
)

type discoveryServer struct {
	server *httptest.Server

	mu      sync.Mutex
	fetches int
	hold    chan struct{}
	entered chan struct{}
}

func newDiscoveryServer(t *testing.T) *discoveryServer {
	t.Helper()
	d := &discoveryServer{}
	d.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		d.mu.Lock()
		d.fetches++
		n, hold, entered := d.fetches, d.hold, d.entered
		d.hold = nil
		d.mu.Unlock()
		if hold != nil {
			entered <- struct{}{}
			<-hold
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"issuer":                 d.server.URL,
			"authorization_endpoint": fmt.Sprintf("%s/authorize/%d", d.server.URL, n),
			"token_endpoint":         d.server.URL + "/token",
			"jwks_uri":               d.server.URL + "/jwks",
		})
	}))
	t.Cleanup(d.server.Close)
	return d
}

func (d *discoveryServer) holdNext() (entered, release chan struct{}) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.hold, d.entered = make(chan struct{}), make(chan struct{}, 1)
	return d.entered, d.hold
}

func socialAdmin(t *testing.T) (*harness, workspace, adminv1connect.SocialProviderServiceClient, dashboardv1connect.SocialProviderTestServiceClient) {
	t.Helper()
	h := newHarness(t, func(cfg *config.Config) { cfg.Social.AllowPrivateIssuers = true })
	w := h.workspace()
	return h, w, adminv1connect.NewSocialProviderServiceClient(rpcClient(w.owner.client, h.api)), dashboardv1connect.NewSocialProviderTestServiceClient(rpcClient(w.owner.client, h.api))
}

func TestIssuerChangeNeedsTheClientSecret(t *testing.T) {
	h, w, providers, _ := socialAdmin(t)
	first, second := newDiscoveryServer(t), newDiscoveryServer(t)
	settings := map[emailauthnv1.SocialProviderKind]func(p *adminv1.SocialProvider, issuer string) string{
		emailauthnv1.SocialProviderKind_SOCIAL_PROVIDER_KIND_OIDC: func(p *adminv1.SocialProvider, issuer string) string {
			p.SetOidc(adminv1.OidcSettings_builder{Issuer: proto.String(issuer)}.Build())
			return "oidc"
		},
		emailauthnv1.SocialProviderKind_SOCIAL_PROVIDER_KIND_GITLAB: func(p *adminv1.SocialProvider, issuer string) string {
			p.SetGitlab(adminv1.GitlabSettings_builder{BaseUri: proto.String(issuer)}.Build())
			return "gitlab"
		},
	}
	for kind, set := range settings {
		id := strings.ToLower(strings.TrimPrefix(kind.String(), "SOCIAL_PROVIDER_KIND_"))
		provider := adminv1.SocialProvider_builder{Id: proto.String(id), Kind: kind.Enum(), ClientId: proto.String("client"), ClientSecret: proto.String("the-first-client-secret")}.Build()
		path := set(provider, first.server.URL)
		created, err := providers.CreateSocialProvider(h.ctx, adminv1.CreateSocialProviderRequest_builder{Parent: proto.String(w.project), SocialProvider: provider}.Build())
		if err != nil {
			t.Fatal(err)
		}
		name := created.GetSocialProvider().GetName()
		update := func(issuer, secret string, paths ...string) (*adminv1.UpdateSocialProviderResponse, error) {
			p := adminv1.SocialProvider_builder{Name: proto.String(name), ClientSecret: proto.String(secret)}.Build()
			set(p, issuer)
			return providers.UpdateSocialProvider(h.ctx, adminv1.UpdateSocialProviderRequest_builder{SocialProvider: p, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths}}.Build())
		}

		t.Run(id, func(t *testing.T) {
			_, err := update(second.server.URL, "", path)
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
			if err == nil || !strings.Contains(err.Error(), "client_secret is required") {
				t.Fatalf("the refusal does not say why: %v", err)
			}
			kept, err := providers.GetSocialProvider(h.ctx, adminv1.GetSocialProviderRequest_builder{Name: proto.String(name)}.Build())
			if err != nil || kept.GetSocialProvider().GetEtag() != created.GetSocialProvider().GetEtag() {
				t.Fatalf("a refused update changed the provider (%v)", err)
			}
			if _, err := update(first.server.URL, "", path); err != nil {
				t.Fatalf("an update that keeps the issuer needed the secret: %v", err)
			}
			moved, err := update(second.server.URL, "the-second-client-secret", path, "client_secret")
			if err != nil {
				t.Fatalf("an issuer change with its secret was refused: %v", err)
			}
			if got := moved.GetSocialProvider(); got.GetClientSecretHint() != "cret" || !strings.Contains(got.GetOidc().GetIssuer()+got.GetGitlab().GetBaseUri(), second.server.URL) {
				t.Fatalf("the moved provider is %v", got)
			}
		})
	}
}

func TestProviderTestKeepsAConcurrentChange(t *testing.T) {
	h, w, providers, tests := socialAdmin(t)
	issuer := newDiscoveryServer(t)
	created, err := providers.CreateSocialProvider(h.ctx, adminv1.CreateSocialProviderRequest_builder{
		Parent: proto.String(w.project),
		SocialProvider: adminv1.SocialProvider_builder{
			Id: proto.String("acme"), Kind: emailauthnv1.SocialProviderKind_SOCIAL_PROVIDER_KIND_OIDC.Enum(), ClientId: proto.String("client"), ClientSecret: proto.String("the-client-secret"),
			Oidc: adminv1.OidcSettings_builder{Issuer: proto.String(issuer.server.URL)}.Build(),
		}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	name := created.GetSocialProvider().GetName()

	entered, release := issuer.holdNext()
	started := make(chan error, 1)
	go func() {
		_, err := tests.StartSocialProviderTest(h.ctx, dashboardv1.StartSocialProviderTestRequest_builder{Name: proto.String(name)}.Build())
		started <- err
	}()
	<-entered
	if _, err := providers.UpdateSocialProvider(h.ctx, adminv1.UpdateSocialProviderRequest_builder{
		SocialProvider: adminv1.SocialProvider_builder{Name: proto.String(name), Enabled: proto.Bool(false)}.Build(),
		UpdateMask:     &fieldmaskpb.FieldMask{Paths: []string{"enabled"}},
	}.Build()); err != nil {
		close(release)
		t.Fatal(err)
	}
	close(release)
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	got, err := providers.GetSocialProvider(h.ctx, adminv1.GetSocialProviderRequest_builder{Name: proto.String(name)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if got.GetSocialProvider().GetEnabled() {
		t.Fatal("a provider test that read the provider before it was disabled enabled it again")
	}
}

func TestCaptchaProviderChangeNeedsTheSecret(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	rules := adminv1connect.NewAbuseRulesServiceClient(rpcClient(w.owner.client, h.api))
	name := w.project + "/abuseRules"
	captcha := func(provider emailauthnv1.CaptchaProvider, siteKey, secret string) *adminv1.AbuseRules {
		return adminv1.AbuseRules_builder{Name: proto.String(name), CaptchaProvider: provider.Enum(), CaptchaSiteKey: proto.String(siteKey), CaptchaSecret: proto.String(secret)}.Build()
	}
	update := func(in *adminv1.AbuseRules, paths ...string) (*adminv1.AbuseRules, error) {
		resp, err := rules.UpdateAbuseRules(h.ctx, adminv1.UpdateAbuseRulesRequest_builder{AbuseRules: in, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths}}.Build())
		return resp.GetAbuseRules(), err
	}
	const (
		none      = emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_NONE
		turnstile = emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_TURNSTILE
		hcaptcha  = emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_HCAPTCHA
	)
	tests := map[string]struct {
		rules    *adminv1.AbuseRules
		paths    []string
		refused  string
		wantHint string
	}{
		"another provider alone":            {rules: captcha(hcaptcha, "", ""), paths: []string{"captcha_provider"}, refused: "captcha_secret is required when captcha_provider changes"},
		"another provider and site key":     {rules: captcha(hcaptcha, "another-site-key", ""), paths: []string{"captcha_provider", "captcha_site_key"}, refused: "captcha_secret is required when captcha_provider changes"},
		"another provider, an empty secret": {rules: captcha(hcaptcha, "", ""), paths: []string{"captcha_provider", "captcha_secret"}, refused: "a CAPTCHA secret is required"},
		"another provider and its secret":   {rules: captcha(hcaptcha, "another-site-key", "the-hcaptcha-secret"), paths: []string{"captcha_provider", "captcha_secret", "captcha_site_key"}, wantHint: "cret"},
		"the same provider":                 {rules: captcha(turnstile, "", ""), paths: []string{"captcha_provider"}, wantHint: "lock"},
		"none":                              {rules: captcha(none, "", ""), paths: []string{"captcha_provider"}},
	}
	for testName, tc := range tests {
		t.Run(testName, func(t *testing.T) {
			stored, err := update(captcha(turnstile, "0x4AAA", "the-turnstile-lock"), "captcha_provider", "captcha_site_key", "captcha_secret")
			if err != nil {
				t.Fatal(err)
			}
			got, err := update(tc.rules, tc.paths...)
			if tc.refused == "" {
				if err != nil || got.GetCaptchaSecretSet() != (tc.wantHint != "") || got.GetCaptchaSecretHint() != tc.wantHint {
					t.Fatalf("got %v (%v), want the secret hint %q", got, err, tc.wantHint)
				}
				return
			}
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
			if !strings.Contains(err.Error(), tc.refused) {
				t.Fatalf("the refusal does not say why: %v", err)
			}
			kept, err := rules.GetAbuseRules(h.ctx, adminv1.GetAbuseRulesRequest_builder{Name: proto.String(name)}.Build())
			if err != nil || kept.GetAbuseRules().GetEtag() != stored.GetEtag() {
				t.Fatalf("a refused update changed the rules (%v)", err)
			}
		})
	}
}

func TestSMTPServerChangeNeedsThePassword(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	name := w.project + "/emailProvider"
	smtp := func(host string, port int32, security adminv1.SmtpSecurity, password string) *adminv1.EmailProvider {
		return adminv1.EmailProvider_builder{
			Name:        proto.String(name),
			FromAddress: proto.String("auth@example.com"),
			Smtp: adminv1.SmtpConfig_builder{
				Host: proto.String(host), Port: proto.Int32(port), Username: proto.String("relay"), Password: proto.String(password), Security: security.Enum(),
			}.Build(),
		}.Build()
	}
	withoutUsername := func(p *adminv1.EmailProvider) *adminv1.EmailProvider {
		p.GetSmtp().SetUsername("")
		return p
	}
	const host, port, starttls = "smtp.example.com", 587, adminv1.SmtpSecurity_SMTP_SECURITY_STARTTLS
	tests := map[string]struct {
		provider *adminv1.EmailProvider
		paths    []string
		refused  bool
		cleared  bool
	}{
		"a new host without a username":    {provider: withoutUsername(smtp("mail.example.net", port, starttls, "")), cleared: true},
		"masked host and no username":      {provider: withoutUsername(smtp("mail.example.net", port, starttls, "")), paths: []string{"smtp.host", "smtp.username"}, cleared: true},
		"a new host":                       {provider: smtp("mail.attacker.example", port, starttls, ""), refused: true},
		"a new port":                       {provider: smtp(host, 2525, starttls, ""), refused: true},
		"new security":                     {provider: smtp(host, port, adminv1.SmtpSecurity_SMTP_SECURITY_TLS, ""), refused: true},
		"a new host with its password":     {provider: smtp("mail.example.net", port, starttls, "the-new-password")},
		"the same server":                  {provider: smtp("SMTP.example.com", port, starttls, "")},
		"masked host":                      {provider: smtp("mail.attacker.example", port, starttls, ""), paths: []string{"smtp.host"}, refused: true},
		"masked port":                      {provider: smtp(host, 2525, starttls, ""), paths: []string{"smtp.port"}, refused: true},
		"masked security":                  {provider: smtp(host, port, adminv1.SmtpSecurity_SMTP_SECURITY_NONE, ""), paths: []string{"smtp.security"}, refused: true},
		"masked host with its password":    {provider: smtp("mail.example.net", port, starttls, "the-new-password"), paths: []string{"smtp.host", "smtp.password"}},
		"masked username":                  {provider: smtp(host, port, starttls, ""), paths: []string{"smtp.username"}},
		"security left to its default":     {provider: smtp(host, port, adminv1.SmtpSecurity_SMTP_SECURITY_UNSPECIFIED, "")},
		"masked from address, same server": {provider: smtp(host, port, starttls, ""), paths: []string{"from_address"}},
	}
	for testName, tc := range tests {
		t.Run(testName, func(t *testing.T) {
			if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: smtp(host, port, starttls, "the-stored-password")}.Build()); err != nil {
				t.Fatal(err)
			}
			req := adminv1.UpdateEmailProviderRequest_builder{EmailProvider: tc.provider}.Build()
			if tc.paths != nil {
				req.SetUpdateMask(&fieldmaskpb.FieldMask{Paths: tc.paths})
			}
			_, err := w.console.providers.UpdateEmailProvider(h.ctx, req)
			if tc.refused {
				wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
				if !strings.Contains(err.Error(), "smtp.password is required") {
					t.Fatalf("the refusal does not say why: %v", err)
				}
			} else if err != nil {
				t.Fatalf("refused: %v", err)
			}
			got, err := w.console.providers.GetEmailProvider(h.ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(name)}.Build())
			if err != nil {
				t.Fatal(err)
			}
			if smtp := got.GetEmailProvider().GetSmtp(); smtp.GetPasswordSet() == tc.cleared || tc.refused && (smtp.GetHost() != host || smtp.GetPort() != port || smtp.GetSecurity() != starttls) {
				t.Fatalf("the stored SMTP config is %v", smtp)
			}
		})
	}
}
