//go:build integration

package identity_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/abuse"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
	"github.com/MicahParks/emailauthn/internal/project"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type fixture struct {
	t       *testing.T
	ctx     context.Context
	db      *postgres.DB
	svc     *identity.Service
	engine  *flow.Engine
	clock   *clock
	project sqlc.Project
	other   sqlc.Project
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	db := postgrestest.New(t)
	keys, err := secret.NewKeyring([]secret.Key{{ID: "test", Bytes: secret.Hash("test key")}})
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := emailtmpl.New()
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{now: time.Now()}
	svc := identity.New(identity.Options{
		Logger:   slog.New(slog.DiscardHandler),
		DB:       db,
		Keys:     keys,
		Guard:    abuse.NewGuard(keys, nil),
		Renderer: renderer,
		APIURL:   "https://auth.example.com/api",
		Now:      c.Now,
	})
	f := &fixture{t: t, ctx: ctx, db: db, svc: svc, engine: flow.New(svc, flow.Hooks{}), clock: c}
	f.project, f.other = f.provision("Acme"), f.provision("Other")
	return f
}

func (f *fixture) provision(name string) sqlc.Project {
	f.t.Helper()
	var created sqlc.Project
	err := f.db.Tx(f.ctx, func(q *sqlc.Queries) error {
		var err error
		created, err = project.Provision(f.ctx, q, f.svc, name, false)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return created
}

func (f *fixture) reload() {
	f.t.Helper()
	var err error
	if f.project, err = f.svc.Project(f.ctx, f.project.ID); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) caller(p sqlc.Project, trusted bool) identity.Caller {
	ip := netip.MustParseAddr("203.0.113.9")
	return identity.Caller{Project: p, Trusted: trusted, Origin: securitylog.Origin{IP: &ip, UserAgent: "integration-test"}}
}

func (f *fixture) publishable() identity.Caller { return f.caller(f.project, false) }
func (f *fixture) secret() identity.Caller      { return f.caller(f.project, true) }

func (f *fixture) lastEmail(p sqlc.Project, to string) sqlc.EmailMessage {
	f.t.Helper()
	rows, err := f.db.ListEmailMessages(f.ctx, sqlc.ListEmailMessagesParams{ProjectID: p.ID, ToContains: to, Statuses: []string{}, RowLimit: 1})
	if err != nil {
		f.t.Fatal(err)
	}
	if len(rows) == 0 {
		f.t.Fatalf("no email was captured for %s", to)
	}
	message, err := f.db.GetEmailMessage(f.ctx, sqlc.GetEmailMessageParams{ProjectID: p.ID, ID: rows[0].ID})
	if err != nil {
		f.t.Fatal(err)
	}
	return message
}

func (f *fixture) emailCount(p sqlc.Project, to string) int {
	f.t.Helper()
	rows, err := f.db.ListEmailMessages(f.ctx, sqlc.ListEmailMessagesParams{ProjectID: p.ID, ToContains: to, Statuses: []string{}, RowLimit: 100})
	if err != nil {
		f.t.Fatal(err)
	}
	return len(rows)
}

func (f *fixture) events(p sqlc.Project) []string {
	f.t.Helper()
	params := sqlc.ListSecurityEventsParams{ProjectIds: []uuid.UUID{p.ID}, RowLimit: 200}
	if p.System {
		params = sqlc.ListSecurityEventsParams{Instance: true, RowLimit: 200}
	}
	rows, err := f.db.ListSecurityEvents(f.ctx, params)
	if err != nil {
		f.t.Fatal(err)
	}
	types := make([]string, len(rows))
	for i, row := range rows {
		types[len(rows)-1-i] = row.Type
	}
	return types
}

func (f *fixture) create(c identity.Caller, p flow.CreateParams) (flow.Result, error) {
	if p.Intent == "" {
		p.Intent = flow.IntentSignIn
	}
	return f.engine.Create(f.ctx, c, flow.SurfaceAPI, flow.Binding{}, p)
}

func (f *fixture) enter(c identity.Caller, started flow.Result, code string) (flow.Result, error) {
	return f.engine.Advance(f.ctx, c, flow.SurfaceAPI, started.Flow.ID, flow.Binding{Token: started.Token}, flow.Input{Kind: flow.InputEmailCode, Value: code})
}

func (f *fixture) signIn(c identity.Caller, email string) *flow.SignIn {
	f.t.Helper()
	started, err := f.create(c, flow.CreateParams{Email: email})
	if err != nil {
		f.t.Fatal(err)
	}
	message := f.lastEmail(c.Project, email)
	done, err := f.enter(c, started, *message.Code)
	if err != nil {
		f.t.Fatal(err)
	}
	if done.SignIn == nil {
		f.t.Fatalf("the code completed no sign-in for %s", email)
	}
	return done.SignIn
}

func (f *fixture) disableSignUps() {
	f.t.Helper()
	if _, err := f.db.UpdateSignInPolicySignUps(f.ctx, sqlc.UpdateSignInPolicySignUpsParams{ProjectID: f.project.ID, SignUpsEnabled: false}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) allowSeveralEmails() {
	f.t.Helper()
	if _, err := postgres.Strings(f.ctx, f.db, `UPDATE sign_in_policy SET one_email_per_user = FALSE WHERE project_id = $1 RETURNING ''`, f.project.ID); err != nil {
		f.t.Fatal(err)
	}
}

func wantReason(t *testing.T, err error, want emailauthnv1.ErrorReason) {
	t.Helper()
	if err == nil {
		t.Fatalf("succeeded; want %v", want)
	}
	if got := apierr.ReasonOf(err); got != want {
		t.Fatalf("reason = %v (%v), want %v", got, err, want)
	}
}

func wrongCode(code string) string {
	if code[0] == '0' {
		return "1" + code[1:]
	}
	return "0" + code[1:]
}

func TestCodeFlow(t *testing.T) {
	f := newFixture(t)
	created, err := f.create(f.publishable(), flow.CreateParams{Email: " New.User@Example.com "})
	if err != nil {
		t.Fatal(err)
	}
	if created.Code != "" || created.Link != "" {
		t.Fatal("an emailed flow returned its credentials")
	}
	if created.Flow.Email != "new.user@example.com" || created.Flow.Step != flow.StepFirstFactor || created.Challenge == nil {
		t.Fatalf("unexpected flow: email %q, step %s", created.Flow.Email, created.Flow.Step)
	}
	if created.Challenge.Preset != "code_only" {
		t.Fatalf("preset = %s; with no redirect URI the default should fall back to code_only", created.Challenge.Preset)
	}
	message := f.lastEmail(f.project, "new.user@example.com")
	if message.Status != "captured" || message.Code == nil || len(*message.Code) != 6 || !strings.Contains(*message.Html, *message.Code) {
		t.Fatalf("captured email is wrong: status %s", message.Status)
	}

	_, err = f.enter(f.publishable(), created, wrongCode(*message.Code))
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_CODE_INCORRECT)

	done, err := f.enter(f.publishable(), created, *message.Code)
	if err != nil {
		t.Fatal(err)
	}
	verified := done.SignIn
	if verified == nil || !verified.UserCreated || verified.User.Email != "new.user@example.com" || verified.User.EmailVerifiedAt == nil || verified.Session == nil {
		t.Fatalf("unexpected sign-in: %+v", verified)
	}
	if done.Challenge.Attempts != 1 || done.Flow.State != flow.StateCompleted {
		t.Fatalf("attempts = %d, state %s; want the one wrong code and a completed flow", done.Challenge.Attempts, done.Flow.State)
	}

	_, err = f.enter(f.publishable(), created, *message.Code)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)

	session, user, err := f.svc.AuthenticateSession(f.ctx, f.secret(), verified.Tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if session.ID != verified.Session.ID || user.ID != verified.User.ID {
		t.Fatal("the access token authenticated as someone else")
	}
	_, _, err = f.svc.AuthenticateSession(f.ctx, f.caller(f.other, true), verified.Tokens.AccessToken)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_ACCESS_TOKEN_INVALID)

	jwks, err := f.svc.JWKS(f.ctx, f.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	var set struct {
		Keys []map[string]string `json:"keys"`
	}
	if err := json.Unmarshal(jwks, &set); err != nil || len(set.Keys) != 1 || set.Keys[0]["alg"] != "RS256" || set.Keys[0]["d"] != "" {
		t.Fatalf("unexpected JWKS: %s", jwks)
	}

	again := f.signIn(f.publishable(), "new.user@example.com")
	if again.UserCreated || again.User.ID != verified.User.ID {
		t.Fatal("a second sign-in did not find the same user")
	}

	want := []string{
		"challenge.created", "email.sent", "sign_in.failed", "user.created", "challenge.verified", "session.created", "sign_in.succeeded",
		"challenge.created", "email.sent", "challenge.verified", "session.created", "sign_in.succeeded",
	}
	if got := f.events(f.project); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("events = %v\nwant     %v", got, want)
	}
}

func TestLinkFlow(t *testing.T) {
	f := newFixture(t)
	const redirect = "https://app.example.com/auth/callback?next=%2Fhome"
	if _, err := f.db.UpdateProject(f.ctx, sqlc.UpdateProjectParams{ID: f.project.ID, RedirectUris: []string{redirect}}); err != nil {
		t.Fatal(err)
	}
	f.reload()

	_, err := f.create(f.publishable(), flow.CreateParams{Email: "a@example.com", SendEmail: &flow.SendEmail{RedirectURI: "https://evil.example/cb"}})
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_REDIRECT_URI_NOT_ALLOWED)

	created, err := f.create(f.publishable(), flow.CreateParams{Email: "a@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if created.Challenge.Preset != "code_and_link" {
		t.Fatalf("preset = %s", created.Challenge.Preset)
	}
	message := f.lastEmail(f.project, "a@example.com")
	link, err := url.Parse(*message.Link)
	if err != nil {
		t.Fatal(err)
	}
	token := link.Query().Get("token")
	if link.Host != "app.example.com" || link.Path != "/auth/callback" || link.Query().Get("next") != "/home" || !strings.HasPrefix(token, "ea_lt_") {
		t.Fatalf("unexpected link %s", *message.Link)
	}
	if !strings.Contains(*message.Html, token) || !strings.Contains(*message.Html, *message.Code) {
		t.Fatal("the default email does not carry both the code and the link")
	}

	own := flow.Binding{Token: created.Token}
	verifyLink := func(c identity.Caller, token string) (flow.LinkResult, error) {
		return f.engine.VerifyLink(f.ctx, c, flow.SurfaceAPI, token, own, emailauthnv1.LinkDecision_LINK_DECISION_UNSPECIFIED)
	}
	_, err = verifyLink(f.caller(f.other, false), token)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_LINK_TOKEN_INVALID)
	_, err = verifyLink(f.publishable(), token+"x")
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_LINK_TOKEN_INVALID)

	verified, err := verifyLink(f.publishable(), token)
	if err != nil {
		t.Fatal(err)
	}
	if verified.Own == nil || verified.Own.SignIn == nil || verified.Approval != nil {
		t.Fatalf("the flow's own browser did not complete with its link: %+v", verified)
	}
	if *verified.Own.Challenge.VerifiedBy != "link" {
		t.Fatalf("verified by %s", *verified.Own.Challenge.VerifiedBy)
	}
	_, err = verifyLink(f.publishable(), token)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)
	_, err = f.enter(f.publishable(), created, *message.Code)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_COMPLETED)

	if _, err := f.create(f.publishable(), flow.CreateParams{Email: "b@example.com", SendEmail: &flow.SendEmail{Preset: "link_only"}}); err != nil {
		t.Fatal(err)
	}
	if linkOnly := f.lastEmail(f.project, "b@example.com"); linkOnly.Code != nil || linkOnly.Link == nil {
		t.Fatal("a link-only email carried a code or no link")
	}
}

