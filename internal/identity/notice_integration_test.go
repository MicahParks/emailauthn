//go:build integration

package identity_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/abuse"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/janitor"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
	"github.com/MicahParks/emailauthn/internal/project"
	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	chromeMac = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	safariIOS = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1"
)

func (f *fixture) browser(userAgent string) identity.Caller {
	c := f.publishable()
	c.Origin.UserAgent = userAgent
	return c
}

func (f *fixture) notices(p sqlc.Project, to string) []sqlc.EmailMessage {
	f.t.Helper()
	rows, err := f.db.ListEmailMessages(f.ctx, sqlc.ListEmailMessagesParams{ProjectID: p.ID, ToContains: to, Statuses: []string{}, RowLimit: 100})
	if err != nil {
		f.t.Fatal(err)
	}
	var out []sqlc.EmailMessage
	for _, row := range rows {
		if row.Purpose != identity.PurposeSecurityNotice {
			continue
		}
		message, err := f.db.GetEmailMessage(f.ctx, sqlc.GetEmailMessageParams{ProjectID: p.ID, ID: row.ID})
		if err != nil {
			f.t.Fatal(err)
		}
		out = append(out, message)
	}
	return out
}

func (f *fixture) queue(queue func(q *sqlc.Queries) (*identity.Outbound, error)) *identity.Outbound {
	f.t.Helper()
	var notice *identity.Outbound
	if err := f.db.Tx(f.ctx, func(q *sqlc.Queries) error {
		var err error
		notice, err = queue(q)
		return err
	}); err != nil {
		f.t.Fatal(err)
	}
	f.svc.SendNotices(f.ctx, notice)
	return notice
}

