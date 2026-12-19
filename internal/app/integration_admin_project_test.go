//go:build integration

package app_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
)

func adminProjects(c *connect.Client) adminv1connect.ProjectServiceClient {
	return adminv1connect.NewProjectServiceClient(c)
}

func (h *harness) adminProject(c *connect.Client, name string) *adminv1.Project {
	h.t.Helper()
	got, err := adminProjects(c).GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(name)}.Build())
	if err != nil {
		h.t.Fatal(err)
	}
	return got.GetProject()
}

func TestAdminProjects(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	runGates(t, callers, map[string]gate{
		"get": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := adminProjects(c).GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(w.project)}.Build())
			return err
		}},
		"update redirect URIs": {min: developerRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := adminProjects(c).UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
				Project:    adminv1.Project_builder{Name: proto.String(w.project), RedirectUris: []string{"https://" + label + ".example.com/callback"}}.Build(),
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"redirect_uris"}},
			}.Build())
			return err
		}},
		"update the code length": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := adminProjects(c).UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
				Project:    adminv1.Project_builder{Name: proto.String(w.project), CodeLength: proto.Int32(8)}.Build(),
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"code_length"}},
			}.Build())
			return err
		}},
		"create": {min: instanceRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := adminProjects(c).CreateProject(h.ctx, adminv1.CreateProjectRequest_builder{
				Project: adminv1.Project_builder{DisplayName: proto.String("By " + label)}.Build(),
			}.Build())
			return err
		}},
	})
	h.wantActors("project.updated", callers, developerRole)
	h.wantActors("project.created", callers, instanceRole)

	t.Run("create", func(t *testing.T) {
		create := func(id, displayName string) (*adminv1.CreateProjectResponse, error) {
			return adminProjects(callers.bootstrap).CreateProject(h.ctx, adminv1.CreateProjectRequest_builder{
				Project:   adminv1.Project_builder{DisplayName: proto.String(displayName)}.Build(),
				RequestId: proto.String(id),
			}.Build())
		}
		first, err := create("4b6f7c2a-terraform", "Terraform")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(first.GetSecretKey().GetSecret(), "ea_sk_") || !strings.HasPrefix(first.GetPublishableKey().GetSecret(), "ea_pk_") ||
			first.GetSecretKey().GetCreator() != "bootstrap" || first.GetProject().GetRole() != adminv1.MemberRole_MEMBER_ROLE_OWNER ||
			!first.GetProject().GetCapturesEmail() || first.GetProject().GetEtag() == "" {
			t.Fatalf("created %v", first)
		}
		again, err := create("4b6f7c2a-terraform", "Terraform")
		if err != nil || !proto.Equal(first, again) {
			t.Fatalf("a retry got %v (%v), want the first response", again, err)
		}
		_, err = create("4b6f7c2a-terraform", "Other")
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		keys, err := adminv1connect.NewApiKeyServiceClient(callers.bootstrap).ListApiKeys(h.ctx, adminv1.ListApiKeysRequest_builder{Parent: proto.String(first.GetProject().GetName())}.Build())
		if err != nil || len(keys.GetApiKeys()) != 2 {
			t.Fatalf("the new project has %d keys (%v), want 2", len(keys.GetApiKeys()), err)
		}
		_, err = adminProjects(callers.bootstrap).CreateProject(h.ctx, adminv1.CreateProjectRequest_builder{Project: &adminv1.Project{}}.Build())
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	})

	t.Run("list", func(t *testing.T) {
		all := map[string]bool{}
		token := ""
		for range 20 {
			listed, err := adminProjects(callers.bootstrap).ListProjects(h.ctx, adminv1.ListProjectsRequest_builder{PageSize: proto.Int32(2), PageToken: proto.String(token)}.Build())
			if err != nil {
				t.Fatal(err)
			}
			if len(listed.GetProjects()) > 2 {
				t.Fatalf("a page of %d, want at most 2", len(listed.GetProjects()))
			}
			for _, p := range listed.GetProjects() {
				if all[p.GetName()] {
					t.Fatalf("%s listed twice", p.GetName())
				}
				all[p.GetName()] = true
			}
			if token = listed.GetNextPageToken(); token == "" {
				break
			}
		}
		if len(all) != 4 || !all[w.project] {
			t.Fatalf("the bootstrap token listed %d projects, want every one", len(all))
		}
		viewer := callers.named("viewer")
		listed, err := adminProjects(viewer.client).ListProjects(h.ctx, &adminv1.ListProjectsRequest{})
		if err != nil || len(listed.GetProjects()) != 1 || listed.GetProjects()[0].GetName() != w.project || listed.GetProjects()[0].GetRole() != adminv1.MemberRole_MEMBER_ROLE_VIEWER {
			t.Fatalf("a viewer listed %v (%v), want only its project, as a viewer", listed.GetProjects(), err)
		}
		listed, err = adminProjects(callers.named("non-member").client).ListProjects(h.ctx, &adminv1.ListProjectsRequest{})
		if err != nil || len(listed.GetProjects()) != 0 {
			t.Fatalf("a non-member listed %v (%v), want none", listed.GetProjects(), err)
		}
		_, err = adminProjects(callers.bootstrap).ListProjects(h.ctx, adminv1.ListProjectsRequest_builder{PageToken: proto.String("not a token")}.Build())
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	})

	t.Run("etag", func(t *testing.T) {
		before := h.adminProject(callers.bootstrap, w.project)
		update := func(etag, displayName string) (*adminv1.UpdateProjectResponse, error) {
			return adminProjects(callers.bootstrap).UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
				Project:    adminv1.Project_builder{Name: proto.String(w.project), DisplayName: proto.String(displayName), Etag: proto.String(etag)}.Build(),
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
			}.Build())
		}
		updated, err := update(before.GetEtag(), "Renamed")
		if err != nil {
			t.Fatal(err)
		}
		if updated.GetProject().GetEtag() == before.GetEtag() || updated.GetProject().GetDisplayName() != "Renamed" {
			t.Fatalf("updated %v, want a new etag and the name", updated.GetProject())
		}
		_, err = update(before.GetEtag(), "Stale")
		wantReason(t, err, connect.CodeAborted, emailauthnv1.ErrorReason_ERROR_REASON_ETAG_MISMATCH)
		if _, err := update("", "Storefront"); err != nil {
			t.Fatal(err)
		}
		doomed, err := adminProjects(callers.bootstrap).CreateProject(h.ctx, adminv1.CreateProjectRequest_builder{Project: adminv1.Project_builder{DisplayName: proto.String("Doomed")}.Build()}.Build())
		if err != nil {
			t.Fatal(err)
		}
		_, err = adminProjects(callers.bootstrap).DeleteProject(h.ctx, adminv1.DeleteProjectRequest_builder{Name: proto.String(doomed.GetProject().GetName()), Etag: proto.String(`"stale"`)}.Build())
		wantReason(t, err, connect.CodeAborted, emailauthnv1.ErrorReason_ERROR_REASON_ETAG_MISMATCH)
		if _, err := adminProjects(callers.bootstrap).DeleteProject(h.ctx, adminv1.DeleteProjectRequest_builder{Name: proto.String(doomed.GetProject().GetName()), Etag: proto.String(doomed.GetProject().GetEtag())}.Build()); err != nil {
			t.Fatal(err)
		}
		_, err = adminProjects(callers.bootstrap).GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(doomed.GetProject().GetName())}.Build())
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	})

	t.Run("validation", func(t *testing.T) {
		tests := map[string]struct {
			project *adminv1.Project
			paths   []string
		}{
			"an http origin":         {project: adminv1.Project_builder{AllowedOrigins: []string{"http://app.example.com"}}.Build(), paths: []string{"allowed_origins"}},
			"a code too long":        {project: adminv1.Project_builder{CodeLength: proto.Int32(11)}.Build(), paths: []string{"code_length"}},
			"sign-ups in the policy": {project: &adminv1.Project{}, paths: []string{"sign_ups_enabled"}},
			"no mask":                {project: &adminv1.Project{}},
		}
		for name, tc := range tests {
			t.Run(name, func(t *testing.T) {
				tc.project.SetName(w.project)
				_, err := adminProjects(callers.bootstrap).UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{Project: tc.project, UpdateMask: &fieldmaskpb.FieldMask{Paths: tc.paths}}.Build())
				wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
			})
		}
	})

	t.Run("delete", func(t *testing.T) {
		tests := map[string]struct {
			role     adminv1.MemberRole
			readOnly bool
		}{
			"an admin":          {role: adminRole},
			"an owner":          {role: ownerRole},
			"a read-only token": {role: ownerRole, readOnly: true},
			"a non-member":      {role: noRole},
		}
		for name, tc := range tests {
			t.Run(name, func(t *testing.T) {
				doomed, err := adminProjects(callers.bootstrap).CreateProject(h.ctx, adminv1.CreateProjectRequest_builder{Project: adminv1.Project_builder{DisplayName: proto.String("Doomed")}.Build()}.Build())
				if err != nil {
					t.Fatal(err)
				}
				b := h.signedIn("doomer" + strings.ReplaceAll(name, " ", "") + "@example.com")
				if tc.role != noRole {
					h.join(b, doomed.GetProject().GetName(), tc.role)
				}
				client := b.rpc()
				if tc.readOnly {
					client = h.bearer(b.token("read-only", true))
				}
				_, err = adminProjects(client).DeleteProject(h.ctx, adminv1.DeleteProjectRequest_builder{Name: proto.String(doomed.GetProject().GetName())}.Build())
				if tc.readOnly {
					wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_TOKEN_READ_ONLY)
					return
				}
				wantRoleOutcome(t, err, tc.role, ownerRole)
			})
		}
		h.wantActors("project.deleted", adminCallers{all: []adminCaller{callers.named("bootstrap")}}, instanceRole)
	})

	t.Run("a developer's mask", func(t *testing.T) {
		developer := h.signedIn("signupdev@example.com")
		h.join(developer, w.project, developerRole)
		if _, err := developer.projects.UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
			Project:    adminv1.Project_builder{Name: proto.String(w.project), RedirectUris: []string{"https://dev.example.com/cb"}}.Build(),
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"redirect_uris"}},
		}.Build()); err != nil {
			t.Fatalf("a developer could not set the redirect URIs: %v", err)
		}
		_, err := developer.projects.UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
			Project:    adminv1.Project_builder{Name: proto.String(w.project), DisplayName: proto.String("Dev"), RedirectUris: []string{"https://dev.example.com/cb"}}.Build(),
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"redirect_uris", "display_name"}},
		}.Build())
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
	})
}

