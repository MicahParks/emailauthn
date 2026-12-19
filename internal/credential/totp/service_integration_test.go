//go:build integration

package totp

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/json"
	"log/slog"
	"maps"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/abuse"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
	"github.com/MicahParks/emailauthn/internal/project"
	"github.com/MicahParks/emailauthn/internal/secret"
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

type queued struct {
	notice    string
	user      uuid.UUID
	remaining int
	committed bool
}

type fakeNotices struct {
	db     *postgres.DB
	mu     sync.Mutex
	queued []*queued
	sent   []string
}

func (f *fakeNotices) queue(notice string, user sqlc.EndUser, remaining int) (*identity.Outbound, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queued = append(f.queued, &queued{notice: notice, user: user.ID, remaining: remaining})
	return &identity.Outbound{}, nil
}

func (f *fakeNotices) QueueTOTPEnrolledNotice(_ context.Context, _ *sqlc.Queries, _ identity.Caller, user sqlc.EndUser, _ string) (*identity.Outbound, error) {
	return f.queue("totp_enrolled", user, 0)
}

func (f *fakeNotices) QueueTOTPRemovedNotice(_ context.Context, _ *sqlc.Queries, _ identity.Caller, user sqlc.EndUser, _ string) (*identity.Outbound, error) {
	return f.queue("totp_removed", user, 0)
}

func (f *fakeNotices) QueueRecoveryCodeUsedNotice(_ context.Context, _ *sqlc.Queries, _ identity.Caller, user sqlc.EndUser, _ string, remaining int) (*identity.Outbound, error) {
	return f.queue("recovery_code_used", user, remaining)
}

func (f *fakeNotices) QueueRecoveryCodesRegeneratedNotice(_ context.Context, _ *sqlc.Queries, _ identity.Caller, user sqlc.EndUser, _ string) (*identity.Outbound, error) {
	return f.queue("recovery_codes_regenerated", user, 0)
}

func (f *fakeNotices) SendNotices(_ context.Context, notices ...*identity.Outbound) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for range notices {
		last := f.queued[len(f.queued)-1]
		last.committed = true
		f.sent = append(f.sent, last.notice)
	}
}

func (f *fakeNotices) take() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	sent := f.sent
	f.sent, f.queued = nil, nil
	return sent
}

type fixture struct {
	t       *testing.T
	ctx     context.Context
	db      *postgres.DB
	ids     *identity.Service
	svc     *Service
	notices *fakeNotices
	clock   *clock
	project sqlc.Project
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
	c := &clock{now: time.Unix(1_800_000_000, 0)}
	ids := identity.New(identity.Options{
		Logger:   slog.New(slog.DiscardHandler),
		DB:       db,
		Keys:     keys,
		Guard:    abuse.NewGuard(keys, nil),
		Renderer: renderer,
		APIURL:   "https://auth.example.com/api",
		Now:      c.Now,
	})
	notices := &fakeNotices{db: db}
	svc := New(ids)
	svc.notices = notices
	f := &fixture{t: t, ctx: ctx, db: db, ids: ids, svc: svc, notices: notices, clock: c}
	f.project = f.provision("Acme Shop", false)
	f.setMFA("optional", true)
	return f
}

func (f *fixture) provision(name string, system bool) sqlc.Project {
	f.t.Helper()
	var created sqlc.Project
	if err := f.db.Tx(f.ctx, func(q *sqlc.Queries) error {
		var err error
		created, err = project.Provision(f.ctx, q, f.ids, name, system)
		return err
	}); err != nil {
		f.t.Fatal(err)
	}
	return created
}

func (f *fixture) setMFA(mode string, totp bool) {
	f.t.Helper()
	if err := postgres.Exec(f.ctx, f.db, `UPDATE sign_in_policy SET mfa = $2, mfa_totp = $3 WHERE project_id = $1`, f.project.ID, mode, totp); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) secret() identity.Caller {
	return identity.Caller{Project: f.project, Trusted: true}
}

func (f *fixture) user(email string) sqlc.EndUser {
	f.t.Helper()
	user, err := f.ids.CreateUser(f.ctx, f.secret(), identity.UserFields{}, email, true)
	if err != nil {
		f.t.Fatal(err)
	}
	return user
}