func TestSecurityNotices(t *testing.T) {
	f := newFixture(t)
	user := f.signIn(f.publishable(), "nadia@example.com").User
	c := f.browser(chromeMac)
	tests := map[string]struct {
		queue   func(q *sqlc.Queries) (*identity.Outbound, error)
		to      string
		locale  string
		subject string
		says    []string
	}{
		"password changed": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueuePasswordChangedNotice(f.ctx, q, c, user, "")
			},
			subject: "Your Acme password was changed",
		},
		"password removed": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueuePasswordRemovedNotice(f.ctx, q, c, user, "")
			},
			subject: "Your Acme password was removed",
		},
		"address added": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueueEmailAddedNotice(f.ctx, q, c, user, "", "second.address@example.org")
			},
			subject: "An email address was added to your Acme account",
			says:    []string{"s•••@example.org was added"},
		},
		"address removed": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueueEmailRemovedNotice(f.ctx, q, c, user, "", "second.address@example.org")
			},
			subject: "An email address was removed from your Acme account",
			says:    []string{"s•••@example.org was removed"},
		},
		"address changed": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueueEmailChangedNotice(f.ctx, q, c, user, "", "previous@example.net", "second.address@example.org")
			},
			to:      "previous@example.net",
			subject: "The email for your Acme account was changed",
			says:    []string{"is now s•••@example.org", "removed from your account"},
		},
		"primary address changed": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueuePrimaryEmailChangedNotice(f.ctx, q, c, user, "", "previous@example.net", "second.address@example.org")
			},
			to:      "previous@example.net",
			subject: "The primary email for your Acme account was changed",
			says:    []string{"is now s•••@example.org"},
		},
		"authenticator app added": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueueTOTPEnrolledNotice(f.ctx, q, c, user, "")
			},
			subject: "An authenticator app was added to your Acme account",
		},
		"authenticator app removed": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueueTOTPRemovedNotice(f.ctx, q, c, user, "")
			},
			subject: "The authenticator app was removed from your Acme account",
		},
		"recovery code used": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueueRecoveryCodeUsedNotice(f.ctx, q, c, user, "", 0)
			},
			subject: "A recovery code was used on your Acme account",
			says:    []string{"Recovery codes left: 0"},
		},
		"recovery codes regenerated": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueueRecoveryCodesRegeneratedNotice(f.ctx, q, c, user, "")
			},
			subject: "New recovery codes were created for your Acme account",
		},
		"passkey added": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueuePasskeyAddedNotice(f.ctx, q, c, user, "", "Nadia's MacBook")
			},
			subject: "A passkey was added to your Acme account",
			says:    []string{"Passkey: Nadia's MacBook"},
		},
		"passkey removed, in French": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueuePasskeyRemovedNotice(f.ctx, q, c, user, "fr-CA", "YubiKey")
			},
			locale:  "fr",
			subject: "Une clé d'accès a été retirée de votre compte Acme",
			says:    []string{"Clé d'accès: YubiKey", "Appareil: Chrome sur macOS", "Adresse IP: 203.0.113.9"},
		},
		"social identity linked": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueueSocialLinkedNotice(f.ctx, q, c, user, "", "GitHub")
			},
			subject: "GitHub was connected to your Acme account",
			says:    []string{"You can now sign in with GitHub."},
		},
		"social identity unlinked": {
			queue: func(q *sqlc.Queries) (*identity.Outbound, error) {
				return f.svc.QueueSocialUnlinkedNotice(f.ctx, q, c, user, "", "GitHub")
			},
			subject: "GitHub was disconnected from your Acme account",
			says:    []string{"You can no longer sign in with GitHub."},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			to, locale := tc.to, tc.locale
			if to == "" {
				to = user.Email
			}
			if locale == "" {
				locale = "en"
				tc.says = append(tc.says, "Device: Chrome on macOS", "IP address: 203.0.113.9", "If this was you, there's nothing more to do.")
			}
			before := len(f.notices(f.project, to))
			if f.queue(tc.queue) == nil {
				t.Fatal("no notice was queued")
			}
			sent := f.notices(f.project, to)
			if len(sent) != before+1 {
				t.Fatalf("%d notices to %s, want %d", len(sent), to, before+1)
			}
			m := sent[0]
			if m.Preset != "notice" || m.Status != "captured" || m.Subject != tc.subject || m.Locale != locale || m.ToAddress != to {
				t.Errorf("row = preset %s, status %s, subject %q, locale %s, to %s", m.Preset, m.Status, m.Subject, m.Locale, m.ToAddress)
			}
			if m.EndUserID == nil || *m.EndUserID != user.ID || m.ChallengeID != nil || m.Code != nil || m.Link != nil {
				t.Error("the row does not name its user, or carries a challenge, a code, or a link")
			}
			if m.Html == nil || m.TextBody == nil {
				t.Fatal("a captured notice keeps no body")
			}
			for _, s := range append(tc.says, "UTC") {
				if !strings.Contains(*m.TextBody, s) {
					t.Errorf("the text part does not say %q:\n%s", s, *m.TextBody)
				}
			}
			if !strings.Contains(*m.Html, "<title>"+strings.ReplaceAll(tc.subject, "'", "&#39;")+"</title>") {
				t.Error("the HTML is not this notice's")
			}
			received := strings.ToLower(*m.Html + *m.TextBody + m.Subject)
			if strings.Contains(received, "emailauthn") || strings.Contains(received, "second.address") {
				t.Error("the notice names EmailAuthn, or shows an address unmasked")
			}
		})
	}
	events := f.events(f.project)
	if got := events[len(events)-1]; got != "email.sent" {
		t.Errorf("the last event is %s, want the captured notice's email.sent", got)
	}
}

