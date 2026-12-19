package policy_test

import (
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/policy"
)

func defaults() sqlc.SignInPolicy {
	return sqlc.SignInPolicy{
		EmailEnabled:            true,
		EmailPreset:             "code_and_link",
		PasswordMinLength:       15,
		PasswordAtSignUp:        "off",
		PasskeyRpID:             "example.com",
		PasskeySatisfiesMfa:     true,
		PasskeyEnrollmentPrompt: true,
		Mfa:                     "off",
		MfaTotp:                 true,
		MfaPasskey:              true,
		SignUpsEnabled:          true,
		AutoLinkSocial:          true,
		ReauthenticationWindow:  10 * time.Minute,
		SecurityNotices:         true,
		OneEmailPerUser:         true,
	}
}

func wantReason(t *testing.T, err error, code connect.Code, reason emailauthnv1.ErrorReason) {
	t.Helper()
	if reason == emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
		if err != nil {
			t.Fatalf("error = %v, want none", err)
		}
		return
	}
	if connect.CodeOf(err) != code || apierr.ReasonOf(err) != reason {
		t.Fatalf("error = %v (%v %v), want %v %v", err, connect.CodeOf(err), apierr.ReasonOf(err), code, reason)
	}
}

func TestValidate(t *testing.T) {
	invalid := emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT
	tests := map[string]struct {
		edit   func(p *sqlc.SignInPolicy)
		code   connect.Code
		reason emailauthnv1.ErrorReason
	}{
		"defaults":                           {edit: func(*sqlc.SignInPolicy) {}},
		"no preset":                          {edit: func(p *sqlc.SignInPolicy) { p.EmailPreset = "" }, code: connect.CodeInvalidArgument, reason: invalid},
		"unknown preset":                     {edit: func(p *sqlc.SignInPolicy) { p.EmailPreset = "carrier_pigeon" }, code: connect.CodeInvalidArgument, reason: invalid},
		"password length 8":                  {edit: func(p *sqlc.SignInPolicy) { p.PasswordMinLength = 8 }},
		"password length 64":                 {edit: func(p *sqlc.SignInPolicy) { p.PasswordMinLength = 64 }},
		"password length 7":                  {edit: func(p *sqlc.SignInPolicy) { p.PasswordMinLength = 7 }, code: connect.CodeInvalidArgument, reason: invalid},
		"password length 65":                 {edit: func(p *sqlc.SignInPolicy) { p.PasswordMinLength = 65 }, code: connect.CodeInvalidArgument, reason: invalid},
		"no password at sign-up":             {edit: func(p *sqlc.SignInPolicy) { p.PasswordAtSignUp = "" }, code: connect.CodeInvalidArgument, reason: invalid},
		"password at sign-up, passwords off": {edit: func(p *sqlc.SignInPolicy) { p.PasswordAtSignUp = "required" }},
		"no MFA mode":                        {edit: func(p *sqlc.SignInPolicy) { p.Mfa = "" }, code: connect.CodeInvalidArgument, reason: invalid},
		"window 1 minute":                    {edit: func(p *sqlc.SignInPolicy) { p.ReauthenticationWindow = time.Minute }},
		"window 24 hours":                    {edit: func(p *sqlc.SignInPolicy) { p.ReauthenticationWindow = 24 * time.Hour }},
		"window under a minute":              {edit: func(p *sqlc.SignInPolicy) { p.ReauthenticationWindow = 59 * time.Second }, code: connect.CodeInvalidArgument, reason: invalid},
		"window over a day":                  {edit: func(p *sqlc.SignInPolicy) { p.ReauthenticationWindow = 24*time.Hour + time.Second }, code: connect.CodeInvalidArgument, reason: invalid},
		"empty RP ID": {
			edit: func(p *sqlc.SignInPolicy) { p.PasskeyRpID = "" }, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_RP_ID_INVALID,
		},
		"RP ID with a scheme": {
			edit: func(p *sqlc.SignInPolicy) { p.PasskeyRpID = "https://example.com" }, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_RP_ID_INVALID,
		},
		"RP ID with a port": {
			edit: func(p *sqlc.SignInPolicy) { p.PasskeyRpID = "example.com:443" }, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_RP_ID_INVALID,
		},
		"MFA required with TOTP":        {edit: func(p *sqlc.SignInPolicy) { p.Mfa = "required"; p.MfaPasskey = false }},
		"MFA optional with passkeys on": {edit: func(p *sqlc.SignInPolicy) { p.Mfa = "optional"; p.MfaTotp = false; p.PasskeyEnabled = true }},
		"MFA with only passkeys, passkeys off": {
			edit:   func(p *sqlc.SignInPolicy) { p.Mfa = "required"; p.MfaTotp = false },
			code:   connect.CodeFailedPrecondition,
			reason: emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED,
		},
		"MFA with no second factor": {
			edit:   func(p *sqlc.SignInPolicy) { p.Mfa = "optional"; p.MfaTotp = false; p.MfaPasskey = false },
			code:   connect.CodeFailedPrecondition,
			reason: emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED,
		},
		"MFA off with no second factor": {edit: func(p *sqlc.SignInPolicy) { p.MfaTotp = false; p.MfaPasskey = false }},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := defaults()
			tc.edit(&p)
			wantReason(t, policy.Validate(p), tc.code, tc.reason)
		})
	}
}