func (f *fixture) userCaller(user sqlc.EndUser, aal int16, authTime time.Time) identity.Caller {
	f.t.Helper()
	amr := []string{identity.AMREmail}
	if aal == 2 {
		amr = append(amr, identity.AMROTP, identity.AMRMFA)
	}
	c := identity.Caller{Project: f.project, User: &user}
	var session sqlc.Session
	if err := f.db.Tx(f.ctx, func(q *sqlc.Queries) error {
		var err error
		session, _, err = f.ids.InsertSession(f.ctx, q, c, user, nil, identity.Auth{AMR: amr, AAL: aal, Time: authTime})
		return err
	}); err != nil {
		f.t.Fatal(err)
	}
	c.Session = &session
	return c
}

func (f *fixture) reload(c identity.Caller) identity.Caller {
	f.t.Helper()
	session, err := f.db.GetSession(f.ctx, sqlc.GetSessionParams{ProjectID: f.project.ID, ID: c.Session.ID})
	if err != nil {
		f.t.Fatal(err)
	}
	c.Session = &session
	return c
}

func (f *fixture) reauthentications(session uuid.UUID) []string {
	f.t.Helper()
	details, err := postgres.Strings(f.ctx, f.db, `SELECT detail::TEXT FROM security_event WHERE type = 'session.reauthenticated' AND session_id = $1 ORDER BY id`, session)
	if err != nil {
		f.t.Fatal(err)
	}
	return details
}

