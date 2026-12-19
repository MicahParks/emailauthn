package admin

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/durationpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/apikey"
	"github.com/MicahParks/emailauthn/internal/page"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/project"
	"github.com/MicahParks/emailauthn/internal/redirect"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	maxRedirectURIs   = 50
	maxAllowedOrigins = 50
)

var (
	developerProjectPaths = []string{"redirect_uris", "allowed_origins"}
	projectPaths          = []string{"redirect_uris", "allowed_origins", "display_name", "challenge_lifetime", "code_length", "max_attempts",
		"access_token_lifetime", "session_lifetime", "session_idle_lifetime"}
)

type ProjectServer struct {
	adminv1connect.UnimplementedProjectServiceHandler
	Deps *Deps
}

var _ adminv1connect.ProjectServiceHandler = (*ProjectServer)(nil)

func projectTarget(p sqlc.Project) securitylog.Target {
	return securitylog.Target{Type: "project", ID: &p.ID, Label: p.DisplayName, Resource: resource.Format(resource.Project, p.ID)}
}

func (d *Deps) wireProjects(ctx context.Context, projects []sqlc.Project, roles []Role) ([]*adminv1.Project, error) {
	ids := make([]uuid.UUID, len(projects))
	for i, p := range projects {
		ids[i] = p.ID
	}
	sending, err := d.DB.ListProjectsWithEmailProvider(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list email providers: %w", err)
	}
	wired := make([]*adminv1.Project, len(projects))
	for i, p := range projects {
		wired[i] = wire.AdminProject(p, d.Identities.Issuer(p.ID), roles[i], !slices.Contains(sending, p.ID))
	}
	return wired, nil
}

func (d *Deps) wireProject(ctx context.Context, p sqlc.Project, role Role) (*adminv1.Project, error) {
	projects, err := d.wireProjects(ctx, []sqlc.Project{p}, []Role{role})
	if err != nil {
		return nil, err
	}
	return projects[0], nil
}

func (d *Deps) lockProject(ctx context.Context, q *sqlc.Queries, id uuid.UUID, etag string) (sqlc.Project, error) {
	current, err := q.GetProjectForUpdate(ctx, id)
	if postgres.IsNotFound(err) {
		return sqlc.Project{}, apierr.NotFound("project %s does not exist", id)
	}
	if err != nil {
		return sqlc.Project{}, fmt.Errorf("lock project: %w", err)
	}
	if err := checkEtag("project", etag, current.UpdatedAt); err != nil {
		return sqlc.Project{}, err
	}
	return current, nil
}

func (s *ProjectServer) CreateProject(ctx context.Context, req *adminv1.CreateProjectRequest) (*adminv1.CreateProjectResponse, error) {
	caller, err := s.Deps.InstanceAdmin(ctx, true)
	if err != nil {
		return nil, err
	}
	name, err := field.RequiredDisplayName(req.GetProject().GetDisplayName(), "project.display_name")
	if err != nil {
		return nil, err
	}
	paths := createdProjectPaths(req.GetProject())
	params, err := projectChange(uuid.UUID{}, req.GetProject(), paths)
	if err != nil {
		return nil, err
	}
	resp, _, err := create(ctx, s.Deps, caller, req, func(q *sqlc.Queries) (*adminv1.CreateProjectResponse, error) {
		created, err := project.Provision(ctx, q, s.Deps.Identities, name, false)
		if err != nil {
			return nil, err
		}
		event := securitylog.Event{Type: emailauthnv1.EventType_EVENT_TYPE_PROJECT_CREATED}
		if len(paths) > 0 {
			params.ID = created.ID
			if created, err = q.UpdateProject(ctx, params); err != nil {
				return nil, fmt.Errorf("set project fields: %w", err)
			}
			event.Detail = map[string]any{"fields": paths}
		}
		event.Target = projectTarget(created)
		scope := Scope{Caller: caller, Project: created, Role: Owner}
		if err := s.Deps.Record(ctx, q, scope, event); err != nil {
			return nil, err
		}
		secretKey, secretValue, err := s.Deps.createApiKey(ctx, q, scope, newKey{kind: apikey.Secret, displayName: "Default secret key"})
		if err != nil {
			return nil, err
		}
		publishableKey, _, err := s.Deps.createApiKey(ctx, q, scope, newKey{kind: apikey.Publishable, displayName: "Default publishable key"})
		if err != nil {
			return nil, err
		}
		return adminv1.CreateProjectResponse_builder{
			Project:        wire.AdminProject(created, s.Deps.Identities.Issuer(created.ID), Owner, true),
			SecretKey:      wire.AdminApiKey(secretKey, secretValue),
			PublishableKey: wire.AdminApiKey(publishableKey, ""),
		}.Build(), nil
	})
	return resp, err
}

