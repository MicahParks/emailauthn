package admin

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/emailtmpl"
	"github.com/MicahParks/emailauthn/internal/oidc"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/redirect"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	maxClientURIs          = 50
	maxClientAllowedGroups = 100
	maxClientSecrets       = 2
	maxClientLogoPixels    = 4000
)

var clientUpdatePaths = []string{"display_name", "redirect_uris", "post_logout_redirect_uris", "allowed_groups", "always_reauthenticate", "introspection_allowed"}

type OidcClientServer struct {
	Deps *Deps
}

var _ adminv1connect.OidcClientServiceHandler = (*OidcClientServer)(nil)

func (s *OidcClientServer) client(ctx context.Context, field, name string, write bool) (Scope, sqlc.OidcClient, error) {
	min := Viewer
	if write {
		min = Developer
	}
	scope, ids, err := s.Deps.Named(ctx, resource.OidcClient, field, name, min, write)
	if err != nil {
		return Scope{}, sqlc.OidcClient{}, err
	}
	return s.row(ctx, scope, ids[1].UUID)
}

func (s *OidcClientServer) row(ctx context.Context, scope Scope, clientID uuid.UUID) (Scope, sqlc.OidcClient, error) {
	row, err := s.Deps.DB.GetOidcClient(ctx, sqlc.GetOidcClientParams{ProjectID: scope.Project.ID, ID: clientID})
	if postgres.IsNotFound(err) {
		return Scope{}, sqlc.OidcClient{}, apierr.NotFound("%s does not exist", resource.Format(resource.OidcClient, scope.Project.ID, clientID))
	}
	if err != nil {
		return Scope{}, sqlc.OidcClient{}, fmt.Errorf("load OIDC client: %w", err)
	}
	return scope, row, nil
}

func (s *OidcClientServer) wire(ctx context.Context, q *sqlc.Queries, clients []sqlc.OidcClient) ([]*adminv1.OidcClient, error) {
	ids := make([]uuid.UUID, len(clients))
	for i, c := range clients {
		ids[i] = c.ID
	}
	secretRows, err := q.ListOidcClientSecrets(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list OIDC client secrets: %w", err)
	}
	groupRows, err := q.ListOidcClientAllowedGroups(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list OIDC client allowed groups: %w", err)
	}
	logoRows, err := q.ListOidcClientLogoVersions(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list OIDC client logos: %w", err)
	}
	secrets := map[uuid.UUID][]sqlc.OidcClientSecret{}
	for _, row := range secretRows {
		secrets[row.OidcClientID] = append(secrets[row.OidcClientID], row)
	}
	groups := map[uuid.UUID][]uuid.UUID{}
	for _, row := range groupRows {
		groups[row.OidcClientID] = append(groups[row.OidcClientID], row.GroupID)
	}
	logos := map[uuid.UUID]sqlc.ListOidcClientLogoVersionsRow{}
	for _, row := range logoRows {
		logos[row.OidcClientID] = row
	}
	out := make([]*adminv1.OidcClient, len(clients))
	for i, c := range clients {
		logoURI := ""
		logo, ok := logos[c.ID]
		if ok {
			logoURI = oidc.ClientLogoURI(s.Deps.Identities.Issuer(c.ProjectID), c.ID, logo.Version)
		}
		out[i] = wire.OidcClient(c, groups[c.ID], secrets[c.ID], logoURI, logo.Sha256)
	}
	return out, nil
}

func (s *OidcClientServer) wireOne(ctx context.Context, q *sqlc.Queries, c sqlc.OidcClient) (*adminv1.OidcClient, error) {
	out, err := s.wire(ctx, q, []sqlc.OidcClient{c})
	if err != nil {
		return nil, err
	}
	return out[0], nil
}

func (s *OidcClientServer) event(ctx context.Context, q *sqlc.Queries, scope Scope, t emailauthnv1.EventType, c sqlc.OidcClient, detail map[string]any) error {
	return s.Deps.Record(ctx, q, scope, securitylog.Event{
		Type:  t,
		Actor: scope.Actor(),
		Target: securitylog.Target{
			Type:     "oidc_client",
			ID:       &c.ID,
			Label:    c.DisplayName,
			Resource: resource.Format(resource.OidcClient, c.ProjectID, c.ID),
		},
		ClientID: c.ID.String(),
		Detail:   detail,
	})
}

