//go:build integration

package app_test

import (
	"encoding/json"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

func eventDetails(t *testing.T, h *harness, eventType string) []map[string]any {
	t.Helper()
	rows, err := postgres.Strings(h.ctx, h.db, `SELECT detail::TEXT FROM security_event WHERE type = $1 ORDER BY id`, eventType)
	if err != nil {
		t.Fatal(err)
	}
	details := make([]map[string]any, len(rows))
	for i, row := range rows {
		if err := json.Unmarshal([]byte(row), &details[i]); err != nil {
			t.Fatal(err)
		}
	}
	return details
}

func lastDetail(t *testing.T, h *harness, eventType string) map[string]any {
	t.Helper()
	details := eventDetails(t, h, eventType)
	if len(details) == 0 {
		t.Fatalf("no %s event", eventType)
	}
	return details[len(details)-1]
}

func withoutIdentity[M interface {
	proto.Message
	ClearName()
	ClearUpdateTime()
	ClearEtag()
}](m M) M {
	m = proto.Clone(m).(M)
	m.ClearName()
	m.ClearUpdateTime()
	m.ClearEtag()
	return m
}

func TestAdminResets(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	policies := func(c *connect.Client) adminv1connect.SignInPolicyServiceClient {
		return adminv1connect.NewSignInPolicyServiceClient(c)
	}
	brandings := func(c *connect.Client) adminv1connect.BrandingServiceClient {
		return adminv1connect.NewBrandingServiceClient(c)
	}
	abuse := func(c *connect.Client) adminv1connect.AbuseRulesServiceClient {
		return adminv1connect.NewAbuseRulesServiceClient(c)
	}
	resetPolicy := func(c *connect.Client, project, etag string) (*adminv1.SignInPolicy, error) {
		r, err := policies(c).ResetSignInPolicy(h.ctx, adminv1.ResetSignInPolicyRequest_builder{Name: proto.String(project + "/signInPolicy"), Etag: proto.String(etag)}.Build())
		return r.GetSignInPolicy(), err
	}
	resetBranding := func(c *connect.Client, project, etag string) (*adminv1.Branding, error) {
		r, err := brandings(c).ResetBranding(h.ctx, adminv1.ResetBrandingRequest_builder{Name: proto.String(project + "/branding"), Etag: proto.String(etag)}.Build())
		return r.GetBranding(), err
	}
	resetAbuse := func(c *connect.Client, project, etag string) (*adminv1.AbuseRules, error) {
		r, err := abuse(c).ResetAbuseRules(h.ctx, adminv1.ResetAbuseRulesRequest_builder{Name: proto.String(project + "/abuseRules"), Etag: proto.String(etag)}.Build())
		return r.GetAbuseRules(), err
	}

	runGates(t, callers, map[string]gate{
		"reset the sign-in policy": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := resetPolicy(c, w.project, "")
			return err
		}},
		"reset branding": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := resetBranding(c, w.project, "")
			return err
		}},
		"reset abuse rules": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := resetAbuse(c, w.project, "")
			return err
		}},
	})
	for _, eventType := range []string{"sign_in_policy.updated", "branding.updated", "abuse_rules.updated"} {
		h.wantActors(eventType, callers, adminRole)
		if detail := lastDetail(t, h, eventType); detail["change"] != "reset" {
			t.Fatalf("the %s event of a reset has detail %v", eventType, detail)
		}
	}

	fresh := w.owner.createProject("Storefront")
	c := callers.bootstrap

	t.Run("sign-in policy", func(t *testing.T) {
		changed, err := updatePolicyAs(h, c, w.project, adminv1.SignInPolicy_builder{
			PasswordEnabled:        proto.Bool(true),
			PasswordMinLength:      proto.Int32(20),
			Mfa:                    emailauthnv1.MfaMode_MFA_MODE_OPTIONAL.Enum(),
			ReauthenticationWindow: durationpb.New(time.Hour),
			NewDeviceNotices:       proto.Bool(true),
		}.Build(), "password_enabled", "password_min_length", "mfa", "reauthentication_window", "new_device_notices")
		if err != nil {
			t.Fatal(err)
		}
		_, err = resetPolicy(c, w.project, `"stale"`)
		wantStale(t, err)
		reset, err := resetPolicy(c, w.project, changed.GetEtag())
		if err != nil {
			t.Fatal(err)
		}
		want, err := policies(c).GetSignInPolicy(h.ctx, adminv1.GetSignInPolicyRequest_builder{Name: proto.String(fresh + "/signInPolicy")}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(withoutIdentity(reset), withoutIdentity(want.GetSignInPolicy())) {
			t.Fatalf("the reset policy is %v, want a new project's %v", reset, want.GetSignInPolicy())
		}
		if reset.GetEtag() == changed.GetEtag() {
			t.Fatal("a reset left the etag")
		}
		detail := lastDetail(t, h, "sign_in_policy.updated")
		if detail["password_enabled"] != false || detail["change"] != "reset" {
			t.Fatalf("the reset's event detail is %v, want what changed", detail)
		}
	})

	t.Run("branding", func(t *testing.T) {
		name := w.project + "/branding"
		if _, err := brandings(c).UpdateBranding(h.ctx, adminv1.UpdateBrandingRequest_builder{
			Branding:   adminv1.Branding_builder{Name: proto.String(name), ProductName: proto.String("Renamed"), BrandColor: proto.String("#123456"), FooterText: proto.String("Acme Inc.")}.Build(),
			UpdateMask: mask("product_name", "brand_color", "footer_text"),
		}.Build()); err != nil {
			t.Fatal(err)
		}
		for _, variant := range []adminv1.LogoVariant{adminv1.LogoVariant_LOGO_VARIANT_LIGHT, adminv1.LogoVariant_LOGO_VARIANT_ICON} {
			size := 200
			if variant == adminv1.LogoVariant_LOGO_VARIANT_ICON {
				size = 64
			}
			height := size
			if variant == adminv1.LogoVariant_LOGO_VARIANT_LIGHT {
				height = 48
			}
			if _, err := brandings(c).UploadLogo(h.ctx, adminv1.UploadLogoRequest_builder{Name: proto.String(name), Variant: variant.Enum(), Content: logoPNG(t, size, height)}.Build()); err != nil {
				t.Fatal(err)
			}
		}
		reset, err := resetBranding(c, w.project, "")
		if err != nil {
			t.Fatal(err)
		}
		want, err := brandings(c).GetBranding(h.ctx, adminv1.GetBrandingRequest_builder{Name: proto.String(fresh + "/branding")}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(withoutIdentity(reset), withoutIdentity(want.GetBranding())) {
			t.Fatalf("the reset branding is %v, want a new project's %v", reset, want.GetBranding())
		}
		if reset.GetLogoUri() != "" || reset.GetIconUri() != "" || reset.GetProductName() != "Storefront" {
			t.Fatalf("the reset branding kept %v", reset)
		}
	})

	t.Run("abuse rules", func(t *testing.T) {
		name := w.project + "/abuseRules"
		if _, err := abuse(c).UpdateAbuseRules(h.ctx, adminv1.UpdateAbuseRulesRequest_builder{
			AbuseRules: adminv1.AbuseRules_builder{
				Name:                proto.String(name),
				CaptchaProvider:     emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_TURNSTILE.Enum(),
				CaptchaSecret:       proto.String("0x4AAAAAAA-secret-value"),
				CaptchaSiteKey:      proto.String("0x4AAA"),
				BlockedEmailDomains: []string{"spam.example"},
			}.Build(),
			UpdateMask: mask("captcha_provider", "captcha_secret", "captcha_site_key", "blocked_email_domains"),
		}.Build()); err != nil {
			t.Fatal(err)
		}
		reset, err := resetAbuse(c, w.project, "")
		if err != nil {
			t.Fatal(err)
		}
		want, err := abuse(c).GetAbuseRules(h.ctx, adminv1.GetAbuseRulesRequest_builder{Name: proto.String(fresh + "/abuseRules")}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if !proto.Equal(withoutIdentity(reset), withoutIdentity(want.GetAbuseRules())) {
			t.Fatalf("the reset rules are %v, want a new project's %v", reset, want.GetAbuseRules())
		}
		if reset.GetCaptchaSecretSet() || reset.GetCaptchaSecretHint() != "" {
			t.Fatalf("the reset kept the CAPTCHA secret: %v", reset)
		}
	})
}

func updatePolicyAs(h *harness, c *connect.Client, project string, p *adminv1.SignInPolicy, paths ...string) (*adminv1.SignInPolicy, error) {
	p.SetName(project + "/signInPolicy")
	r, err := adminv1connect.NewSignInPolicyServiceClient(c).UpdateSignInPolicy(h.ctx, adminv1.UpdateSignInPolicyRequest_builder{SignInPolicy: p, UpdateMask: mask(paths...)}.Build())
	return r.GetSignInPolicy(), err
}