func (s *ProjectServer) GetProject(ctx context.Context, req *adminv1.GetProjectRequest) (*adminv1.GetProjectResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	wired, err := s.Deps.wireProject(ctx, scope.Project, scope.Role)
	if err != nil {
		return nil, err
	}
	return adminv1.GetProjectResponse_builder{Project: wired}.Build(), nil
}

func (s *ProjectServer) ListProjects(ctx context.Context, req *adminv1.ListProjectsRequest) (*adminv1.ListProjectsResponse, error) {
	caller, err := s.Deps.Caller(ctx)
	if err != nil {
		return nil, err
	}
	size := page.Size(req.GetPageSize())
	before, err := page.Decode(req.GetPageToken())
	if err != nil {
		return nil, err
	}
	var projects []sqlc.Project
	var roles []Role
	var next string
	if caller.InstanceAdmin() {
		rows, err := s.Deps.DB.ListProjectsPage(ctx, sqlc.ListProjectsPageParams{Before: before, RowLimit: size + 1})
		if err != nil {
			return nil, fmt.Errorf("list projects: %w", err)
		}
		projects, next = page.Next(rows, size, func(p sqlc.Project) uuid.UUID { return p.ID })
		for range projects {
			roles = append(roles, Owner)
		}
	} else {
		rows, err := s.Deps.DB.ListProjectsForAccountPage(ctx, sqlc.ListProjectsForAccountPageParams{AccountID: caller.Account.ID, Before: before, RowLimit: size + 1})
		if err != nil {
			return nil, fmt.Errorf("list projects: %w", err)
		}
		rows, next = page.Next(rows, size, func(row sqlc.ListProjectsForAccountPageRow) uuid.UUID { return row.Project.ID })
		for _, row := range rows {
			projects = append(projects, row.Project)
			roles = append(roles, wire.EnumOf[Role](row.Role))
		}
	}
	wired, err := s.Deps.wireProjects(ctx, projects, roles)
	if err != nil {
		return nil, err
	}
	return adminv1.ListProjectsResponse_builder{Projects: wired, NextPageToken: &next}.Build(), nil
}

func boundedDuration(d *durationpb.Duration, path string, min, max time.Duration) (*time.Duration, error) {
	value := d.AsDuration()
	if value < min || value > max {
		return nil, apierr.InvalidArgument("%s must be between %s and %s", field.Label(path), min, max)
	}
	return &value, nil
}