func TestAttemptsAndExpiry(t *testing.T) {
	f := newFixture(t)
	created, err := f.create(f.publishable(), flow.CreateParams{Email: "a@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	code := *f.lastEmail(f.project, "a@example.com").Code
	for attempt := 1; attempt <= 5; attempt++ {
		_, err := f.enter(f.publishable(), created, wrongCode(code))
		want := emailauthnv1.ErrorReason_ERROR_REASON_CODE_INCORRECT
		if attempt == 5 {
			want = emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_FAILED
		}
		wantReason(t, err, want)
	}
	_, err = f.enter(f.publishable(), created, code)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_FAILED)

	created, err = f.create(f.publishable(), flow.CreateParams{Email: "b@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	code = *f.lastEmail(f.project, "b@example.com").Code
	f.clock.Advance(10*time.Minute + time.Second)
	_, err = f.enter(f.publishable(), created, code)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_CHALLENGE_EXPIRED)
}

func TestRefreshRotation(t *testing.T) {
	f := newFixture(t)
	verified := f.signIn(f.publishable(), "a@example.com")
	first := verified.Tokens.RefreshToken

	_, _, err := f.svc.RefreshSession(f.ctx, f.caller(f.other, false), first, nil)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_REFRESH_TOKEN_INVALID)

	_, rotated, err := f.svc.RefreshSession(f.ctx, f.publishable(), first, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rotated.RefreshToken == first {
		t.Fatal("refresh did not rotate the token")
	}

	f.clock.Advance(5 * time.Second)
	_, raced, err := f.svc.RefreshSession(f.ctx, f.publishable(), first, nil)
	if err != nil {
		t.Fatalf("a replay inside the grace window failed: %v", err)
	}
	if raced.RefreshToken != rotated.RefreshToken {
		t.Fatal("a replay inside the grace window forked the session")
	}

	f.clock.Advance(time.Minute)
	_, next, err := f.svc.RefreshSession(f.ctx, f.publishable(), rotated.RefreshToken, nil)
	if err != nil {
		t.Fatal(err)
	}

	f.clock.Advance(time.Minute)
	_, _, err = f.svc.RefreshSession(f.ctx, f.publishable(), rotated.RefreshToken, nil)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_REFRESH_TOKEN_REUSED)
	_, _, err = f.svc.RefreshSession(f.ctx, f.publishable(), next.RefreshToken, nil)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED)
	_, _, err = f.svc.AuthenticateSession(f.ctx, f.secret(), next.AccessToken)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED)

	fresh := f.signIn(f.publishable(), "a@example.com")
	f.clock.Advance(31 * 24 * time.Hour)
	_, _, err = f.svc.RefreshSession(f.ctx, f.publishable(), fresh.Tokens.RefreshToken, nil)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_SESSION_EXPIRED)
}

