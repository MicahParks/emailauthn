//go:build integration

package app_test

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

func (f *flowWorld) addAddress(user, address string) error {
	_, err := f.secret.userEmails.CreateUserEmail(f.h.ctx, emailauthnv1.CreateUserEmailRequest_builder{Parent: proto.String(user), Address: proto.String(address)}.Build())
	return err
}

func (f *flowWorld) addressesOf(user string) []string {
	f.h.t.Helper()
	got, err := f.secret.users.GetUser(f.h.ctx, emailauthnv1.GetUserRequest_builder{Name: proto.String(user)}.Build())
	if err != nil {
		f.h.t.Fatal(err)
	}
	return addresses(got.GetUser())
}

func addressFlow(intent emailauthnv1.FlowIntent, address string) emailauthnv1.CreateFlowRequest_builder {
	return emailauthnv1.CreateFlowRequest_builder{Intent: intent.Enum(), Email: proto.String(address), SendEmail: &emailauthnv1.SendEmailInput{}}
}

const (
	verifyEmail = emailauthnv1.FlowIntent_FLOW_INTENT_VERIFY_EMAIL
	changeEmail = emailauthnv1.FlowIntent_FLOW_INTENT_CHANGE_EMAIL
)

func TestOneEmailPerUser(t *testing.T) {
	f := newFlowWorld(t)
	ada := f.createUser("ada@example.com", false).GetName()
	f.createUser("bob@example.com", false)
	user := f.h.sdk(f.h.flowSignIn(f.secret, "ada@example.com").GetAccessToken(), "")

	configured := func(want bool) {
		t.Helper()
		got, err := f.publishable.config.GetProjectConfig(f.h.ctx, &emailauthnv1.GetProjectConfigRequest{})
		if err != nil || got.GetProjectConfig().GetOneEmailPerUser() != want {
			t.Fatalf("one_email_per_user = %v (%v), want %v", got.GetProjectConfig().GetOneEmailPerUser(), err, want)
		}
	}
	configured(true)

	t.Run("a second address is refused", func(t *testing.T) {
		for _, address := range []string{"free@example.com", "bob@example.com"} {
			_, err := user.flows.CreateFlow(f.h.ctx, addressFlow(verifyEmail, address).Build())
			wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_ONE_EMAIL_PER_USER)
		}
		if n := len(f.captured("free@example.com")); n != 0 {
			t.Fatalf("%d emails went to the refused address", n)
		}
		wantReason(t, f.addAddress(ada, "free@example.com"), connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_ONE_EMAIL_PER_USER)
		f.start(user, addressFlow(verifyEmail, "ada@example.com"))
	})

	t.Run("an import with several is refused", func(t *testing.T) {
		unverified := importedEmail("two@example.com", false)
		unverified.SetVerified(false)
		imported, err := f.secret.users.ImportUsers(f.h.ctx, emailauthnv1.ImportUsersRequest_builder{Users: []*emailauthnv1.ImportedUser{
			bcryptImport(importedEmail("one@example.com", true), importedEmail("two@example.com", false)),
			bcryptImport(importedEmail("one@example.com", true), unverified),
			bcryptImport(importedEmail("one@example.com", true)),
		}}.Build())
		if err != nil {
			t.Fatal(err)
		}
		results := imported.GetResults()
		if got := results[0].GetReason(); got != emailauthnv1.ErrorReason_ERROR_REASON_ONE_EMAIL_PER_USER {
			t.Errorf("two verified addresses = %v, want ONE_EMAIL_PER_USER", results[0])
		}
		if got := results[1].GetReason(); got != emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT {
			t.Errorf("an unverified second address = %v, want INVALID_ARGUMENT", results[1])
		}
		if !slices.Equal(addresses(results[2].GetUser()), []string{"one@example.com"}) {
			t.Errorf("the refused imports left their address taken: %v", results[2])
		}
	})

	t.Run("turning it on waits for users with several", func(t *testing.T) {
		f.w.allowSeveralEmails()
		configured(false)
		if err := f.addAddress(ada, "ada@work.example.com"); err != nil {
			t.Fatal(err)
		}
		refused := map[string]func() error{
			"update": func() error { return f.w.setOneEmailPerUser(true) },
			"reset": func() error {
				_, err := f.w.owner.policies().ResetSignInPolicy(f.h.ctx, adminv1.ResetSignInPolicyRequest_builder{Name: proto.String(f.w.project + "/signInPolicy")}.Build())
				return err
			},
		}
		for name, call := range refused {
			err := call()
			wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_ONE_EMAIL_PER_USER)
			if got := metadataOf(t, err)["users"]; got != "1" {
				t.Fatalf("%s: users = %q, want 1", name, got)
			}
		}
		configured(false)
		f.setSignUps(true)

		listed, err := f.w.console.users.ListProjectUsers(f.h.ctx, adminv1.ListProjectUsersRequest_builder{Parent: proto.String(f.w.project), MultipleEmails: proto.Bool(true)}.Build())
		if err != nil || !slices.Equal(userNames(listed.GetUsers()), []string{ada}) {
			t.Fatalf("users with several addresses = %v (%v), want only %s", userNames(listed.GetUsers()), err, ada)
		}

		emails, err := f.secret.userEmails.ListUserEmails(f.h.ctx, emailauthnv1.ListUserEmailsRequest_builder{Parent: proto.String(ada)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range emails.GetUserEmails() {
			if e.GetPrimary() {
				continue
			}
			if _, err := f.secret.userEmails.DeleteUserEmail(f.h.ctx, emailauthnv1.DeleteUserEmailRequest_builder{Name: proto.String(e.GetName())}.Build()); err != nil {
				t.Fatal(err)
			}
		}
		if err := f.w.setOneEmailPerUser(true); err != nil {
			t.Fatal(err)
		}
		configured(true)
	})

	t.Run("an add and the setting never both win", func(t *testing.T) {
		for i := range 8 {
			f.w.allowSeveralEmails()
			racer := f.createUser(fmt.Sprintf("racer-%d@example.com", i), false).GetName()
			var addErr, setErr error
			var wg sync.WaitGroup
			wg.Go(func() { addErr = f.addAddress(racer, fmt.Sprintf("racer-%d@work.example.com", i)) })
			wg.Go(func() { setErr = f.w.setOneEmailPerUser(true) })
			wg.Wait()
			if (addErr == nil) == (setErr == nil) {
				t.Fatalf("round %d: add = %v, set = %v; want exactly one to fail", i, addErr, setErr)
			}
			if addErr == nil {
				if _, err := f.secret.users.DeleteUser(f.h.ctx, emailauthnv1.DeleteUserRequest_builder{Name: proto.String(racer)}.Build()); err != nil {
					t.Fatal(err)
				}
			}
		}
	})
}

