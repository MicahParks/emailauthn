package flow

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/secret"
)

func testEngine(t *testing.T, keyID string) *Engine {
	t.Helper()
	keys, err := secret.NewKeyring([]secret.Key{{ID: keyID, Bytes: secret.Hash("flow test " + keyID)}})
	if err != nil {
		t.Fatal(err)
	}
	return &Engine{keys: keys, factors: factors()}
}

func wantReason(t *testing.T, err error, code connect.Code, reason emailauthnv1.ErrorReason) {
	t.Helper()
	if err == nil {
		t.Fatalf("succeeded; want %v %v", code, reason)
	}
	if connect.CodeOf(err) != code || apierr.ReasonOf(err) != reason {
		t.Fatalf("error = %v %v (%v), want %v %v", connect.CodeOf(err), apierr.ReasonOf(err), err, code, reason)
	}
}

func TestBinding(t *testing.T) {
	e := testEngine(t, "one")
	flowID, otherID := uuid.NewV7(), uuid.NewV7()
	token := e.Token(flowID)
	cookie := NewCookieValue()
	api := sqlc.Flow{ID: flowID, Surface: string(SurfaceAPI)}
	hosted := sqlc.Flow{ID: flowID, Surface: string(SurfaceHosted), BrowserHash: CookieHash(cookie)}
	publishable := identity.Caller{}
	trusted := identity.Caller{Trusted: true}

	tests := map[string]struct {
		flow    sqlc.Flow
		caller  identity.Caller
		binding Binding
		want    bool
	}{
		"own token":                    {flow: api, caller: publishable, binding: Binding{Token: token}, want: true},
		"no token":                     {flow: api, caller: publishable},
		"another flow's token":         {flow: api, caller: publishable, binding: Binding{Token: e.Token(otherID)}},
		"another keyring's token":      {flow: api, caller: publishable, binding: Binding{Token: testEngine(t, "two").Token(flowID)}},
		"tampered token":               {flow: api, caller: publishable, binding: Binding{Token: tamper(token)}},
		"no prefix":                    {flow: api, caller: publishable, binding: Binding{Token: token[len(tokenPrefix):]}},
		"secret key without token":     {flow: api, caller: trusted, want: true},
		"secret key with a wrong one":  {flow: api, caller: trusted, binding: Binding{Token: e.Token(otherID)}},
		"own cookie":                   {flow: hosted, caller: publishable, binding: Binding{CookieHash: CookieHash(cookie)}, want: true},
		"another cookie":               {flow: hosted, caller: publishable, binding: Binding{CookieHash: CookieHash(NewCookieValue())}},
		"no cookie":                    {flow: hosted, caller: publishable},
		"secret key needs the cookie":  {flow: hosted, caller: trusted},
		"a token does not bind hosted": {flow: hosted, caller: publishable, binding: Binding{Token: token}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := e.bound(tc.flow, tc.caller, tc.binding); got != tc.want {
				t.Fatalf("bound = %v, want %v", got, tc.want)
			}
		})
	}
}

func tamper(token string) string {
	i := len(token) - 10
	c := byte('A')
	if token[i] == c {
		c = 'B'
	}
	return token[:i] + string(c) + token[i+1:]
}

func TestCookie(t *testing.T) {
	tests := map[string]struct {
		secure   bool
		name     string
		path     string
		fallback string
	}{
		"https": {secure: true, name: CookieName, path: "/", fallback: DevCookieName},
		"http":  {name: DevCookieName, path: "/api", fallback: CookieName},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			value := NewCookieValue()
			c := Cookie(tc.secure, value)
			if c.Name != tc.name || c.Path != tc.path || c.Secure != tc.secure || !c.HttpOnly || c.MaxAge != 0 || !c.Expires.IsZero() {
				t.Fatalf("unexpected cookie %+v", c)
			}
			r := httptest.NewRequest("GET", "/", nil)
			r.AddCookie(c)
			if got := CookieValue(r, tc.secure); got != value {
				t.Fatalf("read %q, want %q", got, value)
			}
			other := httptest.NewRequest("GET", "/", nil)
			other.AddCookie(&http.Cookie{Name: tc.fallback, Value: value})
			if got := CookieValue(other, tc.secure); got != "" {
				t.Fatalf("read %q from the other surface's cookie name", got)
			}
		})
	}
}

