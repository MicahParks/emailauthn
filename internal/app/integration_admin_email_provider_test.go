//go:build integration

package app_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
)

func adminPostmark(name, token string) *adminv1.EmailProvider {
	return adminv1.EmailProvider_builder{
		Name:        proto.String(name),
		FromAddress: proto.String("auth@example.com"),
		FromName:    proto.String("Acme"),
		Postmark:    adminv1.PostmarkConfig_builder{ServerToken: proto.String(token)}.Build(),
	}.Build()
}

func (h *harness) setAdminProvider(c *connect.Client, name string) {
	h.t.Helper()
	if _, err := adminv1connect.NewEmailProviderServiceClient(c).UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{
		EmailProvider: adminPostmark(name, "pm-server-token"),
	}.Build()); err != nil {
		h.t.Fatal(err)
	}
}

func TestAdminEmailProviders(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	name := w.project + "/emailProvider"
	providers := func(c *connect.Client) adminv1connect.EmailProviderServiceClient {
		return adminv1connect.NewEmailProviderServiceClient(c)
	}
	ensure := func() { h.setAdminProvider(callers.bootstrap, name) }

	runGates(t, callers, map[string]gate{
		"get": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			ensure()
			_, err := providers(c).GetEmailProvider(h.ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(name)}.Build())
			return err
		}},
		"update": {min: adminRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := providers(c).UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: adminPostmark(name, "pm-"+label)}.Build())
			return err
		}},
		"delete": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			ensure()
			_, err := providers(c).DeleteEmailProvider(h.ctx, adminv1.DeleteEmailProviderRequest_builder{Name: proto.String(name)}.Build())
			return err
		}},
		"send test": {min: adminRole, write: true, call: func(c *connect.Client, label string) error {
			ensure()
			_, err := providers(c).SendTestEmail(h.ctx, adminv1.SendTestEmailRequest_builder{Name: proto.String(name), To: proto.String(label + "@example.com")}.Build())
			return err
		}},
		"rotate webhook token": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			ensure()
			_, err := providers(c).RotateEmailProviderWebhookToken(h.ctx, adminv1.RotateEmailProviderWebhookTokenRequest_builder{Name: proto.String(name)}.Build())
			return err
		}},
	})
	h.wantActors("email_provider.updated", callers, adminRole)
	h.wantActors("email_provider.deleted", callers, adminRole)
	h.wantActors("email_provider.tested", callers, adminRole)

	ensure()
	_, err := providers(callers.bootstrap).SendTestEmail(h.ctx, adminv1.SendTestEmailRequest_builder{Name: proto.String(name)}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	sent, err := providers(callers.named("owner").client).SendTestEmail(h.ctx, adminv1.SendTestEmailRequest_builder{Name: proto.String(name)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if sent.GetProviderMessageId() == "" {
		t.Fatal("a sent test email has no provider message ID")
	}
	messages := h.postmark.messages()
	if last := messages[len(messages)-1]; last["To"] != "ownermember@example.com" || !strings.HasPrefix(last["Subject"].(string), "[Test] ") {
		t.Fatalf("the test email went to %v with subject %v, want the caller's own address", last["To"], last["Subject"])
	}

	got, err := providers(callers.bootstrap).GetEmailProvider(h.ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(name)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	p := got.GetEmailProvider()
	if p.GetPostmark().GetServerToken() != "" || p.GetPostmark().GetServerTokenHint() != "oken" || !p.HasVerifyTime() || !strings.Contains(p.GetWebhookUri(), "/webhooks/email/") {
		t.Fatalf("got %v, want the token hidden behind a hint, verified, with a webhook URI", p)
	}

	_, err = providers(callers.bootstrap).UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{
		EmailProvider: adminv1.EmailProvider_builder{Name: proto.String(name), FromAddress: proto.String("auth@example.com")}.Build(),
	}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)

	for _, c := range callers.all {
		if c.invalid || c.role == noRole {
			continue
		}
		t.Run(c.label+"/webhook uri", func(t *testing.T) {
			got, err := providers(c.client).GetEmailProvider(h.ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(name)}.Build())
			if err != nil {
				t.Fatal(err)
			}
			if shown := got.GetEmailProvider().GetWebhookUri() != ""; shown != (roleRank[c.role] >= roleRank[adminRole]) {
				t.Fatalf("%s (%v) got webhook URI %q, want it only from the admin role up", c.label, c.role, got.GetEmailProvider().GetWebhookUri())
			}
		})
	}
}

func TestAdminEmailProviderWebhookToken(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	providers := adminv1connect.NewEmailProviderServiceClient(h.bearer(bootstrapToken))
	name := w.project + "/emailProvider"
	rotate := func(etag, requestID string) (*adminv1.EmailProvider, error) {
		resp, err := providers.RotateEmailProviderWebhookToken(h.ctx, adminv1.RotateEmailProviderWebhookTokenRequest_builder{
			Name: proto.String(name), Etag: proto.String(etag), RequestId: proto.String(requestID),
		}.Build())
		return resp.GetEmailProvider(), err
	}

	_, err := rotate("", "")
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	saved, err := providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkWithWebhook(name, "pm-server-token")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	before := saved.GetEmailProvider()
	delivery := `{"RecordType":"Delivery","MessageID":"pm-none","Recipient":"user@example.com"}`
	if got := h.postPostmark(before.GetWebhookUri(), delivery); got != http.StatusNoContent {
		t.Fatalf("the first webhook URI got %d", got)
	}

	_, err = rotate(`"stale"`, "")
	wantStale(t, err)
	rotated, err := rotate(before.GetEtag(), "rotate-1")
	if err != nil {
		t.Fatal(err)
	}
	if rotated.GetWebhookUri() == before.GetWebhookUri() || !strings.HasPrefix(rotated.GetWebhookUri(), h.api+"/webhooks/email/") || rotated.GetEtag() == before.GetEtag() {
		t.Fatalf("rotated %v from %v, want a new URI and etag", rotated, before)
	}
	if rotated.GetPostmark().GetServerTokenHint() != before.GetPostmark().GetServerTokenHint() || !rotated.GetPostmark().GetWebhookPasswordSet() {
		t.Fatalf("rotating the token changed the configuration: %v", rotated)
	}
	if detail := lastDetail(t, h, "email_provider.updated"); detail["change"] != "webhook_token_rotated" || detail["kind"] != "postmark" {
		t.Fatalf("the rotation's event detail is %v", detail)
	}
	replayed, err := rotate(before.GetEtag(), "rotate-1")
	if err != nil || replayed.GetWebhookUri() != rotated.GetWebhookUri() {
		t.Fatalf("a retry with the same request_id got %v (%v), want the first rotation's URI", replayed.GetWebhookUri(), err)
	}
	_, err = rotate("", "rotate-1")
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)

	if got := h.postPostmark(before.GetWebhookUri(), delivery); got != http.StatusNotFound {
		t.Fatalf("the old webhook URI got %d after a rotation, want 404", got)
	}
	if got := h.postPostmark(rotated.GetWebhookUri(), delivery); got != http.StatusNoContent {
		t.Fatalf("the new webhook URI got %d", got)
	}
	current, err := providers.GetEmailProvider(h.ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(name)}.Build())
	if err != nil || current.GetEmailProvider().GetWebhookUri() != rotated.GetWebhookUri() || current.GetEmailProvider().GetEtag() != rotated.GetEtag() {
		t.Fatalf("GetEmailProvider after the rotation: %v (%v)", current.GetEmailProvider(), err)
	}
}

