package policy

import (
	"net"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"golang.org/x/net/publicsuffix"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	PasswordMinLengthLow      = 8
	PasswordMinLengthHigh     = 64
	MinReauthenticationWindow = time.Minute
	MaxReauthenticationWindow = 24 * time.Hour
	maxRPIDLength             = 253
)

var Paths = []string{
	"email_enabled", "email_preset", "password_enabled", "password_min_length", "password_breach_check",
	"password_at_sign_up", "passkey_enabled", "passkey_rp_id", "passkey_satisfies_mfa", "passkey_enrollment_prompt",
	"mfa", "mfa_totp", "mfa_passkey", "sign_ups_enabled", "auto_link_social", "reauthentication_window",
	"security_notices", "new_device_notices", "one_email_per_user",
}

var (
	presets = []string{"code_and_link", "code_only", "link_only"}
	modes   = []string{"off", "optional", "required"}
)

type Change struct {
	Paths  []string
	Values sqlc.SignInPolicy
	Check  func(updated time.Time) error
}

func ChangeFromProto(in *adminv1.SignInPolicy, mask *fieldmaskpb.FieldMask) (Change, error) {
	if len(mask.GetPaths()) == 0 {
		return Change{}, apierr.InvalidArgument("update_mask is required")
	}
	c := Change{}
	v := &c.Values
	for _, path := range mask.GetPaths() {
		switch path {
		case "email_enabled":
			v.EmailEnabled = in.GetEmailEnabled()
		case "email_preset":
			v.EmailPreset = wire.EnumText(in.GetEmailPreset())
		case "password_enabled":
			v.PasswordEnabled = in.GetPasswordEnabled()
		case "password_min_length":
			v.PasswordMinLength = in.GetPasswordMinLength()
		case "password_breach_check":
			v.PasswordBreachCheck = in.GetPasswordBreachCheck()
		case "password_at_sign_up":
			v.PasswordAtSignUp = wire.EnumText(in.GetPasswordAtSignUp())
		case "passkey_enabled":
			v.PasskeyEnabled = in.GetPasskeyEnabled()
		case "passkey_rp_id":
			v.PasskeyRpID = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(in.GetPasskeyRpId())), ".")
		case "passkey_satisfies_mfa":
			v.PasskeySatisfiesMfa = in.GetPasskeySatisfiesMfa()
		case "passkey_enrollment_prompt":
			v.PasskeyEnrollmentPrompt = in.GetPasskeyEnrollmentPrompt()
		case "mfa":
			v.Mfa = wire.EnumText(in.GetMfa())
		case "mfa_totp":
			v.MfaTotp = in.GetMfaTotp()
		case "mfa_passkey":
			v.MfaPasskey = in.GetMfaPasskey()
		case "sign_ups_enabled":
			v.SignUpsEnabled = in.GetSignUpsEnabled()
		case "auto_link_social":
			v.AutoLinkSocial = in.GetAutoLinkSocial()
		case "reauthentication_window":
			if !in.HasReauthenticationWindow() || in.GetReauthenticationWindow().CheckValid() != nil {
				return Change{}, apierr.InvalidArgument("reauthentication_window is required")
			}
			v.ReauthenticationWindow = in.GetReauthenticationWindow().AsDuration()
		case "security_notices":
			v.SecurityNotices = in.GetSecurityNotices()
		case "new_device_notices":
			v.NewDeviceNotices = in.GetNewDeviceNotices()
		case "one_email_per_user":
			v.OneEmailPerUser = in.GetOneEmailPerUser()
		default:
			return Change{}, apierr.InvalidArgument("update_mask path %q cannot be written", path)
		}
		if !slices.Contains(c.Paths, path) {
			c.Paths = append(c.Paths, path)
		}
	}
	return c, nil
}

func (c Change) Apply(p sqlc.SignInPolicy) sqlc.SignInPolicy {
	v := c.Values
	for _, path := range c.Paths {
		switch path {
		case "email_enabled":
			p.EmailEnabled = v.EmailEnabled
		case "email_preset":
			p.EmailPreset = v.EmailPreset
		case "password_enabled":
			p.PasswordEnabled = v.PasswordEnabled
		case "password_min_length":
			p.PasswordMinLength = v.PasswordMinLength
		case "password_breach_check":
			p.PasswordBreachCheck = v.PasswordBreachCheck
		case "password_at_sign_up":
			p.PasswordAtSignUp = v.PasswordAtSignUp
		case "passkey_enabled":
			p.PasskeyEnabled = v.PasskeyEnabled
		case "passkey_rp_id":
			p.PasskeyRpID = v.PasskeyRpID
		case "passkey_satisfies_mfa":
			p.PasskeySatisfiesMfa = v.PasskeySatisfiesMfa
		case "passkey_enrollment_prompt":
			p.PasskeyEnrollmentPrompt = v.PasskeyEnrollmentPrompt
		case "mfa":
			p.Mfa = v.Mfa
		case "mfa_totp":
			p.MfaTotp = v.MfaTotp
		case "mfa_passkey":
			p.MfaPasskey = v.MfaPasskey
		case "sign_ups_enabled":
			p.SignUpsEnabled = v.SignUpsEnabled
		case "auto_link_social":
			p.AutoLinkSocial = v.AutoLinkSocial
		case "reauthentication_window":
			p.ReauthenticationWindow = v.ReauthenticationWindow
		case "security_notices":
			p.SecurityNotices = v.SecurityNotices
		case "new_device_notices":
			p.NewDeviceNotices = v.NewDeviceNotices
		case "one_email_per_user":
			p.OneEmailPerUser = v.OneEmailPerUser
		}
	}
	return p
}