func TestSecurityNoticeGates(t *testing.T) {
	f := newFixture(t)
	user := f.signIn(f.publishable(), "nadia@example.com").User
	passwordChanged := func(c identity.Caller) func(q *sqlc.Queries) (*identity.Outbound, error) {
		return func(q *sqlc.Queries) (*identity.Outbound, error) {
			return f.svc.QueuePasswordChangedNotice(f.ctx, q, c, user, "")
		}
	}

	t.Run("a new device says nothing unless the project turns it on", func(t *testing.T) {
		notice := f.queue(func(q *sqlc.Queries) (*identity.Outbound, error) {
			return f.svc.QueueNewDeviceNotice(f.ctx, q, f.browser(chromeMac), user, "")
		})
		if notice != nil || len(f.notices(f.project, user.Email)) != 0 {
			t.Fatal("a new-device notice went with new_device_notices off")
		}
	})

	t.Run("a backend's own origin is not shown", func(t *testing.T) {
		if f.queue(passwordChanged(f.secret())) == nil {
			t.Fatal("no notice was queued")
		}
		text := *f.notices(f.project, user.Email)[0].TextBody
		if strings.Contains(text, "Device") || strings.Contains(text, "IP address") || !strings.Contains(text, "When: ") {
			t.Errorf("a secret key's notice shows its origin, or no time:\n%s", text)
		}
	})

	t.Run("a browser a backend forwards is shown", func(t *testing.T) {
		c := f.secret()
		c.Origin.UserAgent = safariIOS
		if f.queue(passwordChanged(c)) == nil {
			t.Fatal("no notice was queued")
		}
		text := *f.notices(f.project, user.Email)[0].TextBody
		if !strings.Contains(text, "Device: Safari on iOS\nIP address: 203.0.113.9\n") {
			t.Errorf("the forwarded device is missing:\n%s", text)
		}
	})

	t.Run("an app shows its address alone", func(t *testing.T) {
		if f.queue(passwordChanged(f.publishable())) == nil {
			t.Fatal("no notice was queued")
		}
		text := *f.notices(f.project, user.Email)[0].TextBody
		if strings.Contains(text, "Device") || !strings.Contains(text, "IP address: 203.0.113.9") {
			t.Errorf("an unrecognized User-Agent is shown, or the address is not:\n%s", text)
		}
	})

	t.Run("a suppressed address is not written to", func(t *testing.T) {
		if _, err := f.db.UpsertSuppression(f.ctx, sqlc.UpsertSuppressionParams{ProjectID: f.project.ID, Email: user.Email, Reason: "bounce"}); err != nil {
			t.Fatal(err)
		}
		before := len(f.notices(f.project, user.Email))
		if f.queue(passwordChanged(f.browser(chromeMac))) != nil || len(f.notices(f.project, user.Email)) != before {
			t.Fatal("a notice went to a suppressed address")
		}
		err := f.db.Tx(f.ctx, func(q *sqlc.Queries) error {
			_, err := f.svc.QueueInvitationEmail(f.ctx, q, f.secret(), user, "", "https://app.example.com/welcome")
			return err
		})
		wantReason(t, err, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_SUPPRESSED)
	})

	t.Run("another project's suppression list does not apply", func(t *testing.T) {
		other := f.caller(f.other, false)
		otherUser := f.signIn(other, "nadia@example.com").User
		notice := f.queue(func(q *sqlc.Queries) (*identity.Outbound, error) {
			return f.svc.QueueTOTPEnrolledNotice(f.ctx, q, other, otherUser, "")
		})
		if notice == nil || len(f.notices(f.other, otherUser.Email)) != 1 {
			t.Fatal("the other project's user got no notice")
		}
	})
}

type outbox struct {
	mu       sync.Mutex
	sent     []mail.Message
	canceled bool
	err      error
}

func (o *outbox) Send(ctx context.Context, m mail.Message) (string, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.canceled = o.canceled || ctx.Err() != nil
	if o.err != nil {
		return "", o.err
	}
	o.sent = append(o.sent, m)
	return "provider-" + m.ID, nil
}

