//go:build integration

package app_test

import (
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

func (f *flowWorld) block(user string) {
	f.h.t.Helper()
	if _, err := f.secret.users.UpdateUser(f.h.ctx, emailauthnv1.UpdateUserRequest_builder{
		User:       emailauthnv1.User_builder{Name: proto.String(user), Blocked: proto.Bool(true)}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"blocked"}},
	}.Build()); err != nil {
		f.h.t.Fatal(err)
	}
}

func (f *flowWorld) revokeAll(user string) {
	f.h.t.Helper()
	if _, err := f.secret.sessions.RevokeUserSessions(f.h.ctx, emailauthnv1.RevokeUserSessionsRequest_builder{User: proto.String(user)}.Build()); err != nil {
		f.h.t.Fatal(err)
	}
}

func (f *flowWorld) moveTo(user, address string) {
	f.h.t.Helper()
	if _, err := f.secret.userEmails.ChangeUserEmail(f.h.ctx, emailauthnv1.ChangeUserEmailRequest_builder{User: proto.String(user), Address: proto.String(address)}.Build()); err != nil {
		f.h.t.Fatal(err)
	}
}

func (f *flowWorld) stateOf(created *emailauthnv1.CreateFlowResponse) emailauthnv1.FlowState {
	f.h.t.Helper()
	got, err := f.secret.flows.GetFlow(f.h.ctx, emailauthnv1.GetFlowRequest_builder{Name: proto.String(created.GetFlow().GetName())}.Build())
	if err != nil {
		f.h.t.Fatal(err)
	}
	return got.GetFlow().GetState()
}

func TestSignInFollowsItsAddress(t *testing.T) {
	const shared = "shared@example.com"
	tests := map[string]struct {
		taken    bool
		password string
		signsIn  bool
	}{
		"the former holder's password, the address free":  {password: goodPassword},
		"the former holder's password, the address taken": {taken: true, password: goodPassword},
		"the new holder's password":                       {taken: true, password: otherPassword, signsIn: true},
		"the code sent to the address":                    {taken: true, signsIn: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := newPasswordWorld(t)
			former := p.withPassword(shared, goodPassword)
			next := p.withPassword("next@example.com", otherPassword)
			open := p.signIn(p.publishable, shared)
			input := code(p.emailCode(p.publishable, open, shared))
			if tc.password != "" {
				input = pwInput(tc.password)
			}
			p.moveTo(former.GetName(), "former@example.com")
			if tc.taken {
				p.moveTo(next.GetName(), shared)
			}
			advanced, err := p.advance(p.publishable, open, input)
			if !tc.signsIn {
				wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_INCORRECT)
				return
			}
			if got := completed(t)(advanced, err).GetUser(); got.GetName() != next.GetName() || got.GetEmail() != shared {
				t.Fatalf("signed in as %v, want %s", got, next.GetName())
			}
		})
	}
}