func TestAdminEmailProviderSESKeys(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	providers := adminv1connect.NewEmailProviderServiceClient(h.bearer(bootstrapToken))
	name := w.project + "/emailProvider"
	ses := func(cfg *adminv1.SesConfig) (*adminv1.EmailProvider, error) {
		resp, err := providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{
			EmailProvider: adminv1.EmailProvider_builder{Name: proto.String(name), FromAddress: proto.String("auth@example.com"), Ses: cfg}.Build(),
		}.Build())
		return resp.GetEmailProvider(), err
	}
	refusals := map[string]struct {
		cfg    *adminv1.SesConfig
		wantIn string
	}{
		"no keys":             {cfg: adminv1.SesConfig_builder{Region: proto.String("us-east-1")}.Build(), wantIn: "SES access key ID is required"},
		"a secret alone":      {cfg: adminv1.SesConfig_builder{Region: proto.String("us-east-1"), SecretAccessKey: proto.String("secret-access-key")}.Build(), wantIn: "SES access key ID is required"},
		"an access key alone": {cfg: adminv1.SesConfig_builder{Region: proto.String("us-east-1"), AccessKeyId: proto.String("AKIAEXAMPLE")}.Build(), wantIn: "SES secret access key is required"},
		"a queue for a topic": {cfg: adminv1.SesConfig_builder{Region: proto.String("us-east-1"), AccessKeyId: proto.String("AKIAEXAMPLE"), SecretAccessKey: proto.String("secret-access-key"),
			SnsTopicArn: proto.String("arn:aws:sqs:us-east-1:123456789012:emailauthn")}.Build(), wantIn: "is not a topic's ARN"},
	}
	for label, tc := range refusals {
		t.Run(label, func(t *testing.T) {
			_, err := ses(tc.cfg)
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
			if !strings.Contains(err.Error(), tc.wantIn) {
				t.Fatalf("the error %q does not say %q", err, tc.wantIn)
			}
		})
	}
	const topic = "arn:aws:sns:us-east-1:123456789012:emailauthn"
	saved, err := ses(adminv1.SesConfig_builder{Region: proto.String("us-east-1"), AccessKeyId: proto.String("AKIAEXAMPLE"), SecretAccessKey: proto.String("secret-access-key"), SnsTopicArn: proto.String(" " + topic + " ")}.Build())
	if err != nil || saved.GetSes().GetSnsTopicArn() != topic || saved.GetSes().GetSecretAccessKeyHint() != "-key" {
		t.Fatalf("an SES provider with keys and a topic got %v (%v)", saved, err)
	}
	_, err = providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{
		EmailProvider: adminv1.EmailProvider_builder{Name: proto.String(name), Ses: adminv1.SesConfig_builder{AccessKeyId: proto.String("")}.Build()}.Build(),
		UpdateMask:    mask("ses.access_key_id"),
	}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
}

