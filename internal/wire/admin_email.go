package wire

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/dnscheck"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/resource"
)

const hintMinLength = 12

var pemFooter = regexp.MustCompile(`-----END [A-Z ]+-----\s*$`)

func SecretHint(secret string) string {
	runes := []rune(strings.TrimSpace(pemFooter.ReplaceAllString(secret, "")))
	if len(runes) < hintMinLength {
		return ""
	}
	return string(runes[len(runes)-4:])
}

func secretHint(secret string) *string {
	return proto.String(SecretHint(secret))
}

func LogoSHA256(sum []byte) string {
	return hex.EncodeToString(sum)
}

func AdminEmailProvider(row sqlc.EmailProvider, cfg mail.Config, webhookURI string) *adminv1.EmailProvider {
	out := adminv1.EmailProvider_builder{
		Name:        proto.String(resource.Format(resource.EmailProvider, row.ProjectID)),
		Kind:        EnumOf[adminv1.EmailProviderKind](string(cfg.Kind)).Enum(),
		FromAddress: proto.String(cfg.FromAddress),
		FromName:    proto.String(cfg.FromName),
		ReplyTo:     proto.String(cfg.ReplyTo),
		WebhookUri:  proto.String(webhookURI),
		UpdateTime:  timestamppb.New(row.UpdatedAt),
		VerifyTime:  Time(row.VerifiedAt),
		Etag:        proto.String(Etag(row.UpdatedAt)),
	}.Build()
	switch cfg.Kind {
	case mail.Resend:
		out.SetResend(adminv1.ResendConfig_builder{
			ApiKeyHint:        secretHint(cfg.Resend.APIKey),
			WebhookSecretSet:  proto.Bool(cfg.Resend.WebhookSecret != ""),
			WebhookSecretHint: secretHint(cfg.Resend.WebhookSecret),
		}.Build())
	case mail.SES:
		out.SetSes(adminv1.SesConfig_builder{
			Region:              proto.String(cfg.SES.Region),
			AccessKeyId:         proto.String(cfg.SES.AccessKeyID),
			SecretAccessKeyHint: secretHint(cfg.SES.SecretAccessKey),
			ConfigurationSet:    proto.String(cfg.SES.ConfigurationSet),
			SnsTopicArn:         proto.String(cfg.SES.SNSTopicARN),
		}.Build())
	case mail.Mailgun:
		out.SetMailgun(adminv1.MailgunConfig_builder{
			ApiKeyHint:            secretHint(cfg.Mailgun.APIKey),
			Domain:                proto.String(cfg.Mailgun.Domain),
			Region:                EnumOf[adminv1.MailgunRegion](cfg.Mailgun.Region).Enum(),
			WebhookSigningKeySet:  proto.Bool(cfg.Mailgun.WebhookSigningKey != ""),
			WebhookSigningKeyHint: secretHint(cfg.Mailgun.WebhookSigningKey),
		}.Build())
	case mail.SendGrid:
		out.SetSendgrid(adminv1.SendgridConfig_builder{
			ApiKeyHint:           secretHint(cfg.SendGrid.APIKey),
			WebhookPublicKeySet:  proto.Bool(cfg.SendGrid.WebhookPublicKey != ""),
			WebhookPublicKeyHint: secretHint(cfg.SendGrid.WebhookPublicKey),
		}.Build())
	case mail.Postmark:
		out.SetPostmark(adminv1.PostmarkConfig_builder{
			ServerTokenHint:     secretHint(cfg.Postmark.ServerToken),
			MessageStream:       proto.String(cfg.Postmark.MessageStream),
			WebhookUsername:     proto.String(cfg.Postmark.WebhookUsername),
			WebhookPasswordSet:  proto.Bool(cfg.Postmark.WebhookPassword != ""),
			WebhookPasswordHint: secretHint(cfg.Postmark.WebhookPassword),
		}.Build())
	case mail.SMTP:
		out.SetSmtp(adminv1.SmtpConfig_builder{
			Host:        proto.String(cfg.SMTP.Host),
			Port:        proto.Int32(int32(cfg.SMTP.Port)),
			Username:    proto.String(cfg.SMTP.Username),
			PasswordSet: proto.Bool(cfg.SMTP.Password != ""),
			Security:    EnumOf[adminv1.SmtpSecurity](cfg.SMTP.Security).Enum(),
		}.Build())
	}
	return out
}