func normalizeOrigin(raw string) (string, error) {
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", apierr.InvalidArgument("%q is not an origin; use scheme://host[:port]", raw)
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !redirect.IsLoopback(u.Hostname())) {
		return "", apierr.InvalidArgument("%q must use https; http is accepted for localhost only", raw)
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

func redirectURIs(raw []string) ([]string, error) {
	if len(raw) > maxRedirectURIs {
		return nil, apierr.InvalidArgument("a project holds at most %d redirect URIs", maxRedirectURIs)
	}
	uris := []string{}
	for _, uri := range raw {
		uri = strings.TrimSpace(uri)
		if err := redirect.Validate(uri); err != nil {
			return nil, apierr.InvalidArgument("%v", err)
		}
		if !slices.Contains(uris, uri) {
			uris = append(uris, uri)
		}
	}
	return uris, nil
}

func allowedOrigins(raw []string) ([]string, error) {
	if len(raw) > maxAllowedOrigins {
		return nil, apierr.InvalidArgument("a project holds at most %d allowed origins", maxAllowedOrigins)
	}
	origins := []string{}
	for _, value := range raw {
		origin, err := normalizeOrigin(strings.TrimSpace(value))
		if err != nil {
			return nil, err
		}
		if !slices.Contains(origins, origin) {
			origins = append(origins, origin)
		}
	}
	return origins, nil
}

func createdProjectPaths(in *adminv1.Project) []string {
	set := map[string]bool{
		"redirect_uris":         len(in.GetRedirectUris()) > 0,
		"allowed_origins":       len(in.GetAllowedOrigins()) > 0,
		"challenge_lifetime":    in.HasChallengeLifetime(),
		"code_length":           in.HasCodeLength(),
		"max_attempts":          in.HasMaxAttempts(),
		"access_token_lifetime": in.HasAccessTokenLifetime(),
		"session_lifetime":      in.HasSessionLifetime(),
		"session_idle_lifetime": in.HasSessionIdleLifetime(),
	}
	var paths []string
	for _, path := range projectPaths {
		if set[path] {
			paths = append(paths, path)
		}
	}
	return paths
}

func projectChange(id uuid.UUID, in *adminv1.Project, paths []string) (sqlc.UpdateProjectParams, error) {
	params := sqlc.UpdateProjectParams{ID: id}
	var err error
	for _, path := range paths {
		switch path {
		case "redirect_uris":
			params.RedirectUris, err = redirectURIs(in.GetRedirectUris())
		case "allowed_origins":
			params.AllowedOrigins, err = allowedOrigins(in.GetAllowedOrigins())
		case "display_name":
			var name string
			name, err = field.RequiredDisplayName(in.GetDisplayName(), "project.display_name")
			params.DisplayName = &name
		case "challenge_lifetime":
			params.ChallengeLifetime, err = boundedDuration(in.GetChallengeLifetime(), path, time.Minute, time.Hour)
		case "code_length":
			if in.GetCodeLength() < 6 || in.GetCodeLength() > 10 {
				return params, apierr.InvalidArgument("the code length must be between 6 and 10 digits")
			}
			params.CodeLength = field.Masked(paths, path, in.GetCodeLength())
		case "max_attempts":
			if in.GetMaxAttempts() < 3 || in.GetMaxAttempts() > 10 {
				return params, apierr.InvalidArgument("the number of attempts must be between 3 and 10")
			}
			params.MaxAttempts = field.Masked(paths, path, in.GetMaxAttempts())
		case "access_token_lifetime":
			params.AccessTokenLifetime, err = boundedDuration(in.GetAccessTokenLifetime(), path, time.Minute, 24*time.Hour)
		case "session_lifetime":
			params.SessionLifetime, err = boundedDuration(in.GetSessionLifetime(), path, time.Hour, 400*24*time.Hour)
		case "session_idle_lifetime":
			params.SessionIdleLifetime, err = boundedDuration(in.GetSessionIdleLifetime(), path, 0, 400*24*time.Hour)
		}
		if err != nil {
			return params, err
		}
	}
	return params, nil
}

func (s *ProjectServer) UpdateProject(ctx context.Context, req *adminv1.UpdateProjectRequest) (*adminv1.UpdateProjectResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "project.name", req.GetProject().GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	paths := req.GetUpdateMask().GetPaths()
	if err := field.RequireMask(paths, projectPaths...); err != nil {
		return nil, err
	}
	if slices.ContainsFunc(paths, func(path string) bool { return !slices.Contains(developerProjectPaths, path) }) {
		if err := scope.Require(Admin); err != nil {
			return nil, err
		}
	}
	params, err := projectChange(scope.Project.ID, req.GetProject(), paths)
	if err != nil {
		return nil, err
	}
	var updated sqlc.Project
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := s.Deps.lockProject(ctx, q, scope.Project.ID, req.GetProject().GetEtag()); err != nil {
			return err
		}
		var err error
		updated, err = q.UpdateProject(ctx, params)
		if err != nil {
			return fmt.Errorf("update project: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_PROJECT_UPDATED,
			Target: projectTarget(updated),
			Detail: map[string]any{"fields": paths},
		})
	})
	if err != nil {
		return nil, err
	}
	wired, err := s.Deps.wireProject(ctx, updated, scope.Role)
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateProjectResponse_builder{Project: wired}.Build(), nil
}

func (s *ProjectServer) DeleteProject(ctx context.Context, req *adminv1.DeleteProjectRequest) (*adminv1.DeleteProjectResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "name", req.GetName(), Owner, true)
	if err != nil {
		return nil, err
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		locked, err := s.Deps.lockProject(ctx, q, scope.Project.ID, req.GetEtag())
		if err != nil {
			return err
		}
		if err := s.Deps.Record(ctx, q, scope, securitylog.Event{Type: emailauthnv1.EventType_EVENT_TYPE_PROJECT_DELETED, Target: projectTarget(locked)}); err != nil {
			return err
		}
		if err := q.DeleteProject(ctx, scope.Project.ID); err != nil {
			return fmt.Errorf("delete project: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.Deps.Identities.ForgetKeys(scope.Project.ID)
	return &adminv1.DeleteProjectResponse{}, nil
}