func TestAdminEmailProviderPostmarkWebhook(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	providers := adminv1connect.NewEmailProviderServiceClient(h.bearer(bootstrapToken))
	name := w.project + "/emailProvider"
	update := func(p *adminv1.EmailProvider, paths ...string) (*adminv1.EmailProvider, error) {
		req := adminv1.UpdateEmailProviderRequest_builder{EmailProvider: p}.Build()
		if len(paths) > 0 {
			req.SetUpdateMask(mask(paths...))
		}
		resp, err := providers.UpdateEmailProvider(h.ctx, req)
		return resp.GetEmailProvider(), err
	}
	credentials := func(username, password string) *adminv1.EmailProvider {
		p := adminPostmark(name, "pm-server-token")
		p.GetPostmark().SetWebhookUsername(username)
		p.GetPostmark().SetWebhookPassword(password)
		return p
	}

	created, err := update(credentials("emailauthn", "postmark-webhook-password"))
	if err != nil || created.GetPostmark().GetWebhookUsername() != "emailauthn" || !created.GetPostmark().GetWebhookPasswordSet() ||
		created.GetPostmark().GetWebhookPasswordHint() != "word" || created.GetPostmark().GetWebhookPassword() != "" {
		t.Fatalf("created %v (%v), want the password behind a hint", created, err)
	}
	kept, err := update(credentials("emailauthn", ""))
	if err != nil || !kept.GetPostmark().GetWebhookPasswordSet() {
		t.Fatalf("an update without a mask got %v (%v), want the password kept", kept, err)
	}
	refusals := map[string]*adminv1.EmailProvider{
		"a colon in the username": credentials("email:authn", "postmark-webhook-password"),
		"a short password":        credentials("emailauthn", "too-short"),
	}
	for label, p := range refusals {
		t.Run(label, func(t *testing.T) {
			_, err := update(p)
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		})
	}
	cleared, err := update(credentials("", ""))
	if err != nil || cleared.GetPostmark().GetWebhookUsername() != "" || cleared.GetPostmark().GetWebhookPasswordSet() {
		t.Fatalf("an empty username got %v (%v), want both credentials cleared", cleared, err)
	}
	if got := h.postPostmark(cleared.GetWebhookUri(), `{"RecordType":"Delivery","MessageID":"pm-none"}`); got != http.StatusForbidden {
		t.Fatalf("an event to a provider with no webhook credentials got %d, want 403", got)
	}
}

