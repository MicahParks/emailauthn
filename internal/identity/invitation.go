package identity

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/redirect"
)

func (s *Service) InviteUser(ctx context.Context, c Caller, f UserFields, rawEmail string, emailVerified bool, invitationURI string, groups ...uuid.UUID) (sqlc.EndUser, error) {
	if invitationURI == "" {
		return sqlc.EndUser{}, apierr.InvalidArgument("invitation_uri is required with send_invitation")
	}
	if err := redirect.Validate(invitationURI); err != nil {
		return sqlc.EndUser{}, apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVITATION_URI_NOT_ALLOWED, "invitation_uri: %v", err)
	}
	origins, err := s.invitationOrigins(ctx, c.Project)
	if err != nil {
		return sqlc.EndUser{}, err
	}
	if _, ok := origins[originOf(invitationURI)]; !ok {
		return sqlc.EndUser{}, apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVITATION_URI_NOT_ALLOWED,
			"invitation_uri %s shares no origin with a redirect URI or allowed origin of this project; add its origin to the project or to an OpenID Connect client first", invitationURI)
	}
	return s.createUser(ctx, c, f, rawEmail, emailVerified, invitationURI, groups)
}

func (s *Service) invitationOrigins(ctx context.Context, project sqlc.Project) (map[string]struct{}, error) {
	clients, err := s.db.ListOidcClients(ctx, project.ID)
	if err != nil {
		return nil, fmt.Errorf("list OIDC clients: %w", err)
	}
	uris := append(append([]string{}, project.RedirectUris...), project.AllowedOrigins...)
	for _, client := range clients {
		uris = append(uris, client.RedirectUris...)
	}
	origins := map[string]struct{}{}
	for _, uri := range uris {
		if origin := originOf(uri); origin != "" {
			origins[origin] = struct{}{}
		}
	}
	return origins, nil
}

func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

func (s *Service) queueInvitation(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, invitationURI string) (*Outbound, error) {
	link, err := redirect.WithQuery(invitationURI, url.Values{"login_hint": {user.Email}})
	if err != nil {
		return nil, err
	}
	return s.QueueInvitationEmail(ctx, q, c, user, "", link)
}
