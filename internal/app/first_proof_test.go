//go:build integration

package app_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"uuid"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/credential/webauthn/webauthntest"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

const (
	unprovenAddress = "victim@example.com"
	nextAddress     = "next@example.com"
)

func (f *flowWorld) unverified(email string) *emailauthnv1.User {
	f.h.t.Helper()
	created, err := f.secret.users.CreateUser(f.h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String(email)}.Build())
	if err != nil {
		f.h.t.Fatal(err)
	}
	return created.GetUser()
}

var everyCredential = creds{password: true, totp: true, passkeys: 1, codes: 10, social: "acme", mfa: true}

type preparedUser struct {
	in                     *emailauthnv1.SignInResult
	caller                 sdk
	verify, change         *emailauthnv1.CreateFlowResponse
	verifyCode, changeCode string
}

// prepared registers one way in of every kind for a user whose address no one has proven, and leaves two
// flows open that their session started: to verify the address and to change it.
func (w *credentialsWorld) prepared() preparedUser {
	w.h.t.Helper()
	user := w.unverified(unprovenAddress).GetName()
	w.setPassword(user)
	in := completed(w.h.t)(w.advance(w.publishable, w.start(w.publishable, emailauthnv1.CreateFlowRequest_builder{
		Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
		Email:  proto.String(unprovenAddress),
	}), pwInput(goodPassword)))
	p := preparedUser{in: in, caller: w.h.sdk(in.GetAccessToken(), "")}
	p.verify = w.start(p.caller, addressFlow(verifyEmail, unprovenAddress))
	p.verifyCode = w.lastProjectCode(unprovenAddress)
	p.change = w.start(p.caller, addressFlow(changeEmail, nextAddress))
	p.changeCode = w.lastProjectCode(nextAddress)
	w.issuer.as(issuerAccount{subject: "prepared", email: "elsewhere@example.com"})
	link := w.start(w.secret, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_LINK_IDENTITY.Enum(), User: proto.String(user)})
	if _, err := w.advance(w.secret, link, socialResult(w.roundTrip(w.secret, link, "acme"))); err != nil {
		w.h.t.Fatal(err)
	}
	w.enrollTotp(user)
	w.registerPasskey(user, webauthntest.New(uuid.NewV4()))
	if got := credsOf(w.h.t, w.get(w.secret, user)); got != everyCredential {
		w.h.t.Fatalf("the user holds %+v", got)
	}
	return p
}

