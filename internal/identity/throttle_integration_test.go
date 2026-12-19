//go:build integration

package identity_test

import (
	"errors"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

func retryInfo(t *testing.T, err error) *errdetails.RetryInfo {
	t.Helper()
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		t.Fatalf("%v is not a Connect error", err)
	}
	for _, detail := range connectErr.Details() {
		if message, err := connectproto.UnmarshalErrorDetail(detail); err == nil {
			if info, ok := message.(*errdetails.RetryInfo); ok {
				return info
			}
		}
	}
	return nil
}

func (f *fixture) concurrently(n int, fn func(q *sqlc.Queries) error) []error {
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = f.db.Tx(f.ctx, fn)
		})
	}
	close(start)
	wg.Wait()
	return errs
}

func tally(t *testing.T, errs []error, refusal emailauthnv1.ErrorReason) (passed, refused int) {
	t.Helper()
	for _, err := range errs {
		switch {
		case err == nil:
			passed++
		case apierr.ReasonOf(err) == refusal:
			refused++
		default:
			t.Fatalf("want nil or %v, got %v", refusal, err)
		}
	}
	return passed, refused
}

func (f *fixture) count(event string) int {
	f.t.Helper()
	return strings.Count(strings.Join(f.events(f.project), ","), event)
}

func TestThrottleConcurrentFailures(t *testing.T) {
	f := newFixture(t)
	c := f.publishable()
	throttled := identity.Throttled{Subject: identity.EmailSubject("target@example.com"), Factor: identity.ThrottlePassword, Email: "target@example.com"}
	if err := f.svc.CheckThrottle(f.ctx, f.db.Queries, c, throttled); err != nil {
		t.Fatal(err)
	}
	const guesses = 16
	counted, locked := tally(t, f.concurrently(guesses, func(q *sqlc.Queries) error {
		return f.svc.RecordThrottleFailure(f.ctx, q, c, throttled)
	}), emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS)
	if counted != identity.ThrottleFreeFailures+1 || locked != guesses-counted {
		t.Fatalf("%d guesses counted and %d refused, want the five free and the one that locks", counted, locked)
	}
	row, err := f.db.GetCredentialThrottle(f.ctx, sqlc.GetCredentialThrottleParams{ProjectID: f.project.ID, Subject: throttled.Subject, Factor: throttled.Factor})
	if err != nil || row.Failures != identity.ThrottleFreeFailures+1 {
		t.Fatalf("throttle row %+v, %v", row, err)
	}
	if n := f.count("sign_in.locked"); n != 1 {
		t.Fatalf("%d sign_in.locked events, want one", n)
	}
}

func TestThrottleSuccessAfterLock(t *testing.T) {
	f := newFixture(t)
	c := f.publishable()
	throttled := identity.Throttled{Subject: identity.EmailSubject("right@example.com"), Factor: identity.ThrottlePassword, Email: "right@example.com"}
	fail := func() error {
		return f.db.Tx(f.ctx, func(q *sqlc.Queries) error { return f.svc.RecordThrottleFailure(f.ctx, q, c, throttled) })
	}
	succeed := func() error {
		return f.db.Tx(f.ctx, func(q *sqlc.Queries) error { return f.svc.RecordThrottleSuccess(f.ctx, q, c, throttled) })
	}
	row := func() (sqlc.CredentialThrottle, error) {
		return f.db.GetCredentialThrottle(f.ctx, sqlc.GetCredentialThrottleParams{ProjectID: f.project.ID, Subject: throttled.Subject, Factor: throttled.Factor})
	}

	if err := succeed(); err != nil {
		t.Fatalf("a right answer with no throttle row: %v", err)
	}
	for range identity.ThrottleFreeFailures {
		if err := fail(); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.svc.CheckThrottle(f.ctx, f.db.Queries, c, throttled); err != nil {
		t.Fatalf("the right guess's check: %v", err)
	}
	if err := fail(); err != nil {
		t.Fatalf("the concurrent wrong guess that locks: %v", err)
	}
	err := succeed()
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS)
	if got := retryInfo(t, err).GetRetryDelay().AsDuration(); got <= 30*time.Second-time.Microsecond || got > 30*time.Second {
		t.Fatalf("retry after %v, want 30s", got)
	}
	if locked, err := row(); err != nil || locked.Failures != identity.ThrottleFreeFailures+1 {
		t.Fatalf("a refused right answer changed the row: %+v, %v", locked, err)
	}

	f.clock.Advance(30 * time.Second)
	if err := succeed(); err != nil {
		t.Fatalf("a right answer after the lock: %v", err)
	}
	if _, err := row(); !postgres.IsNotFound(err) {
		t.Fatalf("a right answer left the row: %v", err)
	}

	if err := postgres.Exec(f.ctx, f.db, "INSERT INTO credential_throttle (project_id, subject, factor, failures, updated_at) VALUES ($1, $2, $3, $4, $5)",
		f.project.ID, throttled.Subject, throttled.Factor, identity.ThrottleHardLimit, f.clock.Now()); err != nil {
		t.Fatal(err)
	}
	err = succeed()
	wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_TOO_MANY_ATTEMPTS)
	if retry := retryInfo(t, err); retry != nil {
		t.Fatalf("the hard limit carries RetryInfo %v", retry)
	}
}