func TestAdminEmailProviderPasswordNeedsItsUsername(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	providers := adminv1connect.NewEmailProviderServiceClient(h.bearer(bootstrapToken))
	name := w.project + "/emailProvider"
	postmark := func(username, password string) *adminv1.EmailProvider {
		p := adminPostmark(name, "pm-server-token")
		p.GetPostmark().SetWebhookUsername(username)
		p.GetPostmark().SetWebhookPassword(password)
		return p
	}
	smtp := func(username, password string) *adminv1.EmailProvider {
		return adminv1.EmailProvider_builder{
			Name: proto.String(name), FromAddress: proto.String("auth@example.com"),
			Smtp: adminv1.SmtpConfig_builder{Host: proto.String("smtp.example.com"), Port: proto.Int32(587), Username: proto.String(username), Password: proto.String(password)}.Build(),
		}.Build()
	}
	const password = "a-long-enough-password"
	passwordSet := func(p *adminv1.EmailProvider) bool {
		return p.GetPostmark().GetWebhookPasswordSet() || p.GetSmtp().GetPasswordSet()
	}
	tests := map[string]struct {
		stored  *adminv1.EmailProvider
		update  *adminv1.EmailProvider
		paths   []string
		refused string
	}{
		"Postmark, no mask":                        {stored: postmark("", ""), update: postmark("", password), refused: "postmark.webhook_username is required"},
		"Postmark, the whole config":               {stored: smtp("", ""), update: postmark("", password), paths: []string{"postmark"}, refused: "postmark.webhook_username is required"},
		"Postmark, the password alone":             {stored: postmark("", ""), update: postmark("", password), paths: []string{"postmark.webhook_password"}, refused: "postmark.webhook_username is required"},
		"Postmark, the username cleared":           {stored: postmark("emailauthn", password), update: postmark("", ""), paths: []string{"postmark.webhook_username"}},
		"Postmark, a password the mask leaves out": {stored: postmark("emailauthn", password), update: postmark("", password), paths: []string{"postmark.webhook_username"}},
		"SMTP, no mask":                            {stored: smtp("", ""), update: smtp("", password), refused: "smtp.username is required"},
		"SMTP, the password alone":                 {stored: smtp("", ""), update: smtp("", password), paths: []string{"smtp.password"}, refused: "smtp.username is required"},
		"SMTP, the username cleared":               {stored: smtp("relay", password), update: smtp("", ""), paths: []string{"smtp.username"}},
	}
	for testName, tc := range tests {
		t.Run(testName, func(t *testing.T) {
			stored, err := providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: tc.stored}.Build())
			if err != nil {
				t.Fatal(err)
			}
			req := adminv1.UpdateEmailProviderRequest_builder{EmailProvider: tc.update}.Build()
			if tc.paths != nil {
				req.SetUpdateMask(mask(tc.paths...))
			}
			updated, err := providers.UpdateEmailProvider(h.ctx, req)
			if tc.refused == "" {
				if err != nil || passwordSet(updated.GetEmailProvider()) {
					t.Fatalf("got %v (%v), want the stored password cleared", updated, err)
				}
				return
			}
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
			if !strings.Contains(err.Error(), tc.refused) {
				t.Fatalf("the refusal does not say why: %v", err)
			}
			kept, err := providers.GetEmailProvider(h.ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(name)}.Build())
			if err != nil || kept.GetEmailProvider().GetEtag() != stored.GetEmailProvider().GetEtag() {
				t.Fatalf("a refused update changed the provider (%v)", err)
			}
		})
	}
}