func TestFirstEmailedProof(t *testing.T) {
	signIn := func(w *credentialsWorld) *emailauthnv1.CreateFlowResponse {
		return w.start(w.publishable, emailauthnv1.CreateFlowRequest_builder{
			Intent:    emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(),
			Email:     proto.String(unprovenAddress),
			SendEmail: &emailauthnv1.SendEmailInput{},
		})
	}
	byCode := func(w *credentialsWorld, caller sdk, created *emailauthnv1.CreateFlowResponse, address string) *emailauthnv1.AdvanceFlowResponse {
		w.h.t.Helper()
		advanced, err := w.advance(caller, created, code(w.lastProjectCode(address)))
		if err != nil {
			w.h.t.Fatal(err)
		}
		return advanced
	}
	account := func(intent emailauthnv1.FlowIntent, address, user, session string) emailauthnv1.CreateFlowRequest_builder {
		b := addressFlow(intent, address)
		b.User = proto.String(user)
		if session != "" {
			b.Session = proto.String(session)
		}
		return b
	}
	tests := map[string]struct {
		prove func(w *credentialsWorld, p preparedUser)
		kept  bool
		left  creds
	}{
		"a stranger's emailed code": {
			prove: func(w *credentialsWorld, p preparedUser) {
				got := completed(w.h.t)(byCode(w, w.publishable, signIn(w), unprovenAddress), nil)
				if got.GetUser().GetName() != p.in.GetUser().GetName() || got.GetUserCreated() {
					w.h.t.Fatalf("signed in as %v", got.GetUser())
				}
				if _, err := w.secret.sessions.AuthenticateSession(w.h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(got.GetAccessToken())}.Build()); err != nil {
					w.h.t.Fatalf("the session the proof started: %v", err)
				}
			},
		},
		"a stranger's emailed link": {
			prove: func(w *credentialsWorld, _ preparedUser) {
				created := w.h.returnedFlow(w.secret, unprovenAddress)
				if _, err := w.publishable.flows.VerifyEmailLink(w.h.ctx, emailauthnv1.VerifyEmailLinkRequest_builder{
					LinkToken: proto.String(linkToken(w.h.t, created.GetLink())),
					Decision:  emailauthnv1.LinkDecision_LINK_DECISION_APPROVE.Enum(),
				}.Build()); err != nil {
					w.h.t.Fatal(err)
				}
				if _, err := w.collect(w.secret, created, true); err != nil {
					w.h.t.Fatal(err)
				}
			},
		},
		"a reset": {
			prove: func(w *credentialsWorld, _ preparedUser) {
				created := w.start(w.publishable, emailauthnv1.CreateFlowRequest_builder{Intent: emailauthnv1.FlowIntent_FLOW_INTENT_SIGN_IN.Enum(), Email: proto.String(unprovenAddress)})
				if _, err := w.advance(w.publishable, created, emailauthnv1.FlowInput_builder{ForgotPassword: &emptypb.Empty{}}.Build()); err != nil {
					w.h.t.Fatal(err)
				}
				if got := byCode(w, w.publishable, created, unprovenAddress).GetFlow(); got.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_NEW_PASSWORD {
					w.h.t.Fatalf("after the reset's code: %v", got)
				}
				completed(w.h.t)(w.advance(w.publishable, created, newPasswordInput(otherPassword)))
			},
			left: creds{password: true},
		},
		"a social account whose provider did not verify the address": {
			prove: func(w *credentialsWorld, _ preparedUser) {
				created, _, err := w.signIn(issuerAccount{subject: "stranger", email: unprovenAddress})
				if err != nil {
					w.h.t.Fatal(err)
				}
				completed(w.h.t)(byCode(w, w.publishable, created, unprovenAddress), nil)
			},
			left: creds{social: "acme"},
		},
		"the backend's VERIFY_EMAIL, naming no session": {
			prove: func(w *credentialsWorld, p preparedUser) {
				byCode(w, w.secret, w.start(w.secret, account(verifyEmail, unprovenAddress, p.in.GetUser().GetName(), "")), unprovenAddress)
			},
		},
		"the backend's CHANGE_EMAIL, naming no session": {
			prove: func(w *credentialsWorld, p preparedUser) {
				byCode(w, w.secret, w.start(w.secret, account(changeEmail, nextAddress, p.in.GetUser().GetName(), "")), nextAddress)
			},
		},
		"the backend's VERIFY_EMAIL, naming their session": {
			prove: func(w *credentialsWorld, p preparedUser) {
				byCode(w, w.secret, w.start(w.secret, account(verifyEmail, unprovenAddress, p.in.GetUser().GetName(), p.in.GetSession().GetName())), unprovenAddress)
			},
			kept: true,
		},
		"their own VERIFY_EMAIL": {
			prove: func(w *credentialsWorld, p preparedUser) {
				if _, err := w.advance(p.caller, p.verify, code(p.verifyCode)); err != nil {
					w.h.t.Fatal(err)
				}
			},
			kept: true,
		},
		"their own CHANGE_EMAIL": {
			prove: func(w *credentialsWorld, p preparedUser) {
				if _, err := w.advance(p.caller, p.change, code(p.changeCode)); err != nil {
					w.h.t.Fatal(err)
				}
			},
			kept: true,
		},
		"a proof of an address beside one already verified": {
			prove: func(w *credentialsWorld, p preparedUser) {
				w.w.allowSeveralEmails()
				if _, err := w.secret.userEmails.CreateUserEmail(w.h.ctx, emailauthnv1.CreateUserEmailRequest_builder{
					Parent: proto.String(p.in.GetUser().GetName()), Address: proto.String("verified@example.com"),
				}.Build()); err != nil {
					w.h.t.Fatal(err)
				}
				byCode(w, w.publishable, signIn(w), unprovenAddress)
			},
			kept: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			w := newCredentialsWorld(t)
			p := w.prepared()
			user := p.in.GetUser().GetName()
			since := w.h.newestEvent()
			tc.prove(w, p)

			got, want := credsOf(t, w.get(w.secret, user)), tc.left
			if tc.kept {
				want = everyCredential
			}
			if got != want {
				t.Errorf("the user is left with %+v, want %+v", got, want)
			}
			_, err := w.secret.sessions.AuthenticateSession(w.h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(p.in.GetAccessToken())}.Build())
			if (err == nil) != tc.kept {
				t.Errorf("the session from before the proof: %v", err)
			}
			for _, open := range []*emailauthnv1.CreateFlowResponse{p.verify, p.change} {
				if got := w.stateOf(open); (got == emailauthnv1.FlowState_FLOW_STATE_CANCELLED) == tc.kept {
					t.Errorf("the %v flow opened before the proof is %v", open.GetFlow().GetIntent(), got)
				}
			}
			removed := map[string]int{}
			for _, e := range w.h.eventsSince(since) {
				var detail struct {
					Cause string `json:"cause"`
				}
				if err := json.Unmarshal(e.Detail, &detail); err != nil {
					t.Fatal(err)
				}
				if detail.Cause == "address_proven" {
					removed[e.Type]++
				}
			}
			events := map[string]int{}
			if !tc.kept {
				events = map[string]int{"password.removed": 1, "passkey.removed": 1, "mfa.totp_removed": 1, "social.unlinked": 1, "session.revoked": 1}
			}
			if !maps.Equal(removed, events) {
				t.Errorf("the events of the removal are %v, want %v", removed, events)
			}
			var subjects []string
			for _, email := range w.captured(unprovenAddress) {
				subjects = append(subjects, email.Subject)
			}
			for _, notice := range []string{
				"Your Storefront password was removed",
				"A passkey was removed from your Storefront account",
				"The authenticator app was removed from your Storefront account",
				"acme was disconnected from your Storefront account",
			} {
				if slices.Contains(subjects, notice) == tc.kept {
					t.Errorf("the notice %q among %q", notice, subjects)
				}
			}
		})
	}
}