func TestRevocation(t *testing.T) {
	f := newFixture(t)
	one := f.signIn(f.publishable(), "a@example.com")
	two := f.signIn(f.publishable(), "a@example.com")
	three := f.signIn(f.publishable(), "a@example.com")

	if _, err := f.svc.RevokeSessionByRefreshToken(f.ctx, f.publishable(), one.Tokens.RefreshToken); err != nil {
		t.Fatal(err)
	}
	_, _, err := f.svc.RefreshSession(f.ctx, f.publishable(), one.Tokens.RefreshToken, nil)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED)

	other := f.signIn(f.publishable(), "b@example.com")
	_, err = f.svc.RevokeSession(f.ctx, f.secret(), other.User.ID, two.Session.ID)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	revoked, err := f.svc.RevokeUserSessions(f.ctx, f.secret(), one.User.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if revoked != 2 {
		t.Fatalf("revoked %d sessions, want the 2 still active", revoked)
	}
	for _, s := range []*flow.SignIn{two, three} {
		_, _, err := f.svc.AuthenticateSession(f.ctx, f.secret(), s.Tokens.AccessToken)
		wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED)
	}
	if _, _, err := f.svc.AuthenticateSession(f.ctx, f.secret(), other.Tokens.AccessToken); err != nil {
		t.Fatalf("another user's session was revoked: %v", err)
	}
}