func TestAdminEmailProviderMask(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	name := w.project + "/emailProvider"
	providers := adminv1connect.NewEmailProviderServiceClient(h.bearer(bootstrapToken))
	update := func(p *adminv1.EmailProvider, paths ...string) (*adminv1.EmailProvider, error) {
		p.SetName(name)
		req := adminv1.UpdateEmailProviderRequest_builder{EmailProvider: p}.Build()
		if len(paths) > 0 {
			req.SetUpdateMask(mask(paths...))
		}
		r, err := providers.UpdateEmailProvider(h.ctx, req)
		return r.GetEmailProvider(), err
	}
	resend := func(apiKey, webhookSecret string) *adminv1.EmailProvider {
		return adminv1.EmailProvider_builder{
			FromAddress: proto.String("auth@example.com"),
			Resend:      adminv1.ResendConfig_builder{ApiKey: proto.String(apiKey), WebhookSecret: proto.String(webhookSecret)}.Build(),
		}.Build()
	}

	_, err := update(adminv1.EmailProvider_builder{FromName: proto.String("Acme")}.Build(), "from_name")
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	created, err := update(resend("re_live_api_key_1234", "whsec_signing_secret_wxyz"), "from_address", "resend")
	if err != nil {
		t.Fatal(err)
	}
	r := created.GetResend()
	if r.GetApiKeyHint() != "1234" || r.GetWebhookSecretHint() != "wxyz" || !r.GetWebhookSecretSet() || r.GetApiKey() != "" || r.GetWebhookSecret() != "" {
		t.Fatalf("created %v, want hints of the last four characters", created)
	}
	for label, hint := range map[string]string{"api key": r.GetApiKeyHint(), "webhook secret": r.GetWebhookSecretHint()} {
		if len([]rune(hint)) > 4 {
			t.Fatalf("the %s hint %q is longer than four characters", label, hint)
		}
	}

	renamed, err := update(adminv1.EmailProvider_builder{FromName: proto.String("Acme")}.Build(), "from_name")
	if err != nil || renamed.GetFromName() != "Acme" || renamed.GetFromAddress() != "auth@example.com" || renamed.GetResend().GetWebhookSecretHint() != "wxyz" {
		t.Fatalf("a masked from_name got %v (%v), want the rest kept", renamed, err)
	}

	cleared, err := update(adminv1.EmailProvider_builder{Resend: &adminv1.ResendConfig{}}.Build(), "resend.webhook_secret")
	if err != nil || cleared.GetResend().GetWebhookSecretSet() || cleared.GetResend().GetWebhookSecretHint() != "" || cleared.GetResend().GetApiKeyHint() != "1234" {
		t.Fatalf("a masked empty webhook secret got %v (%v), want it cleared and the API key kept", cleared, err)
	}
	if detail := lastDetail(t, h, "email_provider.updated"); detail["fields"] == nil {
		t.Fatalf("a masked update's event detail is %v, want its fields", detail)
	}

	kept, err := update(resend("", ""))
	if err != nil || kept.GetResend().GetApiKeyHint() != "1234" {
		t.Fatalf("an update without a mask got %v (%v), want empty secrets kept", kept, err)
	}

	refusals := map[string]struct {
		provider *adminv1.EmailProvider
		paths    []string
	}{
		"another kind's field":       {provider: adminv1.EmailProvider_builder{Postmark: adminv1.PostmarkConfig_builder{ServerToken: proto.String("token")}.Build()}.Build(), paths: []string{"postmark.server_token"}},
		"a kind without its config":  {provider: &adminv1.EmailProvider{}, paths: []string{"postmark"}},
		"a field without its config": {provider: &adminv1.EmailProvider{}, paths: []string{"resend.api_key"}},
		"a path that is not a field": {provider: &adminv1.EmailProvider{}, paths: []string{"webhook_uri"}},
		"a masked empty sending key": {provider: adminv1.EmailProvider_builder{Resend: &adminv1.ResendConfig{}}.Build(), paths: []string{"resend.api_key"}},
	}
	for label, tc := range refusals {
		t.Run(label, func(t *testing.T) {
			_, err := update(tc.provider, tc.paths...)
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		})
	}

	switched, err := update(adminPostmark(name, "pm-server-token-abcd"), "postmark")
	if err != nil || switched.GetKind() != adminv1.EmailProviderKind_EMAIL_PROVIDER_KIND_POSTMARK || switched.GetPostmark().GetServerTokenHint() != "abcd" || switched.GetFromAddress() != "auth@example.com" {
		t.Fatalf("switching kinds under a mask got %v (%v)", switched, err)
	}

	short, err := update(adminPostmark(name, "pm-short"), "postmark")
	if err != nil || short.GetPostmark().GetServerTokenHint() != "" {
		t.Fatalf("a token under 12 characters got hint %q (%v), want none", short.GetPostmark().GetServerTokenHint(), err)
	}
}