func AdminDomainCheck(row sqlc.DomainCheck) (*adminv1.DomainCheck, error) {
	var findings []dnscheck.Finding
	if err := json.Unmarshal(row.Findings, &findings); err != nil {
		return nil, fmt.Errorf("decode domain check: %w", err)
	}
	out := make([]*adminv1.DnsFinding, len(findings))
	for i, f := range findings {
		out[i] = adminv1.DnsFinding_builder{
			Kind:           EnumOf[adminv1.DnsRecordKind](string(f.Kind)).Enum(),
			Status:         EnumOf[adminv1.DnsFindingStatus](string(f.Status)).Enum(),
			Host:           proto.String(f.Host),
			Value:          proto.String(f.Value),
			Message:        proto.String(f.Message),
			Recommendation: proto.String(f.Recommendation),
		}.Build()
	}
	return adminv1.DomainCheck_builder{
		Name:          proto.String(resource.Format(resource.DomainCheck, row.ProjectID)),
		Domain:        proto.String(row.Domain),
		CheckTime:     timestamppb.New(row.CheckedAt),
		Findings:      out,
		DkimSelectors: row.DkimSelectors,
		ProviderKind:  EnumOf[adminv1.EmailProviderKind](row.ProviderKind).Enum(),
	}.Build(), nil
}

func AdminEmailMessage(m sqlc.EmailMessage) *adminv1.EmailMessage {
	deref := func(s *string) *string {
		if s == nil {
			return proto.String("")
		}
		return s
	}
	return adminv1.EmailMessage_builder{
		Name:              proto.String(resource.Format(resource.EmailMessage, m.ProjectID, m.ID)),
		To:                proto.String(m.ToAddress),
		Subject:           proto.String(m.Subject),
		Purpose:           EnumOf[adminv1.EmailPurpose](m.Purpose).Enum(),
		Preset:            EnumOf[emailauthnv1.EmailPreset](m.Preset).Enum(),
		Locale:            proto.String(m.Locale),
		Status:            EnumOf[adminv1.EmailStatus](m.Status).Enum(),
		Provider:          EnumOf[adminv1.EmailProviderKind](m.ProviderKind).Enum(),
		ProviderMessageId: proto.String(m.ProviderMessageID),
		StatusDetail:      proto.String(m.StatusDetail),
		CreateTime:        timestamppb.New(m.CreatedAt),
		UpdateTime:        timestamppb.New(m.UpdatedAt),
		Html:              deref(m.Html),
		Text:              deref(m.TextBody),
		Code:              deref(m.Code),
		Link:              deref(m.Link),
	}.Build()
}

func AdminSuppression(s sqlc.Suppression) *adminv1.Suppression {
	return adminv1.Suppression_builder{
		Name:       proto.String(resource.Format(resource.Suppression, s.ProjectID, s.ID)),
		Email:      proto.String(s.Email),
		Reason:     EnumOf[adminv1.SuppressionReason](s.Reason).Enum(),
		CreateTime: timestamppb.New(s.CreatedAt),
	}.Build()
}