func TestEnumerationSafety(t *testing.T) {
	f := newFixture(t)
	known := f.signIn(f.publishable(), "known@example.com")
	f.disableSignUps()

	created, err := f.create(f.publishable(), flow.CreateParams{Email: "stranger@example.com"})
	if err != nil {
		t.Fatalf("a publishable caller learned the address is unknown: %v", err)
	}
	if f.emailCount(f.project, "stranger@example.com") != 0 {
		t.Fatal("an email went to an address that cannot sign in")
	}
	_, err = f.enter(f.publishable(), created, "000000")
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_CODE_INCORRECT)
	_, err = f.create(f.secret(), flow.CreateParams{Email: "stranger@example.com"})
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_SIGN_UPS_DISABLED)

	blocked := true
	if _, err := f.svc.UpdateUser(f.ctx, f.secret(), known.User.ID, identity.UserFields{Blocked: &blocked}); err != nil {
		t.Fatal(err)
	}
	_, _, err = f.svc.AuthenticateSession(f.ctx, f.secret(), known.Tokens.AccessToken)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED)
	before := f.emailCount(f.project, "known@example.com")
	if _, err := f.create(f.publishable(), flow.CreateParams{Email: "known@example.com"}); err != nil {
		t.Fatalf("a publishable caller learned the user is blocked: %v", err)
	}
	if f.emailCount(f.project, "known@example.com") != before {
		t.Fatal("an email went to a blocked user")
	}
	_, err = f.create(f.secret(), flow.CreateParams{Email: "known@example.com"})
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_USER_BLOCKED)
}