func TestAdminFirstEmailProvider(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	providers := adminv1connect.NewEmailProviderServiceClient(h.bearer(bootstrapToken))
	name := w.project + "/emailProvider"
	save := func(etag, from string) (*adminv1.EmailProvider, error) {
		p := adminPostmark(name, "pm-server-token")
		p.SetFromName(from)
		p.SetEtag(etag)
		resp, err := providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: p}.Build())
		return resp.GetEmailProvider(), err
	}
	fromName := func() string {
		t.Helper()
		resp, err := providers.GetEmailProvider(h.ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(name)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetEmailProvider().GetFromName()
	}

	_, err := providers.GetEmailProvider(h.ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(name)}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	absent := errorMetadata(err)["etag"]
	if absent == "" {
		t.Fatalf("the not-found error %v carries no etag", err)
	}

	results := make(chan error, 8)
	for i := range cap(results) {
		go func() {
			_, err := save(absent, fmt.Sprint("Racer ", i))
			results <- err
		}()
	}
	created := 0
	for range cap(results) {
		if err := <-results; err != nil {
			wantStale(t, err)
		} else {
			created++
		}
	}
	if created != 1 {
		t.Fatalf("%d of %d first saves with the absent etag succeeded, want 1", created, cap(results))
	}
	raced := fromName()

	if _, err := save(absent, "Late"); err == nil {
		t.Fatal("a save with the absent etag overwrote a configured provider")
	} else {
		wantStale(t, err)
	}
	_, err = providers.DeleteEmailProvider(h.ctx, adminv1.DeleteEmailProviderRequest_builder{Name: proto.String(name), Etag: proto.String(absent)}.Build())
	wantStale(t, err)
	if got := fromName(); got != raced {
		t.Fatalf("from name %q, want %q kept", got, raced)
	}
	if _, err := save("", "Unchecked"); err != nil || fromName() != "Unchecked" {
		t.Fatalf("a save without an etag got %v, want it to overwrite", err)
	}
	if _, err := providers.DeleteEmailProvider(h.ctx, adminv1.DeleteEmailProviderRequest_builder{Name: proto.String(name)}.Build()); err != nil {
		t.Fatal(err)
	}
	again, err := save(absent, "Again")
	if err != nil || again.GetEtag() == absent {
		t.Fatalf("a save with the absent etag after a delete got %v (%v), want a new provider", again, err)
	}

	sealed, err := keyring(t, "next").Seal(secret.PurposeEmailProvider, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := postgres.Exec(h.ctx, h.db, `UPDATE email_provider SET config_encrypted = $2 WHERE project_id = $1`, mustID(t, w.project), sealed); err != nil {
		t.Fatal(err)
	}
	_, err = providers.GetEmailProvider(h.ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(name)}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_PROVIDER_NOT_CONFIGURED)
	if unreadable := errorMetadata(err)["etag"]; unreadable != again.GetEtag() {
		t.Fatalf("the unreadable provider's error carries etag %q, want the row's %q", unreadable, again.GetEtag())
	}
	reentered, err := save(again.GetEtag(), "Re-entered")
	if err != nil || fromName() != "Re-entered" {
		t.Fatalf("re-entering the credentials with the unreadable provider's etag got %v (%v)", reentered, err)
	}
	if _, err := save(again.GetEtag(), "Second admin"); err == nil {
		t.Fatal("a second re-entry with the same etag overwrote the first")
	} else {
		wantStale(t, err)
	}
}