func clientKind(k adminv1.OidcClientKind) (string, error) {
	kind := wire.EnumText(k)
	if kind != oidc.KindConfidential && kind != oidc.KindPublic {
		return "", apierr.InvalidArgument("oidc_client.kind is required: OIDC_CLIENT_KIND_CONFIDENTIAL or OIDC_CLIENT_KIND_PUBLIC")
	}
	return kind, nil
}

func clientURIs(field string, raw []string, kind string) ([]string, error) {
	if len(raw) > maxClientURIs {
		return nil, apierr.InvalidArgument("oidc_client.%s holds at most %d URIs", field, maxClientURIs)
	}
	out := []string{}
	for _, uri := range raw {
		uri = strings.TrimSpace(uri)
		u, err := url.Parse(uri)
		native := err == nil && kind == oidc.KindPublic && strings.Contains(u.Scheme, ".") && u.Fragment == "" && len(uri) <= redirect.MaxLength
		if !native {
			if err := redirect.Validate(uri); err != nil {
				return nil, apierr.InvalidArgument("oidc_client.%s: %v", field, err)
			}
		}
		if !slices.Contains(out, uri) {
			out = append(out, uri)
		}
	}
	return out, nil
}

func clientAllowedGroups(projectID uuid.UUID, names []string) ([]uuid.UUID, error) {
	if len(names) > maxClientAllowedGroups {
		return nil, apierr.InvalidArgument("oidc_client.allowed_groups holds at most %d groups", maxClientAllowedGroups)
	}
	ids := []uuid.UUID{}
	for _, name := range names {
		parsed, err := resource.Parse(resource.Group, name)
		if err != nil {
			return nil, apierr.InvalidArgument("oidc_client.allowed_groups: %v", err)
		}
		if parsed[0].UUID != projectID {
			return nil, apierr.NotFound("oidc_client.allowed_groups: %s is not a group of this project", name)
		}
		if !slices.Contains(ids, parsed[1].UUID) {
			ids = append(ids, parsed[1].UUID)
		}
	}
	return ids, nil
}

func clientIntrospection(kind string, allowed bool) error {
	if allowed && kind != oidc.KindConfidential {
		return apierr.InvalidArgument("oidc_client.introspection_allowed is for confidential clients only; a public client cannot authenticate to the introspection endpoint")
	}
	return nil
}

func clientLogo(content []byte, declared string) (string, image.Config, error) {
	if len(content) == 0 || len(content) > emailtmpl.LogoMaxBytes {
		return "", image.Config{}, apierr.InvalidArgument("content is required and at most %d KB", emailtmpl.LogoMaxBytes>>10)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return "", image.Config{}, apierr.InvalidArgument("content is not a PNG or JPEG image")
	}
	contentType := "image/" + format
	if !slices.Contains(emailtmpl.LogoContentTypes, contentType) {
		return "", image.Config{}, apierr.InvalidArgument("content is %s; a logo is a PNG or JPEG", format)
	}
	if declared != "" && declared != contentType {
		return "", image.Config{}, apierr.InvalidArgument("content_type is %s, but the content is %s", declared, contentType)
	}
	if cfg.Width > maxClientLogoPixels || cfg.Height > maxClientLogoPixels {
		return "", image.Config{}, apierr.InvalidArgument("the image is %d×%d; a logo is at most %d pixels on a side", cfg.Width, cfg.Height, maxClientLogoPixels)
	}
	return contentType, cfg, nil
}

func setAllowedGroups(ctx context.Context, q *sqlc.Queries, c sqlc.OidcClient, groups []uuid.UUID) error {
	if err := q.DeleteOidcClientAllowedGroups(ctx, c.ID); err != nil {
		return fmt.Errorf("clear OIDC client allowed groups: %w", err)
	}
	if len(groups) == 0 {
		return nil
	}
	added, err := q.AddOidcClientAllowedGroups(ctx, sqlc.AddOidcClientAllowedGroupsParams{OidcClientID: c.ID, ProjectID: c.ProjectID, GroupIds: groups})
	if err != nil {
		return fmt.Errorf("add OIDC client allowed groups: %w", err)
	}
	if added == int64(len(groups)) {
		return nil
	}
	found, err := q.ListGroupIDs(ctx, sqlc.ListGroupIDsParams{ProjectID: c.ProjectID, Ids: groups})
	if err != nil {
		return fmt.Errorf("list groups: %w", err)
	}
	for _, id := range groups {
		if !slices.Contains(found, id) {
			return apierr.NotFound("oidc_client.allowed_groups: %s does not exist", resource.Format(resource.Group, c.ProjectID, id))
		}
	}
	return fmt.Errorf("added %d of %d allowed groups", added, len(groups))
}

