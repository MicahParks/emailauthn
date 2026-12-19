//go:build integration

package app_test

import (
	"testing"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/credential/webauthn/webauthntest"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
)

func (f *flowWorld) caller() identity.Caller {
	f.h.t.Helper()
	project, err := f.h.app.Identities.Project(f.h.ctx, mustID(f.h.t, f.w.project))
	if err != nil {
		f.h.t.Fatal(err)
	}
	return identity.Caller{Project: project, Trusted: true}
}

func (f *flowWorld) approve(created *emailauthnv1.CreateFlowResponse) error {
	_, err := f.publishable.flows.VerifyEmailLink(f.h.ctx, emailauthnv1.VerifyEmailLinkRequest_builder{
		LinkToken: proto.String(linkToken(f.h.t, created.GetLink())),
		Decision:  emailauthnv1.LinkDecision_LINK_DECISION_APPROVE.Enum(),
	}.Build())
	return err
}

func TestLinkWaitsForItsFlow(t *testing.T) {
	f := newFlowWorld(t)
	created := f.h.returnedFlow(f.secret, "ada@example.com")
	project, flowID := mustID(t, f.w.project), mustID(t, created.GetFlow().GetName())
	locked, proceed, wrongCode := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		wrongCode <- f.h.db.Tx(f.h.ctx, func(q *sqlc.Queries) error {
			row, err := q.GetFlowForUpdate(f.h.ctx, sqlc.GetFlowForUpdateParams{ProjectID: project, ID: flowID})
			if err != nil {
				return err
			}
			close(locked)
			<-proceed
			emailed, err := q.GetCurrentChallenge(f.h.ctx, row.ID)
			if err != nil {
				return err
			}
			_, err = q.RecordChallengeAttempt(f.h.ctx, sqlc.RecordChallengeAttemptParams{ID: emailed.ID, Now: new(f.h.clock.Now())})
			return err
		})
	}()
	select {
	case <-locked:
	case err := <-wrongCode:
		t.Fatal(err)
	}
	approved := postgrestest.Blocked(t, f.h.db, func() error { return f.approve(created) })
	close(proceed)
	if err := <-wrongCode; err != nil {
		t.Errorf("a wrong code beside the link: %v", err)
	}
	if err := approved(); err != nil {
		t.Fatalf("the link beside a wrong code: %v", err)
	}
}

func TestSignUpWaitsForAnother(t *testing.T) {
	f := newFlowWorld(t)
	const email = "new@example.com"
	created := f.h.returnedFlow(f.secret, email)
	caller := f.caller()
	var first sqlc.EndUser
	commit := postgrestest.Hold(t, f.h.db, func(q *sqlc.Queries) (err error) {
		first, err = f.h.app.Identities.InsertUser(f.h.ctx, q, caller, identity.NewUser{Email: email, EmailVerified: true, Source: identity.SourceSignIn})
		return err
	})
	var advanced *emailauthnv1.AdvanceFlowResponse
	second := postgrestest.Blocked(t, f.h.db, func() (err error) {
		advanced, err = f.advance(f.secret, created, code(created.GetCode()))
		return err
	})
	commit()
	if got := completed(t)(advanced, second()); mustID(t, got.GetUser().GetName()) != first.ID || got.GetUserCreated() {
		t.Fatalf("the second sign-up signed in as %v, created %v; want %s", got.GetUser(), got.GetUserCreated(), first.ID)
	}
}

func TestLastWayInWaitsForAnotherRemoval(t *testing.T) {
	w := newCredentialsWorld(t)
	w.policy("email_enabled = FALSE")
	user := w.createUser("ada@example.com", false).GetName()
	w.setPassword(user)
	w.registerPasskey(user, webauthntest.New(uuid.NewV4()))
	project, id := mustID(t, w.project), mustID(t, user)
	commit := postgrestest.Hold(t, w.h.db, func(q *sqlc.Queries) error {
		if _, err := q.GetEndUserForUpdate(w.h.ctx, sqlc.GetEndUserForUpdateParams{ProjectID: project, ID: id}); err != nil {
			return err
		}
		owned, err := q.ListUserPasskeys(w.h.ctx, sqlc.ListUserPasskeysParams{ProjectID: project, UserID: id})
		if err != nil {
			return err
		}
		_, err = q.DeletePasskey(w.h.ctx, sqlc.DeletePasskeyParams{ProjectID: project, UserID: id, ID: owned[0].ID})
		return err
	})
	removed := postgrestest.Blocked(t, w.h.db, func() error {
		_, err := w.passwords.DeleteUserPassword(w.h.ctx, emailauthnv1.DeleteUserPasswordRequest_builder{User: proto.String(user)}.Build())
		return err
	})
	commit()
	wantReason(t, removed(), connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_SIGN_IN_METHOD)
}

func TestUserRequestsWaitForARevocation(t *testing.T) {
	const ada = "ada@example.com"
	tests := map[string]struct {
		request func(p *passwordWorld, in *emailauthnv1.SignInResult) func() error
		code    connect.Code
		want    emailauthnv1.ErrorReason
	}{
		"completing a change of address": {
			request: func(p *passwordWorld, in *emailauthnv1.SignInResult) func() error {
				change := p.start(p.h.sdk(in.GetAccessToken(), ""), addressFlow(changeEmail, "thief@example.com"))
				emailed := p.lastProjectCode("thief@example.com")
				return func() error {
					_, err := p.advance(p.publishable, change, code(emailed))
					return err
				}
			},
			code: connect.CodeFailedPrecondition, want: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED,
		},
		"starting a change of address": {
			request: func(p *passwordWorld, in *emailauthnv1.SignInResult) func() error {
				return func() error {
					_, err := p.h.sdk(in.GetAccessToken(), "").flows.CreateFlow(p.h.ctx, addressFlow(changeEmail, "thief@example.com").Build())
					return err
				}
			},
			code: connect.CodeUnauthenticated, want: emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED,
		},
		"changing the password": {
			request: func(p *passwordWorld, in *emailauthnv1.SignInResult) func() error {
				return func() error {
					_, err := p.passwordClient(in.GetAccessToken()).ChangePassword(p.h.ctx, emailauthnv1.ChangePasswordRequest_builder{User: proto.String(in.GetUser().GetName()), NewPassword: proto.String(otherPassword)}.Build())
					return err
				}
			},
			code: connect.CodeUnauthenticated, want: emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := newPasswordWorld(t)
			p.withPassword(ada, goodPassword)
			in := completed(t)(p.advance(p.publishable, p.signIn(p.publishable, ada), pwInput(goodPassword)))
			request := tc.request(p, in)
			caller, id := p.caller(), mustID(t, in.GetUser().GetName())
			commit := postgrestest.Hold(t, p.h.db, func(q *sqlc.Queries) error {
				user, err := identity.LockUser(p.h.ctx, q, caller, id)
				if err != nil {
					return err
				}
				_, err = p.h.app.Identities.EndSessions(p.h.ctx, q, caller, user, identity.CauseSecretKey, identity.Kept{})
				return err
			})
			answered := postgrestest.Blocked(t, p.h.db, request)
			commit()
			wantReason(t, answered(), tc.code, tc.want)
		})
	}
}
