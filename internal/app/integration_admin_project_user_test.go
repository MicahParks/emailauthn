//go:build integration

package app_test

import (
	"bytes"
	"encoding/csv"
	"slices"
	"strconv"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

const importedBcrypt = "$2a$05$CCCCCCCCCCCCCCCCCCCCC.E5YPO9kmyuRGyh0XouQYb4YMJKvyOeW"

func projectUsers(c *connect.Client) adminv1connect.ProjectUserServiceClient {
	return adminv1connect.NewProjectUserServiceClient(c)
}

func createProjectUserRequest(project, email string) *adminv1.CreateProjectUserRequest {
	return adminv1.CreateProjectUserRequest_builder{
		Parent: proto.String(project),
		Request: emailauthnv1.CreateUserRequest_builder{
			User:          &emailauthnv1.User{},
			Email:         proto.String(email),
			EmailVerified: proto.Bool(true),
		}.Build(),
	}.Build()
}

func bcryptImport(emails ...*emailauthnv1.ImportedEmail) *emailauthnv1.ImportedUser {
	return emailauthnv1.ImportedUser_builder{
		Emails: emails,
		PasswordHash: emailauthnv1.PasswordHash_builder{
			Algorithm: emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_BCRYPT.Enum(),
			Encoded:   proto.String(importedBcrypt),
		}.Build(),
	}.Build()
}

func importedEmail(address string, primary bool) *emailauthnv1.ImportedEmail {
	return emailauthnv1.ImportedEmail_builder{Address: proto.String(address), Verified: proto.Bool(true), Primary: proto.Bool(primary)}.Build()
}

func TestAdminProjectUsers(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	boot := projectUsers(callers.bootstrap)
	newUser := func(email string) *emailauthnv1.User {
		t.Helper()
		created, err := boot.CreateProjectUser(h.ctx, createProjectUserRequest(w.project, email))
		if err != nil {
			t.Fatal(err)
		}
		return created.GetUser()
	}
	seeded := newUser("seeded@example.com")
	moving := newUser("moving@example.com")
	w.allowSeveralEmails()
	secret := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	addEmail := func(user, address string) (string, error) {
		added, err := secret.userEmails.CreateUserEmail(h.ctx, emailauthnv1.CreateUserEmailRequest_builder{Parent: proto.String(user), Address: proto.String(address)}.Build())
		return added.GetUserEmail().GetName(), err
	}
	fresh := 0
	next := func(label string) string {
		fresh++
		return label + "-" + strconv.Itoa(fresh) + "@example.com"
	}

	runGates(t, callers, map[string]gate{
		"get": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := projectUsers(c).GetProjectUser(h.ctx, adminv1.GetProjectUserRequest_builder{Name: proto.String(seeded.GetName())}.Build())
			return err
		}},
		"list": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := projectUsers(c).ListProjectUsers(h.ctx, adminv1.ListProjectUsersRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"export": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := projectUsers(c).ExportProjectUsers(h.ctx, adminv1.ExportProjectUsersRequest_builder{Parent: proto.String(w.project), Format: adminv1.ExportFormat_EXPORT_FORMAT_CSV.Enum()}.Build())
			return err
		}},
		"list sessions": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := projectUsers(c).ListProjectUserSessions(h.ctx, adminv1.ListProjectUserSessionsRequest_builder{Parent: proto.String(seeded.GetName())}.Build())
			return err
		}},
		"create": {min: developerRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := projectUsers(c).CreateProjectUser(h.ctx, createProjectUserRequest(w.project, next(label)))
			return err
		}},
		"update": {min: developerRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := projectUsers(c).UpdateProjectUser(h.ctx, adminv1.UpdateProjectUserRequest_builder{
				User:       emailauthnv1.User_builder{Name: proto.String(seeded.GetName()), DisplayName: proto.String(label)}.Build(),
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
			}.Build())
			return err
		}},
		"change email": {min: developerRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := projectUsers(c).ChangeProjectUserEmail(h.ctx, adminv1.ChangeProjectUserEmailRequest_builder{
				User:    proto.String(moving.GetName()),
				Address: proto.String(next("change-" + label)),
			}.Build())
			return err
		}},
		"delete email": {min: developerRole, write: true, call: func(c *connect.Client, label string) error {
			added, err := addEmail(newUser(next("holder-"+label)).GetName(), next("extra-"+label))
			if err != nil {
				t.Fatal(err)
			}
			_, err = projectUsers(c).DeleteProjectUserEmail(h.ctx, adminv1.DeleteProjectUserEmailRequest_builder{Name: proto.String(added)}.Build())
			return err
		}},
		"delete": {min: developerRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := projectUsers(c).DeleteProjectUser(h.ctx, adminv1.DeleteProjectUserRequest_builder{Name: proto.String(newUser(next("delete-" + label)).GetName())}.Build())
			return err
		}},
		"import": {min: developerRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := projectUsers(c).ImportProjectUsers(h.ctx, adminv1.ImportProjectUsersRequest_builder{
				Parent: proto.String(w.project),
				Users:  []*emailauthnv1.ImportedUser{bcryptImport(importedEmail(next("import-"+label), true))},
			}.Build())
			return err
		}},
		"reset": {min: developerRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := projectUsers(c).ResetProjectUserCredentials(h.ctx, adminv1.ResetProjectUserCredentialsRequest_builder{
				Name:   proto.String(seeded.GetName()),
				Resets: []adminv1.CredentialReset{adminv1.CredentialReset_CREDENTIAL_RESET_TOTP},
			}.Build())
			return err
		}},
		"revoke sessions": {min: developerRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := projectUsers(c).RevokeProjectUserSessions(h.ctx, adminv1.RevokeProjectUserSessionsRequest_builder{Name: proto.String(seeded.GetName())}.Build())
			return err
		}},
	})
	h.wantActors("user.created", callers, developerRole)
	h.wantActors("user.updated", callers, developerRole)
	h.wantActors("user.deleted", callers, developerRole)
	h.wantActors("user.primary_email_changed", callers, developerRole)
	h.wantActors("user.email_removed", callers, developerRole)
	h.wantActors("users.exported", callers, viewerRole)

	t.Run("get carries credentials and addresses", func(t *testing.T) {
		got, err := boot.GetProjectUser(h.ctx, adminv1.GetProjectUserRequest_builder{Name: proto.String(seeded.GetName())}.Build())
		if err != nil {
			t.Fatal(err)
		}
		if !got.GetUser().HasCredentials() || len(got.GetUser().GetEmails()) != 1 || got.GetUser().GetEmail() != "seeded@example.com" {
			t.Fatalf("GetProjectUser = %v, want credentials and the address", got.GetUser())
		}
	})

	t.Run("addresses", func(t *testing.T) {
		user := newUser("lost@example.com").GetName()
		extra, err := addEmail(user, "extra@example.com")
		if err != nil {
			t.Fatal(err)
		}
		change := func(address string) (*adminv1.ChangeProjectUserEmailResponse, error) {
			return boot.ChangeProjectUserEmail(h.ctx, adminv1.ChangeProjectUserEmailRequest_builder{User: proto.String(user), Address: proto.String(address)}.Build())
		}
		remove := func(name string) (*adminv1.DeleteProjectUserEmailResponse, error) {
			return boot.DeleteProjectUserEmail(h.ctx, adminv1.DeleteProjectUserEmailRequest_builder{Name: proto.String(name)}.Build())
		}
		_, err = change("seeded@example.com")
		wantReason(t, err, connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_ALREADY_IN_USE)
		_, err = change("not an address")
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_INVALID)

		changed, err := change("Found@Example.com")
		if err != nil {
			t.Fatal(err)
		}
		emails := changed.GetUser().GetEmails()
		if changed.GetUser().GetEmail() != "found@example.com" || !changed.GetUser().HasEmailVerifyTime() || len(emails) != 2 {
			t.Fatalf("the changed user = %v, want found@example.com, verified, beside the extra address", changed.GetUser())
		}
		told, err := postgres.Strings(h.ctx, h.db, `SELECT subject || ' | ' || (html LIKE '%An administrator of%')::text FROM email_message WHERE purpose = 'security_notice' AND to_address = 'lost@example.com' ORDER BY id`)
		want := []string{"An email address was added to your Storefront account | false", "The email for your Storefront account was changed | true"}
		if err != nil || !slices.Equal(told, want) {
			t.Fatalf("notices to the old address = %q (%v), want %q", told, err, want)
		}

		_, err = remove(emails[0].GetName())
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_PRIMARY_EMAIL_REQUIRED)
		removed, err := remove(extra)
		if err != nil || len(removed.GetUser().GetEmails()) != 1 || removed.GetUser().GetEmail() != "found@example.com" {
			t.Fatalf("after removing the extra address = %v (%v), want found@example.com alone", removed.GetUser(), err)
		}
		_, err = remove(extra)
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	})

	t.Run("request_id", func(t *testing.T) {
		req := createProjectUserRequest(w.project, "retried@example.com")
		req.GetRequest().SetRequestId("0b6f3f5e-2d4c-4a1e-9f3b-7c8d9e0a1b2c")
		first, err := boot.CreateProjectUser(h.ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		again, err := boot.CreateProjectUser(h.ctx, req)
		if err != nil || again.GetUser().GetName() != first.GetUser().GetName() {
			t.Fatalf("the retry got %v (%v), want the first user", again, err)
		}
	})

	t.Run("import", func(t *testing.T) {
		imported, err := boot.ImportProjectUsers(h.ctx, adminv1.ImportProjectUsersRequest_builder{
			Parent: proto.String(w.project),
			Users: []*emailauthnv1.ImportedUser{
				bcryptImport(importedEmail("ada@example.com", true), importedEmail("ada@work.example.com", false)),
				bcryptImport(importedEmail("seeded@example.com", true)),
				bcryptImport(importedEmail("two@example.com", true), importedEmail("primaries@example.com", true)),
				emailauthnv1.ImportedUser_builder{
					Emails: []*emailauthnv1.ImportedEmail{importedEmail("weak@example.com", true)},
					PasswordHash: emailauthnv1.PasswordHash_builder{
						Algorithm: emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_BCRYPT.Enum(),
						Encoded:   proto.String("5f4dcc3b5aa765d61d8327deb882cf99"),
					}.Build(),
				}.Build(),
			},
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		results := imported.GetResults()
		if len(results) != 4 {
			t.Fatalf("%d results, want 4", len(results))
		}
		ada := results[0].GetUser()
		if !ada.GetCredentials().GetPasswordSet() || len(ada.GetEmails()) != 2 || ada.GetEmail() != "ada@example.com" {
			t.Fatalf("the first import = %v, want a user with both addresses and a password", results[0])
		}
		if !results[1].GetSkipped() || results[1].HasUser() {
			t.Fatalf("the second import = %v, want skipped: the address is held", results[1])
		}
		if results[2].GetReason() != emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT {
			t.Fatalf("the third import = %v, want INVALID_ARGUMENT for two primaries", results[2])
		}
		if results[3].GetReason() != emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_HASH_UNSUPPORTED {
			t.Fatalf("the fourth import = %v, want PASSWORD_HASH_UNSUPPORTED", results[3])
		}
		_, err = boot.ImportProjectUsers(h.ctx, adminv1.ImportProjectUsersRequest_builder{Parent: proto.String(w.project)}.Build())
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	})

	t.Run("reset credentials", func(t *testing.T) {
		imported, err := boot.ImportProjectUsers(h.ctx, adminv1.ImportProjectUsersRequest_builder{
			Parent: proto.String(w.project),
			Users:  []*emailauthnv1.ImportedUser{bcryptImport(importedEmail("reset@example.com", true))},
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		name := imported.GetResults()[0].GetUser().GetName()
		resetting := func(force bool, resets ...adminv1.CredentialReset) (*adminv1.ResetProjectUserCredentialsResponse, error) {
			return boot.ResetProjectUserCredentials(h.ctx, adminv1.ResetProjectUserCredentialsRequest_builder{Name: proto.String(name), Resets: resets, Force: proto.Bool(force)}.Build())
		}
		required, err := resetting(false, adminv1.CredentialReset_CREDENTIAL_RESET_REQUIRE_PASSWORD_CHANGE)
		if err != nil || !required.GetUser().GetCredentials().GetPasswordChangeRequired() {
			t.Fatalf("REQUIRE_PASSWORD_CHANGE = %v (%v), want a change required", required, err)
		}
		_, err = resetting(false, adminv1.CredentialReset_CREDENTIAL_RESET_PASSWORD)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_SIGN_IN_METHOD)
		cleared, err := resetting(true, adminv1.CredentialReset_CREDENTIAL_RESET_PASSWORD, adminv1.CredentialReset_CREDENTIAL_RESET_RECOVERY_CODES)
		if err != nil || cleared.GetUser().GetCredentials().GetPasswordSet() {
			t.Fatalf("a forced PASSWORD reset = %v (%v), want no password", cleared, err)
		}
		_, err = resetting(false, adminv1.CredentialReset_CREDENTIAL_RESET_REQUIRE_PASSWORD_CHANGE)
		wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_NOT_SET)
		set, err := boot.ResetProjectUserCredentials(h.ctx, adminv1.ResetProjectUserCredentialsRequest_builder{
			Name:   proto.String(name),
			Resets: []adminv1.CredentialReset{adminv1.CredentialReset_CREDENTIAL_RESET_PASSWORD},
			PasswordHash: emailauthnv1.PasswordHash_builder{
				Algorithm: emailauthnv1.PasswordHashAlgorithm_PASSWORD_HASH_ALGORITHM_BCRYPT.Enum(),
				Encoded:   proto.String(importedBcrypt),
			}.Build(),
		}.Build())
		if err != nil || !set.GetUser().GetCredentials().GetPasswordSet() {
			t.Fatalf("a PASSWORD reset with a hash = %v (%v), want a password", set, err)
		}
		_, err = resetting(false)
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		for _, eventType := range []string{"password.change_required", "password.removed", "password.set"} {
			if got := h.events(eventType); len(got) == 0 || got[len(got)-1].actorKind != "bootstrap_token" {
				t.Fatalf("%s events = %v, want the last by the bootstrap token", eventType, got)
			}
		}
	})

	t.Run("sessions", func(t *testing.T) {
		secret := w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
		h.flowSignIn(h.sdk(secret, ""), "seeded@example.com")
		h.flowSignIn(h.sdk(secret, ""), "seeded@example.com")
		listed, err := boot.ListProjectUserSessions(h.ctx, adminv1.ListProjectUserSessionsRequest_builder{Parent: proto.String(seeded.GetName())}.Build())
		if err != nil || len(listed.GetSessions()) != 2 {
			t.Fatalf("ListProjectUserSessions = %v (%v), want 2 sessions", listed, err)
		}
		one, err := boot.RevokeProjectUserSessions(h.ctx, adminv1.RevokeProjectUserSessionsRequest_builder{Name: proto.String(listed.GetSessions()[0].GetName())}.Build())
		if err != nil || one.GetRevokedCount() != 1 {
			t.Fatalf("revoking one session = %v (%v)", one, err)
		}
		rest, err := boot.RevokeProjectUserSessions(h.ctx, adminv1.RevokeProjectUserSessionsRequest_builder{Name: proto.String(seeded.GetName())}.Build())
		if err != nil || rest.GetRevokedCount() != 1 {
			t.Fatalf("revoking the rest = %v (%v), want 1", rest, err)
		}
		active, err := boot.ListProjectUserSessions(h.ctx, adminv1.ListProjectUserSessionsRequest_builder{Parent: proto.String(seeded.GetName())}.Build())
		if err != nil || len(active.GetSessions()) != 0 {
			t.Fatalf("active sessions = %v (%v), want none", active, err)
		}
	})

	t.Run("export", func(t *testing.T) {
		first, err := boot.ExportProjectUsers(h.ctx, adminv1.ExportProjectUsersRequest_builder{
			Parent:   proto.String(w.project),
			Format:   adminv1.ExportFormat_EXPORT_FORMAT_CSV.Enum(),
			PageSize: proto.Int32(2),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		records, err := csv.NewReader(bytes.NewReader(first.GetContent())).ReadAll()
		if err != nil || len(records) != 3 || records[0][0] != "id" || first.GetNextPageToken() == "" {
			t.Fatalf("the first CSV page = %q (%v), want a header, two rows, and a next page", first.GetContent(), err)
		}
		second, err := boot.ExportProjectUsers(h.ctx, adminv1.ExportProjectUsersRequest_builder{
			Parent:    proto.String(w.project),
			Format:    adminv1.ExportFormat_EXPORT_FORMAT_JSONL.Enum(),
			PageSize:  proto.Int32(2),
			PageToken: proto.String(first.GetNextPageToken()),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(string(second.GetContent())), "\n")
		if len(lines) != 2 || !strings.HasPrefix(lines[0], `{"name":"projects/`) || strings.Contains(string(second.GetContent()), "$2a$") {
			t.Fatalf("the second page = %q, want two JSON users and no hashes", second.GetContent())
		}
		_, err = boot.ExportProjectUsers(h.ctx, adminv1.ExportProjectUsersRequest_builder{Parent: proto.String(w.project)}.Build())
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	})

	t.Run("list filters", func(t *testing.T) {
		filtered, err := boot.ListProjectUsers(h.ctx, adminv1.ListProjectUsersRequest_builder{Parent: proto.String(w.project), EmailContains: proto.String("SEEDED")}.Build())
		if err != nil || len(filtered.GetUsers()) != 1 || !filtered.GetUsers()[0].HasCredentials() {
			t.Fatalf("filtered = %v (%v), want the seeded user with credentials", filtered, err)
		}
		other := w.owner.createProject("Elsewhere")
		_, err = boot.ListProjectUsers(h.ctx, adminv1.ListProjectUsersRequest_builder{Parent: proto.String(w.project), Group: proto.String(other + "/groups/0193b2b4-7c7d-7d3e-8f00-000000000000")}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	})

	t.Run("delete redacts events", func(t *testing.T) {
		erased := newUser("erase-me@example.com")
		if _, err := boot.UpdateProjectUser(h.ctx, adminv1.UpdateProjectUserRequest_builder{
			User:       emailauthnv1.User_builder{Name: proto.String(erased.GetName()), Blocked: proto.Bool(true)}.Build(),
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"blocked"}},
		}.Build()); err != nil {
			t.Fatal(err)
		}
		if _, err := boot.DeleteProjectUser(h.ctx, adminv1.DeleteProjectUserRequest_builder{Name: proto.String(erased.GetName()), RedactEvents: proto.Bool(true)}.Build()); err != nil {
			t.Fatal(err)
		}
		left, err := postgres.Strings(h.ctx, h.db, `SELECT type FROM security_event WHERE email = 'erase-me@example.com' OR actor_label = 'erase-me@example.com' OR target_label = 'erase-me@example.com'`)
		if err != nil || len(left) != 0 {
			t.Fatalf("events still naming the address: %v (%v)", left, err)
		}
		if got := h.events("user.events_redacted"); len(got) != 1 || got[0].actorKind != "bootstrap_token" {
			t.Fatalf("user.events_redacted events = %v", got)
		}
		_, err = boot.GetProjectUser(h.ctx, adminv1.GetProjectUserRequest_builder{Name: proto.String(erased.GetName())}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	})
}