func createClientSecret(ctx context.Context, q *sqlc.Queries, clientID uuid.UUID) (sqlc.OidcClientSecret, string, error) {
	plaintext := oidc.NewSecret()
	row, err := q.CreateOidcClientSecret(ctx, sqlc.CreateOidcClientSecretParams{
		OidcClientID: clientID,
		SecretHash:   secret.Hash(plaintext),
		Hint:         wire.SecretHint(plaintext),
	})
	if err != nil {
		return sqlc.OidcClientSecret{}, "", fmt.Errorf("store OIDC client secret: %w", err)
	}
	return row, plaintext, nil
}

func touchClient(ctx context.Context, q *sqlc.Queries, c sqlc.OidcClient) (sqlc.OidcClient, error) {
	row, err := q.UpdateOidcClient(ctx, sqlc.UpdateOidcClientParams{ProjectID: c.ProjectID, ID: c.ID})
	if err != nil {
		return sqlc.OidcClient{}, fmt.Errorf("touch OIDC client: %w", err)
	}
	return row, nil
}

func lockClient(ctx context.Context, q *sqlc.Queries, c sqlc.OidcClient, etag string) (sqlc.OidcClient, error) {
	locked, err := q.GetOidcClientForUpdate(ctx, sqlc.GetOidcClientForUpdateParams{ProjectID: c.ProjectID, ID: c.ID})
	if postgres.IsNotFound(err) {
		return sqlc.OidcClient{}, apierr.NotFound("%s does not exist", resource.Format(resource.OidcClient, c.ProjectID, c.ID))
	}
	if err != nil {
		return sqlc.OidcClient{}, fmt.Errorf("lock OIDC client: %w", err)
	}
	return locked, checkEtag("OIDC client", etag, locked.UpdatedAt)
}

func (s *OidcClientServer) CreateOidcClient(ctx context.Context, req *adminv1.CreateOidcClientRequest) (*adminv1.CreateOidcClientResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Developer, true)
	if err != nil {
		return nil, err
	}
	in := req.GetOidcClient()
	if in == nil {
		return nil, apierr.InvalidArgument("oidc_client is required")
	}
	name, err := field.RequiredDisplayName(in.GetDisplayName(), "oidc_client.display_name")
	if err != nil {
		return nil, err
	}
	kind, err := clientKind(in.GetKind())
	if err != nil {
		return nil, err
	}
	redirectURIs, err := clientURIs("redirect_uris", in.GetRedirectUris(), kind)
	if err != nil {
		return nil, err
	}
	logoutURIs, err := clientURIs("post_logout_redirect_uris", in.GetPostLogoutRedirectUris(), kind)
	if err != nil {
		return nil, err
	}
	groups, err := clientAllowedGroups(scope.Project.ID, in.GetAllowedGroups())
	if err != nil {
		return nil, err
	}
	if err := clientIntrospection(kind, in.GetIntrospectionAllowed()); err != nil {
		return nil, err
	}
	resp, _, err := create(ctx, s.Deps, scope.Caller, req, func(q *sqlc.Queries) (*adminv1.CreateOidcClientResponse, error) {
		created, err := q.CreateOidcClient(ctx, sqlc.CreateOidcClientParams{
			ProjectID:              scope.Project.ID,
			DisplayName:            name,
			Kind:                   kind,
			RedirectUris:           redirectURIs,
			PostLogoutRedirectUris: logoutURIs,
			AlwaysReauthenticate:   in.GetAlwaysReauthenticate(),
			IntrospectionAllowed:   in.GetIntrospectionAllowed(),
		})
		if err != nil {
			return nil, fmt.Errorf("create OIDC client: %w", err)
		}
		if err := setAllowedGroups(ctx, q, created, groups); err != nil {
			return nil, err
		}
		var outSecret *adminv1.OidcClientSecret
		if kind == oidc.KindConfidential {
			row, plaintext, err := createClientSecret(ctx, q, created.ID)
			if err != nil {
				return nil, err
			}
			outSecret = wire.OidcClientSecret(created.ProjectID, row, plaintext)
		}
		if err := s.event(ctx, q, scope, emailauthnv1.EventType_EVENT_TYPE_OIDC_CLIENT_CREATED, created, map[string]any{"kind": kind}); err != nil {
			return nil, err
		}
		out, err := s.wireOne(ctx, q, created)
		if err != nil {
			return nil, err
		}
		return adminv1.CreateOidcClientResponse_builder{OidcClient: out, Secret: outSecret}.Build(), nil
	})
	return resp, err
}