// The codes of an authenticator app whose secret a lost key sealed outlive it.
func TestFirstEmailedProofRemovesRecoveryCodesAlone(t *testing.T) {
	w := newCredentialsWorld(t)
	user := w.unverified(unprovenAddress).GetName()
	w.enrollTotp(user)
	if err := postgres.Exec(w.h.ctx, w.h.db, "DELETE FROM totp_factor WHERE user_id = $1", mustID(t, user)); err != nil {
		t.Fatal(err)
	}
	if got := credsOf(t, w.get(w.secret, user)); got != (creds{codes: 10}) {
		t.Fatalf("the user holds %+v", got)
	}
	since := w.h.newestEvent()
	w.h.flowSignIn(w.secret, unprovenAddress)
	if got := credsOf(t, w.get(w.secret, user)); got != (creds{}) {
		t.Errorf("the user is left with %+v", got)
	}
	if !slices.ContainsFunc(w.h.eventsSince(since), func(e sqlc.SecurityEvent) bool {
		return e.Type == "mfa.recovery_codes_removed" && strings.Contains(string(e.Detail), `"address_proven"`)
	}) {
		t.Error("no event says why the codes are gone")
	}
}

func TestFirstEmailedProofOfAnImportedUser(t *testing.T) {
	p := newPasswordWorld(t)
	address := importedEmail("imported@example.com", true)
	address.SetVerified(false)
	if _, err := p.secret.users.ImportUsers(p.h.ctx, emailauthnv1.ImportUsersRequest_builder{Users: []*emailauthnv1.ImportedUser{bcryptImport(address), bcryptImport(importedEmail("proven@example.com", true))}}.Build()); err != nil {
		t.Fatal(err)
	}
	for email, want := range map[string]bool{"imported@example.com": false, "proven@example.com": true} {
		user := completed(t)(p.advance(p.publishable, p.signIn(p.publishable, email), pwInput("U*U"))).GetUser()
		created := p.signIn(p.publishable, email)
		completed(t)(p.advance(p.publishable, created, code(p.emailCode(p.publishable, created, email))))
		if got := p.credential(user) != nil; got != want {
			t.Errorf("%s has a password after the emailed code: %v, want %v", email, got, want)
		}
	}
}