func TestChangeEmail(t *testing.T) {
	f := newFlowWorld(t)
	f.createUser("bob@example.com", false)
	signedIn := f.h.flowSignIn(f.secret, "ada@example.com")
	ada := signedIn.GetUser().GetName()
	user := f.h.sdk(signedIn.GetAccessToken(), "")
	want := func(t *testing.T, want ...string) {
		t.Helper()
		if got := f.addressesOf(ada); !slices.Equal(got, want) {
			t.Fatalf("addresses = %v, want %v", got, want)
		}
	}
	mailed := func(t *testing.T, address string) string {
		t.Helper()
		sent := f.h.emailLog(mustID(t, f.w.project), address)
		if len(sent) == 0 || sent[0].Code == nil {
			t.Fatalf("no code went to %s", address)
		}
		return *sent[0].Code
	}

	t.Run("refusals", func(t *testing.T) {
		asUser := addressFlow(changeEmail, "new@example.com")
		asUser.User = proto.String(ada)
		_, err := f.publishable.flows.CreateFlow(f.h.ctx, asUser.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
		_, err = f.publishable.flows.CreateFlow(f.h.ctx, addressFlow(changeEmail, "new@example.com").Build())
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		_, err = user.flows.CreateFlow(f.h.ctx, emailauthnv1.CreateFlowRequest_builder{Intent: changeEmail.Enum()}.Build())
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		_, err = user.flows.CreateFlow(f.h.ctx, addressFlow(changeEmail, "ada@example.com").Build())
		wantReason(t, err, connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_ALREADY_IN_USE)
		_, err = user.userEmails.ChangeUserEmail(f.h.ctx, emailauthnv1.ChangeUserEmailRequest_builder{User: proto.String(ada), Address: proto.String("new@example.com")}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED)
	})

	t.Run("another user's address", func(t *testing.T) {
		before := len(f.captured("bob@example.com"))
		taken, free := f.start(user, addressFlow(changeEmail, "bob@example.com")).GetFlow(), f.start(user, addressFlow(changeEmail, "nobody@example.com")).GetFlow()
		if taken.GetState() != free.GetState() || taken.GetStep() != free.GetStep() || !slices.Equal(taken.GetFactors(), free.GetFactors()) {
			t.Fatalf("a held address answers %v, a free one %v; the difference tells the user who has it", taken, free)
		}
		if n := len(f.captured("bob@example.com")); n != before {
			t.Fatalf("%d emails went to the other user", n-before)
		}
		trusted := addressFlow(changeEmail, "bob@example.com")
		trusted.User = proto.String(ada)
		_, err := f.secret.flows.CreateFlow(f.h.ctx, trusted.Build())
		wantReason(t, err, connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_ALREADY_IN_USE)
		_, err = f.secret.userEmails.ChangeUserEmail(f.h.ctx, emailauthnv1.ChangeUserEmailRequest_builder{User: proto.String(ada), Address: proto.String("bob@example.com")}.Build())
		wantReason(t, err, connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_ALREADY_IN_USE)
		want(t, "ada@example.com")
	})

	t.Run("proof swaps the address, and only the newest change stays open", func(t *testing.T) {
		first := f.start(user, addressFlow(changeEmail, "typo@example.com"))
		second := f.start(user, addressFlow(changeEmail, "new@example.com"))
		since := f.h.newestEvent()
		_, err := f.advance(user, first, code(mailed(t, "typo@example.com")))
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FLOW_EXPIRED)
		want(t, "ada@example.com")

		done, err := f.advance(user, second, code(mailed(t, "new@example.com")))
		if err != nil {
			t.Fatal(err)
		}
		if got := done.GetResult(); got.GetUser().GetName() != ada || got.GetUser().GetEmail() != "new@example.com" || got.HasSession() {
			t.Fatalf("result = %v, want the user at the new address and no session", got)
		}
		want(t, "new@example.com")
		if _, err := f.secret.sessions.AuthenticateSession(f.h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(signedIn.GetAccessToken())}.Build()); err != nil {
			t.Fatalf("the change ended the session that made it: %v", err)
		}
		if got := f.h.flowSignIn(f.secret, "new@example.com").GetUser().GetName(); got != ada {
			t.Fatalf("the new address signs in %s, want %s", got, ada)
		}
		var seen []string
		for _, e := range f.h.eventsSince(since) {
			if strings.HasPrefix(e.Type, "user.") {
				seen = append(seen, e.Type+" "+e.TargetLabel)
			}
		}
		slices.Sort(seen)
		if !slices.Equal(seen, []string{"user.email_added new@example.com", "user.email_removed ada@example.com", "user.email_verified new@example.com", "user.primary_email_changed new@example.com"}) {
			t.Fatalf("events = %v", seen)
		}
	})

	t.Run("the old address is free", func(t *testing.T) {
		again := f.h.flowSignIn(f.secret, "ada@example.com")
		if !again.GetUserCreated() || again.GetUser().GetName() == ada {
			t.Fatalf("the old address signed in %v, want a new user", again.GetUser())
		}
	})

	t.Run("several starts at once leave one open", func(t *testing.T) {
		errs := make([]error, 6)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() {
				_, errs[i] = user.flows.CreateFlow(f.h.ctx, emailauthnv1.CreateFlowRequest_builder{Intent: changeEmail.Enum(), Email: proto.String(fmt.Sprintf("at-once-%d@example.com", i))}.Build())
			})
		}
		wg.Wait()
		if !slices.Contains(errs, nil) {
			t.Fatalf("every start failed: %v", errs)
		}
		open, err := postgres.Strings(f.h.ctx, f.h.db, `SELECT email FROM flow WHERE user_id = $1 AND intent = 'change_email' AND state = 'active'`, mustID(t, ada))
		if err != nil || len(open) != 1 {
			t.Fatalf("open changes = %v (%v), want one", open, err)
		}
	})

	t.Run("several addresses", func(t *testing.T) {
		f.w.allowSeveralEmails()
		for _, address := range []string{"second@example.com", "third@example.com"} {
			if err := f.addAddress(ada, address); err != nil {
				t.Fatal(err)
			}
		}
		changed, err := f.secret.userEmails.ChangeUserEmail(f.h.ctx, emailauthnv1.ChangeUserEmailRequest_builder{User: proto.String(ada), Address: proto.String("second@example.com")}.Build())
		if err != nil || !changed.GetUserEmail().GetPrimary() || !changed.GetUserEmail().HasVerifyTime() {
			t.Fatalf("changing to the user's own other address = %v (%v)", changed, err)
		}
		want(t, "second@example.com", "third@example.com")
	})

	t.Run("an old sign-in must be proved again", func(t *testing.T) {
		if _, err := updatePolicy(f.w.owner, f.w.project, adminv1.SignInPolicy_builder{ReauthenticationWindow: durationpb.New(time.Minute)}.Build(), "reauthentication_window"); err != nil {
			t.Fatal(err)
		}
		f.h.clock.Advance(2 * time.Minute)
		_, err := user.flows.CreateFlow(f.h.ctx, addressFlow(changeEmail, "late@example.com").Build())
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)
	})
}