func TestCheckCreate(t *testing.T) {
	e := testEngine(t, "one")
	userID, sessionID := uuid.NewV7(), uuid.NewV7()
	publishable := identity.Caller{}
	trusted := identity.Caller{Trusted: true}
	user := identity.Caller{User: &sqlc.EndUser{ID: userID}, Session: &sqlc.Session{ID: sessionID}}

	tests := map[string]struct {
		caller identity.Caller
		params CreateParams
		code   connect.Code
		reason emailauthnv1.ErrorReason
	}{
		"sign-in":                       {caller: publishable, params: CreateParams{Intent: IntentSignIn}},
		"no intent":                     {caller: trusted, params: CreateParams{}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"user caller signs in":          {caller: user, params: CreateParams{Intent: IntentSignIn}, code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED},
		"user caller resets":            {caller: user, params: CreateParams{Intent: IntentResetPassword, Email: "a@example.com"}, code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED},
		"publishable resets":            {caller: publishable, params: CreateParams{Intent: IntentResetPassword, Email: "a@example.com"}},
		"user caller reauthenticates":   {caller: user, params: CreateParams{Intent: IntentReauthenticate}},
		"user caller verifies":          {caller: user, params: CreateParams{Intent: IntentVerifyEmail, Email: "a@example.com"}},
		"verify without an address":     {caller: user, params: CreateParams{Intent: IntentVerifyEmail}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"reauthenticate without a user": {caller: publishable, params: CreateParams{Intent: IntentReauthenticate}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"secret reauthenticates":        {caller: trusted, params: CreateParams{Intent: IntentReauthenticate, UserID: &userID, SessionID: &sessionID}},
		"secret reauthenticate no sess": {caller: trusted, params: CreateParams{Intent: IntentReauthenticate, UserID: &userID}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"publishable names a user":      {caller: publishable, params: CreateParams{Intent: IntentVerifyEmail, UserID: &userID, Email: "a@example.com"}, code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED},
		"publishable skips the session": {caller: publishable, params: CreateParams{Intent: IntentSignIn, SkipSession: true}, code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED},
		"publishable request ID":        {caller: publishable, params: CreateParams{Intent: IntentSignIn, RequestID: "r"}, code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED},
		"publishable returned delivery": {caller: publishable, params: CreateParams{Intent: IntentSignIn, SendEmail: &SendEmail{Returned: true}}, code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED},
		"user caller returned delivery": {caller: user, params: CreateParams{Intent: IntentReauthenticate, SendEmail: &SendEmail{Returned: true}}, code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED},
		"user caller links":             {caller: user, params: CreateParams{Intent: IntentLinkIdentity}},
		"user caller links an address":  {caller: user, params: CreateParams{Intent: IntentLinkIdentity, Email: "a@example.com"}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"secret links by email":         {caller: trusted, params: CreateParams{Intent: IntentLinkIdentity, UserID: &userID, SendEmail: &SendEmail{}}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"user caller names an address":  {caller: user, params: CreateParams{Intent: IntentReauthenticate, Email: "a@example.com"}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"secret names an address":       {caller: trusted, params: CreateParams{Intent: IntentReauthenticate, UserID: &userID, SessionID: &sessionID, Email: "a@example.com"}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"secret links a user":           {caller: trusted, params: CreateParams{Intent: IntentLinkIdentity, UserID: &userID}},
		"link without a user":           {caller: trusted, params: CreateParams{Intent: IntentLinkIdentity}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"reset needs an address":        {caller: publishable, params: CreateParams{Intent: IntentResetPassword}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"aal out of range":              {caller: trusted, params: CreateParams{Intent: IntentSignIn, MinAAL: 3}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"request ID too long":           {caller: trusted, params: CreateParams{Intent: IntentSignIn, RequestID: string(make([]byte, 129))}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := tc.params
			err := e.checkCreate(tc.caller, &p)
			if tc.reason == emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
				if err != nil {
					t.Fatal(err)
				}
				if tc.caller.User != nil && (p.UserID == nil || *p.UserID != userID || p.SessionID == nil || *p.SessionID != sessionID) {
					t.Fatalf("a user caller's flow names user %v session %v", p.UserID, p.SessionID)
				}
				return
			}
			wantReason(t, err, tc.code, tc.reason)
		})
	}
}

func TestActionFrom(t *testing.T) {
	tests := map[string]struct {
		request *emailauthnv1.AdvanceFlowRequest
		want    Input
		invalid bool
	}{
		"collect": {
			request: emailauthnv1.AdvanceFlowRequest_builder{Collect: emailauthnv1.CollectInput_builder{Confirmed: proto.Bool(true)}.Build()}.Build(),
			want:    Input{Kind: InputCollect, Confirmed: true},
		},
		"code": {
			request: emailauthnv1.AdvanceFlowRequest_builder{Input: emailauthnv1.FlowInput_builder{EmailCode: proto.String("123456")}.Build()}.Build(),
			want:    Input{Kind: InputEmailCode, Value: "123456"},
		},
		"identify": {
			request: emailauthnv1.AdvanceFlowRequest_builder{Input: emailauthnv1.FlowInput_builder{Identify: emailauthnv1.IdentifyInput_builder{Email: proto.String("a@example.com")}.Build()}.Build()}.Build(),
			want:    Input{Kind: InputIdentify, Email: "a@example.com"},
		},
		"returned send": {
			request: emailauthnv1.AdvanceFlowRequest_builder{Input: emailauthnv1.FlowInput_builder{SendEmail: emailauthnv1.SendEmailInput_builder{
				Preset:   emailauthnv1.EmailPreset_EMAIL_PRESET_CODE_ONLY.Enum(),
				Delivery: emailauthnv1.EmailDelivery_EMAIL_DELIVERY_RETURNED.Enum(),
			}.Build()}.Build()}.Build(),
			want: Input{Kind: InputSendEmail, SendEmail: SendEmail{Preset: "code_only", Returned: true}},
		},
		"nothing": {request: &emailauthnv1.AdvanceFlowRequest{}, invalid: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := ActionFrom(tc.request)
			if tc.invalid {
				wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("input = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestChallengeUsable(t *testing.T) {
	now := time.Now()
	s := &State{Now: now}
	live := sqlc.Challenge{ExpiresAt: now.Add(time.Minute)}
	tests := map[string]struct {
		challenge sqlc.Challenge
		reason    emailauthnv1.ErrorReason
	}{
		"live":       {challenge: live},
		"verified":   {challenge: sqlc.Challenge{ExpiresAt: live.ExpiresAt, VerifiedAt: &now}, reason: emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_ALREADY_VERIFIED},
		"superseded": {challenge: sqlc.Challenge{ExpiresAt: live.ExpiresAt, SupersededAt: &now}, reason: emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_EXPIRED},
		"failed":     {challenge: sqlc.Challenge{ExpiresAt: live.ExpiresAt, FailedAt: &now}, reason: emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_FAILED},
		"expired":    {challenge: sqlc.Challenge{ExpiresAt: now}, reason: emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_EXPIRED},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := challengeUsable(s, tc.challenge)
			if tc.reason == emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			wantReason(t, err, connect.CodeFailedPrecondition, tc.reason)
		})
	}
}

func TestUsable(t *testing.T) {
	now := time.Now()
	e := testEngine(t, "one")
	tests := map[string]struct {
		flow   sqlc.Flow
		reason emailauthnv1.ErrorReason
		failed emailauthnv1.ErrorReason
	}{
		"active":    {flow: sqlc.Flow{State: StateActive, ExpiresAt: now.Add(time.Minute)}},
		"completed": {flow: sqlc.Flow{State: StateCompleted, ExpiresAt: now.Add(time.Minute)}, reason: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED},
		"failed":    {flow: sqlc.Flow{State: StateFailed, ExpiresAt: now.Add(time.Minute)}, reason: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_FAILED},
		"cancelled": {flow: sqlc.Flow{State: StateCancelled, ExpiresAt: now.Add(time.Minute)}, reason: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED},
		"lapsed":    {flow: sqlc.Flow{State: StateActive, ExpiresAt: now}, failed: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			s := &State{Flow: tc.flow, Now: now}
			err := e.usable(s)
			switch {
			case tc.reason != emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED:
				wantReason(t, err, connect.CodeFailedPrecondition, tc.reason)
			case err != nil:
				t.Fatal(err)
			case tc.failed != emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED:
				wantReason(t, s.failed, connect.CodeFailedPrecondition, tc.failed)
				if s.Flow.State != StateExpired {
					t.Fatalf("a lapsed flow stays %s", s.Flow.State)
				}
			case s.failed != nil:
				t.Fatal(s.failed)
			}
		})
	}
}

func TestEmailFactorOffers(t *testing.T) {
	tests := map[string]struct {
		state State
		want  []emailauthnv1.AuthFactor
	}{
		"code and link": {
			state: State{Flow: sqlc.Flow{State: StateActive, Step: StepFirstFactor, Intent: IntentSignIn}, Policy: sqlc.SignInPolicy{EmailEnabled: true, EmailPreset: "code_and_link"}},
			want:  []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_CODE, emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_LINK},
		},
		"link only": {
			state: State{Flow: sqlc.Flow{State: StateActive, Step: StepFirstFactor, Intent: IntentSignIn}, Policy: sqlc.SignInPolicy{EmailEnabled: true, EmailPreset: "link_only"}},
			want:  []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_LINK},
		},
		"email sign-in off": {
			state: State{Flow: sqlc.Flow{State: StateActive, Step: StepFirstFactor, Intent: IntentSignIn}, Policy: sqlc.SignInPolicy{EmailPreset: "code_only"}},
		},
		"verification ignores the policy": {
			state: State{Flow: sqlc.Flow{State: StateActive, Step: StepFirstFactor, Intent: IntentVerifyEmail}, Policy: sqlc.SignInPolicy{EmailPreset: "code_only"}},
			want:  []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_CODE},
		},
		"done offers nothing": {
			state: State{Flow: sqlc.Flow{State: StateCompleted, Step: StepDone, Intent: IntentSignIn}, Policy: sqlc.SignInPolicy{EmailEnabled: true, EmailPreset: "code_only"}},
		},
		"a social confirmation": {
			state: State{Flow: sqlc.Flow{State: StateActive, Step: StepConfirmEmail, Intent: IntentSignIn, UpstreamIdentity: []byte(`{}`)}},
			want:  []emailauthnv1.AuthFactor{emailauthnv1.AuthFactor_AUTH_FACTOR_EMAIL_CODE},
		},
		"a denied social confirmation": {
			state: State{Flow: sqlc.Flow{State: StateActive, Step: StepConfirmEmail, Intent: IntentSignIn}, Policy: sqlc.SignInPolicy{EmailEnabled: true, EmailPreset: "code_only"}},
		},
	}
	e := testEngine(t, "one")
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := e.offered(&tc.state)
			if len(got) != len(tc.want) {
				t.Fatalf("offered %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("offered %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestEmailFactorAccepts(t *testing.T) {
	policy := sqlc.SignInPolicy{EmailEnabled: true, EmailPreset: "code_only"}
	pending := []byte(`{}`)
	tests := map[string]struct {
		flow sqlc.Flow
		kind InputKind
		want bool
	}{
		"a code at the first factor":        {flow: sqlc.Flow{Step: StepFirstFactor, Intent: IntentSignIn}, kind: InputEmailCode, want: true},
		"a send at the first factor":        {flow: sqlc.Flow{Step: StepFirstFactor, Intent: IntentSignIn}, kind: InputSendEmail, want: true},
		"nothing before an address":         {flow: sqlc.Flow{Step: StepIdentify, Intent: IntentSignIn}, kind: InputSendEmail},
		"a resend of the confirmation":      {flow: sqlc.Flow{Step: StepConfirmEmail, Intent: IntentSignIn, UpstreamIdentity: pending}, kind: InputSendEmail, want: true},
		"the confirmation's code is social": {flow: sqlc.Flow{Step: StepConfirmEmail, Intent: IntentSignIn, UpstreamIdentity: pending}, kind: InputEmailCode},
		"no send after a denial":            {flow: sqlc.Flow{Step: StepConfirmEmail, Intent: IntentSignIn}, kind: InputSendEmail},
		"no code after a denial":            {flow: sqlc.Flow{Step: StepConfirmEmail, Intent: IntentSignIn}, kind: InputEmailCode},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			s := &State{Flow: tc.flow, Policy: policy}
			if got := (emailFactor{}).Accepts(s, Input{Kind: tc.kind}); got != tc.want {
				t.Fatalf("accepts = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSocialResultSteps(t *testing.T) {
	e := testEngine(t, "one")
	tests := map[string]struct {
		flow   sqlc.Flow
		reason emailauthnv1.ErrorReason
	}{
		"sign-in before an address":   {flow: sqlc.Flow{Intent: IntentSignIn, Step: StepIdentify}, reason: emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_RESULT_INVALID},
		"sign-in at the first factor": {flow: sqlc.Flow{Intent: IntentSignIn, Step: StepFirstFactor}, reason: emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_RESULT_INVALID},
		"a link":                      {flow: sqlc.Flow{Intent: IntentLinkIdentity, Step: StepFirstFactor}, reason: emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_RESULT_INVALID},
		"at the second factor":        {flow: sqlc.Flow{Intent: IntentSignIn, Step: StepSecondFactor, Aal: 1}, reason: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID},
		"at the offer after aal 2":    {flow: sqlc.Flow{Intent: IntentSignIn, Step: StepEnroll, Aal: 2}, reason: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID},
		"at a new password":           {flow: sqlc.Flow{Intent: IntentSignIn, Step: StepNewPassword, Aal: 1}, reason: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID},
		"at a social confirmation":    {flow: sqlc.Flow{Intent: IntentSignIn, Step: StepConfirmEmail}, reason: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID},
		"a reauthentication":          {flow: sqlc.Flow{Intent: IntentReauthenticate, Step: StepFirstFactor}, reason: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_STEP_INVALID},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := e.socialResult(t.Context(), nil, &State{Flow: tc.flow}, "a result")
			if apierr.ReasonOf(err) != tc.reason {
				t.Fatalf("error %v, want %v", err, tc.reason)
			}
		})
	}
}

func TestPurpose(t *testing.T) {
	user := &sqlc.EndUser{}
	tests := map[string]struct {
		state State
		want  string
	}{
		"sign-in of a user":     {state: State{Flow: sqlc.Flow{Intent: IntentSignIn, Step: StepFirstFactor}, User: user}, want: "sign_in"},
		"sign-in of a new user": {state: State{Flow: sqlc.Flow{Intent: IntentSignIn, Step: StepFirstFactor}}, want: "sign_up"},
		"social confirmation":   {state: State{Flow: sqlc.Flow{Intent: IntentSignIn, Step: StepConfirmEmail}}, want: "confirm_link"},
		"verification":          {state: State{Flow: sqlc.Flow{Intent: IntentVerifyEmail}, User: user}, want: "verify_email"},
		"reset":                 {state: State{Flow: sqlc.Flow{Intent: IntentResetPassword}, User: user}, want: "reset_password"},
		"reauthentication":      {state: State{Flow: sqlc.Flow{Intent: IntentReauthenticate}, User: user}, want: "reauthenticate"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := purpose(&tc.state); got != tc.want {
				t.Fatalf("purpose = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRecoveryCodesOffered(t *testing.T) {
	passkey := "passkey"
	policy := sqlc.SignInPolicy{Mfa: "optional", MfaTotp: true, MfaPasskey: true, PasskeyEnabled: true, PasskeyRpID: "example.com"}
	tests := map[string]struct {
		flow     sqlc.Flow
		enrolled Enrolled
		want     bool
	}{
		"beside TOTP": {
			flow:     sqlc.Flow{Step: StepSecondFactor, Intent: IntentSignIn},
			enrolled: Enrolled{TOTP: true, RecoveryCodes: 10},
			want:     true,
		},
		"beside a passkey": {
			flow:     sqlc.Flow{Step: StepSecondFactor, Intent: IntentSignIn},
			enrolled: Enrolled{Passkeys: 1, RecoveryCodes: 10},
			want:     true,
		},
		"the only passkey was the first factor": {
			flow:     sqlc.Flow{Step: StepSecondFactor, Intent: IntentSignIn, FirstFactor: &passkey},
			enrolled: Enrolled{Passkeys: 1, RecoveryCodes: 10},
		},
		"none left": {
			flow:     sqlc.Flow{Step: StepSecondFactor, Intent: IntentSignIn},
			enrolled: Enrolled{TOTP: true},
		},
		"not at the first factor": {
			flow:     sqlc.Flow{Step: StepFirstFactor, Intent: IntentSignIn},
			enrolled: Enrolled{TOTP: true, RecoveryCodes: 10},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			s := &State{Flow: tc.flow, Policy: policy, Enrolled: tc.enrolled}
			if got := (recoveryFactor{}).Offered(s); got != tc.want {
				t.Fatalf("offered = %v, want %v", got, tc.want)
			}
		})
	}
}