func (s *OidcClientServer) GetOidcClient(ctx context.Context, req *adminv1.GetOidcClientRequest) (*adminv1.GetOidcClientResponse, error) {
	_, row, err := s.client(ctx, "name", req.GetName(), false)
	if err != nil {
		return nil, err
	}
	out, err := s.wireOne(ctx, s.Deps.DB.Queries, row)
	if err != nil {
		return nil, err
	}
	return adminv1.GetOidcClientResponse_builder{OidcClient: out}.Build(), nil
}

func (s *OidcClientServer) ListOidcClients(ctx context.Context, req *adminv1.ListOidcClientsRequest) (*adminv1.ListOidcClientsResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	rows, err := s.Deps.DB.ListOidcClients(ctx, scope.Project.ID)
	if err != nil {
		return nil, fmt.Errorf("list OIDC clients: %w", err)
	}
	out, err := s.wire(ctx, s.Deps.DB.Queries, rows)
	if err != nil {
		return nil, err
	}
	return adminv1.ListOidcClientsResponse_builder{
		OidcClients:  out,
		DiscoveryUri: proto.String(s.Deps.Identities.Issuer(scope.Project.ID) + "/.well-known/openid-configuration"),
	}.Build(), nil
}

func (s *OidcClientServer) UpdateOidcClient(ctx context.Context, req *adminv1.UpdateOidcClientRequest) (*adminv1.UpdateOidcClientResponse, error) {
	in := req.GetOidcClient()
	if in == nil {
		return nil, apierr.InvalidArgument("oidc_client is required")
	}
	var paths []string
	for _, path := range req.GetUpdateMask().GetPaths() {
		switch {
		case path == "kind":
			return nil, apierr.InvalidArgument("oidc_client.kind cannot change; create a new client instead")
		case !slices.Contains(clientUpdatePaths, path):
			return nil, apierr.InvalidArgument("update_mask path %q cannot be written", path)
		case !slices.Contains(paths, path):
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return nil, apierr.InvalidArgument("update_mask is required")
	}
	scope, current, err := s.client(ctx, "oidc_client.name", in.GetName(), true)
	if err != nil {
		return nil, err
	}
	params := sqlc.UpdateOidcClientParams{ProjectID: current.ProjectID, ID: current.ID}
	var groups []uuid.UUID
	for _, path := range paths {
		switch path {
		case "display_name":
			name, err := field.RequiredDisplayName(in.GetDisplayName(), "oidc_client.display_name")
			if err != nil {
				return nil, err
			}
			params.DisplayName = &name
		case "redirect_uris":
			if params.RedirectUris, err = clientURIs(path, in.GetRedirectUris(), current.Kind); err != nil {
				return nil, err
			}
		case "post_logout_redirect_uris":
			if params.PostLogoutRedirectUris, err = clientURIs(path, in.GetPostLogoutRedirectUris(), current.Kind); err != nil {
				return nil, err
			}
		case "allowed_groups":
			if groups, err = clientAllowedGroups(current.ProjectID, in.GetAllowedGroups()); err != nil {
				return nil, err
			}
		case "always_reauthenticate":
			params.AlwaysReauthenticate = new(in.GetAlwaysReauthenticate())
		case "introspection_allowed":
			if err := clientIntrospection(current.Kind, in.GetIntrospectionAllowed()); err != nil {
				return nil, err
			}
			params.IntrospectionAllowed = new(in.GetIntrospectionAllowed())
		}
	}
	var out *adminv1.OidcClient
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := lockClient(ctx, q, current, in.GetEtag()); err != nil {
			return err
		}
		updated, err := q.UpdateOidcClient(ctx, params)
		if postgres.IsNotFound(err) {
			return apierr.NotFound("%s does not exist", in.GetName())
		}
		if err != nil {
			return fmt.Errorf("update OIDC client: %w", err)
		}
		if slices.Contains(paths, "allowed_groups") {
			if err := setAllowedGroups(ctx, q, updated, groups); err != nil {
				return err
			}
		}
		if err := s.event(ctx, q, scope, emailauthnv1.EventType_EVENT_TYPE_OIDC_CLIENT_UPDATED, updated, map[string]any{"fields": paths}); err != nil {
			return err
		}
		out, err = s.wireOne(ctx, q, updated)
		return err
	})
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateOidcClientResponse_builder{OidcClient: out}.Build(), nil
}