func TestAbuseRules(t *testing.T) {
	f := newFixture(t)
	for i := range 5 {
		if _, err := f.create(f.publishable(), flow.CreateParams{Email: "a@example.com"}); err != nil {
			t.Fatalf("flow %d: %v", i+1, err)
		}
	}
	_, err := f.create(f.publishable(), flow.CreateParams{Email: "a@example.com"})
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
	if _, err := f.create(f.caller(f.other, true), flow.CreateParams{Email: "a@example.com", SendEmail: &flow.SendEmail{Returned: true}}); err != nil {
		t.Fatalf("another project shared this project's window: %v", err)
	}

	block := true
	if _, err := f.db.UpdateAbuseRules(f.ctx, sqlc.UpdateAbuseRulesParams{ProjectID: f.project.ID, BlockDisposableEmails: &block, BlockedEmailDomains: []string{"blocked.test"}}); err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"x@mailinator.com", "x@blocked.test", "x@mx.blocked.test"} {
		_, err := f.create(f.publishable(), flow.CreateParams{Email: email})
		wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_NOT_ALLOWED)
	}
	events := strings.Join(f.events(f.project), ",")
	if strings.Count(events, "sign_in.blocked") != 4 {
		t.Fatalf("want 4 blocked events, got: %s", events)
	}
}

