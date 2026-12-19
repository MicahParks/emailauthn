//go:build integration

package app_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/webhook"
)

func postmarkProvider(name, token string) *adminv1.EmailProvider {
	return adminv1.EmailProvider_builder{
		Name:        proto.String(name),
		FromAddress: proto.String("auth@example.com"),
		FromName:    proto.String("Acme"),
		Postmark:    adminv1.PostmarkConfig_builder{ServerToken: proto.String(token)}.Build(),
	}.Build()
}

const (
	postmarkHookUsername = "emailauthn"
	postmarkHookPassword = "postmark-webhook-password"
)

func postmarkWithWebhook(name, token string) *adminv1.EmailProvider {
	p := postmarkProvider(name, token)
	p.GetPostmark().SetWebhookUsername(postmarkHookUsername)
	p.GetPostmark().SetWebhookPassword(postmarkHookPassword)
	return p
}

func (h *harness) postEvent(url, body, username, password string) int {
	h.t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if username != "" {
		req.SetBasicAuth(username, password)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func (h *harness) postPostmark(url, body string) int {
	h.t.Helper()
	return h.postEvent(url, body, postmarkHookUsername, postmarkHookPassword)
}

const unconfirmedSender = `{"ErrorCode":400,"Message":"The From address is not a confirmed Sender Signature."}`

func TestSendTestEmailFaults(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	name := w.project + "/emailProvider"
	if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(name, "pm-server-token")}.Build()); err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		status   int
		body     string
		wantCode connect.Code
		wantIn   string
	}{
		"refused":   {status: http.StatusUnprocessableEntity, body: unconfirmedSender, wantCode: connect.CodeFailedPrecondition, wantIn: "Postmark refused the email with status 422: The From address is not a confirmed Sender Signature."},
		"throttled": {status: http.StatusTooManyRequests, body: `{"ErrorCode":429,"Message":"Rate limit exceeded."}`, wantCode: connect.CodeResourceExhausted, wantIn: "Postmark rate limited the email with status 429: Rate limit exceeded."},
		"outage":    {status: http.StatusServiceUnavailable, body: `{"ErrorCode":0,"Message":"Service unavailable."}`, wantCode: connect.CodeUnavailable, wantIn: "Postmark failed to accept the email with status 503: Service unavailable."},
	}
	for testName, tc := range tests {
		t.Run(testName, func(t *testing.T) {
			h.postmark.refuse(tc.status, tc.body)
			_, err := w.console.providers.SendTestEmail(h.ctx, adminv1.SendTestEmailRequest_builder{Name: proto.String(name)}.Build())
			wantReason(t, err, tc.wantCode, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_SEND_FAILED)
			if !strings.Contains(err.Error(), tc.wantIn) {
				t.Fatalf("the error %q does not carry %q", err, tc.wantIn)
			}
		})
	}
}

func TestDeliveryEventBeforeTheSendReturns(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	saved, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkWithWebhook(w.project+"/emailProvider", "pm-server-token")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	list := func() []*adminv1.EmailMessage {
		resp, err := w.console.emails.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project)}.Build())
		if err != nil {
			t.Error(err)
		}
		return resp.GetEmailMessages()
	}
	var during []*adminv1.EmailMessage
	var hookStatus int
	h.postmark.onAccept(func(email map[string]any, id string) {
		during = list()
		ref, _ := email["Metadata"].(map[string]any)["message_ref"].(string)
		event := fmt.Sprintf(`{"RecordType":"Delivery","MessageID":%q,"Recipient":"user@example.com","Metadata":{"message_ref":%q}}`, id, ref)
		req, err := http.NewRequest(http.MethodPost, saved.GetEmailProvider().GetWebhookUri(), strings.NewReader(event))
		if err != nil {
			t.Error(err)
			return
		}
		req.SetBasicAuth(postmarkHookUsername, postmarkHookPassword)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Error(err)
			return
		}
		resp.Body.Close()
		hookStatus = resp.StatusCode
	})
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	if _, err := backend.flows.CreateFlow(h.ctx, signInFlowRequest("user@example.com")); err != nil {
		t.Fatal(err)
	}
	if len(during) != 1 || during[0].GetStatus() != adminv1.EmailStatus_EMAIL_STATUS_PENDING || during[0].GetProviderMessageId() != "" {
		t.Fatalf("while the provider held the request the messages were %v", during)
	}
	if hookStatus != http.StatusNoContent {
		t.Fatalf("the delivery event got %d", hookStatus)
	}
	after := list()
	if len(after) != 1 || after[0].GetStatus() != adminv1.EmailStatus_EMAIL_STATUS_DELIVERED || after[0].GetProviderMessageId() != "pm-1" {
		t.Fatalf("the send's answer overwrote the delivery: %v", after)
	}
	events, err := listEvents(t, w.owner, w.project, adminv1.SecurityEventFilter_builder{
		Types: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_EMAIL_SENT, emailauthnv1.EventType_EVENT_TYPE_EMAIL_DELIVERED},
	}.Build())
	if err != nil || len(events) != 2 {
		t.Fatalf("unexpected delivery events %v (%v)", events, err)
	}
}

