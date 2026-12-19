package wire

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

type PasskeyOrigin struct {
	Origin         string
	SameSite       bool
	PastLabelLimit bool
}

func SignInPolicy(p sqlc.SignInPolicy, origins []PasskeyOrigin) *adminv1.SignInPolicy {
	wired := make([]*adminv1.PasskeyOrigin, len(origins))
	for i, o := range origins {
		wired[i] = adminv1.PasskeyOrigin_builder{Origin: proto.String(o.Origin), SameSite: proto.Bool(o.SameSite), PastLabelLimit: proto.Bool(o.PastLabelLimit)}.Build()
	}
	return adminv1.SignInPolicy_builder{
		Name:                    proto.String(resource.Format(resource.SignInPolicy, p.ProjectID)),
		EmailEnabled:            proto.Bool(p.EmailEnabled),
		EmailPreset:             EnumOf[emailauthnv1.EmailPreset](p.EmailPreset).Enum(),
		PasswordEnabled:         proto.Bool(p.PasswordEnabled),
		PasswordMinLength:       proto.Int32(p.PasswordMinLength),
		PasswordBreachCheck:     proto.Bool(p.PasswordBreachCheck),
		PasswordAtSignUp:        EnumOf[adminv1.PasswordAtSignUp](p.PasswordAtSignUp).Enum(),
		PasskeyEnabled:          proto.Bool(p.PasskeyEnabled),
		PasskeyRpId:             proto.String(p.PasskeyRpID),
		PasskeySatisfiesMfa:     proto.Bool(p.PasskeySatisfiesMfa),
		PasskeyEnrollmentPrompt: proto.Bool(p.PasskeyEnrollmentPrompt),
		Mfa:                     EnumOf[emailauthnv1.MfaMode](p.Mfa).Enum(),
		MfaTotp:                 proto.Bool(p.MfaTotp),
		MfaPasskey:              proto.Bool(p.MfaPasskey),
		SignUpsEnabled:          proto.Bool(p.SignUpsEnabled),
		AutoLinkSocial:          proto.Bool(p.AutoLinkSocial),
		ReauthenticationWindow:  durationpb.New(p.ReauthenticationWindow),
		SecurityNotices:         proto.Bool(p.SecurityNotices),
		NewDeviceNotices:        proto.Bool(p.NewDeviceNotices),
		OneEmailPerUser:         proto.Bool(p.OneEmailPerUser),
		UpdateTime:              timestamppb.New(p.UpdatedAt),
		PasskeyOrigins:          wired,
		Etag:                    proto.String(Etag(p.UpdatedAt)),
	}.Build()
}

func FirstFactors(p sqlc.SignInPolicy, social bool) []emailauthnv1.AuthFactor {
	var first []emailauthnv1.AuthFactor
	if p.EmailEnabled {
		switch p.EmailPreset {
		case "code_only":
			first = append(first, emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_CODE)
		case "link_only":
			first = append(first, emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_LINK)
		default:
			first = append(first, emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_CODE, emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_LINK)
		}
	}
	if p.PasswordEnabled {
		first = append(first, emailauthnv1.AuthFactor_AUTH_FACTOR_PASSWORD)
	}
	if p.PasskeyEnabled {
		first = append(first, emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY)
	}
	if social {
		first = append(first, emailauthnv1.AuthFactor_AUTH_FACTOR_SOCIAL)
	}
	return first
}

func SecondFactors(p sqlc.SignInPolicy) []emailauthnv1.AuthFactor {
	if p.Mfa == "off" {
		return nil
	}
	var second []emailauthnv1.AuthFactor
	if p.MfaTotp {
		second = append(second, emailauthnv1.AuthFactor_AUTH_FACTOR_TOTP)
	}
	if p.MfaPasskey && p.PasskeyEnabled {
		second = append(second, emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY)
	}
	if len(second) > 0 {
		second = append(second, emailauthnv1.AuthFactor_AUTH_FACTOR_RECOVERY_CODE)
	}
	return second
}