func TestAccountFlowsEndWithTheirSession(t *testing.T) {
	const target = "target@example.com"
	tests := map[string]struct {
		setUp func(p *passwordWorld)
		end   func(p *passwordWorld, in *emailauthnv1.SignInResult)
		state emailauthnv1.FlowState
		code  connect.Code
		want  emailauthnv1.ErrorReason
	}{
		"its session is revoked": {
			end: func(p *passwordWorld, in *emailauthnv1.SignInResult) {
				if _, err := p.secret.sessions.RevokeSession(p.h.ctx, emailauthnv1.RevokeSessionRequest_builder{Name: proto.String(in.GetSession().GetName())}.Build()); err != nil {
					p.h.t.Fatal(err)
				}
			},
			state: emailauthnv1.FlowState_FLOW_STATE_ACTIVE, code: connect.CodeUnauthenticated, want: emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED,
		},
		"its session expires": {
			setUp: func(p *passwordWorld) {
				if err := postgres.Exec(p.h.ctx, p.h.db, "UPDATE project SET session_lifetime = '1 minute' WHERE id = $1", p.project); err != nil {
					p.h.t.Fatal(err)
				}
			},
			end:   func(p *passwordWorld, _ *emailauthnv1.SignInResult) { p.h.clock.Advance(time.Minute) },
			state: emailauthnv1.FlowState_FLOW_STATE_ACTIVE, code: connect.CodeUnauthenticated, want: emailauthnv1.ErrorReason_ERROR_REASON_SESSION_EXPIRED,
		},
		"every session is revoked": {
			end:   func(p *passwordWorld, in *emailauthnv1.SignInResult) { p.revokeAll(in.GetUser().GetName()) },
			state: emailauthnv1.FlowState_FLOW_STATE_CANCELLED, code: connect.CodeFailedPrecondition, want: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED,
		},
		"the user is blocked": {
			end:   func(p *passwordWorld, in *emailauthnv1.SignInResult) { p.block(in.GetUser().GetName()) },
			state: emailauthnv1.FlowState_FLOW_STATE_CANCELLED, code: connect.CodeFailedPrecondition, want: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED,
		},
		"the password changes": {
			end:   func(p *passwordWorld, in *emailauthnv1.SignInResult) { p.setPassword(in.GetUser(), otherPassword) },
			state: emailauthnv1.FlowState_FLOW_STATE_CANCELLED, code: connect.CodeFailedPrecondition, want: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED,
		},
		"the password is reset": {
			end: func(p *passwordWorld, in *emailauthnv1.SignInResult) {
				reset := p.start(p.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_RESET_PASSWORD.Enum(), Email: proto.String(in.GetUser().GetEmail())})
				if _, err := p.advance(p.publishable, reset, code(p.lastProjectCode(in.GetUser().GetEmail()))); err != nil {
					p.h.t.Fatal(err)
				}
				completed(p.h.t)(p.advance(p.publishable, reset, newPasswordInput(otherPassword)))
			},
			state: emailauthnv1.FlowState_FLOW_STATE_CANCELLED, code: connect.CodeFailedPrecondition, want: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED,
		},
		"the password is removed": {
			end: func(p *passwordWorld, in *emailauthnv1.SignInResult) {
				if _, err := p.passwords.DeleteUserPassword(p.h.ctx, emailauthnv1.DeleteUserPasswordRequest_builder{User: proto.String(in.GetUser().GetName())}.Build()); err != nil {
					p.h.t.Fatal(err)
				}
			},
			state: emailauthnv1.FlowState_FLOW_STATE_CANCELLED, code: connect.CodeFailedPrecondition, want: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := newPasswordWorld(t)
			if tc.setUp != nil {
				tc.setUp(p)
			}
			p.withPassword("ada@example.com", goodPassword)
			in := completed(t)(p.advance(p.publishable, p.signIn(p.publishable, "ada@example.com"), pwInput(goodPassword)))
			change := p.start(p.h.sdk(in.GetAccessToken(), ""), addressFlow(changeEmail, target))
			emailed := p.lastProjectCode(target)
			tc.end(p, in)
			if got := p.stateOf(change); got != tc.state {
				t.Errorf("the open change of address is %v, want %v", got, tc.state)
			}
			_, err := p.advance(p.publishable, change, code(emailed))
			wantReason(t, err, tc.code, tc.want)
			if got := p.addressesOf(in.GetUser().GetName()); !slices.Equal(got, []string{"ada@example.com"}) {
				t.Fatalf("the user's addresses are %v", got)
			}
		})
	}

	t.Run("their own flows survive a password change", func(t *testing.T) {
		p := newPasswordWorld(t)
		p.withPassword("ada@example.com", goodPassword)
		signIn := func() *emailauthnv1.SignInResult {
			return completed(t)(p.advance(p.publishable, p.signIn(p.publishable, "ada@example.com"), pwInput(goodPassword)))
		}
		here, elsewhere := signIn(), signIn()
		own := p.start(p.h.sdk(here.GetAccessToken(), ""), addressFlow(verifyEmail, "ada@example.com"))
		other := p.start(p.h.sdk(elsewhere.GetAccessToken(), ""), addressFlow(verifyEmail, "ada@example.com"))
		if _, err := p.passwordClient(here.GetAccessToken()).ChangePassword(p.h.ctx, emailauthnv1.ChangePasswordRequest_builder{User: proto.String(here.GetUser().GetName()), NewPassword: proto.String(otherPassword)}.Build()); err != nil {
			t.Fatal(err)
		}
		if a, b := p.stateOf(own), p.stateOf(other); a != emailauthnv1.FlowState_FLOW_STATE_ACTIVE || b != emailauthnv1.FlowState_FLOW_STATE_CANCELLED {
			t.Fatalf("after the change this session's flow is %v and the other session's %v", a, b)
		}
	})
}