func TestProviderDeliveryAndSuppression(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	name := w.project + "/emailProvider"

	_, err := w.console.providers.GetEmailProvider(h.ctx, adminv1.GetEmailProviderRequest_builder{Name: proto.String(name)}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkWithWebhook(name, "")}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)

	saved, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkWithWebhook(name, "pm-server-token")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	provider := saved.GetEmailProvider()
	if provider.GetKind() != adminv1.EmailProviderKind_EMAIL_PROVIDER_KIND_POSTMARK || provider.GetPostmark().GetServerToken() != "" ||
		provider.GetPostmark().GetServerTokenHint() != "oken" || provider.GetPostmark().GetMessageStream() != "outbound" ||
		provider.GetPostmark().GetWebhookUsername() != postmarkHookUsername || !provider.GetPostmark().GetWebhookPasswordSet() ||
		provider.GetPostmark().GetWebhookPassword() != "" || !strings.HasPrefix(provider.GetWebhookUri(), h.api+"/webhooks/email/") {
		t.Fatalf("unexpected saved provider %v", provider)
	}

	if _, err := w.console.providers.SendTestEmail(h.ctx, adminv1.SendTestEmailRequest_builder{Name: proto.String(name)}.Build()); err != nil {
		t.Fatal(err)
	}
	sent := h.postmark.messages()
	if len(sent) != 1 || sent[0]["To"] != "owner@example.com" || !strings.HasPrefix(sent[0]["Subject"].(string), "[Test] ") || sent[0]["From"] != `"Acme" <auth@example.com>` {
		t.Fatalf("unexpected test email %v", sent)
	}
	again, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkWithWebhook(name, "")}.Build())
	if err != nil {
		t.Fatalf("an update that leaves the secret empty did not keep it: %v", err)
	}
	if !again.GetEmailProvider().HasVerifyTime() {
		t.Fatal("an unchanged provider lost its verification")
	}
	renamed := postmarkWithWebhook(name, "")
	renamed.SetFromName("Acme Sign-in")
	changed, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: renamed}.Build())
	if err != nil || changed.GetEmailProvider().HasVerifyTime() {
		t.Fatalf("a provider that sends differently kept its verification (%v)", err)
	}
	if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkWithWebhook(name, "")}.Build()); err != nil {
		t.Fatal(err)
	}

	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	challenge := func() error {
		_, err := backend.flows.CreateFlow(h.ctx, signInFlowRequest("user@example.com"))
		return err
	}
	if err := challenge(); err != nil {
		t.Fatal(err)
	}
	sent = h.postmark.messages()
	if len(sent) != 2 || sent[1]["To"] != "user@example.com" || sent[1]["TrackLinks"] != "None" {
		t.Fatalf("the challenge email did not reach the provider: %v", sent)
	}
	messages, err := w.console.emails.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil || len(messages.GetEmailMessages()) != 1 {
		t.Fatalf("%d email messages (%v)", len(messages.GetEmailMessages()), err)
	}
	message := messages.GetEmailMessages()[0]
	if message.GetStatus() != adminv1.EmailStatus_EMAIL_STATUS_SENT || message.GetProviderMessageId() != "pm-2" {
		t.Fatalf("unexpected message %v", message)
	}
	full, err := w.console.emails.GetEmailMessage(h.ctx, adminv1.GetEmailMessageRequest_builder{Name: proto.String(message.GetName())}.Build())
	if err != nil || full.GetEmailMessage().GetHtml() != "" || full.GetEmailMessage().GetCode() != "" {
		t.Fatalf("a sent email kept its body or code: %v", err)
	}

	hook := provider.GetWebhookUri()
	if got := h.postPostmark(h.api+"/webhooks/email/not-the-token", `{}`); got != http.StatusNotFound {
		t.Fatalf("a wrong webhook token got %d", got)
	}
	status := func() adminv1.EmailStatus {
		t.Helper()
		resp, err := w.console.emails.GetEmailMessage(h.ctx, adminv1.GetEmailMessageRequest_builder{Name: proto.String(message.GetName())}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetEmailMessage().GetStatus()
	}
	complaint := `{"RecordType":"SpamComplaint","MessageID":"pm-2","Email":"user@example.com"}`
	for label, credentials := range map[string][2]string{
		"no credentials":   {"", ""},
		"a wrong password": {postmarkHookUsername, postmarkHookPassword + "x"},
		"a wrong username": {"someone", postmarkHookPassword},
	} {
		if got := h.postEvent(hook, complaint, credentials[0], credentials[1]); got != http.StatusForbidden {
			t.Fatalf("a complaint with %s got %d, want 403", label, got)
		}
	}
	if status() != adminv1.EmailStatus_EMAIL_STATUS_SENT {
		t.Fatalf("a refused complaint moved the status to %v", status())
	}
	if got := h.postPostmark(hook, `{"RecordType":"Delivery","MessageID":"pm-2","Recipient":"user@example.com"}`); got != http.StatusNoContent {
		t.Fatalf("delivery event got %d", got)
	}
	if status() != adminv1.EmailStatus_EMAIL_STATUS_DELIVERED {
		t.Fatalf("status after delivery = %v", status())
	}
	if got := h.postPostmark(hook, `{"RecordType":"Bounce","MessageID":"pm-2","Email":"user@example.com","Type":"HardBounce","Description":"no mailbox"}`); got != http.StatusNoContent {
		t.Fatalf("bounce event got %d", got)
	}
	if got := h.postPostmark(hook, `{"RecordType":"Delivery","MessageID":"pm-2","Recipient":"user@example.com"}`); got != http.StatusNoContent || status() != adminv1.EmailStatus_EMAIL_STATUS_BOUNCED {
		t.Fatalf("a late delivery event downgraded a bounce: %d %v", got, status())
	}
	suppressions, err := w.console.emails.ListSuppressions(h.ctx, adminv1.ListSuppressionsRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil || len(suppressions.GetSuppressions()) != 1 || suppressions.GetSuppressions()[0].GetReason() != adminv1.SuppressionReason_SUPPRESSION_REASON_BOUNCE {
		t.Fatalf("unexpected suppressions %v (%v)", suppressions.GetSuppressions(), err)
	}
	wantReason(t, challenge(), connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_SUPPRESSED)

	events, err := listEvents(t, w.owner, w.project, adminv1.SecurityEventFilter_builder{
		Types: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_EMAIL_SENT, emailauthnv1.EventType_EVENT_TYPE_EMAIL_DELIVERED, emailauthnv1.EventType_EVENT_TYPE_EMAIL_BOUNCED},
	}.Build())
	if err != nil || len(events) != 3 || events[0].GetType() != emailauthnv1.EventType_EVENT_TYPE_EMAIL_BOUNCED || events[0].GetDetail().GetFields()["detail"].GetStringValue() != "no mailbox" {
		t.Fatalf("unexpected delivery events %v (%v)", events, err)
	}

	if _, err := w.console.emails.DeleteSuppression(h.ctx, adminv1.DeleteSuppressionRequest_builder{Name: proto.String(suppressions.GetSuppressions()[0].GetName())}.Build()); err != nil {
		t.Fatal(err)
	}
	if err := challenge(); err != nil {
		t.Fatalf("the address stayed suppressed after removal: %v", err)
	}
	h.postmark.refuse(http.StatusUnprocessableEntity, unconfirmedSender)
	err = challenge()
	wantReason(t, err, connect.CodeUnavailable, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_SEND_FAILED)
	if !strings.Contains(err.Error(), "Sender Signature") {
		t.Fatalf("a secret-key caller did not get the provider's reason: %v", err)
	}
	refused, err := w.console.emails.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project), PageSize: proto.Int32(1)}.Build())
	if err != nil || len(refused.GetEmailMessages()) != 1 || refused.GetEmailMessages()[0].GetStatus() != adminv1.EmailStatus_EMAIL_STATUS_FAILED ||
		!strings.Contains(refused.GetEmailMessages()[0].GetStatusDetail(), "Sender Signature") {
		t.Fatalf("a refused email was not settled as failed: %v (%v)", refused.GetEmailMessages(), err)
	}

	h.zone.txt = map[string][]string{
		"_dmarc.example.com": {"v=DMARC1; p=reject"},
		"example.com":        {"v=spf1 include:spf.mtasv.net ~all"},
	}
	check, err := w.console.domains.RunDomainCheck(h.ctx, adminv1.RunDomainCheckRequest_builder{Name: proto.String(w.project + "/domainCheck")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	statuses := map[adminv1.DnsRecordKind]adminv1.DnsFindingStatus{}
	for _, finding := range check.GetDomainCheck().GetFindings() {
		statuses[finding.GetKind()] = finding.GetStatus()
	}
	if check.GetDomainCheck().GetDomain() != "example.com" || check.GetDomainCheck().GetProviderKind() != adminv1.EmailProviderKind_EMAIL_PROVIDER_KIND_POSTMARK ||
		statuses[adminv1.DnsRecordKind_DNS_RECORD_KIND_SPF] != adminv1.DnsFindingStatus_DNS_FINDING_STATUS_PASS ||
		statuses[adminv1.DnsRecordKind_DNS_RECORD_KIND_DMARC] != adminv1.DnsFindingStatus_DNS_FINDING_STATUS_PASS ||
		statuses[adminv1.DnsRecordKind_DNS_RECORD_KIND_DKIM] != adminv1.DnsFindingStatus_DNS_FINDING_STATUS_WARN {
		t.Fatalf("unexpected domain check %v", check.GetDomainCheck())
	}
}

func logoPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		img.Set(x, height/2, color.RGBA{R: 79, G: 70, B: 229, A: 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestBrandingAndCopy(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	name := w.project + "/branding"

	got, err := w.console.branding.GetBranding(h.ctx, adminv1.GetBrandingRequest_builder{Name: proto.String(name)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	requirements := got.GetLogoRequirements()
	if got.GetBranding().GetProductName() != "Storefront" || requirements.GetDisplayMaxWidth() != 200 || requirements.GetDisplayMaxHeight() != 48 ||
		requirements.GetRecommendedWidth() != 400 || requirements.GetRecommendedHeight() != 96 {
		t.Fatalf("unexpected branding %v, requirements %v", got.GetBranding(), requirements)
	}

	upload := func(content []byte) error {
		_, err := w.console.branding.UploadLogo(h.ctx, adminv1.UploadLogoRequest_builder{
			Name: proto.String(name), Variant: adminv1.LogoVariant_LOGO_VARIANT_LIGHT.Enum(), Content: content,
		}.Build())
		return err
	}
	wantReason(t, upload([]byte("<svg xmlns='http://www.w3.org/2000/svg'/>")), connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	wantReason(t, upload(append(logoPNG(t, 10, 10), make([]byte, 600<<10)...)), connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	tooLarge := upload(append(logoPNG(t, 10, 10), make([]byte, 2<<20)...))
	wantReason(t, tooLarge, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	if !strings.Contains(tooLarge.Error(), "at most 1 MiB") {
		t.Fatalf("an oversized request answered %v", tooLarge)
	}
	if err := upload(logoPNG(t, 800, 96)); err != nil {
		t.Fatal(err)
	}
	got, err = w.console.branding.GetBranding(h.ctx, adminv1.GetBrandingRequest_builder{Name: proto.String(name)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	logoURI := got.GetBranding().GetLogoUri()
	resp, err := http.Get(logoURI)
	if err != nil {
		t.Fatal(err)
	}
	served, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" || !bytes.Equal(served, logoPNG(t, 800, 96)) {
		t.Fatalf("the logo was not served back: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	update := func(branding *adminv1.Branding, paths ...string) error {
		branding.SetName(name)
		_, err := w.console.branding.UpdateBranding(h.ctx, adminv1.UpdateBrandingRequest_builder{Branding: branding, UpdateMask: &fieldmaskpb.FieldMask{Paths: paths}}.Build())
		return err
	}
	wantReason(t, update(adminv1.Branding_builder{BrandColor: proto.String("#FFFFFF")}.Build(), "brand_color"), connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	wantReason(t, update(adminv1.Branding_builder{BrandColor: proto.String("green")}.Build(), "brand_color"), connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	wantReason(t, update(adminv1.Branding_builder{LogoLinkUri: proto.String("javascript:alert(1)")}.Build(), "logo_link_uri"), connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	if err := update(adminv1.Branding_builder{BrandColor: proto.String("#16A34A"), FooterText: proto.String("Acme Inc, 1 Main St")}.Build(), "brand_color", "footer_text"); err != nil {
		t.Fatal(err)
	}

	preview := func(theme dashboardv1.EmailTheme, draft *dashboardv1.TemplateCopy) *dashboardv1.PreviewEmailResponse {
		t.Helper()
		resp, err := w.console.previews.PreviewEmail(h.ctx, dashboardv1.PreviewEmailRequest_builder{Name: proto.String(name), Theme: theme.Enum(), TemplateCopy: draft}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	light := preview(dashboardv1.EmailTheme_EMAIL_THEME_LIGHT, nil)
	for _, want := range []string{"#16a34a", logoURI[:strings.Index(logoURI, "?")], "Acme Inc, 1 Main St", `width="200"`, `height="24"`, "Sign in to Storefront"} {
		if !strings.Contains(light.GetHtml(), want) {
			t.Errorf("the preview is missing %q", want)
		}
	}
	if strings.Contains(strings.ToLower(light.GetHtml()+light.GetText()+light.GetSubject()), "emailauthn") {
		t.Error("the preview names EmailAuthn")
	}
	dark := preview(dashboardv1.EmailTheme_EMAIL_THEME_DARK, nil)
	if strings.Contains(dark.GetHtml(), "prefers-color-scheme") || strings.Contains(light.GetHtml(), "prefers-color-scheme") || dark.GetHtml() == light.GetHtml() {
		t.Fatal("the theme parameter did not pin the preview's color scheme")
	}
	drafted := preview(dashboardv1.EmailTheme_EMAIL_THEME_LIGHT, dashboardv1.TemplateCopy_builder{Heading: proto.String("Welcome back to {product}")}.Build())
	if !strings.Contains(drafted.GetHtml(), "Welcome back to Storefront") || !strings.Contains(drafted.GetHtml(), "Use the code below") {
		t.Fatal("a draft copy did not render over the defaults")
	}

	copyName := w.project + "/templateCopies/en.sign_in"
	custom := adminv1.TemplateCopy_builder{Name: proto.String(copyName), Heading: proto.String("Welcome back to {product}"), Subject: proto.String("{code} is your {product} code")}.Build()
	rules := adminv1.AbuseRules_builder{Name: proto.String(w.project + "/abuseRules"), BlockedEmailDomains: []string{"@Blocked.test "}}.Build()

	wantReason(t, update(adminv1.Branding_builder{}.Build(), "hide_attribution"), connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	saved, err := w.console.branding.UpdateTemplateCopy(h.ctx, adminv1.UpdateTemplateCopyRequest_builder{TemplateCopy: custom}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if !saved.GetTemplateCopy().GetCustomized() || saved.GetTemplateCopy().GetBody() == "" {
		t.Fatalf("unexpected saved copy %v", saved.GetTemplateCopy())
	}
	updated, err := w.console.abuse.UpdateAbuseRules(h.ctx, adminv1.UpdateAbuseRulesRequest_builder{AbuseRules: rules, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"blocked_email_domains"}}}.Build())
	if err != nil || len(updated.GetAbuseRules().GetBlockedEmailDomains()) != 1 || updated.GetAbuseRules().GetBlockedEmailDomains()[0] != "blocked.test" {
		t.Fatalf("unexpected abuse rules %v (%v)", updated.GetAbuseRules(), err)
	}

	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	if _, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("user@example.com")}.Build()); err != nil {
		t.Fatal(err)
	}
	_, err = backend.flows.CreateFlow(h.ctx, signInFlowRequest("x@blocked.test"))
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_NOT_ALLOWED)
	if _, err := backend.flows.CreateFlow(h.ctx, signInFlowRequest("user@example.com")); err != nil {
		t.Fatal(err)
	}
	inbox, err := w.console.emails.ListEmailMessages(h.ctx, adminv1.ListEmailMessagesRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil || len(inbox.GetEmailMessages()) != 1 {
		t.Fatalf("%d captured emails (%v)", len(inbox.GetEmailMessages()), err)
	}
	captured, err := w.console.emails.GetEmailMessage(h.ctx, adminv1.GetEmailMessageRequest_builder{Name: proto.String(inbox.GetEmailMessages()[0].GetName())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	email := captured.GetEmailMessage()
	if email.GetStatus() != adminv1.EmailStatus_EMAIL_STATUS_CAPTURED || len(email.GetCode()) != 6 ||
		email.GetSubject() != "•••••• is your Storefront code" || !strings.Contains(email.GetHtml(), "Welcome back to Storefront") ||
		strings.Contains(strings.ToLower(email.GetHtml()+email.GetText()+email.GetSubject()), "emailauthn") {
		t.Fatalf("the captured email does not reflect the custom copy and branding: subject %q", email.GetSubject())
	}

	if _, err := w.console.branding.DeleteTemplateCopy(h.ctx, adminv1.DeleteTemplateCopyRequest_builder{Name: proto.String(copyName)}.Build()); err != nil {
		t.Fatal(err)
	}
	copies, err := w.console.branding.ListTemplateCopies(h.ctx, adminv1.ListTemplateCopiesRequest_builder{Parent: proto.String(w.project), Locale: proto.String("de")}.Build())
	if err != nil || len(copies.GetTemplateCopies()) != len(emailtmpl.Purposes) || copies.GetTemplateCopies()[0].GetCustomized() || len(copies.GetLocales()) != 8 || len(copies.GetDefaultCopies()) != len(emailtmpl.Purposes) {
		t.Fatalf("unexpected copies: %d, %d locales, %d defaults (%v)", len(copies.GetTemplateCopies()), len(copies.GetLocales()), len(copies.GetDefaultCopies()), err)
	}
	builtIn := copies.GetDefaultCopies()[0]
	echoed := proto.CloneOf(builtIn)
	echoed.SetHeading("Willkommen zurück")
	partly, err := w.console.branding.UpdateTemplateCopy(h.ctx, adminv1.UpdateTemplateCopyRequest_builder{TemplateCopy: echoed}.Build())
	if err != nil || !partly.GetTemplateCopy().GetCustomized() || partly.GetTemplateCopy().GetSubject() != builtIn.GetSubject() {
		t.Fatalf("unexpected partly customized copy %v (%v)", partly.GetTemplateCopy(), err)
	}
	restored, err := w.console.branding.UpdateTemplateCopy(h.ctx, adminv1.UpdateTemplateCopyRequest_builder{TemplateCopy: builtIn}.Build())
	if err != nil || restored.GetTemplateCopy().GetCustomized() {
		t.Fatalf("saving the built-in copy left it customized (%v)", err)
	}
}

func TestSecurityNoticePreview(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	name := w.project + "/branding"
	const support = "https://example.com/support"
	when := h.clock.Now().UTC().Format("2006-01-02 15:04 UTC")
	preview := func(previews dashboardv1connect.PreviewServiceClient, kind dashboardv1.SecurityNoticeKind, locale string, draft *dashboardv1.Branding) (*dashboardv1.PreviewEmailResponse, error) {
		return previews.PreviewEmail(h.ctx, dashboardv1.PreviewEmailRequest_builder{
			Name:               proto.String(name),
			Purpose:            adminv1.EmailPurpose_EMAIL_PURPOSE_SECURITY_NOTICE.Enum(),
			SecurityNoticeKind: kind.Enum(),
			Locale:             proto.String(locale),
			Theme:              dashboardv1.EmailTheme_EMAIL_THEME_DARK.Enum(),
			Branding:           draft,
			TemplateCopy:       dashboardv1.TemplateCopy_builder{Heading: proto.String("Never shown")}.Build(),
		}.Build())
	}

	tests := map[string]struct {
		kind    dashboardv1.SecurityNoticeKind
		locale  string
		draft   *dashboardv1.Branding
		subject string
		both    []string
		html    []string
		absent  []string
	}{
		"no kind is the first": {
			subject: "Your Storefront password was changed",
			both:    []string{"The password for your Storefront account was just changed.", when, "Safari on macOS", "203.0.113.7", "Sign in to Storefront and review your sign-in methods right away."},
			absent:  []string{"Contact support", "Passkey", "Recovery codes left", "Never shown", "493817", "sample-link", "prefers-color-scheme"},
		},
		"a passkey is named": {
			kind:    dashboardv1.SecurityNoticeKind_SECURITY_NOTICE_KIND_PASSKEY_ADDED,
			subject: "A passkey was added to your Storefront account",
			both:    []string{"Passkey", "MacBook Pro"},
			absent:  []string{"Recovery codes left"},
		},
		"a recovery code counts the rest": {
			kind:    dashboardv1.SecurityNoticeKind_SECURITY_NOTICE_KIND_RECOVERY_CODE_USED,
			subject: "A recovery code was used on your Storefront account",
			both:    []string{"Recovery codes left"},
			absent:  []string{"Passkey"},
		},
		"an address is masked": {
			kind:    dashboardv1.SecurityNoticeKind_SECURITY_NOTICE_KIND_PRIMARY_EMAIL_CHANGED,
			subject: "The primary email for your Storefront account was changed",
			both:    []string{"The primary email for your Storefront account is now a•••@example.com."},
			absent:  []string{"ana@example.com"},
		},
		"a provider is named": {
			kind:    dashboardv1.SecurityNoticeKind_SECURITY_NOTICE_KIND_SOCIAL_LINKED,
			subject: "Google was connected to your Storefront account",
			both:    []string{"You can now sign in with Google."},
		},
		"another locale": {
			kind:    dashboardv1.SecurityNoticeKind_SECURITY_NOTICE_KIND_NEW_DEVICE,
			locale:  "de",
			subject: "Neue Anmeldung bei Ihrem Konto bei Storefront",
			both:    []string{"Safari unter macOS", "IP-Adresse"},
			html:    []string{`lang="de"`},
		},
		"the draft branding": {
			kind: dashboardv1.SecurityNoticeKind_SECURITY_NOTICE_KIND_PASSWORD_REMOVED,
			draft: dashboardv1.Branding_builder{
				ProductName: proto.String("Acme"), BrandColor: proto.String("#16A34A"), FooterText: proto.String("Acme Inc, 1 Main St"), SupportUri: proto.String(support),
			}.Build(),
			subject: "Your Acme password was removed",
			both:    []string{"Acme Inc, 1 Main St", "Contact Acme support right away.", "Contact support", support},
			html:    []string{"#16a34a"},
			absent:  []string{"Storefront", "review your sign-in methods"},
		},
	}
	for label, tc := range tests {
		t.Run(label, func(t *testing.T) {
			got, err := preview(w.console.previews, tc.kind, tc.locale, tc.draft)
			if err != nil {
				t.Fatal(err)
			}
			if got.GetSubject() != tc.subject {
				t.Errorf("subject %q, want %q", got.GetSubject(), tc.subject)
			}
			for _, want := range tc.both {
				if !strings.Contains(got.GetHtml(), want) || !strings.Contains(got.GetText(), want) {
					t.Errorf("a part is missing %q", want)
				}
			}
			for _, want := range tc.html {
				if !strings.Contains(got.GetHtml(), want) {
					t.Errorf("the HTML is missing %q", want)
				}
			}
			for _, not := range append(tc.absent, "{product}", "{email}", "{provider}", "emailauthn") {
				if strings.Contains(strings.ToLower(got.GetHtml()+got.GetText()+got.GetSubject()), strings.ToLower(not)) {
					t.Errorf("the notice holds %q", not)
				}
			}
		})
	}

	if _, err := w.console.branding.UpdateBranding(h.ctx, adminv1.UpdateBrandingRequest_builder{
		Branding:   adminv1.Branding_builder{Name: proto.String(name), SupportUri: proto.String(support)}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"support_uri"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	viewer := h.signedIn("viewer@example.com")
	h.join(viewer, w.project, viewerRole)
	saved, err := preview(viewer.console().previews, 0, "", nil)
	if err != nil || !strings.Contains(saved.GetText(), "Contact support: "+support) {
		t.Fatalf("a viewer's preview does not carry the saved support link (%v):\n%s", err, saved.GetText())
	}
	cleared, err := preview(w.console.previews, 0, "", dashboardv1.Branding_builder{SupportUri: proto.String("")}.Build())
	if err != nil || strings.Contains(cleared.GetText(), "Contact support") {
		t.Fatalf("a draft with no support link kept the saved one (%v)", err)
	}
	insecure := dashboardv1.Branding_builder{SupportUri: proto.String("http://example.com/support")}.Build()
	_, err = preview(w.console.previews, 0, "", insecure)
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	if _, err := w.console.previews.PreviewEmail(h.ctx, dashboardv1.PreviewEmailRequest_builder{Name: proto.String(name), Branding: insecure}.Build()); err != nil {
		t.Fatalf("a sign-in preview read the draft support link: %v", err)
	}
	_, err = preview(w.console.previews, 0, "tlh", nil)
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	outsider := h.signedIn("outsider@example.com").console().previews
	_, err = preview(outsider, 0, "", nil)
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	list := func(previews dashboardv1connect.PreviewServiceClient, locale string) (*dashboardv1.ListSecurityNoticeCopiesResponse, error) {
		return previews.ListSecurityNoticeCopies(h.ctx, dashboardv1.ListSecurityNoticeCopiesRequest_builder{Parent: proto.String(w.project), Locale: proto.String(locale)}.Build())
	}
	listed, err := list(viewer.console().previews, "de")
	if err != nil || len(listed.GetSecurityNoticeCopies()) != len(emailtmpl.SecurityNotices) {
		t.Fatalf("%d security notice copies (%v)", len(listed.GetSecurityNoticeCopies()), err)
	}
	for i, c := range listed.GetSecurityNoticeCopies() {
		if int(c.GetKind()) != i+1 || c.GetLocale() != "de" || !strings.Contains(c.GetSubject(), "{product}") || c.GetHeading() == "" || !strings.Contains(c.GetBody(), "{product}") {
			t.Errorf("unexpected copy %d: %v", i, c)
		}
	}
	if last := listed.GetSecurityNoticeCopies()[len(emailtmpl.SecurityNotices)-1]; last.GetSubject() != "Neue Anmeldung bei Ihrem Konto bei {product}" {
		t.Errorf("the new-device subject is %q", last.GetSubject())
	}
	_, err = list(w.console.previews, "tlh")
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	_, err = list(outsider, "")
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
}

func TestLogsUsersAndAnalytics(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	for _, email := range []string{"a@example.com", "b@example.com", "=cmd@example.com"} {
		req := returnedFlowRequest(email)
		req.SetEndUserIpAddress("198.51.100.7")
		created, err := backend.flows.CreateFlow(h.ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		advance := emailCodeRequest(created, created.GetCode())
		advance.SetEndUserIpAddress("198.51.100.7")
		advance.SetEndUserAgent("Mozilla/5.0 (test)")
		advanced, err := backend.flows.AdvanceFlow(h.ctx, advance)
		if err != nil {
			t.Fatal(err)
		}
		if got := advanced.GetResult().GetSession().GetIpAddress(); got != "198.51.100.7" {
			t.Fatalf("the session for %s records %q, not the forwarded end user", email, got)
		}
	}

	users, err := w.console.users.ListProjectUsers(h.ctx, adminv1.ListProjectUsersRequest_builder{Parent: proto.String(w.project), PageSize: proto.Int32(2)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if len(users.GetUsers()) != 2 || users.GetNextPageToken() == "" {
		t.Fatalf("unexpected first page: %d users", len(users.GetUsers()))
	}
	second, err := w.console.users.ListProjectUsers(h.ctx, adminv1.ListProjectUsersRequest_builder{Parent: proto.String(w.project), PageSize: proto.Int32(2), PageToken: proto.String(users.GetNextPageToken())}.Build())
	if err != nil || len(second.GetUsers()) != 1 || second.GetNextPageToken() != "" || second.GetUsers()[0].GetEmail() != "a@example.com" {
		t.Fatalf("unexpected second page (%v)", err)
	}
	matching, err := w.console.users.ListProjectUsers(h.ctx, adminv1.ListProjectUsersRequest_builder{Parent: proto.String(w.project), EmailContains: proto.String(" A@EXAMPLE")}.Build())
	if err != nil || len(matching.GetUsers()) != 1 {
		t.Fatalf("a search matched %d users (%v)", len(matching.GetUsers()), err)
	}
	other, err := w.console.users.ListProjectUsers(h.ctx, adminv1.ListProjectUsersRequest_builder{Parent: proto.String(w.owner.createProject("Back office"))}.Build())
	if err != nil || len(other.GetUsers()) != 0 {
		t.Fatalf("another project lists %d of this project's users (%v)", len(other.GetUsers()), err)
	}

	target := second.GetUsers()[0]
	activeSessions := func() int {
		t.Helper()
		listed, err := w.console.users.ListProjectUserSessions(h.ctx, adminv1.ListProjectUserSessionsRequest_builder{Parent: proto.String(target.GetName())}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return len(listed.GetSessions())
	}
	if got := activeSessions(); got != 1 {
		t.Fatalf("%d active sessions before blocking", got)
	}
	blocked, err := w.console.users.UpdateProjectUser(h.ctx, adminv1.UpdateProjectUserRequest_builder{
		User:       emailauthnv1.User_builder{Name: proto.String(target.GetName()), Blocked: proto.Bool(true)}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"blocked"}},
	}.Build())
	if err != nil || !blocked.GetUser().GetBlocked() || activeSessions() != 0 {
		t.Fatalf("blocking did not revoke the user's sessions (%v)", err)
	}
	_, err = w.console.users.UpdateProjectUser(h.ctx, adminv1.UpdateProjectUserRequest_builder{
		User:       emailauthnv1.User_builder{Name: proto.String(target.GetName()), Email: proto.String("z@example.com")}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"email"}},
	}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)

	events, err := listEvents(t, w.owner, w.project, adminv1.SecurityEventFilter_builder{
		Email: proto.String("a@example.com"), Types: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_CHALLENGE_VERIFIED},
	}.Build())
	if err != nil || len(events) != 1 {
		t.Fatalf("%d filtered events (%v)", len(events), err)
	}
	verified := events[0]
	if verified.GetIpAddress() != "198.51.100.7" || verified.GetUserAgent() != "Mozilla/5.0 (test)" || !strings.HasPrefix(verified.GetActor().GetLabel(), "test (ea_sk_") || verified.GetDetail().GetFields()["by"].GetStringValue() != "code" || verified.GetEndUser() != target.GetName() {
		t.Fatalf("unexpected event %v", verified)
	}

	signedIn := h.flowSignIn(backend, "b@example.com")
	refreshed, err := backend.sessions.RefreshSession(h.ctx, emailauthnv1.RefreshSessionRequest_builder{
		RefreshToken: proto.String(signedIn.GetRefreshToken()), EndUserIpAddress: proto.String("203.0.113.9"), EndUserAgent: proto.String("Refresher/1.0"),
	}.Build())
	if err != nil || refreshed.GetRefreshToken() == signedIn.GetRefreshToken() {
		t.Fatalf("a refresh with a forwarded end user did not rotate (%v)", err)
	}

	byMember, err := listEvents(t, w.owner, w.project, adminv1.SecurityEventFilter_builder{
		Types: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_USER_BLOCKED},
	}.Build())
	if err != nil || len(byMember) != 1 || byMember[0].GetActor().GetLabel() != "owner@example.com" || byMember[0].GetSource() != emailauthnv1.EventSource_EVENT_SOURCE_DASHBOARD ||
		byMember[0].GetIpAddress() != "127.0.0.1" || byMember[0].GetTarget().GetLabel() != "a@example.com" {
		t.Fatalf("a member's action is not logged as the member's, from the dashboard, with the member's address: %v (%v)", byMember, err)
	}

	analytics, err := w.console.analytics.GetAnalytics(h.ctx, dashboardv1.GetAnalyticsRequest_builder{Parent: proto.String(w.project), Interval: dashboardv1.AnalyticsInterval_ANALYTICS_INTERVAL_DAY.Enum()}.Build())
	if err != nil {
		t.Fatal(err)
	}
	totals := analytics.GetSummary().GetTotals()
	if totals.GetChallengesCreated() != 4 || totals.GetVerifiedByCode() != 4 || totals.GetUsersCreated() != 3 || totals.GetSessionsCreated() != 4 ||
		analytics.GetSummary().GetVerificationRate() != 1 || analytics.GetSummary().GetActiveUsers() != 3 || analytics.GetSummary().GetTotalUsers() != 3 ||
		len(analytics.GetPoints()) < 30 || len(analytics.GetPoints()) > 31 {
		t.Fatalf("unexpected analytics: %v, %d points", analytics.GetSummary(), len(analytics.GetPoints()))
	}
	var summed int64
	for _, point := range analytics.GetPoints() {
		summed += point.GetChallengesCreated()
	}
	if summed != 4 {
		t.Fatalf("the points sum to %d challenges, the totals say 4", summed)
	}

	export, err := w.console.users.ExportProjectUsers(h.ctx, adminv1.ExportProjectUsersRequest_builder{Parent: proto.String(w.project), Format: adminv1.ExportFormat_EXPORT_FORMAT_CSV.Enum()}.Build())
	if err != nil || export.GetNextPageToken() != "" {
		t.Fatalf("unexpected export page (%v)", err)
	}
	lines := strings.Split(strings.TrimSpace(string(export.GetContent())), "\n")
	if len(lines) != 4 || !strings.HasPrefix(lines[0], "id,email,email_verified_at") || !strings.Contains(string(export.GetContent()), ",'=cmd@example.com,") {
		t.Fatalf("unexpected export:\n%s", export.GetContent())
	}

}

func TestMedianTimeToVerifyBelowASecond(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	for _, wait := range []time.Duration{200 * time.Millisecond, 300 * time.Millisecond, 400 * time.Millisecond} {
		created := h.returnedFlow(backend, "fast@example.com")
		h.clock.Advance(wait)
		if _, err := backend.flows.AdvanceFlow(h.ctx, emailCodeRequest(created, created.GetCode())); err != nil {
			t.Fatal(err)
		}
	}
	analytics, err := w.console.analytics.GetAnalytics(h.ctx, dashboardv1.GetAnalyticsRequest_builder{Parent: proto.String(w.project), Interval: dashboardv1.AnalyticsInterval_ANALYTICS_INTERVAL_DAY.Enum()}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if got := analytics.GetSummary().GetMedianTimeToVerify().AsDuration(); got != 300*time.Millisecond {
		t.Fatalf("the median time to verify is %v, want 300ms", got)
	}
}

func TestWebhookDelivery(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	var mu sync.Mutex
	var received []*http.Request
	var bodies [][]byte
	status := http.StatusOK
	receiver := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		received, bodies = append(received, r), append(bodies, body)
		code := status
		mu.Unlock()
		rw.WriteHeader(code)
		io.WriteString(rw, "handled")
	}))
	defer receiver.Close()

	created, err := w.console.webhooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
		Parent: proto.String(w.project),
		WebhookEndpoint: adminv1.WebhookEndpoint_builder{
			Uri: proto.String("ftp://hooks.example.com/emailauthn"), EventTypes: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_USER_CREATED},
		}.Build(),
	}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	_ = created

	endpointURI := "https://hooks.example.com/emailauthn"
	created, err = w.console.webhooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
		Parent: proto.String(w.project),
		WebhookEndpoint: adminv1.WebhookEndpoint_builder{
			Uri: proto.String(endpointURI), EventTypes: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_USER_CREATED},
		}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	endpoint := created.GetWebhookEndpoint()
	if !strings.HasPrefix(endpoint.GetSecret(), webhook.SecretPrefix) {
		t.Fatalf("unexpected secret %q", endpoint.GetSecret())
	}
	h.app.Webhooks.Client = &http.Client{Transport: reroute{"hooks.example.com": receiver.URL}}

	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	if _, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("new@example.com")}.Build()); err != nil {
		t.Fatal(err)
	}
	if _, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("other@example.com")}.Build()); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	status = http.StatusInternalServerError
	mu.Unlock()
	if sent, err := h.app.Webhooks.Drain(h.ctx); err != nil || sent != 2 {
		t.Fatalf("drained %d deliveries (%v)", sent, err)
	}
	mu.Lock()
	request, body := received[0], bodies[0]
	mu.Unlock()
	if request.Header.Get(webhook.EventHeader) != "user.created" || request.URL.Scheme != "" && request.Host == "" ||
		!webhook.Verify(endpoint.GetSecret(), request.Header.Get(webhook.SignatureHeader), body, h.clock.Now(), 5*time.Minute) {
		t.Fatalf("the delivery's headers or signature are wrong: %v", request.Header)
	}
	var payload struct {
		Type string `json:"type"`
		User struct {
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.Type != "EVENT_TYPE_USER_CREATED" || payload.User.Email != "new@example.com" {
		t.Fatalf("unexpected payload %s (%v)", body, err)
	}

	deliveries, err := w.console.webhooks.ListWebhookDeliveries(h.ctx, adminv1.ListWebhookDeliveriesRequest_builder{Parent: proto.String(endpoint.GetName())}.Build())
	if err != nil || len(deliveries.GetDeliveries()) != 2 {
		t.Fatalf("%d deliveries (%v)", len(deliveries.GetDeliveries()), err)
	}
	failed := deliveries.GetDeliveries()[0]
	if failed.GetState() != adminv1.WebhookDeliveryState_WEBHOOK_DELIVERY_STATE_RETRYING || failed.GetResponseCode() != 500 ||
		failed.GetResponseExcerpt() != "handled" || failed.GetAttemptCount() != 1 || !failed.HasNextAttemptTime() {
		t.Fatalf("unexpected failed delivery %v", failed)
	}
	if sent, err := h.app.Webhooks.Drain(h.ctx); err != nil || sent != 0 {
		t.Fatalf("a delivery waiting for its retry was sent again: %d (%v)", sent, err)
	}

	mu.Lock()
	status = http.StatusOK
	mu.Unlock()
	if _, err := w.console.webhooks.RetryWebhookDelivery(h.ctx, adminv1.RetryWebhookDeliveryRequest_builder{Name: proto.String(failed.GetName())}.Build()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.console.webhooks.SendTestWebhook(h.ctx, adminv1.SendTestWebhookRequest_builder{Name: proto.String(endpoint.GetName())}.Build()); err != nil {
		t.Fatal(err)
	}
	if sent, err := h.app.Webhooks.Drain(h.ctx); err != nil || sent != 2 {
		t.Fatalf("drained %d deliveries after the retry and the test (%v)", sent, err)
	}
	deliveries, err = w.console.webhooks.ListWebhookDeliveries(h.ctx, adminv1.ListWebhookDeliveriesRequest_builder{Parent: proto.String(endpoint.GetName())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	states := map[adminv1.WebhookDeliveryState]int{}
	for _, delivery := range deliveries.GetDeliveries() {
		states[delivery.GetState()]++
	}
	if states[adminv1.WebhookDeliveryState_WEBHOOK_DELIVERY_STATE_SUCCEEDED] != 2 || states[adminv1.WebhookDeliveryState_WEBHOOK_DELIVERY_STATE_RETRYING] != 1 {
		t.Fatalf("unexpected delivery states %v", states)
	}

	rotated, err := w.console.webhooks.RotateWebhookEndpointSecret(h.ctx, adminv1.RotateWebhookEndpointSecretRequest_builder{Name: proto.String(endpoint.GetName())}.Build())
	if err != nil || rotated.GetWebhookEndpoint().GetSecret() == endpoint.GetSecret() || rotated.GetWebhookEndpoint().GetSecret() == "" {
		t.Fatalf("the secret did not rotate (%v)", err)
	}
	listed, err := w.console.webhooks.ListWebhookEndpoints(h.ctx, adminv1.ListWebhookEndpointsRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil || len(listed.GetWebhookEndpoints()) != 1 || listed.GetWebhookEndpoints()[0].GetSecret() != "" {
		t.Fatalf("a listed endpoint carried its secret (%v)", err)
	}
}

func TestRevokeRecordsTheEndUser(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	signIn := func() *emailauthnv1.SignInResult {
		t.Helper()
		created, err := backend.flows.CreateFlow(h.ctx, returnedFlowRequest("a@example.com"))
		if err != nil || !created.HasCode() || created.HasLink() {
			t.Fatalf("a project with no redirect URI returned a link, or no code (%v)", err)
		}
		advanced, err := backend.flows.AdvanceFlow(h.ctx, emailCodeRequest(created, created.GetCode()))
		if err != nil {
			t.Fatal(err)
		}
		return advanced.GetResult()
	}

	first := signIn()
	_, err := backend.sessions.RevokeSession(h.ctx, emailauthnv1.RevokeSessionRequest_builder{
		Name: proto.String(first.GetSession().GetName()), EndUserIpAddress: proto.String("not an address"),
	}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	if _, err := backend.sessions.RevokeSession(h.ctx, emailauthnv1.RevokeSessionRequest_builder{
		Name: proto.String(first.GetSession().GetName()), EndUserIpAddress: proto.String("203.0.113.9"), EndUserAgent: proto.String("Mozilla/5.0 (one)"),
	}.Build()); err != nil {
		t.Fatal(err)
	}
	second := signIn()
	if _, err := backend.sessions.RevokeUserSessions(h.ctx, emailauthnv1.RevokeUserSessionsRequest_builder{
		User: proto.String(second.GetUser().GetName()), EndUserIpAddress: proto.String("203.0.113.10"), EndUserAgent: proto.String("Mozilla/5.0 (all)"),
	}.Build()); err != nil {
		t.Fatal(err)
	}

	events, err := listEvents(t, w.owner, w.project, adminv1.SecurityEventFilter_builder{
		Types: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_SESSION_REVOKED},
	}.Build())
	if err != nil || len(events) != 2 {
		t.Fatalf("%d revoke events (%v)", len(events), err)
	}
	all, one := events[0], events[1]
	if all.GetIpAddress() != "203.0.113.10" || all.GetUserAgent() != "Mozilla/5.0 (all)" || one.GetIpAddress() != "203.0.113.9" || one.GetUserAgent() != "Mozilla/5.0 (one)" {
		t.Fatalf("the revoke events name %s %q and %s %q", all.GetIpAddress(), all.GetUserAgent(), one.GetIpAddress(), one.GetUserAgent())
	}
	for _, detail := range eventDetails(t, h, "session.revoked") {
		if detail["cause"] != "secret_key" {
			t.Fatalf("a secret key's revoke event has cause %v", detail["cause"])
		}
	}
	revoked, err := backend.sessions.GetSession(h.ctx, emailauthnv1.GetSessionRequest_builder{Name: proto.String(first.GetSession().GetName())}.Build())
	if err != nil || revoked.GetSession().GetRevokeCause() != emailauthnv1.SessionRevokeCause_SESSION_REVOKE_CAUSE_SECRET_KEY {
		t.Fatalf("the session a secret key revoked has cause %v (%v)", revoked.GetSession().GetRevokeCause(), err)
	}
}

func TestWebhookClaimOutlivesTheBatch(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	arrived, release := make(chan struct{}, 2), make(chan struct{})
	var mu sync.Mutex
	calls := 0
	receiver := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		calls++
		first := calls == 1
		mu.Unlock()
		arrived <- struct{}{}
		if first {
			<-release
		}
		rw.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()
	created, err := w.console.webhooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
		Parent: proto.String(w.project),
		WebhookEndpoint: adminv1.WebhookEndpoint_builder{
			Uri: proto.String("https://hooks.example.com/slow"), EventTypes: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_USER_CREATED},
		}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	h.app.Webhooks.Client = &http.Client{Transport: reroute{"hooks.example.com": receiver.URL}}
	second := *h.app.Webhooks
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	if _, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("slow@example.com")}.Build()); err != nil {
		t.Fatal(err)
	}

	slow := make(chan error, 1)
	go func() { _, err := h.app.Webhooks.Drain(h.ctx); slow <- err }()
	<-arrived
	listed, err := w.console.webhooks.ListWebhookDeliveries(h.ctx, adminv1.ListWebhookDeliveriesRequest_builder{Parent: proto.String(created.GetWebhookEndpoint().GetName())}.Build())
	if err != nil || len(listed.GetDeliveries()) != 1 {
		t.Fatalf("%d deliveries (%v)", len(listed.GetDeliveries()), err)
	}
	claimed := listed.GetDeliveries()[0]
	if lease := time.Until(claimed.GetNextAttemptTime().AsTime()); lease < 20*10*time.Second {
		t.Fatalf("a claim holds a batch for %s, less than 20 sends at their 10 s timeout", lease)
	}

	id, err := resource.ParseID(claimed.GetName()[strings.LastIndex(claimed.GetName(), "/")+1:])
	if err != nil {
		t.Fatal(err)
	}
	if err := h.db.RetryWebhookDelivery(h.ctx, id); err != nil {
		t.Fatal(err)
	}
	if sent, err := second.Drain(h.ctx); err != nil || sent != 1 {
		t.Fatalf("the second worker drained %d (%v)", sent, err)
	}
	close(release)
	if err := <-slow; err != nil {
		t.Fatal(err)
	}
	listed, err = w.console.webhooks.ListWebhookDeliveries(h.ctx, adminv1.ListWebhookDeliveriesRequest_builder{Parent: proto.String(created.GetWebhookEndpoint().GetName())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if got := listed.GetDeliveries()[0]; got.GetState() != adminv1.WebhookDeliveryState_WEBHOOK_DELIVERY_STATE_SUCCEEDED || got.GetAttemptCount() != 1 {
		t.Fatalf("the worker that lost its claim recorded its attempt too: %v", got)
	}
}
