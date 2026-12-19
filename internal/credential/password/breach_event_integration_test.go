//go:build integration

package password_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/abuse"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/password"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
	"github.com/MicahParks/emailauthn/internal/project"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

func TestBreachedPasswordIsRecorded(t *testing.T) {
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
	now := time.Now()
	svc := identity.New(identity.Options{
		Logger:   slog.New(slog.DiscardHandler),
		DB:       db,
		Keys:     keys,
		Guard:    abuse.NewGuard(keys, nil),
		Renderer: renderer,
		APIURL:   "https://auth.example.com/api",
		Now:      func() time.Time { return now },
	})
	var p sqlc.Project
	if err := db.Tx(ctx, func(q *sqlc.Queries) error {
		p, err = project.Provision(ctx, q, svc, "Acme", false)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := postgres.Exec(ctx, db, "UPDATE sign_in_policy SET password_enabled = true, password_breach_check = true WHERE project_id = $1", p.ID); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(&rangeStub{})
	defer srv.Close()
	defer password.UseBreach(&password.Breach{Client: srv.Client(), URL: srv.URL})()
	passwords := password.New(svc)

	ip := netip.MustParseAddr("203.0.113.9")
	origin := securitylog.Origin{IP: &ip, UserAgent: "integration-test"}
	keyID := uuid.NewV7()
	newUser := func(t *testing.T, address string) sqlc.EndUser {
		t.Helper()
		user, err := svc.CreateUser(ctx, identity.Caller{Project: p, Trusted: true, Origin: origin}, identity.UserFields{}, address, true)
		if err != nil {
			t.Fatal(err)
		}
		return user
	}
	set := func(caller identity.Caller, ch password.Change, value string, commit bool) (error, error) {
		policy, err := svc.Policy(ctx, db.Queries, p.ID)
		if err != nil {
			return nil, err
		}
		if ch.New, err = passwords.Prepare(ctx, caller, policy, ch.User, value); err != nil {
			return nil, err
		}
		var denied error
		err = db.Tx(ctx, func(q *sqlc.Queries) error {
			_, _, err := passwords.Set(ctx, q, caller, policy, ch)
			if commit && password.Recorded(err) {
				denied = err
				return nil
			}
			return err
		})
		return denied, err
	}
	eventsOf := func(t *testing.T, user sqlc.EndUser) []sqlc.SecurityEvent {
		t.Helper()
		events, err := db.ListSecurityEvents(ctx, sqlc.ListSecurityEventsParams{ProjectIds: []uuid.UUID{p.ID}, UserID: &user.ID, TypePrefix: "password.", RowLimit: 100})
		if err != nil {
			t.Fatal(err)
		}
		return events
	}

	tests := map[string]struct {
		address   string
		event     emailauthnv1.EventType
		caller    func(user *sqlc.EndUser) identity.Caller
		flow      bool
		wantType  string
		wantActor func(user sqlc.EndUser) (string, uuid.UUID)
	}{
		"set by a secret key": {
			address: "set@example.com",
			event:   emailauthnv1.EventType_EVENT_TYPE_PASSWORD_SET,
			caller: func(*sqlc.EndUser) identity.Caller {
				o := origin
				o.APIKeyID = &keyID
				return identity.Caller{Project: p, Trusted: true, Origin: o}
			},
			wantType:  "password.set",
			wantActor: func(sqlc.EndUser) (string, uuid.UUID) { return "api_key", keyID },
		},
		"changed by the user": {
			address: "changed@example.com",
			event:   emailauthnv1.EventType_EVENT_TYPE_PASSWORD_CHANGED,
			caller: func(user *sqlc.EndUser) identity.Caller {
				return identity.Caller{Project: p, Origin: origin, User: user}
			},
			wantType:  "password.changed",
			wantActor: func(user sqlc.EndUser) (string, uuid.UUID) { return "user", user.ID },
		},
		"reset in a flow": {
			address:   "reset@example.com",
			event:     emailauthnv1.EventType_EVENT_TYPE_PASSWORD_RESET,
			caller:    func(*sqlc.EndUser) identity.Caller { return identity.Caller{Project: p, Origin: origin} },
			flow:      true,
			wantType:  "password.reset",
			wantActor: func(user sqlc.EndUser) (string, uuid.UUID) { return "user", user.ID },
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			user := newUser(t, tc.address)
			ch := password.Change{User: user, Event: tc.event}
			var flowID uuid.UUID
			if tc.flow {
				flowID = uuid.NewV7()
				ch.FlowID = &flowID
			}
			denied, err := set(tc.caller(&user), ch, breachedPassword, true)
			if err != nil {
				t.Fatalf("the caller's transaction failed: %v", err)
			}
			if !password.Recorded(denied) || connect.CodeOf(denied) != connect.CodeInvalidArgument || apierr.ReasonOf(denied) != emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_BREACHED {
				t.Fatalf("denied with %v", denied)
			}
			if cred, err := passwords.Credential(ctx, db.Queries, p.ID, user.ID); err != nil || cred != nil {
				t.Fatalf("a refused password was stored: %v (%v)", cred, err)
			}
			events := eventsOf(t, user)
			if len(events) != 1 {
				t.Fatalf("%d password events, want 1", len(events))
			}
			e := events[0]
			if e.Type != tc.wantType || e.Outcome != "failure" || e.Reason != "password_breached" {
				t.Fatalf("event %s %s %q, want %s failure password_breached", e.Type, e.Outcome, e.Reason, tc.wantType)
			}
			wantKind, wantID := tc.wantActor(user)
			if e.ActorKind != wantKind || e.ActorID == nil || *e.ActorID != wantID {
				t.Fatalf("actor %s %v, want %s %s", e.ActorKind, e.ActorID, wantKind, wantID)
			}
			if e.ProjectID == nil || *e.ProjectID != p.ID || e.TargetType != "user" || e.TargetID == nil || *e.TargetID != user.ID || e.Email != user.Email {
				t.Fatalf("project %v, target %s %v, email %q", e.ProjectID, e.TargetType, e.TargetID, e.Email)
			}
			if e.IpAddress == nil || *e.IpAddress != ip || e.UserAgent != "integration-test" {
				t.Fatalf("origin %v %q", e.IpAddress, e.UserAgent)
			}
			if tc.flow != (e.FlowID != nil) || (tc.flow && *e.FlowID != flowID) {
				t.Fatalf("flow %v, want %v", e.FlowID, tc.flow)
			}
			if string(e.Detail) != "{}" {
				t.Fatalf("detail %s", e.Detail)
			}
		})
	}

	t.Run("rolled back with the caller", func(t *testing.T) {
		user := newUser(t, "rolled-back@example.com")
		_, err := set(identity.Caller{Project: p, Trusted: true, Origin: origin}, password.Change{User: user, Event: emailauthnv1.EventType_EVENT_TYPE_PASSWORD_SET}, breachedPassword, false)
		if !password.Recorded(err) {
			t.Fatalf("got %v", err)
		}
		if events := eventsOf(t, user); len(events) != 0 {
			t.Fatalf("%d events outlived the caller's rollback: the event is not in its transaction", len(events))
		}
	})

	t.Run("other refusals are not recorded", func(t *testing.T) {
		user := newUser(t, "weak@example.com")
		_, err := set(identity.Caller{Project: p, Trusted: true, Origin: origin}, password.Change{User: user, Event: emailauthnv1.EventType_EVENT_TYPE_PASSWORD_SET}, "abc", true)
		if apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_TOO_WEAK {
			t.Fatalf("got %v", err)
		}
		for name, refusal := range map[string]error{
			"too weak":  err,
			"incorrect": password.Incorrect(),
			"not set":   password.NotSet(),
			"plain":     errors.New("boom"),
			"nil":       nil,
		} {
			if password.Recorded(refusal) {
				t.Fatalf("%s is Recorded", name)
			}
		}
		if events := eventsOf(t, user); len(events) != 0 {
			t.Fatalf("a weak password wrote %d events", len(events))
		}
	})
}