func value(p sqlc.SignInPolicy, path string) any {
	switch path {
	case "email_enabled":
		return p.EmailEnabled
	case "email_preset":
		return p.EmailPreset
	case "password_enabled":
		return p.PasswordEnabled
	case "password_min_length":
		return p.PasswordMinLength
	case "password_breach_check":
		return p.PasswordBreachCheck
	case "password_at_sign_up":
		return p.PasswordAtSignUp
	case "passkey_enabled":
		return p.PasskeyEnabled
	case "passkey_rp_id":
		return p.PasskeyRpID
	case "passkey_satisfies_mfa":
		return p.PasskeySatisfiesMfa
	case "passkey_enrollment_prompt":
		return p.PasskeyEnrollmentPrompt
	case "mfa":
		return p.Mfa
	case "mfa_totp":
		return p.MfaTotp
	case "mfa_passkey":
		return p.MfaPasskey
	case "sign_ups_enabled":
		return p.SignUpsEnabled
	case "auto_link_social":
		return p.AutoLinkSocial
	case "reauthentication_window":
		return p.ReauthenticationWindow.String()
	case "security_notices":
		return p.SecurityNotices
	case "new_device_notices":
		return p.NewDeviceNotices
	case "one_email_per_user":
		return p.OneEmailPerUser
	default:
		return nil
	}
}

func Changes(before, after sqlc.SignInPolicy, paths []string) map[string]any {
	changed := map[string]any{}
	for _, path := range paths {
		if v := value(after, path); v != value(before, path) {
			changed[path] = v
		}
	}
	return changed
}

func factorNotEnabled(format string, args ...any) error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED, format, args...)
}

func rpIDInvalid(format string, args ...any) error {
	return apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_RP_ID_INVALID, format, args...)
}

func Validate(p sqlc.SignInPolicy) error {
	switch {
	case !slices.Contains(presets, p.EmailPreset):
		return apierr.InvalidArgument("email_preset is required")
	case p.PasswordMinLength < PasswordMinLengthLow || p.PasswordMinLength > PasswordMinLengthHigh:
		return apierr.InvalidArgument("password_min_length is %d to %d", PasswordMinLengthLow, PasswordMinLengthHigh)
	case !slices.Contains(modes, p.PasswordAtSignUp):
		return apierr.InvalidArgument("password_at_sign_up is required")
	case !slices.Contains(modes, p.Mfa):
		return apierr.InvalidArgument("mfa is required")
	case p.ReauthenticationWindow < MinReauthenticationWindow || p.ReauthenticationWindow > MaxReauthenticationWindow:
		return apierr.InvalidArgument("reauthentication_window is 1 minute to 24 hours")
	case !validHostname(p.PasskeyRpID):
		return rpIDInvalid("passkey_rp_id %q is not a host name", p.PasskeyRpID)
	case p.Mfa != "off" && len(wire.SecondFactors(p)) == 0:
		return factorNotEnabled("MFA needs a second factor that can be used: mfa_totp, or mfa_passkey with passkeys enabled")
	}
	return nil
}

func FirstFactorEnabled(p sqlc.SignInPolicy, socialProviders int64) bool {
	return len(wire.FirstFactors(p, socialProviders > 0)) > 0
}

func validHostname(host string) bool {
	if host == "" || len(host) > maxRPIDLength {
		return false
	}
	if net.ParseIP(host) != nil {
		return true
	}
	for label := range strings.SplitSeq(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}

func RPIDAllowed(rpID string, hosts []string) bool {
	if !validHostname(rpID) {
		return false
	}
	for _, host := range hosts {
		if rpID == host {
			return true
		}
		if net.ParseIP(host) != nil || net.ParseIP(rpID) != nil || !strings.HasSuffix(host, "."+rpID) {
			continue
		}
		if _, err := publicsuffix.EffectiveTLDPlusOne(rpID); err == nil {
			return true
		}
	}
	return false
}

func SameSite(host, rpID string) bool {
	return host == rpID || (net.ParseIP(host) == nil && strings.HasSuffix(host, "."+rpID))
}

const relatedOriginLabels = 5

func registrableLabel(origin string) string {
	site, err := publicsuffix.EffectiveTLDPlusOne(originHost(origin))
	if err != nil {
		return ""
	}
	suffix, _ := publicsuffix.PublicSuffix(site)
	return strings.TrimSuffix(site, "."+suffix)
}

func PastLabelLimit(document []string) map[string]bool {
	past := map[string]bool{}
	var labels []string
	for _, origin := range document {
		label := registrableLabel(origin)
		if label == "" || slices.Contains(labels, label) {
			continue
		}
		if len(labels) == relatedOriginLabels {
			past[origin] = true
			continue
		}
		labels = append(labels, label)
	}
	return past
}