func TestSelfDeliveryAndIdempotency(t *testing.T) {
	f := newFixture(t)
	returned := &flow.SendEmail{Returned: true}
	for name, p := range map[string]flow.CreateParams{
		"returned delivery": {Email: "a@example.com", SendEmail: returned},
		"skip_session":      {Email: "a@example.com", SkipSession: true},
		"request_id":        {Email: "a@example.com", RequestID: "req-0"},
	} {
		t.Run(name+" from a publishable key", func(t *testing.T) {
			_, err := f.create(f.publishable(), p)
			wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
		})
	}

	created, err := f.create(f.secret(), flow.CreateParams{Email: "a@example.com", SendEmail: returned, RequestID: "req-1", SkipSession: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Code) != 6 || f.emailCount(f.project, "a@example.com") != 0 {
		t.Fatal("self delivery did not return the code, or sent an email")
	}
	repeat, err := f.create(f.secret(), flow.CreateParams{Email: "a@example.com", SendEmail: returned, RequestID: "req-1", SkipSession: true})
	if err != nil {
		t.Fatal(err)
	}
	if repeat.Flow.ID != created.Flow.ID || repeat.Token != created.Token || repeat.Code != "" || repeat.Challenge == nil || repeat.Challenge.ID != created.Challenge.ID {
		t.Fatal("a repeated request_id made a second flow or challenge, or returned the code again")
	}
	done, err := f.enter(f.secret(), created, created.Code)
	if err != nil {
		t.Fatal(err)
	}
	if done.SignIn == nil || done.SignIn.User.Email != "a@example.com" || done.SignIn.Session != nil || done.SignIn.Tokens.AccessToken != "" {
		t.Fatal("skip_session still created a session, or returned no user")
	}
}

func TestTenantIsolation(t *testing.T) {
	f := newFixture(t)
	other := f.caller(f.other, true)

	mine := f.signIn(f.publishable(), "a@example.com")
	created, err := f.create(f.secret(), flow.CreateParams{Email: "b@example.com", SendEmail: &flow.SendEmail{Returned: true}})
	if err != nil {
		t.Fatal(err)
	}

	_, err = f.enter(other, created, created.Code)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID)
	_, err = f.engine.Get(f.ctx, other, flow.SurfaceAPI, created.Flow.ID, flow.Binding{Token: created.Token})
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_TOKEN_INVALID)
	_, err = f.svc.GetUser(f.ctx, other, mine.User.ID)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = f.svc.ListUserEmails(f.ctx, other, mine.User.ID)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = f.svc.GetSession(f.ctx, other, mine.User.ID, mine.Session.ID)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = f.svc.RevokeSession(f.ctx, other, mine.User.ID, mine.Session.ID)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	wantReason(t, f.svc.DeleteUser(f.ctx, other, mine.User.ID), emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, _, err = f.svc.AuthenticateSession(f.ctx, other, mine.Tokens.AccessToken)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_ACCESS_TOKEN_INVALID)
	users, _, err := f.svc.ListUsers(f.ctx, other, 0, "", identity.UserFilter{})
	if err != nil || len(users) != 0 {
		t.Fatalf("another tenant listed %d users (%v)", len(users), err)
	}
	if _, err := f.enter(f.secret(), created, created.Code); err != nil {
		t.Fatalf("the rightful tenant could not complete its flow after the other's attempts: %v", err)
	}
}