func TestAdminCreateProjectFields(t *testing.T) {
	h := newHarness(t, bootstrapped)
	bootstrap := h.bearer(bootstrapToken)
	created, err := adminProjects(bootstrap).CreateProject(h.ctx, adminv1.CreateProjectRequest_builder{
		Project: adminv1.Project_builder{
			DisplayName:         proto.String("Configured"),
			RedirectUris:        []string{"https://app.example.com/callback"},
			AllowedOrigins:      []string{"https://app.example.com/"},
			ChallengeLifetime:   durationpb.New(20 * time.Minute),
			CodeLength:          proto.Int32(8),
			MaxAttempts:         proto.Int32(3),
			AccessTokenLifetime: durationpb.New(30 * time.Minute),
			SessionLifetime:     durationpb.New(7 * 24 * time.Hour),
			SessionIdleLifetime: durationpb.New(0),
		}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	got := h.adminProject(bootstrap, created.GetProject().GetName())
	if !slices.Equal(got.GetRedirectUris(), []string{"https://app.example.com/callback"}) || !slices.Equal(got.GetAllowedOrigins(), []string{"https://app.example.com"}) ||
		got.GetChallengeLifetime().AsDuration() != 20*time.Minute || got.GetCodeLength() != 8 || got.GetMaxAttempts() != 3 ||
		got.GetAccessTokenLifetime().AsDuration() != 30*time.Minute || got.GetSessionLifetime().AsDuration() != 7*24*time.Hour ||
		got.GetSessionIdleLifetime().AsDuration() != 0 || !proto.Equal(got, created.GetProject()) {
		t.Fatalf("created %v, read %v", created.GetProject(), got)
	}
	if detail := lastDetail(t, h, "project.created"); detail["fields"] == nil {
		t.Fatalf("the created event's detail is %v, want the fields set", detail)
	}

	defaults, err := adminProjects(bootstrap).CreateProject(h.ctx, adminv1.CreateProjectRequest_builder{
		Project: adminv1.Project_builder{DisplayName: proto.String("Defaults"), CodeLength: proto.Int32(7)}.Build(),
	}.Build())
	if err != nil || defaults.GetProject().GetCodeLength() != 7 || defaults.GetProject().GetMaxAttempts() != 5 || defaults.GetProject().GetChallengeLifetime().AsDuration() != 10*time.Minute {
		t.Fatalf("created %v (%v), want the unset fields at their defaults", defaults.GetProject(), err)
	}

	for label, p := range map[string]*adminv1.Project{
		"a code too long":       adminv1.Project_builder{DisplayName: proto.String("Bad"), CodeLength: proto.Int32(11)}.Build(),
		"an origin with a path": adminv1.Project_builder{DisplayName: proto.String("Bad"), AllowedOrigins: []string{"https://app.example.com/path"}}.Build(),
		"a session too long":    adminv1.Project_builder{DisplayName: proto.String("Bad"), SessionLifetime: durationpb.New(500 * 24 * time.Hour)}.Build(),
	} {
		t.Run(label, func(t *testing.T) {
			_, err := adminProjects(bootstrap).CreateProject(h.ctx, adminv1.CreateProjectRequest_builder{Project: p}.Build())
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		})
	}
}

func (h *harness) createNightly() (*adminv1.CreateProjectResponse, error) {
	return adminProjects(h.bearer(bootstrapToken)).CreateProject(h.ctx, adminv1.CreateProjectRequest_builder{
		Project:   adminv1.Project_builder{DisplayName: proto.String("Nightly")}.Build(),
		RequestId: proto.String("nightly-job"),
	}.Build())
}

func TestRequestIDIsKeptForADay(t *testing.T) {
	h := newHarness(t, bootstrapped)
	create := func() *adminv1.CreateProjectResponse {
		t.Helper()
		created, err := h.createNightly()
		if err != nil {
			t.Fatal(err)
		}
		return created
	}
	first := create()
	h.clock.Advance(24*time.Hour - time.Second)
	if again := create(); !proto.Equal(first, again) {
		t.Fatalf("within the day the retry got %v, want the first response", again)
	}
	h.clock.Advance(2 * time.Second)
	second := create()
	if second.GetProject().GetName() == first.GetProject().GetName() {
		t.Fatal("a request_id past its day answered the old response")
	}
	if again := create(); !proto.Equal(second, again) {
		t.Fatalf("a retry of the second create got %v, want its response", again)
	}
}

func TestRequestIDOfACallInFlight(t *testing.T) {
	h := newHarness(t, bootstrapped)
	first, err := h.createNightly()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := postgres.Strings(h.ctx, h.db, "SELECT caller FROM create_request UNION ALL SELECT method FROM create_request")
	if err != nil || len(keys) != 2 {
		t.Fatalf("stored requests %v (%v), want one", keys, err)
	}
	row, err := h.db.GetCreateRequest(h.ctx, sqlc.GetCreateRequestParams{Caller: keys[0], Method: keys[1], RequestID: "nightly-job"})
	if err != nil {
		t.Fatal(err)
	}
	if err := postgres.Exec(h.ctx, h.db, "DELETE FROM create_request"); err != nil {
		t.Fatal(err)
	}
	commit := postgrestest.Hold(t, h.db, func(q *sqlc.Queries) error {
		_, err := q.CreateCreateRequest(h.ctx, sqlc.CreateCreateRequestParams{
			Caller: row.Caller, Method: row.Method, RequestID: row.RequestID, RequestHash: row.RequestHash, ResponseSealed: row.ResponseSealed, CreatedAt: row.CreatedAt,
		})
		return err
	})
	var again *adminv1.CreateProjectResponse
	answered := postgrestest.Blocked(t, h.db, func() error {
		var err error
		again, err = h.createNightly()
		return err
	})
	commit()
	if err := answered(); err != nil || !proto.Equal(first, again) {
		t.Fatalf("a retry beside the call it repeats got %v (%v), want that call's response", again, err)
	}
	named, err := postgres.Strings(h.ctx, h.db, "SELECT id::TEXT FROM project WHERE display_name = 'Nightly'")
	if err != nil || len(named) != 1 {
		t.Fatalf("the request made projects %v (%v), want one", named, err)
	}
}