func TestSignInEndsWithAccess(t *testing.T) {
	const ada = "ada@example.com"
	ends := map[string]struct {
		end  func(f *flowWorld, user string)
		code connect.Code
		want emailauthnv1.ErrorReason
	}{
		"every session is revoked": {end: (*flowWorld).revokeAll, code: connect.CodeFailedPrecondition, want: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED},
		"the user is blocked":      {end: (*flowWorld).block, code: connect.CodeFailedPrecondition, want: emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED},
	}
	approve := func(t *testing.T, f *flowWorld) *emailauthnv1.CreateFlowResponse {
		t.Helper()
		created := f.h.returnedFlow(f.secret, ada)
		if err := f.approve(created); err != nil {
			t.Fatal(err)
		}
		return created
	}
	for name, tc := range ends {
		t.Run(name+" at the second factor", func(t *testing.T) {
			w := newTotpWorld(t, "optional")
			user := w.createUser(ada, false).GetName()
			key, _ := w.enroll(w.totps, user)
			created := w.atSecondFactor(ada)
			tc.end(w.flowWorld, user)
			_, err := w.advance(w.secret, created, totpInput(authenticatorCode(w.h, key, 0)))
			wantReason(t, err, tc.code, tc.want)
		})
		t.Run(name+" before the result is collected", func(t *testing.T) {
			f := newFlowWorld(t)
			user := f.createUser(ada, false).GetName()
			created := approve(t, f)
			tc.end(f, user)
			_, err := f.collect(f.secret, created, true)
			wantReason(t, err, tc.code, tc.want)
		})
	}

	t.Run("one session is revoked before it is collected", func(t *testing.T) {
		f := newFlowWorld(t)
		user := f.createUser(ada, false).GetName()
		created := approve(t, f)
		row, err := f.h.db.GetFlow(f.h.ctx, sqlc.GetFlowParams{ProjectID: mustID(t, f.w.project), ID: mustID(t, created.GetFlow().GetName())})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.secret.sessions.RevokeSession(f.h.ctx, emailauthnv1.RevokeSessionRequest_builder{Name: proto.String(user + "/sessions/" + row.SessionID.String())}.Build()); err != nil {
			t.Fatal(err)
		}
		_, err = f.collect(f.secret, created, true)
		wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED)
	})

	t.Run("the flow expires before it is collected", func(t *testing.T) {
		f := newFlowWorld(t)
		f.createUser(ada, false)
		created := approve(t, f)
		f.h.clock.Advance(40 * time.Minute)
		_, err := f.collect(f.secret, created, true)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED)
	})

	t.Run("a blocked user's unproven sign-in still hides it", func(t *testing.T) {
		f := newFlowWorld(t)
		user := f.createUser(ada, false).GetName()
		created := f.start(f.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(), Email: proto.String(ada)})
		f.block(user)
		if got := f.stateOf(created); got != emailauthnv1.FlowState_FLOW_STATE_ACTIVE {
			t.Fatalf("the open sign-in reads %v", got)
		}
		_, err := f.advance(f.publishable, created, code(f.w.latestEmail(f.w.project).GetCode()))
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_USER_BLOCKED)
	})
}
