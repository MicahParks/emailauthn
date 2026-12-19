package flow

import (
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type InputKind string

const (
	InputIdentify            InputKind = "identify"
	InputSendEmail           InputKind = "send_email"
	InputEmailCode           InputKind = "email_code"
	InputPassword            InputKind = "password"
	InputPasskeyAssertion    InputKind = "passkey_assertion"
	InputStartSocial         InputKind = "start_social"
	InputSocialResult        InputKind = "social_result"
	InputTotpCode            InputKind = "totp_code"
	InputRecoveryCode        InputKind = "recovery_code"
	InputNewPassword         InputKind = "new_password"
	InputBeginTotp           InputKind = "begin_totp_enrollment"
	InputConfirmTotp         InputKind = "confirm_totp_enrollment"
	InputBeginPasskey        InputKind = "begin_passkey_registration"
	InputPasskeyRegistration InputKind = "passkey_registration"
	InputSkip                InputKind = "skip"
	InputRestart             InputKind = "restart"
	InputCancel              InputKind = "cancel"
	InputForgotPassword      InputKind = "forgot_password"
	InputCollect             InputKind = "collect"
)

type SendEmail struct {
	Preset      string
	Returned    bool
	RedirectURI string
	Locale      string
}

type Input struct {
	Kind         InputKind
	Email        string
	SendEmail    SendEmail
	Value        string
	Provider     string
	ReturnURI    string
	DisplayName  string
	CaptchaToken string
	Confirmed    bool
}

func SendEmailFrom(in *emailauthnv1.SendEmailInput) SendEmail {
	return SendEmail{
		Preset:      wire.EnumText(in.GetPreset()),
		Returned:    in.GetDelivery() == emailauthnv1.EmailDelivery_EMAIL_DELIVERY_RETURNED,
		RedirectURI: in.GetRedirectUri(),
		Locale:      in.GetLocale(),
	}
}

type actionRequest interface {
	HasCollect() bool
	GetCollect() *emailauthnv1.CollectInput
	GetInput() *emailauthnv1.FlowInput
}

func ActionFrom(req actionRequest) (Input, error) {
	if req.HasCollect() {
		return Input{Kind: InputCollect, Confirmed: req.GetCollect().GetConfirmed()}, nil
	}
	return InputFrom(req.GetInput())
}

func InputFrom(in *emailauthnv1.FlowInput) (Input, error) {
	switch in.WhichInput() {
	case emailauthnv1.FlowInput_Identify_case:
		return Input{Kind: InputIdentify, Email: in.GetIdentify().GetEmail()}, nil
	case emailauthnv1.FlowInput_SendEmail_case:
		return Input{Kind: InputSendEmail, SendEmail: SendEmailFrom(in.GetSendEmail())}, nil
	case emailauthnv1.FlowInput_EmailCode_case:
		return Input{Kind: InputEmailCode, Value: in.GetEmailCode()}, nil
	case emailauthnv1.FlowInput_Password_case:
		return Input{Kind: InputPassword, Value: in.GetPassword()}, nil
	case emailauthnv1.FlowInput_PasskeyAssertion_case:
		return Input{Kind: InputPasskeyAssertion, Value: in.GetPasskeyAssertion()}, nil
	case emailauthnv1.FlowInput_StartSocial_case:
		return Input{Kind: InputStartSocial, Provider: in.GetStartSocial().GetProvider(), ReturnURI: in.GetStartSocial().GetReturnUri()}, nil
	case emailauthnv1.FlowInput_SocialResult_case:
		return Input{Kind: InputSocialResult, Value: in.GetSocialResult()}, nil
	case emailauthnv1.FlowInput_TotpCode_case:
		return Input{Kind: InputTotpCode, Value: in.GetTotpCode()}, nil
	case emailauthnv1.FlowInput_RecoveryCode_case:
		return Input{Kind: InputRecoveryCode, Value: in.GetRecoveryCode()}, nil
	case emailauthnv1.FlowInput_NewPassword_case:
		return Input{Kind: InputNewPassword, Value: in.GetNewPassword()}, nil
	case emailauthnv1.FlowInput_BeginTotpEnrollment_case:
		return Input{Kind: InputBeginTotp}, nil
	case emailauthnv1.FlowInput_ConfirmTotpEnrollment_case:
		return Input{Kind: InputConfirmTotp, Value: in.GetConfirmTotpEnrollment()}, nil
	case emailauthnv1.FlowInput_BeginPasskeyRegistration_case:
		return Input{Kind: InputBeginPasskey}, nil
	case emailauthnv1.FlowInput_PasskeyRegistration_case:
		r := in.GetPasskeyRegistration()
		return Input{Kind: InputPasskeyRegistration, Value: r.GetCredential(), DisplayName: r.GetDisplayName()}, nil
	case emailauthnv1.FlowInput_Skip_case:
		return Input{Kind: InputSkip}, nil
	case emailauthnv1.FlowInput_Restart_case:
		return Input{Kind: InputRestart}, nil
	case emailauthnv1.FlowInput_Cancel_case:
		return Input{Kind: InputCancel}, nil
	case emailauthnv1.FlowInput_ForgotPassword_case:
		return Input{Kind: InputForgotPassword}, nil
	}
	return Input{}, apierr.InvalidArgument("input is required")
}