func TestFailedProofWindowConcurrent(t *testing.T) {
	f := newFixture(t)
	rules := sqlc.AbuseRule{ProjectID: f.project.ID, FailedSignInsPerIpPerHour: 3}
	ip := netip.MustParseAddr("2001:db8:7:7::1")
	neighbor := netip.MustParseAddr("2001:db8:7:7:ffff::9")
	elsewhere := netip.MustParseAddr("2001:db8:7:8::1")

	const proofs = 12
	errs := f.concurrently(proofs, func(q *sqlc.Queries) error { return f.svc.CountFailedProof(f.ctx, q, rules, &ip) })
	counted, refused := tally(t, errs, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
	if counted != int(rules.FailedSignInsPerIpPerHour) || refused != proofs-counted {
		t.Fatalf("%d failed proofs counted and %d refused, want the limit of %d counted", counted, refused, rules.FailedSignInsPerIpPerHour)
	}
	for _, err := range errs {
		if err != nil && retryInfo(t, err) == nil {
			t.Fatalf("%v carries no RetryInfo", err)
		}
	}
	window := f.clock.Now().UTC().Truncate(time.Hour)
	if n, err := f.db.GetRateWindowCount(f.ctx, sqlc.GetRateWindowCountParams{ProjectID: f.project.ID, Key: "failed_proof:ip:2001:db8:7:7::/64", WindowStart: window}); err != nil || n != rules.FailedSignInsPerIpPerHour {
		t.Fatalf("the /64's window holds %d, %v", n, err)
	}

	wantReason(t, f.svc.CheckFailedProofs(f.ctx, f.db.Queries, rules, &neighbor), emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
	wantReason(t, f.svc.RecheckFailedProofs(f.ctx, f.db.Queries, rules, &neighbor), emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
	if err := f.svc.CheckFailedProofs(f.ctx, f.db.Queries, rules, &elsewhere); err != nil {
		t.Fatalf("another /64 shared the window: %v", err)
	}
	if err := f.svc.RecheckFailedProofs(f.ctx, f.db.Queries, rules, &elsewhere); err != nil {
		t.Fatalf("another /64 shared the window on recheck: %v", err)
	}
	f.clock.Advance(time.Hour)
	if err := f.svc.CheckFailedProofs(f.ctx, f.db.Queries, rules, &ip); err != nil {
		t.Fatalf("the next hour: %v", err)
	}
}

func TestRecheckFailedProofsWaitsForAFailure(t *testing.T) {
	f := newFixture(t)
	rules := sqlc.AbuseRule{ProjectID: f.project.ID, FailedSignInsPerIpPerHour: 2}
	ip := netip.MustParseAddr("198.51.100.77")
	if err := f.db.Tx(f.ctx, func(q *sqlc.Queries) error { return f.svc.CountFailedProof(f.ctx, q, rules, &ip) }); err != nil {
		t.Fatal(err)
	}

	counted := make(chan struct{})
	commit := make(chan struct{})
	failed := make(chan error, 1)
	go func() {
		failed <- f.db.Tx(f.ctx, func(q *sqlc.Queries) error {
			if err := f.svc.CountFailedProof(f.ctx, q, rules, &ip); err != nil {
				return err
			}
			close(counted)
			<-commit
			return nil
		})
	}()
	select {
	case <-counted:
	case err := <-failed:
		t.Fatalf("the uncommitted failure: %v", err)
	}
	rechecked := make(chan error, 1)
	go func() { rechecked <- f.svc.RecheckFailedProofs(f.ctx, f.db.Queries, rules, &ip) }()

	deadline := time.Now().Add(5 * time.Second)
	for {
		waiting, err := postgres.Strings(f.ctx, f.db, "SELECT pid::TEXT FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'")
		if err != nil {
			t.Fatal(err)
		}
		if len(waiting) > 0 {
			break
		}
		if time.Now().After(deadline) {
			close(commit)
			t.Fatalf("the recheck answered %v without waiting for the uncommitted failure", <-rechecked)
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(commit)
	if err := <-failed; err != nil {
		t.Fatal(err)
	}
	wantReason(t, <-rechecked, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
}

func TestChallengeWindows(t *testing.T) {
	f := newFixture(t)
	ipLimit := int32(2)
	if _, err := f.db.UpdateAbuseRules(f.ctx, sqlc.UpdateAbuseRulesParams{ProjectID: f.project.ID, ChallengesPerIpPerHour: &ipLimit}); err != nil {
		t.Fatal(err)
	}
	from := func(addr string) identity.Caller {
		ip := netip.MustParseAddr(addr)
		return identity.Caller{Project: f.project, Origin: securitylog.Origin{IP: &ip, UserAgent: "integration-test"}}
	}
	send := func(c identity.Caller, email string) error {
		_, err := f.create(c, flow.CreateParams{Email: email})
		return err
	}
	window := func(key string) int {
		t.Helper()
		n, err := f.db.GetRateWindowCount(f.ctx, sqlc.GetRateWindowCountParams{ProjectID: f.project.ID, Key: key, WindowStart: f.clock.Now().UTC().Truncate(time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		return int(n)
	}
	refused := func(err error) {
		t.Helper()
		wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
	}

	attacker := from("198.51.100.1")
	for range ipLimit {
		if err := send(attacker, "victim@example.com"); err != nil {
			t.Fatal(err)
		}
	}
	for range 5 {
		refused(send(attacker, "victim@example.com"))
	}
	if n := window("email:victim@example.com"); n != int(ipLimit) {
		t.Fatalf("sends refused for their IP address counted for the address: %d", n)
	}
	for _, addr := range []string{"198.51.100.2", "198.51.100.2", "198.51.100.3"} {
		if err := send(from(addr), "victim@example.com"); err != nil {
			t.Fatalf("the victim's own sign-in from %s: %v", addr, err)
		}
	}
	refused(send(from("198.51.100.3"), "victim@example.com"))
	if n := window("ip:198.51.100.3"); n != 1 {
		t.Fatalf("a send refused for its address counted for its IP address: %d", n)
	}
	if n := f.count("sign_in.blocked"); n != 6 {
		t.Fatalf("%d sign_in.blocked events, want one per refusal", n)
	}

	for i, addr := range []string{"2001:db8:1:2::1", "2001:db8:1:2:ffff:ffff:ffff:fffe"} {
		if err := send(from(addr), "v6-"+string(rune('a'+i))+"@example.com"); err != nil {
			t.Fatal(err)
		}
	}
	refused(send(from("2001:db8:1:2::3"), "v6-c@example.com"))
	if err := send(from("2001:db8:1:3::1"), "v6-d@example.com"); err != nil {
		t.Fatalf("another /64 shared the window: %v", err)
	}
	if n := window("ip:2001:db8:1:2::/64"); n != int(ipLimit) {
		t.Fatalf("the /64's window holds %d", n)
	}
}

func TestZeroTurnsWindowsOff(t *testing.T) {
	f := newFixture(t)
	zero := int32(0)
	rules, err := f.db.UpdateAbuseRules(f.ctx, sqlc.UpdateAbuseRulesParams{ProjectID: f.project.ID, ChallengesPerEmailPerHour: &zero, ChallengesPerIpPerHour: &zero, FailedSignInsPerIpPerHour: &zero})
	if err != nil {
		t.Fatal(err)
	}
	ip := netip.MustParseAddr("198.51.100.9")
	caller := identity.Caller{Project: f.project, Origin: securitylog.Origin{IP: &ip, UserAgent: "integration-test"}}
	for i := range 40 {
		if _, err := f.create(caller, flow.CreateParams{Email: "unlimited@example.com"}); err != nil {
			t.Fatalf("send %d: %v", i+1, err)
		}
		if err := f.db.Tx(f.ctx, func(q *sqlc.Queries) error { return f.svc.CountFailedProof(f.ctx, q, rules, &ip) }); err != nil {
			t.Fatalf("failed proof %d: %v", i+1, err)
		}
	}
	if err := f.svc.CheckFailedProofs(f.ctx, f.db.Queries, rules, &ip); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RecheckFailedProofs(f.ctx, f.db.Queries, rules, &ip); err != nil {
		t.Fatal(err)
	}
	window := f.clock.Now().UTC().Truncate(time.Hour)
	for _, key := range []string{"email:unlimited@example.com", "ip:198.51.100.9", "failed_proof:ip:198.51.100.9"} {
		if n, err := f.db.GetRateWindowCount(f.ctx, sqlc.GetRateWindowCountParams{ProjectID: f.project.ID, Key: key, WindowStart: window}); err != nil || n != 0 {
			t.Fatalf("the turned-off window %s holds %d, %v", key, n, err)
		}
	}
}
