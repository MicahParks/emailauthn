package admin

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"connectrpc.com/connect/v2"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/policy"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/upstream"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const maxProviderDisplayName = 64

var providerSlug = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,30}[a-z0-9])?$`)

var providerDisplayNames = map[upstream.Kind]string{
	upstream.KindGoogle:    "Google",
	upstream.KindApple:     "Apple",
	upstream.KindGitHub:    "GitHub",
	upstream.KindMicrosoft: "Microsoft",
	upstream.KindGitLab:    "GitLab",
	upstream.KindDiscord:   "Discord",
}

var providerSettingsPaths = map[upstream.Kind]string{
	upstream.KindApple:     "apple",
	upstream.KindMicrosoft: "microsoft",
	upstream.KindGitLab:    "gitlab",
	upstream.KindOIDC:      "oidc",
}

var secretDestinationFields = map[upstream.Kind]string{
	upstream.KindOIDC:   "oidc.issuer",
	upstream.KindGitLab: "gitlab.base_uri",
}

var providerUpdatePaths = []string{"display_name", "enabled", "allow_sign_up", "client_id", "client_secret", "apple", "microsoft", "gitlab", "oidc"}

type SocialProviderServer struct {
	Deps     *Deps
	Upstream *upstream.Service
}

var _ adminv1connect.SocialProviderServiceHandler = (*SocialProviderServer)(nil)

func (s *SocialProviderServer) callback(row sqlc.SocialProvider) string {
	return upstream.CallbackURI(s.Deps.Identities.Issuer(row.ProjectID), row.Slug)
}

func (s *SocialProviderServer) wire(row sqlc.SocialProvider) (*adminv1.SocialProvider, error) {
	p, err := upstream.Open(s.Deps.Identities.Keys(), row)
	if err != nil {
		return nil, err
	}
	return wire.SocialProvider(row, p.Settings, s.callback(row), p.ClientSecret), nil
}

func lockSocialProvider(ctx context.Context, q *sqlc.Queries, row sqlc.SocialProvider, etag string) (sqlc.SocialProvider, error) {
	locked, err := q.GetSocialProviderForUpdate(ctx, row.ID)
	if postgres.IsNotFound(err) {
		return sqlc.SocialProvider{}, apierr.NotFound("%s does not exist", resource.Format(resource.SocialProvider, row.ProjectID, row.Slug))
	}
	if err != nil {
		return sqlc.SocialProvider{}, fmt.Errorf("lock social provider: %w", err)
	}
	return locked, checkEtag("social provider", etag, locked.UpdatedAt)
}

func (s *SocialProviderServer) named(ctx context.Context, name string, write bool) (Scope, sqlc.SocialProvider, error) {
	role := Viewer
	if write {
		role = Admin
	}
	scope, ids, err := s.Deps.Named(ctx, resource.SocialProvider, "name", name, role, write)
	if err != nil {
		return Scope{}, sqlc.SocialProvider{}, err
	}
	row, err := s.Deps.DB.GetSocialProvider(ctx, sqlc.GetSocialProviderParams{ProjectID: scope.Project.ID, Slug: ids[1].Text})
	if postgres.IsNotFound(err) {
		return Scope{}, sqlc.SocialProvider{}, apierr.NotFound("%s does not exist", name)
	}
	if err != nil {
		return Scope{}, sqlc.SocialProvider{}, fmt.Errorf("load social provider: %w", err)
	}
	return scope, row, nil
}

func preparedError(err error) error {
	if se, ok := errors.AsType[*upstream.SettingsError](err); ok {
		return apierr.InvalidArgument("%s", se.Error())
	}
	if ie, ok := errors.AsType[*upstream.IssuerError](err); ok {
		return apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_ISSUER_INVALID, "%s", ie.Error())
	}
	return err
}

func providerDisplayName(raw string, kind upstream.Kind, slug string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		name = providerDisplayNames[kind]
	}
	if name == "" {
		name = slug
	}
	if utf8.RuneCountInString(name) > maxProviderDisplayName {
		return "", apierr.InvalidArgument("display_name is longer than %d characters", maxProviderDisplayName)
	}
	return name, nil
}

func providerSettings(kind upstream.Kind, in *adminv1.SocialProvider) (upstream.Settings, error) {
	want := providerSettingsPaths[kind]
	set := map[string]bool{"apple": in.HasApple(), "microsoft": in.HasMicrosoft(), "gitlab": in.HasGitlab(), "oidc": in.HasOidc()}
	for path, has := range set {
		if has && path != want {
			return upstream.Settings{}, apierr.InvalidArgument("%s settings do not fit a %s provider", path, kind)
		}
	}
	if (kind == upstream.KindApple || kind == upstream.KindOIDC) && !set[want] {
		return upstream.Settings{}, apierr.InvalidArgument("a %s provider needs its %s settings", kind, want)
	}
	return wire.SocialSettings(in), nil
}

func (s *SocialProviderServer) event(ctx context.Context, q *sqlc.Queries, scope Scope, t emailauthnv1.EventType, row sqlc.SocialProvider, detail map[string]any) error {
	return s.Deps.Record(ctx, q, scope, securitylog.Event{
		Type: t,
		Target: securitylog.Target{
			Type:     "social_provider",
			ID:       &row.ID,
			Label:    row.Slug,
			Resource: resource.Format(resource.SocialProvider, row.ProjectID, row.Slug),
		},
		Detail: detail,
	})
}

func requireAnotherFirstFactor(ctx context.Context, q *sqlc.Queries, row sqlc.SocialProvider) error {
	if !row.Enabled {
		return nil
	}
	p, err := q.GetSignInPolicyForUpdate(ctx, row.ProjectID)
	if err != nil {
		return fmt.Errorf("lock sign-in policy: %w", err)
	}
	others, err := q.CountOtherEnabledSocialProviders(ctx, sqlc.CountOtherEnabledSocialProvidersParams{ProjectID: row.ProjectID, ID: row.ID})
	if err != nil {
		return fmt.Errorf("count social providers: %w", err)
	}
	if policy.FirstFactorEnabled(p, others) {
		return nil
	}
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED,
		"%s is the project's only way to sign in; enable another first factor first", row.Slug)
}

func (s *SocialProviderServer) CreateSocialProvider(ctx context.Context, req *adminv1.CreateSocialProviderRequest) (*adminv1.CreateSocialProviderResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Admin, true)
	if err != nil {
		return nil, err
	}
	projectID := scope.Project.ID
	in := req.GetSocialProvider()
	if in == nil {
		return nil, apierr.InvalidArgument("social_provider is required")
	}
	slug := in.GetId()
	if !providerSlug.MatchString(slug) {
		return nil, apierr.InvalidArgument("id %q is not 1 to 32 lowercase letters, digits, and hyphens, starting with a letter", slug)
	}
	kind := upstream.Kind(wire.EnumText(in.GetKind()))
	if kind == "" {
		return nil, apierr.InvalidArgument("kind is required")
	}
	settings, err := providerSettings(kind, in)
	if err != nil {
		return nil, err
	}
	name, err := providerDisplayName(in.GetDisplayName(), kind, slug)
	if err != nil {
		return nil, err
	}
	if resp, found, err := stored[*adminv1.CreateSocialProviderResponse](ctx, s.Deps, scope.Caller, req); found || err != nil {
		return resp, err
	}
	p := upstream.Provider{Kind: kind, ClientID: strings.TrimSpace(in.GetClientId()), ClientSecret: in.GetClientSecret(), Settings: settings}
	settings, err = s.Upstream.Prepare(ctx, p)
	if err != nil {
		return nil, preparedError(err)
	}
	sealed, err := s.Deps.Identities.Keys().Seal(secret.PurposeSocialProviderSecret, []byte(p.ClientSecret))
	if err != nil {
		return nil, fmt.Errorf("seal the client secret: %w", err)
	}
	resp, _, err := create(ctx, s.Deps, scope.Caller, req, func(q *sqlc.Queries) (*adminv1.CreateSocialProviderResponse, error) {
		row, err := q.CreateSocialProvider(ctx, sqlc.CreateSocialProviderParams{
			ProjectID:    projectID,
			Slug:         slug,
			Kind:         string(kind),
			DisplayName:  name,
			Enabled:      !in.HasEnabled() || in.GetEnabled(),
			AllowSignUp:  !in.HasAllowSignUp() || in.GetAllowSignUp(),
			ClientID:     p.ClientID,
			SecretSealed: sealed,
			Settings:     settings.JSON(),
			CreatedAt:    s.Deps.Identities.Now(),
		})
		if postgres.IsUniqueViolation(err) {
			return nil, apierr.AlreadyExists("social provider %q already exists in this project", slug)
		}
		if err != nil {
			return nil, fmt.Errorf("create social provider: %w", err)
		}
		if err := s.event(ctx, q, scope, emailauthnv1.EventType_EVENT_TYPE_SOCIAL_PROVIDER_CREATED, row, map[string]any{"kind": string(kind)}); err != nil {
			return nil, err
		}
		out, err := s.wire(row)
		if err != nil {
			return nil, err
		}
		return adminv1.CreateSocialProviderResponse_builder{SocialProvider: out}.Build(), nil
	})
	return resp, err
}

func (s *SocialProviderServer) GetSocialProvider(ctx context.Context, req *adminv1.GetSocialProviderRequest) (*adminv1.GetSocialProviderResponse, error) {
	_, row, err := s.named(ctx, req.GetName(), false)
	if err != nil {
		return nil, err
	}
	out, err := s.wire(row)
	if err != nil {
		return nil, err
	}
	return adminv1.GetSocialProviderResponse_builder{SocialProvider: out}.Build(), nil
}

func (s *SocialProviderServer) ListSocialProviders(ctx context.Context, req *adminv1.ListSocialProvidersRequest) (*adminv1.ListSocialProvidersResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	rows, err := s.Deps.DB.ListSocialProviders(ctx, scope.Project.ID)
	if err != nil {
		return nil, fmt.Errorf("list social providers: %w", err)
	}
	out := make([]*adminv1.SocialProvider, len(rows))
	for i, row := range rows {
		if out[i], err = s.wire(row); err != nil {
			return nil, err
		}
	}
	return adminv1.ListSocialProvidersResponse_builder{SocialProviders: out}.Build(), nil
}

func (s *SocialProviderServer) UpdateSocialProvider(ctx context.Context, req *adminv1.UpdateSocialProviderRequest) (*adminv1.UpdateSocialProviderResponse, error) {
	in := req.GetSocialProvider()
	if in == nil {
		return nil, apierr.InvalidArgument("social_provider is required")
	}
	paths := req.GetUpdateMask().GetPaths()
	if err := field.RequireMask(paths, providerUpdatePaths...); err != nil {
		return nil, err
	}
	scope, row, err := s.named(ctx, in.GetName(), true)
	if err != nil {
		return nil, err
	}
	if err := checkEtag("social provider", in.GetEtag(), row.UpdatedAt); err != nil {
		return nil, err
	}
	kind := upstream.Kind(row.Kind)
	p, err := upstream.Open(s.Deps.Identities.Keys(), row)
	if err != nil {
		return nil, err
	}
	destination := upstream.SecretDestination(p)
	params := sqlc.UpdateSocialProviderParams{
		ID:           row.ID,
		DisplayName:  row.DisplayName,
		Enabled:      row.Enabled,
		AllowSignUp:  row.AllowSignUp,
		ClientID:     row.ClientID,
		SecretSealed: row.SecretSealed,
		Settings:     row.Settings,
		UpdatedAt:    s.Deps.Identities.Now(),
	}
	connection := false
	for _, path := range paths {
		switch path {
		case "display_name":
			if params.DisplayName, err = providerDisplayName(in.GetDisplayName(), kind, row.Slug); err != nil {
				return nil, err
			}
		case "enabled":
			params.Enabled = in.GetEnabled()
		case "allow_sign_up":
			params.AllowSignUp = in.GetAllowSignUp()
		case "client_id":
			p.ClientID, connection = strings.TrimSpace(in.GetClientId()), true
		case "client_secret":
			p.ClientSecret, connection = in.GetClientSecret(), true
		default:
			if path != providerSettingsPaths[kind] {
				return nil, apierr.InvalidArgument("%s settings do not fit a %s provider", path, kind)
			}
			if p.Settings, err = providerSettings(kind, in); err != nil {
				return nil, err
			}
			connection = true
		}
	}
	if upstream.SecretDestination(p) != destination && !slices.Contains(paths, "client_secret") {
		return nil, apierr.InvalidArgument("client_secret is required when %s changes: a stored client secret is never sent to an issuer it was not entered for",
			secretDestinationFields[kind])
	}
	if connection {
		settings, err := s.Upstream.Prepare(ctx, p)
		if err != nil {
			return nil, preparedError(err)
		}
		sealed, err := s.Deps.Identities.Keys().Seal(secret.PurposeSocialProviderSecret, []byte(p.ClientSecret))
		if err != nil {
			return nil, fmt.Errorf("seal the client secret: %w", err)
		}
		params.ClientID, params.SecretSealed, params.Settings = p.ClientID, sealed, settings.JSON()
	}
	read := in.GetEtag()
	if read == "" {
		read = wire.Etag(row.UpdatedAt)
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := lockSocialProvider(ctx, q, row, read); err != nil {
			return err
		}
		if row.Enabled && !params.Enabled {
			if err := requireAnotherFirstFactor(ctx, q, row); err != nil {
				return err
			}
		}
		var err error
		row, err = q.UpdateSocialProvider(ctx, params)
		if err != nil {
			return fmt.Errorf("update social provider: %w", err)
		}
		return s.event(ctx, q, scope, emailauthnv1.EventType_EVENT_TYPE_SOCIAL_PROVIDER_UPDATED, row, map[string]any{"fields": paths})
	})
	if err != nil {
		return nil, err
	}
	out, err := s.wire(row)
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateSocialProviderResponse_builder{SocialProvider: out}.Build(), nil
}

func (s *SocialProviderServer) DeleteSocialProvider(ctx context.Context, req *adminv1.DeleteSocialProviderRequest) (*adminv1.DeleteSocialProviderResponse, error) {
	scope, row, err := s.named(ctx, req.GetName(), true)
	if err != nil {
		return nil, err
	}
	var linked int64
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		locked, err := lockSocialProvider(ctx, q, row, req.GetEtag())
		if err != nil {
			return err
		}
		if err := requireAnotherFirstFactor(ctx, q, locked); err != nil {
			return err
		}
		linked, err = q.CountSocialIdentitiesByProvider(ctx, locked.ID)
		if err != nil {
			return fmt.Errorf("count linked identities: %w", err)
		}
		if linked > 0 && !req.GetForce() {
			return apierr.NewWithMetadata(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_SOCIAL_IDENTITY_IN_USE,
				map[string]string{"linked_identity_count": strconv.FormatInt(linked, 10)},
				"%d users have linked an identity through %s; pass force to delete them with it", linked, locked.Slug)
		}
		if _, err := q.DeleteSocialProvider(ctx, locked.ID); err != nil {
			return fmt.Errorf("delete social provider: %w", err)
		}
		return s.event(ctx, q, scope, emailauthnv1.EventType_EVENT_TYPE_SOCIAL_PROVIDER_DELETED, locked, map[string]any{"deleted_identity_count": linked})
	})
	if err != nil {
		return nil, err
	}
	return adminv1.DeleteSocialProviderResponse_builder{DeletedIdentityCount: new(int32(linked))}.Build(), nil
}