func (f *fixture) enroll(c identity.Caller, user sqlc.EndUser) ([]byte, []string) {
	f.t.Helper()
	e, err := f.svc.BeginEnrollment(f.ctx, c, user.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	key := decodeSecret(f.t, e.Secret)
	_, codes, err := f.svc.ConfirmEnrollment(f.ctx, c, user.ID, Code(key, Step(f.clock.Now())))
	if err != nil {
		f.t.Fatal(err)
	}
	f.clock.Advance(Period)
	return key, codes
}

func (f *fixture) factors(user sqlc.EndUser) sqlc.GetUserSecondFactorsRow {
	f.t.Helper()
	got, err := SecondFactors(f.ctx, f.db.Queries, f.project.ID, user.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	return got
}

func (f *fixture) events(user sqlc.EndUser) []string {
	f.t.Helper()
	types, err := postgres.Strings(f.ctx, f.db, `SELECT type FROM security_event WHERE project_id = $1 AND user_id = $2 ORDER BY id`, f.project.ID, user.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	return types
}

func (f *fixture) verify(user sqlc.EndUser, code string) error {
	return f.db.Tx(f.ctx, func(q *sqlc.Queries) error {
		return f.svc.VerifyCode(f.ctx, q, f.project.ID, user, code, f.clock.Now())
	})
}

func (f *fixture) useRecovery(user sqlc.EndUser, code string) (int64, error) {
	var remaining int64
	err := f.db.Tx(f.ctx, func(q *sqlc.Queries) error {
		var err error
		remaining, err = f.svc.UseRecoveryCode(f.ctx, q, f.secret(), user, code, f.clock.Now())
		return err
	})
	return remaining, err
}

func decodeSecret(t *testing.T, encoded string) []byte {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func wantReason(t *testing.T, err error, code connect.Code, want emailauthnv1.ErrorReason) {
	t.Helper()
	if err == nil {
		t.Fatalf("succeeded; want %v", want)
	}
	if connect.CodeOf(err) != code || apierr.ReasonOf(err) != want {
		t.Fatalf("error = %v %v (%v), want %v %v", connect.CodeOf(err), apierr.ReasonOf(err), err, code, want)
	}
}

func errorDetails(t *testing.T, err error) (*errdetails.ErrorInfo, *errdetails.RetryInfo) {
	t.Helper()
	var connectErr *connect.Error
	if !connectAs(err, &connectErr) {
		t.Fatalf("%v is not a Connect error", err)
	}
	var info *errdetails.ErrorInfo
	var retry *errdetails.RetryInfo
	for _, d := range connectErr.Details() {
		message, err := connectproto.UnmarshalErrorDetail(d)
		if err != nil {
			t.Fatal(err)
		}
		switch m := message.(type) {
		case *errdetails.ErrorInfo:
			info = m
		case *errdetails.RetryInfo:
			retry = m
		}
	}
	return info, retry
}

func connectAs(err error, target **connect.Error) bool {
	e, ok := err.(*connect.Error)
	if ok {
		*target = e
	}
	return ok
}

func TestEnrollment(t *testing.T) {
	f := newFixture(t)
	user := f.user("ada@example.com")

	first, err := f.svc.BeginEnrollment(f.ctx, f.secret(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	key := decodeSecret(t, first.Secret)
	if len(key) != SecretSize || !first.ExpiresAt.Equal(f.clock.Now().Add(EnrollmentLifetime)) {
		t.Fatalf("enrollment %+v", first)
	}
	u, err := url.Parse(first.URI)
	if err != nil {
		t.Fatal(err)
	}
	if u.Query().Get("issuer") != "Acme Shop" || u.Query().Get("secret") != first.Secret || u.Opaque != "" {
		t.Fatalf("otpauth URI %s", first.URI)
	}
	if label, _ := url.PathUnescape(u.EscapedPath()); label != "/Acme Shop:ada@example.com" {
		t.Fatalf("label %q", label)
	}
	pending, err := f.db.GetPendingTotpFactorForUpdate(f.ctx, sqlc.GetPendingTotpFactorForUpdateParams{ProjectID: f.project.ID, UserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(pending.SecretSealed, key) || bytes.Contains(pending.SecretSealed, []byte(first.Secret)) {
		t.Fatal("the stored secret is not sealed")
	}

	second, err := f.svc.BeginEnrollment(f.ctx, f.secret(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if second.Secret == first.Secret {
		t.Fatal("a second begin kept the first secret")
	}
	_, _, err = f.svc.ConfirmEnrollment(f.ctx, f.secret(), user.ID, Code(key, Step(f.clock.Now())))
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_INCORRECT)
	if f.factors(user).Totp {
		t.Fatal("a wrong code confirmed the enrollment")
	}

	key = decodeSecret(t, second.Secret)
	factor, codes, err := f.svc.ConfirmEnrollment(f.ctx, f.secret(), user.ID, Code(key, Step(f.clock.Now())))
	if err != nil {
		t.Fatal(err)
	}
	if factor.ConfirmedAt == nil || factor.ExpiresAt != nil || factor.LastUsedStep != Step(f.clock.Now()) {
		t.Fatalf("confirmed factor %+v", factor)
	}
	if len(codes) != RecoveryCodeCount {
		t.Fatalf("%d recovery codes on the first second factor, want %d", len(codes), RecoveryCodeCount)
	}
	if got := f.factors(user); !got.Totp || got.RecoveryCodes != RecoveryCodeCount {
		t.Fatalf("second factors %+v", got)
	}
	if got := f.notices.take(); !slices.Equal(got, []string{"totp_enrolled"}) {
		t.Fatalf("notices sent %v", got)
	}
	if got := f.events(user); !slices.Equal(got, []string{"user.created", "mfa.totp_enrolled", "mfa.recovery_codes_generated"}) {
		t.Fatalf("events %v", got)
	}

	if err := f.verify(user, Code(key, Step(f.clock.Now()))); err == nil {
		t.Fatal("the code that confirmed the enrollment worked again")
	}

	_, _, err = f.svc.ConfirmEnrollment(f.ctx, f.secret(), user.ID, Code(key, Step(f.clock.Now())))
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_ENROLLMENT_EXPIRED)

	replacement, err := f.svc.BeginEnrollment(f.ctx, f.secret(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	newKey := decodeSecret(t, replacement.Secret)
	f.clock.Advance(EnrollmentLifetime)
	_, _, err = f.svc.ConfirmEnrollment(f.ctx, f.secret(), user.ID, Code(newKey, Step(f.clock.Now())))
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_ENROLLMENT_EXPIRED)

	replacement, err = f.svc.BeginEnrollment(f.ctx, f.secret(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	newKey = decodeSecret(t, replacement.Secret)
	_, codes, err = f.svc.ConfirmEnrollment(f.ctx, f.secret(), user.ID, Code(newKey, Step(f.clock.Now())))
	if err != nil {
		t.Fatal(err)
	}
	if len(codes) != 0 {
		t.Fatal("replacing the authenticator app issued new recovery codes")
	}
	f.clock.Advance(Period)
	if err := f.verify(user, Code(key, Step(f.clock.Now()))); apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_TOTP_INCORRECT {
		t.Fatalf("the replaced app's code: %v", err)
	}
	if err := f.verify(user, Code(newKey, Step(f.clock.Now()))); err != nil {
		t.Fatalf("the new app's code: %v", err)
	}
}

func TestIssuerFallsBackToTheProjectName(t *testing.T) {
	f := newFixture(t)
	user := f.user("ada@example.com")
	empty := ""
	if _, err := f.db.UpdateBranding(f.ctx, sqlc.UpdateBrandingParams{ProductName: &empty, ProjectID: f.project.ID}); err != nil {
		t.Fatal(err)
	}
	e, err := f.svc.BeginEnrollment(f.ctx, f.secret(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(e.URI)
	if err != nil {
		t.Fatal(err)
	}
	if u.Query().Get("issuer") != f.project.DisplayName {
		t.Fatalf("issuer %q, want the project's name %q", u.Query().Get("issuer"), f.project.DisplayName)
	}
}

func TestVerifyCode(t *testing.T) {
	f := newFixture(t)
	user := f.user("ada@example.com")
	err := f.verify(user, "123456")
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_NOT_ENROLLED)
	key, _ := f.enroll(f.secret(), user)

	tests := map[string]struct {
		offset int64
		ok     bool
	}{
		"a step behind": {offset: -1, ok: true},
		"two behind":    {offset: -2},
		"two ahead":     {offset: 2},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			f.clock.Advance(4 * Period)
			err := f.verify(user, Code(key, Step(f.clock.Now())+tc.offset))
			if tc.ok != (err == nil) {
				t.Fatalf("offset %d: %v", tc.offset, err)
			}
			if err != nil {
				wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_INCORRECT)
			}
		})
	}

	f.clock.Advance(4 * Period)
	now := Step(f.clock.Now())
	if err := f.verify(user, Code(key, now+1)); err != nil {
		t.Fatal(err)
	}
	for name, step := range map[string]int64{"the same step again": now + 1, "the step before it": now} {
		t.Run(name, func(t *testing.T) {
			wantReason(t, f.verify(user, Code(key, step)), connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_INCORRECT)
		})
	}
	factor, err := f.db.GetConfirmedTotpFactor(f.ctx, sqlc.GetConfirmedTotpFactorParams{ProjectID: f.project.ID, UserID: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	if factor.LastUsedStep != now+1 || factor.LastUsedAt == nil || !factor.LastUsedAt.Equal(f.clock.Now()) {
		t.Fatalf("factor after use %+v", factor)
	}
}

func TestVerifyCodeConcurrentReplay(t *testing.T) {
	f := newFixture(t)
	user := f.user("ada@example.com")
	key, _ := f.enroll(f.secret(), user)
	code := Code(key, Step(f.clock.Now()))
	results := make(chan error, 8)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { results <- f.verify(user, code) })
	}
	wg.Wait()
	close(results)
	passed := 0
	for err := range results {
		if err == nil {
			passed++
		} else if apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_TOTP_INCORRECT {
			t.Fatalf("a concurrent replay failed with %v", err)
		}
	}
	if passed != 1 {
		t.Fatalf("one code passed %d times", passed)
	}
}

func TestRecoveryCodesAreSingleUse(t *testing.T) {
	f := newFixture(t)
	user := f.user("ada@example.com")
	other := f.user("bob@example.com")
	_, codes := f.enroll(f.secret(), user)
	_, otherCodes := f.enroll(f.secret(), other)
	f.notices.take()

	remaining, err := f.useRecovery(user, codes[0])
	if err != nil || remaining != RecoveryCodeCount-1 {
		t.Fatalf("first use: %d, %v", remaining, err)
	}
	if got := f.notices.queued; len(got) != 0 {
		t.Fatalf("UseRecoveryCode queued notices itself: %v", got)
	}
	tests := map[string]struct {
		code string
	}{
		"the same code again":      {code: codes[0]},
		"typed differently":        {code: "  " + string(bytes.ToUpper([]byte(codes[0]))) + " "},
		"another user's code":      {code: otherCodes[1]},
		"not a code":               {code: "hello"},
		"right shape, never given": {code: "0000-0000-0000-0000"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := f.useRecovery(user, tc.code)
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_RECOVERY_CODE_INCORRECT)
		})
	}
	typed := string(bytes.ReplaceAll(bytes.ToUpper([]byte(codes[1])), []byte("-"), nil))
	if remaining, err := f.useRecovery(user, typed); err != nil || remaining != RecoveryCodeCount-2 {
		t.Fatalf("a code typed without hyphens in upper case: %d, %v", remaining, err)
	}
	if got := f.factors(other).RecoveryCodes; got != RecoveryCodeCount {
		t.Fatalf("the other user has %d codes left", got)
	}
	if got := f.events(user); got[len(got)-1] != "mfa.recovery_code_used" {
		t.Fatalf("events %v", got)
	}
}

func TestRemove(t *testing.T) {
	f := newFixture(t)
	user := f.user("ada@example.com")
	err := f.svc.Remove(f.ctx, f.secret(), user.ID)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_NOT_ENROLLED)
	_, codes := f.enroll(f.secret(), user)
	f.notices.take()
	if err := f.svc.Remove(f.ctx, f.secret(), user.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.factors(user); got.Totp || got.RecoveryCodesIssued != 0 {
		t.Fatalf("after removing the only second factor: %+v", got)
	}
	if got := f.notices.take(); !slices.Equal(got, []string{"totp_removed"}) {
		t.Fatalf("notices %v", got)
	}
	if got := f.events(user); got[len(got)-1] != "mfa.totp_removed" {
		t.Fatalf("events %v", got)
	}
	if _, err := f.useRecovery(user, codes[0]); apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_RECOVERY_CODE_INCORRECT {
		t.Fatalf("a recovery code after removal: %v", err)
	}
	_, codes = f.enroll(f.secret(), user)
	if len(codes) != RecoveryCodeCount {
		t.Fatal("enrolling again after removal issued no recovery codes")
	}
}

func TestRegenerate(t *testing.T) {
	f := newFixture(t)
	user := f.user("ada@example.com")
	_, err := f.svc.Regenerate(f.ctx, f.secret(), user.ID)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_TOTP_NOT_ENROLLED)
	_, old := f.enroll(f.secret(), user)
	if _, err := f.useRecovery(user, old[0]); err != nil {
		t.Fatal(err)
	}
	f.notices.take()
	fresh, err := f.svc.Regenerate(f.ctx, f.secret(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(fresh) != RecoveryCodeCount || slices.ContainsFunc(fresh, func(c string) bool { return slices.Contains(old, c) }) {
		t.Fatalf("regenerated %v from %v", fresh, old)
	}
	if got := f.factors(user); got.RecoveryCodes != RecoveryCodeCount || got.RecoveryCodesIssued != RecoveryCodeCount {
		t.Fatalf("after regenerating: %+v", got)
	}
	if _, err := f.useRecovery(user, old[1]); apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_RECOVERY_CODE_INCORRECT {
		t.Fatalf("an old code after regenerating: %v", err)
	}
	if got := f.notices.take(); !slices.Equal(got, []string{"recovery_codes_regenerated"}) {
		t.Fatalf("notices %v", got)
	}
}

func TestPolicy(t *testing.T) {
	tests := map[string]struct {
		mode string
		totp bool
		ok   bool
	}{
		"off":                     {mode: "off", totp: true},
		"optional":                {mode: "optional", totp: true, ok: true},
		"required":                {mode: "required", totp: true, ok: true},
		"apps turned off":         {mode: "optional"},
		"required, apps disabled": {mode: "required"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			user := f.user("ada@example.com")
			f.setMFA(tc.mode, tc.totp)
			_, err := f.svc.BeginEnrollment(f.ctx, f.secret(), user.ID)
			if tc.ok {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED)
		})
	}
}

func TestUserCallerAssurance(t *testing.T) {
	f := newFixture(t)
	user := f.user("ada@example.com")
	stranger := f.user("eve@example.com")
	recent := f.clock.Now()

	_, err := f.svc.BeginEnrollment(f.ctx, f.userCaller(stranger, 1, recent), user.ID)
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	stale := f.userCaller(user, 1, recent.Add(-11*time.Minute))
	_, err = f.svc.BeginEnrollment(f.ctx, stale, user.ID)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)

	f.enroll(f.userCaller(user, 1, f.clock.Now()), user)

	aal1 := f.userCaller(user, 1, f.clock.Now())
	calls := map[string]func(identity.Caller) error{
		"begin": func(c identity.Caller) error {
			_, err := f.svc.BeginEnrollment(f.ctx, c, user.ID)
			return err
		},
		"regenerate": func(c identity.Caller) error {
			_, err := f.svc.Regenerate(f.ctx, c, user.ID)
			return err
		},
		"remove": func(c identity.Caller) error { return f.svc.Remove(f.ctx, c, user.ID) },
	}
	for _, name := range []string{"begin", "regenerate", "remove"} {
		t.Run(name, func(t *testing.T) {
			err := calls[name](aal1)
			wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)
			info, _ := errorDetails(t, err)
			if info.GetMetadata()["required_aal"] != "2" || info.GetMetadata()["max_age_seconds"] != "600" {
				t.Fatalf("metadata %v", info.GetMetadata())
			}
			if err := calls[name](f.userCaller(user, 2, f.clock.Now())); err != nil {
				t.Fatalf("at assurance 2: %v", err)
			}
		})
	}
}

func TestConfirmRaisesTheSession(t *testing.T) {
	f := newFixture(t)
	user := f.user("ada@example.com")
	signedIn := f.clock.Now()
	enrolling := f.userCaller(user, 1, signedIn)
	elsewhere := f.userCaller(user, 1, signedIn)

	f.enroll(enrolling, user)
	raised := f.reload(enrolling)
	if s := raised.Session; s.Aal != 2 || !slices.Equal(s.Amr, []string{"email", "otp", "mfa"}) || !s.AuthTime.Equal(signedIn) {
		t.Fatalf("the enrolling session: aal %d, amr %v, auth_time %v (signed in %v)", s.Aal, s.Amr, s.AuthTime, signedIn)
	}
	if got := f.reauthentications(raised.Session.ID); len(got) != 1 {
		t.Fatalf("session.reauthenticated events of the enrolling session: %v", got)
	} else {
		var detail struct {
			AMR []string `json:"amr"`
			AAL int      `json:"aal"`
		}
		if err := json.Unmarshal([]byte(got[0]), &detail); err != nil || detail.AAL != 2 || !slices.Equal(detail.AMR, []string{"email", "otp", "mfa"}) {
			t.Fatalf("session.reauthenticated detail %s (%v)", got[0], err)
		}
	}
	if s := f.reload(elsewhere).Session; s.Aal != 1 || len(f.reauthentications(s.ID)) != 0 {
		t.Fatalf("another session of the user was raised: aal %d", s.Aal)
	}

	if _, err := f.svc.Regenerate(f.ctx, raised, user.ID); err != nil {
		t.Fatalf("new recovery codes right after setup: %v", err)
	}
	_, err := f.svc.Regenerate(f.ctx, f.reload(elsewhere), user.ID)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)

	f.enroll(raised, user)
	if got := f.reauthentications(raised.Session.ID); len(got) != 1 {
		t.Fatalf("replacing the app at assurance 2 raised the session again: %v", got)
	}
	if err := f.svc.Remove(f.ctx, raised, user.ID); err != nil {
		t.Fatalf("removing the app right after setup: %v", err)
	}

	f.clock.Advance(time.Hour)
	_, err = f.svc.BeginEnrollment(f.ctx, f.reload(enrolling), user.ID)
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)

	backend := f.user("grace@example.com")
	f.enroll(f.secret(), backend)
	raisedAny, err := postgres.Strings(f.ctx, f.db, `SELECT id::TEXT FROM security_event WHERE type = 'session.reauthenticated' AND user_id = $1`, backend.ID)
	if err != nil || len(raisedAny) != 0 {
		t.Fatalf("a secret key's confirm raised a session: %v (%v)", raisedAny, err)
	}
}

func (f *fixture) lockEvents(user sqlc.EndUser) []map[string]any {
	f.t.Helper()
	rows, err := postgres.Strings(f.ctx, f.db, `SELECT detail::TEXT FROM security_event WHERE project_id = $1 AND user_id = $2 AND type = 'sign_in.locked' ORDER BY id`, f.project.ID, user.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	out := make([]map[string]any, len(rows))
	for i, row := range rows {
		if err := json.Unmarshal([]byte(row), &out[i]); err != nil {
			f.t.Fatal(err)
		}
	}
	return out
}

func TestThrottle(t *testing.T) {
	f := newFixture(t)
	user := f.user("ada@example.com")
	flowID := uuid.NewV7()
	record := func(factor string) error {
		return f.db.Tx(f.ctx, func(q *sqlc.Queries) error {
			return f.ids.RecordThrottleFailure(f.ctx, q, f.secret(), Throttled(user, factor, &flowID))
		})
	}
	check := func(factor string) error {
		return f.ids.CheckThrottle(f.ctx, f.db.Queries, f.secret(), Throttled(user, factor, &flowID))
	}
	fail := func(factor string, n int) {
		t.Helper()
		for range n {
			if check(factor) != nil {
				f.clock.Advance(15 * time.Minute)
			}
			if err := record(factor); err != nil {
				t.Fatal(err)
			}
		}
	}
	retryAfter := func(err error) *errdetails.RetryInfo {
		t.Helper()
		wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS)
		_, retry := errorDetails(t, err)
		return retry
	}

	fail(FactorTOTP, identity.ThrottleFreeFailures)
	if err := check(FactorTOTP); err != nil {
		t.Fatalf("after five failures: %v", err)
	}
	if got := f.lockEvents(user); len(got) != 0 {
		t.Fatalf("free failures wrote %v", got)
	}
	fail(FactorTOTP, 1)
	if got := retryAfter(check(FactorTOTP)).GetRetryDelay().AsDuration(); got != 30*time.Second {
		t.Fatalf("retry after %v, want 30s", got)
	}
	if err := check(FactorRecoveryCode); err != nil {
		t.Fatalf("a locked app locked recovery codes: %v", err)
	}
	locks := f.lockEvents(user)
	want := map[string]any{"factor": FactorTOTP, "failures": float64(6), "locked_until": f.clock.Now().Add(30 * time.Second).UTC().Format(time.RFC3339)}
	if len(locks) != 1 || !maps.Equal(locks[0], want) {
		t.Fatalf("lock events %v, want one %v", locks, want)
	}
	subjects, err := postgres.Strings(f.ctx, f.db, `SELECT subject || ' ' || factor FROM credential_throttle WHERE project_id = $1`, f.project.ID)
	if err != nil || !slices.Equal(subjects, []string{"user:" + user.ID.String() + " totp"}) {
		t.Fatalf("throttle rows %v, %v", subjects, err)
	}
	f.clock.Advance(30 * time.Second)
	if err := check(FactorTOTP); err != nil {
		t.Fatalf("after the lock: %v", err)
	}

	fail(FactorTOTP, identity.ThrottleHardLimit-identity.ThrottleFreeFailures-2)
	if got := retryAfter(check(FactorTOTP)).GetRetryDelay().AsDuration(); got != 15*time.Minute {
		t.Fatalf("the 99th failure: retry after %v, want 15m", got)
	}
	fail(FactorTOTP, 1)
	locks = f.lockEvents(user)
	if len(locks) != identity.ThrottleHardLimit-identity.ThrottleFreeFailures {
		t.Fatalf("%d lock events, want one per lock through the hard limit", len(locks))
	}
	if last := locks[len(locks)-1]; last["failures"] != float64(identity.ThrottleHardLimit) || last["locked_until"] != "" {
		t.Fatalf("the hard limit's event %v", last)
	}
	if retry := retryAfter(record(FactorTOTP)); retry != nil {
		t.Fatalf("a failure at the hard limit carries RetryInfo %v", retry)
	}
	if got := len(f.lockEvents(user)); got != len(locks) {
		t.Fatalf("a failure past the hard limit wrote another event (%d)", got)
	}
	f.clock.Advance(24 * time.Hour)
	if retry := retryAfter(check(FactorTOTP)); retry != nil {
		t.Fatalf("the hard stop carries RetryInfo %v", retry)
	}
	if pruned, err := f.ids.PruneThrottles(f.ctx, f.clock.Now()); err != nil || pruned != 0 {
		t.Fatalf("pruned %d, %v; the hard stop must stay", pruned, err)
	}

	fail(FactorRecoveryCode, identity.ThrottleFreeFailures+1)
	if retryAfter(check(FactorRecoveryCode)) == nil {
		t.Fatal("a locked recovery code carries no RetryInfo")
	}
	if err := f.db.Tx(f.ctx, func(q *sqlc.Queries) error {
		return f.ids.ClearThrottle(f.ctx, q, f.secret(), Throttled(user, FactorTOTP, nil))
	}); err != nil {
		t.Fatal(err)
	}
	if err := check(FactorTOTP); err != nil {
		t.Fatalf("after clearing: %v", err)
	}
	if check(FactorRecoveryCode) == nil {
		t.Fatal("clearing the app cleared recovery codes")
	}
}

func TestPruneQueries(t *testing.T) {
	f := newFixture(t)
	stale := f.user("stale@example.com")
	fresh := f.user("fresh@example.com")
	stopped := f.user("stopped@example.com")
	for _, u := range []sqlc.EndUser{stale, fresh} {
		if _, err := f.svc.BeginEnrollment(f.ctx, f.secret(), u.ID); err != nil {
			t.Fatal(err)
		}
	}
	failures := func(user sqlc.EndUser, n int) {
		t.Helper()
		if err := postgres.Exec(f.ctx, f.db, `INSERT INTO credential_throttle (project_id, subject, factor, failures, updated_at) VALUES ($1, $2, $3, $4, $5)`,
			f.project.ID, identity.UserSubject(user.ID), FactorTOTP, n, f.clock.Now()); err != nil {
			t.Fatal(err)
		}
	}
	failures(stale, 3)
	failures(stopped, identity.ThrottleHardLimit)
	f.clock.Advance(EnrollmentLifetime + time.Second)
	if _, err := f.svc.BeginEnrollment(f.ctx, f.secret(), fresh.ID); err != nil {
		t.Fatal(err)
	}
	failures(fresh, 1)

	enrollments, err := f.db.DeleteExpiredPendingTotpFactors(f.ctx, f.clock.Now())
	if err != nil || enrollments != 1 {
		t.Fatalf("pruned %d expired enrollments, %v; want 1", enrollments, err)
	}
	if _, err := f.db.GetPendingTotpFactorForUpdate(f.ctx, sqlc.GetPendingTotpFactorForUpdateParams{ProjectID: f.project.ID, UserID: fresh.ID}); err != nil {
		t.Fatalf("the live enrollment went too: %v", err)
	}

	f.clock.Advance(24*time.Hour - EnrollmentLifetime)
	throttles, err := f.ids.PruneThrottles(f.ctx, f.clock.Now())
	if err != nil || throttles != 1 {
		t.Fatalf("pruned %d throttles, %v; want only the stale one", throttles, err)
	}
	for user, want := range map[string]bool{"fresh": true, "stopped": true, "stale": false} {
		u := map[string]sqlc.EndUser{"fresh": fresh, "stopped": stopped, "stale": stale}[user]
		_, err := f.db.GetCredentialThrottle(f.ctx, sqlc.GetCredentialThrottleParams{ProjectID: f.project.ID, Subject: identity.UserSubject(u.ID), Factor: FactorTOTP})
		if (err == nil) != want {
			t.Fatalf("%s throttle kept = %v, want %v", user, err == nil, want)
		}
	}
}
