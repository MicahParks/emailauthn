//go:build integration

package password_test

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/abuse"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/password"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
	"github.com/MicahParks/emailauthn/internal/project"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const (
	breachedPassword = "hunter2 hunter2 hunter2"
	cleanPassword    = "tangerine orbit ladder"
)

type rangeStub struct {
	failing atomic.Bool
	calls   atomic.Int32
}

func (r *rangeStub) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.calls.Add(1)
	if r.failing.Load() || req.Header.Get("Add-Padding") != "true" {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	sum := sha1.Sum([]byte(breachedPassword))
	digest := strings.ToUpper(hex.EncodeToString(sum[:]))
	if strings.TrimPrefix(req.URL.Path, "/range/") == digest[:5] {
		_, _ = w.Write([]byte(digest[5:] + ":12\r\n0018A45C4D1DEF81644B54AB7F969B88D65:0\r\n"))
		return
	}
	_, _ = w.Write([]byte("0018A45C4D1DEF81644B54AB7F969B88D65:0\r\n"))
}

func TestBreachCheck(t *testing.T) {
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
	clock := func() time.Time { return now }
	svc := identity.New(identity.Options{
		Logger:   slog.New(slog.DiscardHandler),
		DB:       db,
		Keys:     keys,
		Guard:    abuse.NewGuard(keys, nil),
		Renderer: renderer,
		APIURL:   "https://auth.example.com/api",
		Now:      clock,
	})
	engine := flow.New(svc, flow.Hooks{})
	var p sqlc.Project
	if err := db.Tx(ctx, func(q *sqlc.Queries) error {
		p, err = project.Provision(ctx, q, svc, "Acme", false)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	ip := netip.MustParseAddr("203.0.113.9")
	caller := identity.Caller{Project: p, Origin: securitylog.Origin{IP: &ip, UserAgent: "integration-test"}}
	trusted := identity.Caller{Project: p, Trusted: true, Origin: caller.Origin}
	user, err := svc.CreateUser(ctx, trusted, identity.UserFields{}, "leaked@example.com", true)
	if err != nil {
		t.Fatal(err)
	}
	stub := &rangeStub{}
	srv := httptest.NewServer(stub)
	defer srv.Close()
	defer password.UseBreach(&password.Breach{Client: srv.Client(), URL: srv.URL})()
	passwords := password.New(svc)
	set := func(value string) (sqlc.PasswordCredential, error) {
		policy, err := svc.Policy(ctx, db.Queries, p.ID)
		if err != nil {
			return sqlc.PasswordCredential{}, err
		}
		prepared, err := passwords.Prepare(ctx, trusted, policy, user, value)
		if err != nil {
			return sqlc.PasswordCredential{}, err
		}
		var cred sqlc.PasswordCredential
		err = db.Tx(ctx, func(q *sqlc.Queries) error {
			cred, _, err = passwords.Set(ctx, q, trusted, policy, password.Change{User: user, New: prepared, Event: emailauthnv1.EventType_EVENT_TYPE_PASSWORD_SET})
			return err
		})
		return cred, err
	}

	cred, err := set(breachedPassword)
	if err != nil || cred.BreachCheckedAt != nil || stub.calls.Load() != 0 {
		t.Fatalf("with the check off: %v, checked %v, %d calls", err, cred.BreachCheckedAt, stub.calls.Load())
	}
	if err := postgres.Exec(ctx, db, "UPDATE sign_in_policy SET password_enabled = true, password_breach_check = true WHERE project_id = $1", p.ID); err != nil {
		t.Fatal(err)
	}

	t.Run("set refuses a breached password", func(t *testing.T) {
		_, err := set(breachedPassword)
		if apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_BREACHED {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("fails open", func(t *testing.T) {
		stub.failing.Store(true)
		defer stub.failing.Store(false)
		cred, err := set(cleanPassword)
		if err != nil || cred.BreachCheckedAt != nil {
			t.Fatalf("an unreachable range API: %v, checked %v", err, cred.BreachCheckedAt)
		}
	})

	t.Run("sign-in recheck sends the flow to NEW_PASSWORD", func(t *testing.T) {
		if err := postgres.Exec(ctx, db, "UPDATE sign_in_policy SET password_breach_check = false WHERE project_id = $1", p.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := set(breachedPassword); err != nil {
			t.Fatal(err)
		}
		if err := postgres.Exec(ctx, db, "UPDATE sign_in_policy SET password_breach_check = true WHERE project_id = $1", p.ID); err != nil {
			t.Fatal(err)
		}
		started, err := engine.Create(ctx, caller, flow.SurfaceAPI, flow.Binding{}, flow.CreateParams{Intent: flow.IntentSignIn, Email: "leaked@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		advance := func(in flow.Input) (flow.Result, error) {
			return engine.Advance(ctx, caller, flow.SurfaceAPI, started.Flow.ID, flow.Binding{Token: started.Token}, in)
		}
		res, err := advance(flow.Input{Kind: flow.InputPassword, Value: breachedPassword})
		if err != nil {
			t.Fatal(err)
		}
		if res.Flow.Step != flow.StepNewPassword || res.Flow.PasswordChangeReason == nil || *res.Flow.PasswordChangeReason != "breached" || res.Skippable {
			t.Fatalf("after a breached password: step %s, reason %v", res.Flow.Step, res.Flow.PasswordChangeReason)
		}
		stored, err := passwords.Credential(ctx, db.Queries, p.ID, user.ID)
		if err != nil || stored.BreachedAt == nil || stored.BreachCheckedAt == nil {
			t.Fatalf("stored %+v, %v", stored, err)
		}
		_, err = advance(flow.Input{Kind: flow.InputNewPassword, Value: breachedPassword})
		if apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_BREACHED {
			t.Fatalf("a breached new password: %v", err)
		}
		res, err = advance(flow.Input{Kind: flow.InputNewPassword, Value: cleanPassword})
		if err != nil || res.Flow.State != flow.StateCompleted {
			t.Fatalf("a clean new password: %v, %+v", err, res.Flow)
		}
		stored, err = passwords.Credential(ctx, db.Queries, p.ID, user.ID)
		if err != nil || stored.BreachedAt != nil || stored.BreachCheckedAt == nil {
			t.Fatalf("stored %+v, %v", stored, err)
		}
		calls := stub.calls.Load()
		again, err := engine.Create(ctx, caller, flow.SurfaceAPI, flow.Binding{}, flow.CreateParams{Intent: flow.IntentSignIn, Email: "leaked@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		res, err = engine.Advance(ctx, caller, flow.SurfaceAPI, again.Flow.ID, flow.Binding{Token: again.Token}, flow.Input{Kind: flow.InputPassword, Value: cleanPassword})
		if err != nil || res.Flow.State != flow.StateCompleted {
			t.Fatalf("a sign-in inside 30 days: %v", err)
		}
		if stub.calls.Load() != calls {
			t.Fatal("a sign-in inside 30 days called the range API again")
		}
	})

	t.Run("wrong password", func(t *testing.T) {
		started, err := engine.Create(ctx, caller, flow.SurfaceAPI, flow.Binding{}, flow.CreateParams{Intent: flow.IntentSignIn, Email: "leaked@example.com"})
		if err != nil {
			t.Fatal(err)
		}
		_, err = engine.Advance(ctx, caller, flow.SurfaceAPI, started.Flow.ID, flow.Binding{Token: started.Token}, flow.Input{Kind: flow.InputPassword, Value: breachedPassword})
		if connect.CodeOf(err) != connect.CodeInvalidArgument || apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT {
			t.Fatalf("got %v", err)
		}
	})
}
