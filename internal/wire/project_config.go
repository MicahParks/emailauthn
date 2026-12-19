package wire

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

const PasswordMaxLength = 128

type ProjectConfigView struct {
	Project        sqlc.Project
	Policy         sqlc.SignInPolicy
	Rules          sqlc.AbuseRule
	Branding       sqlc.Branding
	BrandTextColor string
	LogoURI        string
	LogoDarkURI    string
	IconURI        string
	Locales        []string
	Social         []sqlc.SocialProvider
}

func ProjectConfig(v ProjectConfigView) *emailauthnv1.ProjectConfig {
	p := v.Policy
	captcha := emailauthnv1.CaptchaConfig_builder{
		Provider: EnumOf[emailauthnv1.CaptchaProvider](v.Rules.CaptchaProvider).Enum(),
	}.Build()
	if v.Rules.CaptchaProvider != "none" {
		captcha.SetSiteKey(v.Rules.CaptchaSiteKey)
	}
	return emailauthnv1.ProjectConfig_builder{
		Name:            proto.String(resource.Format(resource.ProjectConfig, v.Project.ID)),
		ProductName:     proto.String(v.Branding.ProductName),
		BrandColor:      proto.String(v.Branding.BrandColor),
		BrandTextColor:  proto.String(v.BrandTextColor),
		LogoUri:         proto.String(v.LogoURI),
		LogoDarkUri:     proto.String(v.LogoDarkURI),
		IconUri:         proto.String(v.IconURI),
		FirstFactors:    FirstFactors(p, len(v.Social) > 0),
		SocialProviders: SocialProviderSummaries(v.Social),
		EmailPreset:     EnumOf[emailauthnv1.EmailPreset](p.EmailPreset).Enum(),
		Password: emailauthnv1.PasswordRules_builder{
			MinLength: proto.Int32(p.PasswordMinLength),
			MaxLength: proto.Int32(PasswordMaxLength),
		}.Build(),
		Passkeys: emailauthnv1.PasskeyConfig_builder{
			Enabled: proto.Bool(p.PasskeyEnabled),
			RpId:    proto.String(p.PasskeyRpID),
		}.Build(),
		Mfa:            EnumOf[emailauthnv1.MfaMode](p.Mfa).Enum(),
		SecondFactors:  SecondFactors(p),
		SignUpsEnabled: proto.Bool(p.SignUpsEnabled),
		Captcha:        captcha,
		Links: emailauthnv1.ProjectLinks_builder{
			TermsUri:   proto.String(v.Branding.TermsUri),
			PrivacyUri: proto.String(v.Branding.PrivacyUri),
			SupportUri: proto.String(v.Branding.SupportUri),
		}.Build(),
		Locales:                v.Locales,
		ReauthenticationWindow: durationpb.New(p.ReauthenticationWindow),
		OneEmailPerUser:        proto.Bool(p.OneEmailPerUser),
	}.Build()
}

func SocialProviderSummaries(rows []sqlc.SocialProvider) []*emailauthnv1.SocialProviderSummary {
	out := make([]*emailauthnv1.SocialProviderSummary, len(rows))
	for i, row := range rows {
		out[i] = emailauthnv1.SocialProviderSummary_builder{
			Id:          proto.String(row.Slug),
			Kind:        EnumOf[emailauthnv1.SocialProviderKind](row.Kind).Enum(),
			DisplayName: proto.String(row.DisplayName),
		}.Build()
	}
	return out
}
