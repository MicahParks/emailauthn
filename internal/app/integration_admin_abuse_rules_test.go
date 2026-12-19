//go:build integration

package app_test

import (
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

func TestAdminAbuseRules(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	name := w.project + "/abuseRules"
	rules := func(c *connect.Client) adminv1connect.AbuseRulesServiceClient {
		return adminv1connect.NewAbuseRulesServiceClient(c)
	}
	update := func(c *connect.Client, r *adminv1.AbuseRules, paths ...string) (*adminv1.UpdateAbuseRulesResponse, error) {
		r.SetName(name)
		return rules(c).UpdateAbuseRules(h.ctx, adminv1.UpdateAbuseRulesRequest_builder{AbuseRules: r, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths}}.Build())
	}

	runGates(t, callers, map[string]gate{
		"get": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := rules(c).GetAbuseRules(h.ctx, adminv1.GetAbuseRulesRequest_builder{Name: proto.String(name)}.Build())
			return err
		}},
		"update": {min: adminRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := update(c, adminv1.AbuseRules_builder{BlockedEmailDomains: []string{label + ".example"}}.Build(), "blocked_email_domains")
			return err
		}},
	})
	h.wantActors("abuse_rules.updated", callers, adminRole)

	got, err := rules(callers.bootstrap).GetAbuseRules(h.ctx, adminv1.GetAbuseRulesRequest_builder{Name: proto.String(name)}.Build())
	if err != nil || got.GetAbuseRules().GetFailedSignInsPerIpPerHour() != 100 || got.GetAbuseRules().GetCaptchaProvider() != emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_NONE {
		t.Fatalf("got %v (%v), want the defaults", got.GetAbuseRules(), err)
	}

	refusals := map[string]struct {
		rules *adminv1.AbuseRules
		paths []string
	}{
		"a provider without a secret":   {rules: adminv1.AbuseRules_builder{CaptchaProvider: emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_TURNSTILE.Enum(), CaptchaSiteKey: proto.String("0x4AAA")}.Build(), paths: []string{"captcha_provider", "captcha_site_key"}},
		"a provider without a site key": {rules: adminv1.AbuseRules_builder{CaptchaProvider: emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_TURNSTILE.Enum(), CaptchaSecret: proto.String("0x4BBB")}.Build(), paths: []string{"captcha_provider", "captcha_secret"}},
		"a site key with spaces":        {rules: adminv1.AbuseRules_builder{CaptchaSiteKey: proto.String("two words")}.Build(), paths: []string{"captcha_site_key"}},
		"a negative limit":              {rules: adminv1.AbuseRules_builder{FailedSignInsPerIpPerHour: proto.Int32(-1)}.Build(), paths: []string{"failed_sign_ins_per_ip_per_hour"}},
		"a limit over the maximum":      {rules: adminv1.AbuseRules_builder{ChallengesPerIpPerHour: proto.Int32(10001)}.Build(), paths: []string{"challenges_per_ip_per_hour"}},
		"a path that is not a field":    {rules: &adminv1.AbuseRules{}, paths: []string{"captcha_secret_set"}},
		"not a domain":                  {rules: adminv1.AbuseRules_builder{AllowedEmailDomains: []string{"localhost"}}.Build(), paths: []string{"allowed_email_domains"}},
	}
	for label, tc := range refusals {
		t.Run(label, func(t *testing.T) {
			_, err := update(callers.bootstrap, tc.rules, tc.paths...)
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		})
	}

	off, err := update(callers.bootstrap, adminv1.AbuseRules_builder{
		ChallengesPerEmailPerHour: proto.Int32(0),
		ChallengesPerIpPerHour:    proto.Int32(0),
		FailedSignInsPerIpPerHour: proto.Int32(0),
	}.Build(), "challenges_per_email_per_hour", "challenges_per_ip_per_hour", "failed_sign_ins_per_ip_per_hour")
	if err != nil {
		t.Fatal(err)
	}
	if r := off.GetAbuseRules(); !r.HasChallengesPerEmailPerHour() || r.GetChallengesPerEmailPerHour() != 0 || r.GetChallengesPerIpPerHour() != 0 || r.GetFailedSignInsPerIpPerHour() != 0 {
		t.Fatalf("turned every limit off and got %v", r)
	}

	set, err := update(callers.bootstrap, adminv1.AbuseRules_builder{
		CaptchaProvider:           emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_TURNSTILE.Enum(),
		CaptchaSecret:             proto.String("0x4BBB"),
		CaptchaSiteKey:            proto.String("0x4AAA"),
		FailedSignInsPerIpPerHour: proto.Int32(40),
	}.Build(), "captcha_provider", "captcha_secret", "captcha_site_key", "failed_sign_ins_per_ip_per_hour")
	if err != nil {
		t.Fatal(err)
	}
	r := set.GetAbuseRules()
	if r.GetCaptchaSecret() != "" || !r.GetCaptchaSecretSet() || r.GetCaptchaSiteKey() != "0x4AAA" || r.GetFailedSignInsPerIpPerHour() != 40 {
		t.Fatalf("set %v", r)
	}
	if r.GetCaptchaSecretHint() != "" {
		t.Fatalf("a secret under 12 characters got the hint %q", r.GetCaptchaSecretHint())
	}
	long, err := update(callers.bootstrap, adminv1.AbuseRules_builder{CaptchaSecret: proto.String("0x4AAAAAAAAAAAAAAAAAAAAAAAAA_last")}.Build(), "captcha_secret")
	if err != nil || long.GetAbuseRules().GetCaptchaSecretHint() != "last" {
		t.Fatalf("a long secret got %v (%v), want the hint of its last four characters", long.GetAbuseRules(), err)
	}
	kept, err := update(callers.bootstrap, adminv1.AbuseRules_builder{CaptchaSiteKey: proto.String("0x4AAA")}.Build(), "captcha_site_key")
	if err != nil || !kept.GetAbuseRules().GetCaptchaSecretSet() || kept.GetAbuseRules().GetCaptchaSecretHint() != "last" {
		t.Fatalf("an update that leaves captcha_secret out of the mask got %v (%v), want the secret kept", kept.GetAbuseRules(), err)
	}
	_, err = update(callers.bootstrap, adminv1.AbuseRules_builder{CaptchaSecret: proto.String("")}.Build(), "captcha_secret")
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	config, err := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE), "").config.GetProjectConfig(h.ctx, &emailauthnv1.GetProjectConfigRequest{})
	if err != nil || config.GetProjectConfig().GetCaptcha().GetSiteKey() != "0x4AAA" {
		t.Fatalf("the project config's CAPTCHA = %v (%v), want the site key", config.GetProjectConfig().GetCaptcha(), err)
	}

	cleared, err := update(callers.bootstrap, adminv1.AbuseRules_builder{CaptchaProvider: emailauthnv1.CaptchaProvider_CAPTCHA_PROVIDER_NONE.Enum()}.Build(), "captcha_provider")
	if err != nil || cleared.GetAbuseRules().GetCaptchaSecretSet() {
		t.Fatalf("clearing the provider got %v (%v), want the secret dropped", cleared.GetAbuseRules(), err)
	}
}