func TestFirstFactorEnabled(t *testing.T) {
	tests := map[string]struct {
		edit   func(p *sqlc.SignInPolicy)
		social int64
		want   bool
	}{
		"email":                       {edit: func(*sqlc.SignInPolicy) {}, want: true},
		"nothing":                     {edit: func(p *sqlc.SignInPolicy) { p.EmailEnabled = false }},
		"password":                    {edit: func(p *sqlc.SignInPolicy) { p.EmailEnabled = false; p.PasswordEnabled = true }, want: true},
		"passkey":                     {edit: func(p *sqlc.SignInPolicy) { p.EmailEnabled = false; p.PasskeyEnabled = true }, want: true},
		"a social provider":           {edit: func(p *sqlc.SignInPolicy) { p.EmailEnabled = false }, social: 1, want: true},
		"sign-ups off still signs in": {edit: func(p *sqlc.SignInPolicy) { p.SignUpsEnabled = false }, want: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := defaults()
			tc.edit(&p)
			if got := policy.FirstFactorEnabled(p, tc.social); got != tc.want {
				t.Fatalf("FirstFactorEnabled = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestChangeFromProto(t *testing.T) {
	full := adminv1.SignInPolicy_builder{
		EmailEnabled:            proto.Bool(false),
		EmailPreset:             emailauthnv1.EmailPreset_EMAIL_PRESET_LINK_ONLY.Enum(),
		PasswordEnabled:         proto.Bool(true),
		PasswordMinLength:       proto.Int32(12),
		PasswordBreachCheck:     proto.Bool(true),
		PasswordAtSignUp:        adminv1.PasswordAtSignUp_PASSWORD_AT_SIGN_UP_OPTIONAL.Enum(),
		PasskeyEnabled:          proto.Bool(true),
		PasskeyRpId:             proto.String(" Auth.Example.COM. "),
		PasskeySatisfiesMfa:     proto.Bool(false),
		PasskeyEnrollmentPrompt: proto.Bool(false),
		Mfa:                     emailauthnv1.MfaMode_MFA_MODE_REQUIRED.Enum(),
		MfaTotp:                 proto.Bool(false),
		MfaPasskey:              proto.Bool(true),
		SignUpsEnabled:          proto.Bool(false),
		AutoLinkSocial:          proto.Bool(false),
		ReauthenticationWindow:  durationpb.New(time.Hour),
		SecurityNotices:         proto.Bool(false),
		NewDeviceNotices:        proto.Bool(true),
		OneEmailPerUser:         proto.Bool(false),
	}.Build()
	t.Run("every path", func(t *testing.T) {
		change, err := policy.ChangeFromProto(full, &fieldmaskpb.FieldMask{Paths: policy.Paths})
		if err != nil {
			t.Fatal(err)
		}
		got := change.Apply(defaults())
		want := sqlc.SignInPolicy{
			EmailPreset:            "link_only",
			PasswordEnabled:        true,
			PasswordMinLength:      12,
			PasswordBreachCheck:    true,
			PasswordAtSignUp:       "optional",
			PasskeyEnabled:         true,
			PasskeyRpID:            "auth.example.com",
			Mfa:                    "required",
			MfaPasskey:             true,
			ReauthenticationWindow: time.Hour,
			NewDeviceNotices:       true,
		}
		if got != want {
			t.Fatalf("applied\n%+v\nwant\n%+v", got, want)
		}
		changed := policy.Changes(defaults(), got, change.Paths)
		if _, kept := changed["mfa_passkey"]; kept || len(changed) != len(policy.Paths)-1 {
			t.Fatalf("changes = %v, want every path but mfa_passkey, which stayed true", changed)
		}
	})
	t.Run("only the masked paths", func(t *testing.T) {
		change, err := policy.ChangeFromProto(full, &fieldmaskpb.FieldMask{Paths: []string{"sign_ups_enabled", "mfa", "sign_ups_enabled"}})
		if err != nil {
			t.Fatal(err)
		}
		got := change.Apply(defaults())
		want := defaults()
		want.SignUpsEnabled = false
		want.Mfa = "required"
		if got != want {
			t.Fatalf("applied\n%+v\nwant\n%+v", got, want)
		}
		changed := policy.Changes(defaults(), got, change.Paths)
		if len(changed) != 2 || changed["sign_ups_enabled"] != false || changed["mfa"] != "required" {
			t.Fatalf("changes = %v", changed)
		}
	})
	t.Run("an unchanged value is no change", func(t *testing.T) {
		in := adminv1.SignInPolicy_builder{EmailEnabled: proto.Bool(true)}.Build()
		change, err := policy.ChangeFromProto(in, &fieldmaskpb.FieldMask{Paths: []string{"email_enabled"}})
		if err != nil {
			t.Fatal(err)
		}
		if changed := policy.Changes(defaults(), change.Apply(defaults()), change.Paths); len(changed) != 0 {
			t.Fatalf("changes = %v", changed)
		}
	})
	refused := map[string]struct {
		in    *adminv1.SignInPolicy
		paths []string
	}{
		"no mask":                  {in: full},
		"an output-only path":      {in: full, paths: []string{"update_time"}},
		"the name":                 {in: full, paths: []string{"name"}},
		"an unknown path":          {in: full, paths: []string{"session_lifetime"}},
		"a window left out":        {in: &adminv1.SignInPolicy{}, paths: []string{"reauthentication_window"}},
		"an out-of-range duration": {in: adminv1.SignInPolicy_builder{ReauthenticationWindow: &durationpb.Duration{Seconds: 1, Nanos: -1}}.Build(), paths: []string{"reauthentication_window"}},
	}
	for name, tc := range refused {
		t.Run(name, func(t *testing.T) {
			var mask *fieldmaskpb.FieldMask
			if tc.paths != nil {
				mask = &fieldmaskpb.FieldMask{Paths: tc.paths}
			}
			_, err := policy.ChangeFromProto(tc.in, mask)
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		})
	}
	t.Run("an unspecified enum fails validation", func(t *testing.T) {
		change, err := policy.ChangeFromProto(&adminv1.SignInPolicy{}, &fieldmaskpb.FieldMask{Paths: []string{"email_preset"}})
		if err != nil {
			t.Fatal(err)
		}
		wantReason(t, policy.Validate(change.Apply(defaults())), connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	})
}

func TestRPIDAllowed(t *testing.T) {
	tests := map[string]struct {
		rpID  string
		hosts []string
		want  bool
	}{
		"the instance host":                 {rpID: "auth.example.com", hosts: []string{"auth.example.com"}, want: true},
		"its registrable domain":            {rpID: "example.com", hosts: []string{"auth.example.com"}, want: true},
		"a middle suffix":                   {rpID: "id.example.com", hosts: []string{"auth.id.example.com"}, want: true},
		"a public suffix":                   {rpID: "com", hosts: []string{"auth.example.com"}},
		"a two-label public suffix":         {rpID: "co.uk", hosts: []string{"auth.example.co.uk"}},
		"a private public suffix":           {rpID: "github.io", hosts: []string{"acme.github.io"}},
		"under a private public suffix":     {rpID: "acme.github.io", hosts: []string{"login.acme.github.io"}, want: true},
		"another domain":                    {rpID: "example.org", hosts: []string{"auth.example.com"}},
		"a subdomain of the host":           {rpID: "x.auth.example.com", hosts: []string{"auth.example.com"}},
		"a suffix without a label boundary": {rpID: "ample.com", hosts: []string{"auth.example.com"}},
		"an allowed origin's domain":        {rpID: "shop.test", hosts: []string{"auth.example.com", "app.shop.test"}, want: true},
		"localhost exactly":                 {rpID: "localhost", hosts: []string{"localhost"}, want: true},
		"an IP exactly":                     {rpID: "127.0.0.1", hosts: []string{"127.0.0.1"}, want: true},
		"part of an IP":                     {rpID: "0.0.1", hosts: []string{"127.0.0.1"}},
		"uppercase is not normalized here":  {rpID: "Example.com", hosts: []string{"auth.example.com"}},
		"empty":                             {rpID: "", hosts: []string{"auth.example.com"}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := policy.RPIDAllowed(tc.rpID, tc.hosts); got != tc.want {
				t.Fatalf("RPIDAllowed(%q, %v) = %v, want %v", tc.rpID, tc.hosts, got, tc.want)
			}
		})
	}
}

func TestSameSite(t *testing.T) {
	tests := map[string]struct {
		host, rpID string
		want       bool
	}{
		"equal":          {host: "example.com", rpID: "example.com", want: true},
		"a subdomain":    {host: "app.example.com", rpID: "example.com", want: true},
		"another site":   {host: "shop.test", rpID: "example.com"},
		"a lookalike":    {host: "badexample.com", rpID: "example.com"},
		"an IP":          {host: "127.0.0.1", rpID: "127.0.0.1", want: true},
		"an IP's suffix": {host: "10.0.0.1", rpID: "0.0.1"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := policy.SameSite(tc.host, tc.rpID); got != tc.want {
				t.Fatalf("SameSite(%q, %q) = %v, want %v", tc.host, tc.rpID, got, tc.want)
			}
		})
	}
}

func TestOriginsAndRelatedOrigins(t *testing.T) {
	s := policy.New(nil, "https://auth.example.com")
	p := defaults()
	project := sqlc.Project{AllowedOrigins: []string{"https://app.example.com", "https://shop.test", "https://auth.example.com"}}
	origins := s.Origins(p, project)
	want := []struct {
		origin   string
		sameSite bool
	}{{"https://auth.example.com", true}, {"https://app.example.com", true}, {"https://shop.test", false}}
	if len(origins) != len(want) {
		t.Fatalf("origins = %v", origins)
	}
	for i, w := range want {
		if origins[i].Origin != w.origin || origins[i].SameSite != w.sameSite {
			t.Fatalf("origin %d = %+v, want %+v", i, origins[i], w)
		}
	}
	if got := s.RelatedOrigins(p, project); got != `{"origins":["https://shop.test"]}` {
		t.Fatalf("related origins = %s", got)
	}
	if got := s.RelatedOrigins(p, sqlc.Project{}); got != `{"origins":[]}` {
		t.Fatalf("related origins with none cross-site = %s", got)
	}
}

func TestPastLabelLimit(t *testing.T) {
	tests := map[string]struct {
		document []string
		past     []string
	}{
		"five labels": {
			document: []string{"https://a.com", "https://b.com", "https://c.com", "https://d.com", "https://e.com"},
		},
		"the sixth label": {
			document: []string{"https://a.com", "https://b.com", "https://c.com", "https://d.com", "https://e.com", "https://f.com", "https://g.com"},
			past:     []string{"https://f.com", "https://g.com"},
		},
		"one label on many suffixes": {
			document: []string{"https://a.com", "https://a.co.uk", "https://shop.a.de", "https://b.com", "https://c.com", "https://d.com", "https://e.com", "https://f.com"},
			past:     []string{"https://f.com"},
		},
		"a seen label after the limit": {
			document: []string{"https://a.com", "https://b.com", "https://c.com", "https://d.com", "https://e.com", "https://f.com", "https://a.org"},
			past:     []string{"https://f.com"},
		},
		"no registrable domain": {
			document: []string{"http://localhost:3000", "http://127.0.0.1:8080", "https://a.com", "https://b.com", "https://c.com", "https://d.com", "https://e.com"},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := policy.PastLabelLimit(tc.document)
			if len(got) != len(tc.past) {
				t.Fatalf("past = %v, want %v", got, tc.past)
			}
			for _, origin := range tc.past {
				if !got[origin] {
					t.Fatalf("past = %v, want %v", got, tc.past)
				}
			}
		})
	}
}
