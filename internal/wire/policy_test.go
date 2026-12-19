package wire

import (
	"slices"
	"testing"
	"time"
	"uuid"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
)

const (
	emailCode    = emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_CODE
	emailLink    = emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_LINK
	password     = emailauthnv1.AuthFactor_AUTH_FACTOR_PASSWORD
	passkey      = emailauthnv1.AuthFactor_AUTH_FACTOR_PASSKEY
	social       = emailauthnv1.AuthFactor_AUTH_FACTOR_SOCIAL
	totp         = emailauthnv1.AuthFactor_AUTH_FACTOR_TOTP
	recoveryCode = emailauthnv1.AuthFactor_AUTH_FACTOR_RECOVERY_CODE
)

func TestFirstFactors(t *testing.T) {
	tests := map[string]struct {
		policy sqlc.SignInPolicy
		social bool
		want   []emailauthnv1.AuthFactor
	}{
		"code and link": {policy: sqlc.SignInPolicy{EmailEnabled: true, EmailPreset: "code_and_link"}, want: []emailauthnv1.AuthFactor{emailCode, emailLink}},
		"code only":     {policy: sqlc.SignInPolicy{EmailEnabled: true, EmailPreset: "code_only"}, want: []emailauthnv1.AuthFactor{emailCode}},
		"link only":     {policy: sqlc.SignInPolicy{EmailEnabled: true, EmailPreset: "link_only"}, want: []emailauthnv1.AuthFactor{emailLink}},
		"email off":     {policy: sqlc.SignInPolicy{EmailPreset: "code_only", PasswordEnabled: true}, want: []emailauthnv1.AuthFactor{password}},
		"nothing":       {policy: sqlc.SignInPolicy{EmailPreset: "code_only"}},
		"every method": {
			policy: sqlc.SignInPolicy{EmailEnabled: true, EmailPreset: "code_only", PasswordEnabled: true, PasskeyEnabled: true},
			social: true,
			want:   []emailauthnv1.AuthFactor{emailCode, password, passkey, social},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := FirstFactors(tc.policy, tc.social); !slices.Equal(got, tc.want) {
				t.Fatalf("FirstFactors = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSecondFactors(t *testing.T) {
	tests := map[string]struct {
		policy sqlc.SignInPolicy
		want   []emailauthnv1.AuthFactor
	}{
		"MFA off":                 {policy: sqlc.SignInPolicy{Mfa: "off", MfaTotp: true, MfaPasskey: true, PasskeyEnabled: true}},
		"TOTP":                    {policy: sqlc.SignInPolicy{Mfa: "optional", MfaTotp: true}, want: []emailauthnv1.AuthFactor{totp, recoveryCode}},
		"passkeys":                {policy: sqlc.SignInPolicy{Mfa: "required", MfaPasskey: true, PasskeyEnabled: true}, want: []emailauthnv1.AuthFactor{passkey, recoveryCode}},
		"both":                    {policy: sqlc.SignInPolicy{Mfa: "required", MfaTotp: true, MfaPasskey: true, PasskeyEnabled: true}, want: []emailauthnv1.AuthFactor{totp, passkey, recoveryCode}},
		"passkeys count, but off": {policy: sqlc.SignInPolicy{Mfa: "required", MfaPasskey: true}},
		"TOTP, passkeys off":      {policy: sqlc.SignInPolicy{Mfa: "optional", MfaTotp: true, MfaPasskey: true}, want: []emailauthnv1.AuthFactor{totp, recoveryCode}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := SecondFactors(tc.policy); !slices.Equal(got, tc.want) {
				t.Fatalf("SecondFactors = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSignInPolicy(t *testing.T) {
	project := uuid.NewV7()
	got := SignInPolicy(sqlc.SignInPolicy{
		ProjectID:              project,
		EmailEnabled:           true,
		EmailPreset:            "link_only",
		PasswordAtSignUp:       "required",
		PasskeyRpID:            "example.com",
		Mfa:                    "optional",
		ReauthenticationWindow: 10 * time.Minute,
	}, []PasskeyOrigin{{Origin: "https://auth.example.com", SameSite: true}, {Origin: "https://shop.test"}})
	switch {
	case got.GetName() != "projects/"+project.String()+"/signInPolicy":
		t.Fatalf("name = %q", got.GetName())
	case got.GetEmailPreset() != emailauthnv1.EmailPreset_EMAIL_PRESET_LINK_ONLY:
		t.Fatalf("preset = %v", got.GetEmailPreset())
	case got.GetPasswordAtSignUp() != adminv1.PasswordAtSignUp_PASSWORD_AT_SIGN_UP_REQUIRED:
		t.Fatalf("password at sign-up = %v", got.GetPasswordAtSignUp())
	case got.GetMfa() != emailauthnv1.MfaMode_MFA_MODE_OPTIONAL:
		t.Fatalf("mfa = %v", got.GetMfa())
	case got.GetReauthenticationWindow().AsDuration() != 10*time.Minute:
		t.Fatalf("window = %v", got.GetReauthenticationWindow())
	case len(got.GetPasskeyOrigins()) != 2 || !got.GetPasskeyOrigins()[0].GetSameSite() || got.GetPasskeyOrigins()[1].GetSameSite():
		t.Fatalf("passkey origins = %v", got.GetPasskeyOrigins())
	}
}

func TestGroup(t *testing.T) {
	project, id, other := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	got := Group(sqlc.UserGroup{ID: id, ProjectID: project, DisplayName: "Staff", AutoJoin: "domains", AutoJoinDomains: []string{"example.com"}}, 3)
	if got.GetName() != "projects/"+project.String()+"/groups/"+id.String() || got.GetAutoJoin() != emailauthnv1.GroupAutoJoin_GROUP_AUTO_JOIN_DOMAINS ||
		got.GetMemberCount() != 3 || !slices.Equal(got.GetAutoJoinDomains(), []string{"example.com"}) {
		t.Fatalf("group = %v", got)
	}
	names := GroupNames(project, []uuid.UUID{id, other})
	if len(names) != 2 || names[1] != "projects/"+project.String()+"/groups/"+other.String() {
		t.Fatalf("names = %v", names)
	}
}