func TestFirstEmailedProofAsksForAPasswordItRemoved(t *testing.T) {
	const email = "imported@example.com"
	tests := map[string]struct {
		policy        string
		noPassword    bool
		asked         bool
		skippable     bool
		emailedAtOnce bool
	}{
		"sign-up asks for one":          {policy: "password_at_sign_up = 'required'", asked: true},
		"sign-up offers one":            {policy: "password_at_sign_up = 'optional'", asked: true, skippable: true},
		"sign-up leaves it out":         {policy: "password_at_sign_up = 'off'"},
		"passwords are off":             {policy: "password_at_sign_up = 'required', password_enabled = FALSE", emailedAtOnce: true},
		"the user never had a password": {policy: "password_at_sign_up = 'required'", noPassword: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := newPasswordWorld(t)
			user := p.unverified(email)
			if !tc.noPassword {
				p.setPassword(user, otherPassword)
			}
			p.policy(tc.policy)
			created := p.signIn(p.publishable, email)
			emailed := p.lastProjectCode
			if !tc.emailedAtOnce {
				emailed = func(email string) string { return p.emailCode(p.publishable, created, email) }
			}
			advanced, err := p.advance(p.publishable, created, code(emailed(email)))
			if !tc.asked {
				if in := completed(t)(advanced, err); in.GetUserCreated() {
					t.Fatalf("signed in as a new user: %v", in)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			flow := advanced.GetFlow()
			if flow.GetStep() != emailauthnv1.FlowStep_FLOW_STEP_NEW_PASSWORD || flow.GetSkippable() != tc.skippable ||
				flow.GetPasswordChangeReason() != emailauthnv1.PasswordChangeReason_PASSWORD_CHANGE_REASON_SIGN_UP {
				t.Fatalf("after the code: %v", flow)
			}
			in := completed(t)(p.advance(p.publishable, created, newPasswordInput(goodPassword)))
			if in.GetUser().GetName() != user.GetName() || in.GetUserCreated() {
				t.Fatalf("signed in as %v", in.GetUser())
			}
			completed(t)(p.advance(p.publishable, p.signIn(p.publishable, email), pwInput(goodPassword)))
			again := p.signIn(p.publishable, email)
			completed(t)(p.advance(p.publishable, again, code(p.emailCode(p.publishable, again, email))))
		})
	}
}

func TestSignUpKeepsWhatItsOwnFlowSet(t *testing.T) {
	t.Run("a password", func(t *testing.T) {
		p := newPasswordWorld(t)
		p.policy("password_at_sign_up = 'required'")
		created := p.signIn(p.publishable, "new@example.com")
		if _, err := p.advance(p.publishable, created, code(p.emailCode(p.publishable, created, "new@example.com"))); err != nil {
			t.Fatal(err)
		}
		user := completed(t)(p.advance(p.publishable, created, newPasswordInput(goodPassword))).GetUser()
		again := p.signIn(p.publishable, "new@example.com")
		completed(t)(p.advance(p.publishable, again, code(p.emailCode(p.publishable, again, "new@example.com"))))
		if p.credential(user) == nil {
			t.Fatal("the next emailed code removed the password chosen at sign-up")
		}
	})
	t.Run("a social account whose provider did not verify the address", func(t *testing.T) {
		s := newSocialWorld(t)
		s.createProvider("acme")
		account := issuerAccount{subject: "new", email: "new@example.com"}
		created, _, err := s.signIn(account)
		if err != nil {
			t.Fatal(err)
		}
		in := completed(t)(s.advance(s.publishable, created, code(s.lastProjectCode("new@example.com"))))
		if !in.GetUserCreated() || len(s.identities(in.GetUser().GetName())) != 1 {
			t.Fatalf("the sign-up left %v with %v", in, s.identities(in.GetUser().GetName()))
		}
		s.h.flowSignIn(s.secret, "new@example.com")
		_, again, err := s.signIn(account)
		if got := completed(t)(again, err); got.GetUser().GetName() != in.GetUser().GetName() {
			t.Fatalf("the linked account signed in as %v", got.GetUser())
		}
	})
}