func TestUsers(t *testing.T) {
	f := newFixture(t)
	f.allowSeveralEmails()
	externalID := "crm-1"
	user, err := f.svc.CreateUser(f.ctx, f.secret(), identity.UserFields{ExternalID: &externalID, Metadata: []byte(`{"tier":"gold"}`)}, "A@Example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	if user.Email != "a@example.com" || user.EmailVerifiedAt == nil {
		t.Fatalf("unexpected user %+v", user)
	}
	_, err = f.svc.CreateUser(f.ctx, f.secret(), identity.UserFields{}, "a@example.com", false)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_ALREADY_IN_USE)

	found, err := f.svc.LookupUser(f.ctx, f.secret(), "", "crm-1")
	if err != nil || found.ID != user.ID {
		t.Fatalf("lookup by external ID: %v", err)
	}

	const changed = "b@example.com"
	added, err := f.svc.CreateUserEmail(f.ctx, f.secret(), user.ID, changed, true)
	if err != nil || !added.IsPrimary || added.VerifiedAt == nil {
		t.Fatalf("adding a verified primary address: %+v (%v)", added, err)
	}
	updated, err := f.svc.UpdateUser(f.ctx, f.secret(), user.ID, identity.UserFields{CustomClaims: []byte(`{"role":"admin"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Email != changed || updated.EmailVerifiedAt == nil || string(updated.Metadata) != `{"tier": "gold"}` {
		t.Fatalf("unexpected update %+v metadata %s", updated, updated.Metadata)
	}
	tooBig := []byte(`{"k":"` + strings.Repeat("x", identity.MaxCustomClaimsBytes) + `"}`)
	_, err = f.svc.UpdateUser(f.ctx, f.secret(), user.ID, identity.UserFields{CustomClaims: tooBig})
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)

	for _, address := range []string{changed, "a@example.com"} {
		signedIn := f.signIn(f.publishable(), address)
		if signedIn.UserCreated || signedIn.User.ID != user.ID || signedIn.User.Email != changed {
			t.Fatalf("signing in with %s did not reach the same user by its primary address", address)
		}
	}
	signedIn := f.signIn(f.publishable(), changed)
	if err := f.svc.DeleteUser(f.ctx, f.secret(), user.ID); err != nil {
		t.Fatal(err)
	}
	_, _, err = f.svc.AuthenticateSession(f.ctx, f.secret(), signedIn.Tokens.AccessToken)
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_ACCESS_TOKEN_INVALID)
	again := f.signIn(f.publishable(), changed)
	if !again.UserCreated || again.User.ID == user.ID {
		t.Fatal("a deleted user's address still reached the deleted user")
	}
}

func TestWebhookQueue(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.CreateWebhookEndpoint(f.ctx, sqlc.CreateWebhookEndpointParams{
		ProjectID: f.project.ID, Uri: "https://hooks.example.com/all", EventTypes: []string{}, SecretEncrypted: []byte("x"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.CreateWebhookEndpoint(f.ctx, sqlc.CreateWebhookEndpointParams{
		ProjectID: f.project.ID, Uri: "https://hooks.example.com/users", EventTypes: []string{"user.created"}, SecretEncrypted: []byte("x"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.CreateWebhookEndpoint(f.ctx, sqlc.CreateWebhookEndpointParams{
		ProjectID: f.project.ID, Uri: "https://hooks.example.com/off", EventTypes: []string{}, Disabled: true, SecretEncrypted: []byte("x"),
	}); err != nil {
		t.Fatal(err)
	}
	f.signIn(f.publishable(), "a@example.com")
	due, err := f.db.ClaimDueWebhookDeliveries(f.ctx, sqlc.ClaimDueWebhookDeliveriesParams{LeaseSeconds: 120, ProjectID: &f.project.ID, RowLimit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 7 {
		t.Fatalf("%d deliveries queued, want 6 events to the first endpoint and 1 to the second", len(due))
	}
	sawUser := false
	for _, delivery := range due {
		target, err := f.db.GetWebhookDeliveryTarget(f.ctx, delivery.ID)
		if err != nil {
			t.Fatal(err)
		}
		var payload struct {
			Name string `json:"name"`
			Type string `json:"type"`
			User struct {
				Email string `json:"email"`
			} `json:"user"`
		}
		if err := json.Unmarshal(target.Payload, &payload); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(payload.Name, "events/") || payload.Type == "" {
			t.Fatalf("unexpected payload %s", target.Payload)
		}
		if target.Type == "user.created" && payload.User.Email == "a@example.com" {
			sawUser = true
		}
	}
	if !sawUser {
		t.Fatal("the user.created payload did not carry the user")
	}
}