func (s *OidcClientServer) DeleteOidcClient(ctx context.Context, req *adminv1.DeleteOidcClientRequest) (*adminv1.DeleteOidcClientResponse, error) {
	scope, row, err := s.client(ctx, "name", req.GetName(), true)
	if err != nil {
		return nil, err
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		locked, err := lockClient(ctx, q, row, req.GetEtag())
		if err != nil {
			return err
		}
		if _, err := q.DeleteOidcClient(ctx, sqlc.DeleteOidcClientParams{ProjectID: locked.ProjectID, ID: locked.ID}); err != nil {
			return fmt.Errorf("delete OIDC client: %w", err)
		}
		return s.event(ctx, q, scope, emailauthnv1.EventType_EVENT_TYPE_OIDC_CLIENT_DELETED, locked, map[string]any{"kind": locked.Kind})
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.DeleteOidcClientResponse{}, nil
}

func (s *OidcClientServer) CreateOidcClientSecret(ctx context.Context, req *adminv1.CreateOidcClientSecretRequest) (*adminv1.CreateOidcClientSecretResponse, error) {
	scope, row, err := s.client(ctx, "parent", req.GetParent(), true)
	if err != nil {
		return nil, err
	}
	if row.Kind != oidc.KindConfidential {
		return nil, apierr.InvalidArgument("%s is a public client, which has no secrets; it authenticates with PKCE alone", req.GetParent())
	}
	resp, _, err := create(ctx, s.Deps, scope.Caller, req, func(q *sqlc.Queries) (*adminv1.CreateOidcClientSecretResponse, error) {
		if _, err := lockClient(ctx, q, row, ""); err != nil {
			return nil, err
		}
		existing, err := q.ListOidcClientSecrets(ctx, []uuid.UUID{row.ID})
		if err != nil {
			return nil, fmt.Errorf("list OIDC client secrets: %w", err)
		}
		if len(existing) >= maxClientSecrets {
			return nil, apierr.NewWithMetadata(connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_LIMIT_REACHED,
				map[string]string{"limit": "oidc_client_secrets", "max": strconv.Itoa(maxClientSecrets)},
				"a client holds at most %d secrets; delete the one it no longer uses first", maxClientSecrets)
		}
		created, plaintext, err := createClientSecret(ctx, q, row.ID)
		if err != nil {
			return nil, err
		}
		touched, err := touchClient(ctx, q, row)
		if err != nil {
			return nil, err
		}
		if err := s.event(ctx, q, scope, emailauthnv1.EventType_EVENT_TYPE_OIDC_CLIENT_SECRET_CREATED, touched, map[string]any{"secret": created.ID.String()}); err != nil {
			return nil, err
		}
		return adminv1.CreateOidcClientSecretResponse_builder{Secret: wire.OidcClientSecret(row.ProjectID, created, plaintext)}.Build(), nil
	})
	return resp, err
}

func (s *OidcClientServer) DeleteOidcClientSecret(ctx context.Context, req *adminv1.DeleteOidcClientSecretRequest) (*adminv1.DeleteOidcClientSecretResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.OidcClientSecret, "name", req.GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	scope, row, err := s.row(ctx, scope, ids[1].UUID)
	if err != nil {
		return nil, err
	}
	secretID := ids[2].UUID
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := lockClient(ctx, q, row, ""); err != nil {
			return err
		}
		existing, err := q.ListOidcClientSecrets(ctx, []uuid.UUID{row.ID})
		if err != nil {
			return fmt.Errorf("list OIDC client secrets: %w", err)
		}
		if !slices.ContainsFunc(existing, func(sec sqlc.OidcClientSecret) bool { return sec.ID == secretID }) {
			return apierr.NotFound("%s does not exist", req.GetName())
		}
		if row.Kind == oidc.KindConfidential && len(existing) == 1 {
			return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_SIGN_IN_METHOD,
				"this is the client's only secret; create its replacement and move the client to it before deleting this one")
		}
		if _, err := q.DeleteOidcClientSecret(ctx, sqlc.DeleteOidcClientSecretParams{OidcClientID: row.ID, ID: secretID}); err != nil {
			return fmt.Errorf("delete OIDC client secret: %w", err)
		}
		touched, err := touchClient(ctx, q, row)
		if err != nil {
			return err
		}
		return s.event(ctx, q, scope, emailauthnv1.EventType_EVENT_TYPE_OIDC_CLIENT_SECRET_DELETED, touched, map[string]any{"secret": secretID.String()})
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.DeleteOidcClientSecretResponse{}, nil
}