func AdminAbuseRules(r sqlc.AbuseRule, captchaSecret string) *adminv1.AbuseRules {
	return adminv1.AbuseRules_builder{
		Name:                      proto.String(resource.Format(resource.AbuseRules, r.ProjectID)),
		ChallengesPerEmailPerHour: proto.Int32(r.ChallengesPerEmailPerHour),
		ChallengesPerIpPerHour:    proto.Int32(r.ChallengesPerIpPerHour),
		AllowedEmailDomains:       r.AllowedEmailDomains,
		BlockedEmailDomains:       r.BlockedEmailDomains,
		BlockDisposableEmails:     proto.Bool(r.BlockDisposableEmails),
		CaptchaProvider:           EnumOf[emailauthnv1.CaptchaProvider](r.CaptchaProvider).Enum(),
		CaptchaSecretSet:          proto.Bool(len(r.CaptchaSecretEncrypted) > 0),
		UpdateTime:                timestamppb.New(r.UpdatedAt),
		CaptchaSiteKey:            proto.String(r.CaptchaSiteKey),
		FailedSignInsPerIpPerHour: proto.Int32(r.FailedSignInsPerIpPerHour),
		CaptchaSecretHint:         secretHint(captchaSecret),
		Etag:                      proto.String(Etag(r.UpdatedAt)),
	}.Build()
}

type BrandingLogos struct {
	IconURI string
	SHA256  map[string][]byte
}

func AdminBranding(row sqlc.Branding, rendered emailtmpl.Branding, logos BrandingLogos) *adminv1.Branding {
	return adminv1.Branding_builder{
		Name:           proto.String(resource.Format(resource.Branding, row.ProjectID)),
		ProductName:    proto.String(row.ProductName),
		BrandColor:     proto.String(row.BrandColor),
		LogoLinkUri:    proto.String(row.LogoLinkUri),
		LogoUri:        proto.String(rendered.Logo.URL),
		LogoDarkUri:    proto.String(rendered.LogoDarkURL),
		IconUri:        proto.String(logos.IconURI),
		FooterText:     proto.String(row.FooterText),
		TermsUri:       proto.String(row.TermsUri),
		PrivacyUri:     proto.String(row.PrivacyUri),
		SupportUri:     proto.String(row.SupportUri),
		UpdateTime:     timestamppb.New(row.UpdatedAt),
		LogoSha256:     proto.String(LogoSHA256(logos.SHA256["light"])),
		LogoDarkSha256: proto.String(LogoSHA256(logos.SHA256["dark"])),
		IconSha256:     proto.String(LogoSHA256(logos.SHA256["icon"])),
		Etag:           proto.String(Etag(row.UpdatedAt)),
	}.Build()
}

func AdminTemplateCopy(name, locale, purpose string, c emailtmpl.Copy, customized bool) *adminv1.TemplateCopy {
	return adminv1.TemplateCopy_builder{
		Name:         proto.String(name),
		Locale:       proto.String(locale),
		Purpose:      EnumOf[adminv1.EmailPurpose](purpose).Enum(),
		Subject:      proto.String(c.Subject),
		Preheader:    proto.String(c.Preheader),
		Heading:      proto.String(c.Heading),
		Body:         proto.String(c.Body),
		LinkBody:     proto.String(c.LinkBody),
		CodeCaption:  proto.String(c.CodeCaption),
		ButtonLabel:  proto.String(c.ButtonLabel),
		LinkCaption:  proto.String(c.LinkCaption),
		LinkFallback: proto.String(c.LinkFallback),
		ExpiryNote:   proto.String(c.ExpiryNote),
		SafetyNote:   proto.String(c.SafetyNote),
		Customized:   proto.Bool(customized),
	}.Build()
}

func AdminLogoRequirements() *adminv1.LogoRequirements {
	return adminv1.LogoRequirements_builder{
		DisplayMaxWidth:   proto.Int32(emailtmpl.LogoMaxWidth),
		DisplayMaxHeight:  proto.Int32(emailtmpl.LogoMaxHeight),
		RecommendedWidth:  proto.Int32(emailtmpl.LogoRecommendedWidth),
		RecommendedHeight: proto.Int32(emailtmpl.LogoRecommendedHeight),
		MaxBytes:          proto.Int64(emailtmpl.LogoMaxBytes),
		ContentTypes:      emailtmpl.LogoContentTypes,
	}.Build()
}