func TestNoticeDelivery(t *testing.T) {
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
	out := &outbox{}
	svc := identity.New(identity.Options{
		Logger:       slog.New(slog.DiscardHandler),
		DB:           db,
		Keys:         keys,
		Guard:        abuse.NewGuard(keys, nil),
		Renderer:     renderer,
		SystemSender: out,
		APIURL:       "https://auth.example.com/api",
		Now:          time.Now,
	})
	f := &fixture{t: t, ctx: ctx, db: db, svc: svc}
	var system sqlc.Project
	var user sqlc.EndUser
	if err := db.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		if system, err = project.Provision(ctx, q, svc, "Console", true); err != nil {
			return err
		}
		user, err = svc.InsertUser(ctx, q, identity.Caller{Project: system, Trusted: true}, identity.NewUser{Email: "admin@example.com", EmailVerified: true, Source: identity.SourceAPI})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	c := f.caller(system, false)
	c.Origin.UserAgent = chromeMac
	queue := func() *identity.Outbound {
		t.Helper()
		var notice *identity.Outbound
		if err := db.Tx(ctx, func(q *sqlc.Queries) error {
			var err error
			notice, err = svc.QueuePasskeyAddedNotice(ctx, q, c, user, "", "YubiKey")
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if notice == nil {
			t.Fatal("no notice was queued")
		}
		return notice
	}

	notice := queue()
	pending := f.notices(system, user.Email)[0]
	if pending.Status != "pending" || pending.Html != nil || pending.TextBody != nil || len(out.sent) != 0 {
		t.Fatalf("before the commit's send: status %s, %d sent; want a pending row with no body kept and nothing sent", pending.Status, len(out.sent))
	}
	if got := f.events(system); len(got) != 0 && got[len(got)-1] == "email.sent" {
		t.Fatal("email.sent was written before the provider took the notice")
	}

	gone, cancel := context.WithCancel(ctx)
	cancel()
	svc.SendNotices(gone, nil, notice, nil)
	svc.DrainEmail(ctx)
	sent := f.notices(system, user.Email)[0]
	if sent.Status != "sent" || sent.ProviderMessageID != "provider-"+sent.ID.String() {
		t.Fatalf("after the send: status %s, provider ID %q", sent.Status, sent.ProviderMessageID)
	}
	if out.canceled {
		t.Error("the notice was sent on the request's canceled context")
	}
	if len(out.sent) != 1 || out.sent[0].To != user.Email || out.sent[0].ID != sent.ID.String() ||
		out.sent[0].Subject != "A passkey was added to your Console account" ||
		!strings.Contains(out.sent[0].HTML, "YubiKey") || !strings.Contains(out.sent[0].Text, "Passkey: YubiKey") {
		t.Fatalf("the provider got %+v", out.sent)
	}
	if got := f.events(system); got[len(got)-1] != "email.sent" {
		t.Errorf("events = %v, want email.sent last", got)
	}

	out.err = errors.New("the provider is down")
	svc.SendNotices(ctx, queue())
	svc.DrainEmail(ctx)
	failed := f.notices(system, user.Email)[0]
	if failed.Status != "failed" || failed.StatusDetail != "the provider is down" || len(out.sent) != 1 {
		t.Fatalf("after a refused send: status %s, detail %q", failed.Status, failed.StatusDetail)
	}
	if got := f.events(system); got[len(got)-1] != "email.failed" {
		t.Errorf("events = %v, want email.failed last", got)
	}

	svc.SendNotices(ctx)
	svc.SendNotices(ctx, nil)
}

func TestAddressNotices(t *testing.T) {
	f := newFixture(t)
	f.allowSeveralEmails()
	user := f.signIn(f.publishable(), "nadia@example.com").User
	c := f.secret()
	last := func(to string) sqlc.EmailMessage {
		t.Helper()
		sent := f.notices(f.project, to)
		if len(sent) == 0 {
			t.Fatalf("no notice went to %s", to)
		}
		return sent[0]
	}
	count := func() int {
		return len(f.notices(f.project, "@"))
	}

	second, err := f.svc.CreateUserEmail(f.ctx, c, user.ID, "second@example.com", false)
	if err != nil {
		t.Fatal(err)
	}
	if m := last("nadia@example.com"); count() != 1 || m.Subject != "An email address was added to your Acme account" || !strings.Contains(*m.TextBody, "s•••@example.com was added") {
		t.Fatalf("adding a verified address: %d notices, the last %q", count(), m.Subject)
	}

	if _, err := f.svc.SetPrimaryUserEmail(f.ctx, c, user.ID, second.ID); err != nil {
		t.Fatal(err)
	}
	if m := last("nadia@example.com"); count() != 2 || m.Subject != "The primary email for your Acme account was changed" || !strings.Contains(*m.TextBody, "is now s•••@example.com") {
		t.Fatalf("changing the primary: %d notices, the last %q", count(), m.Subject)
	}
	if _, err := f.svc.SetPrimaryUserEmail(f.ctx, c, user.ID, second.ID); err != nil {
		t.Fatal(err)
	}
	if count() != 2 {
		t.Fatal("making the primary address primary again sent a notice")
	}

	addresses, err := f.svc.UserEmails(f.ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range addresses {
		if address.IsPrimary {
			continue
		}
		if err := f.svc.DeleteUserEmail(f.ctx, c, user.ID, address.ID); err != nil {
			t.Fatal(err)
		}
	}
	if m := last("second@example.com"); count() != 3 || m.Subject != "An email address was removed from your Acme account" || !strings.Contains(*m.TextBody, "n•••@example.com was removed") {
		t.Fatalf("removing an address: %d notices, the last %q", count(), m.Subject)
	}

	if _, err := f.svc.CreateUserEmail(f.ctx, c, user.ID, "third@example.com", true); err != nil {
		t.Fatal(err)
	}
	if m := last("second@example.com"); count() != 4 || m.Subject != "The primary email for your Acme account was changed" || !strings.Contains(*m.TextBody, "is now t•••@example.com") {
		t.Fatalf("adding an address as the primary: %d notices, the last %q; want the one notice, to the old primary", count(), m.Subject)
	}

	prove := func(intent, address string) {
		t.Helper()
		started, err := f.create(c, flow.CreateParams{Intent: intent, Email: address, UserID: &user.ID, Locale: "es"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.enter(c, started, *f.lastEmail(f.project, address).Code); err != nil {
			t.Fatal(err)
		}
	}
	prove(flow.IntentVerifyEmail, "fourth@example.com")
	if m := last("third@example.com"); count() != 5 || m.Locale != "es" || m.Subject != "Se ha añadido una dirección de correo a su cuenta de Acme" || !strings.Contains(*m.TextBody, "f•••@example.com") {
		t.Fatalf("verifying a new address in a flow: %d notices, the last %q in %s", count(), m.Subject, m.Locale)
	}
	prove(flow.IntentVerifyEmail, "fourth@example.com")
	if count() != 5 {
		t.Fatal("verifying an address that was already verified sent a notice")
	}
	prove(flow.IntentChangeEmail, "fifth@example.com")
	if m := last("third@example.com"); count() != 6 || m.Subject != "Se ha cambiado el correo de su cuenta de Acme" || !strings.Contains(*m.TextBody, "f•••@example.com") {
		t.Fatalf("changing the address in a flow: %d notices, the last %q", count(), m.Subject)
	}
	if _, err := f.svc.ChangeUserEmail(f.ctx, c, user.ID, "sixth@example.com"); err != nil {
		t.Fatal(err)
	}
	if m := last("fifth@example.com"); count() != 7 || m.Subject != "The email for your Acme account was changed" || !strings.Contains(*m.TextBody, "is now s•••@example.com") {
		t.Fatalf("changing the address with the secret key: %d notices, the last %q", count(), m.Subject)
	}
}

func TestNewDevice(t *testing.T) {
	f := newFixture(t)
	signIn := func(c identity.Caller, email string) (newDevice bool) {
		t.Helper()
		started, err := f.create(c, flow.CreateParams{Email: email})
		if err != nil {
			t.Fatal(err)
		}
		done, err := f.enter(c, started, *f.lastEmail(c.Project, email).Code)
		if err != nil {
			t.Fatal(err)
		}
		events, err := f.db.ListSecurityEventsForFlow(f.ctx, &done.Flow.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range events {
			if event.Type != "sign_in.succeeded" {
				continue
			}
			var detail struct {
				NewDevice *bool `json:"new_device"`
			}
			if err := json.Unmarshal(event.Detail, &detail); err != nil || detail.NewDevice == nil {
				t.Fatalf("sign_in.succeeded has no new_device: %s (%v)", event.Detail, err)
			}
			return *detail.NewDevice
		}
		t.Fatal("the flow wrote no sign_in.succeeded")
		return false
	}
	laptop, phone := f.browser(chromeMac), f.browser(safariIOS)
	steps := []struct {
		name   string
		caller identity.Caller
		wait   time.Duration
		want   bool
	}{
		{name: "the sign-in that creates the user", caller: laptop},
		{name: "the same device again", caller: laptop},
		{name: "another device", caller: phone, want: true},
		{name: "the first device within 90 days", caller: laptop, wait: 89 * 24 * time.Hour},
		{name: "a device not seen in 90 days", caller: phone, wait: 2 * 24 * time.Hour, want: true},
		{name: "the same device in another project", caller: func() identity.Caller {
			c := f.caller(f.other, false)
			c.Origin.UserAgent = chromeMac
			return c
		}()},
	}
	for _, step := range steps {
		f.clock.Advance(step.wait)
		if got := signIn(step.caller, "nadia@example.com"); got != step.want {
			t.Fatalf("%s: new_device = %v, want %v", step.name, got, step.want)
		}
	}
	if sent := f.notices(f.project, "nadia@example.com"); len(sent) != 0 {
		t.Fatalf("%d new-device notices went with new_device_notices off", len(sent))
	}

	sweep := func() {
		(&janitor.Janitor{Logger: slog.New(slog.DiscardHandler), DB: f.db, Identities: f.svc, Now: f.clock.Now}).Sweep(f.ctx)
	}
	left := func() int64 {
		t.Helper()
		var removed int64
		err := f.db.Tx(f.ctx, func(q *sqlc.Queries) error {
			var err error
			if removed, err = q.DeleteKnownDevicesBefore(f.ctx, f.clock.Now().Add(time.Hour)); err != nil {
				return err
			}
			return errors.New("roll back")
		})
		if err == nil || err.Error() != "roll back" {
			t.Fatal(err)
		}
		return removed
	}
	f.clock.Advance(100 * 24 * time.Hour)
	sweep()
	if got := left(); got != 3 {
		t.Fatalf("%d known devices 100 days after the last sign-in, want all 3 kept", got)
	}
	f.clock.Advance(81 * 24 * time.Hour)
	sweep()
	if got := left(); got != 0 {
		t.Fatalf("%d known devices 181 days after the last sign-in, want them pruned", got)
	}
}

func TestInvitationEmail(t *testing.T) {
	f := newFixture(t)
	const link = "https://app.example.com/welcome?invited=1"
	var user sqlc.EndUser
	invite := func(locale string) sqlc.EmailMessage {
		t.Helper()
		var invitation *identity.Outbound
		if err := f.db.Tx(f.ctx, func(q *sqlc.Queries) error {
			var err error
			if user.Email == "" {
				if user, err = f.svc.InsertUser(f.ctx, q, f.secret(), identity.NewUser{Email: "guest@example.com", Source: identity.SourceAPI}); err != nil {
					return err
				}
			}
			invitation, err = f.svc.QueueInvitationEmail(f.ctx, q, f.secret(), user, locale, link)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.Send(f.ctx, f.secret(), invitation); err != nil {
			t.Fatal(err)
		}
		return f.lastEmail(f.project, "guest@example.com")
	}

	m := invite("de-AT")
	if m.Purpose != identity.PurposeInvitation || m.Preset != "link_only" || m.Status != "captured" || m.Locale != "de" || m.Subject != "Sie wurden zu Acme eingeladen" {
		t.Fatalf("row = purpose %s, preset %s, status %s, locale %s, subject %q", m.Purpose, m.Preset, m.Status, m.Locale, m.Subject)
	}
	if m.EndUserID == nil || *m.EndUserID != user.ID || m.Code != nil || m.Link == nil || *m.Link != link {
		t.Fatal("the row does not name its user and link, or carries a code")
	}
	if !strings.Contains(*m.Html, `href="`+link+`"`) || !strings.Contains(*m.Html, "Einladung annehmen") || !strings.Contains(*m.TextBody, link) {
		t.Fatalf("the invitation does not carry its link and button:\n%s", *m.TextBody)
	}

	custom, err := json.Marshal(emailtmpl.Copy{Subject: "Join the {product} beta", ButtonLabel: "Open {product}", CodeCaption: "Your code", ExpiryNote: "Expires soon."})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.UpsertTemplateCopy(f.ctx, sqlc.UpsertTemplateCopyParams{ProjectID: f.project.ID, Locale: "en", Purpose: identity.PurposeInvitation, Strings: custom}); err != nil {
		t.Fatal(err)
	}
	m = invite("")
	if m.Subject != "Join the Acme beta" || !strings.Contains(*m.Html, "Open Acme") || !strings.Contains(*m.TextBody, "You've been invited to join Acme.") {
		t.Fatalf("the project's copy was not used over the built-in copy: %q\n%s", m.Subject, *m.TextBody)
	}
	if strings.Contains(*m.TextBody, "Your code") || strings.Contains(*m.TextBody, "Expires soon.") || strings.Contains(strings.ToLower(*m.Html+*m.TextBody), "emailauthn") {
		t.Fatalf("an invitation shows a string it does not have, or names EmailAuthn:\n%s", *m.TextBody)
	}
	if got := f.events(f.project); got[len(got)-1] != "email.sent" {
		t.Errorf("events = %v, want email.sent last", got)
	}
}