func (s *OidcClientServer) UploadOidcClientLogo(ctx context.Context, req *adminv1.UploadOidcClientLogoRequest) (*adminv1.UploadOidcClientLogoResponse, error) {
	scope, row, err := s.client(ctx, "name", req.GetName(), true)
	if err != nil {
		return nil, err
	}
	contentType, cfg, err := clientLogo(req.GetContent(), strings.TrimSpace(req.GetContentType()))
	if err != nil {
		return nil, err
	}
	var out *adminv1.OidcClient
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := lockClient(ctx, q, row, req.GetEtag()); err != nil {
			return err
		}
		if err := q.UpsertOidcClientLogo(ctx, sqlc.UpsertOidcClientLogoParams{
			OidcClientID: row.ID,
			Content:      req.GetContent(),
			ContentType:  contentType,
			Width:        int32(cfg.Width),
			Height:       int32(cfg.Height),
		}); err != nil {
			return fmt.Errorf("store OIDC client logo: %w", err)
		}
		touched, err := touchClient(ctx, q, row)
		if err != nil {
			return err
		}
		if err := s.event(ctx, q, scope, emailauthnv1.EventType_EVENT_TYPE_OIDC_CLIENT_UPDATED, touched, map[string]any{
			"logo":   "uploaded",
			"width":  cfg.Width,
			"height": cfg.Height,
		}); err != nil {
			return err
		}
		out, err = s.wireOne(ctx, q, touched)
		return err
	})
	if err != nil {
		return nil, err
	}
	return adminv1.UploadOidcClientLogoResponse_builder{OidcClient: out}.Build(), nil
}

func (s *OidcClientServer) DeleteOidcClientLogo(ctx context.Context, req *adminv1.DeleteOidcClientLogoRequest) (*adminv1.DeleteOidcClientLogoResponse, error) {
	scope, row, err := s.client(ctx, "name", req.GetName(), true)
	if err != nil {
		return nil, err
	}
	var out *adminv1.OidcClient
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := lockClient(ctx, q, row, req.GetEtag()); err != nil {
			return err
		}
		deleted, err := q.DeleteOidcClientLogo(ctx, row.ID)
		if err != nil {
			return fmt.Errorf("delete OIDC client logo: %w", err)
		}
		if deleted == 0 {
			return apierr.NotFound("%s has no logo", req.GetName())
		}
		touched, err := touchClient(ctx, q, row)
		if err != nil {
			return err
		}
		if err := s.event(ctx, q, scope, emailauthnv1.EventType_EVENT_TYPE_OIDC_CLIENT_UPDATED, touched, map[string]any{"logo": "removed"}); err != nil {
			return err
		}
		out, err = s.wireOne(ctx, q, touched)
		return err
	})
	if err != nil {
		return nil, err
	}
	return adminv1.DeleteOidcClientLogoResponse_builder{OidcClient: out}.Build(), nil
}
