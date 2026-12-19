package product

import (
	"context"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type SessionServer struct {
	Identities *identity.Service
}

var _ emailauthnv1connect.SessionServiceHandler = (*SessionServer)(nil)

func (s *SessionServer) RefreshSession(ctx context.Context, req *emailauthnv1.RefreshSessionRequest) (*emailauthnv1.RefreshSessionResponse, error) {
	if req.GetRefreshToken() == "" {
		return nil, apierr.InvalidArgument("refresh_token is required")
	}
	caller, err := endUserCaller(ctx, req)
	if err != nil {
		return nil, err
	}
	session, tokens, err := s.Identities.RefreshSession(ctx, caller, req.GetRefreshToken(), nil)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.RefreshSessionResponse_builder{
		Session:               wire.Session(session),
		AccessToken:           proto.String(tokens.AccessToken),
		AccessTokenExpireTime: timestamppb.New(tokens.AccessExpires),
		RefreshToken:          proto.String(tokens.RefreshToken),
	}.Build(), nil
}

func (s *SessionServer) RevokeSession(ctx context.Context, req *emailauthnv1.RevokeSessionRequest) (*emailauthnv1.RevokeSessionResponse, error) {
	caller, err := endUserCaller(ctx, req)
	if err != nil {
		return nil, err
	}
	var session sqlc.Session
	switch {
	case req.HasRefreshToken():
		session, err = s.Identities.RevokeSessionByRefreshToken(ctx, caller, req.GetRefreshToken())
	case req.HasName():
		if !caller.Trusted && caller.User == nil {
			return nil, apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED,
				"revoking a session by name needs a secret key or the user's access token; a publishable key revokes by refresh_token")
		}
		ids, parseErr := named(caller, resource.UserSession, "name", req.GetName())
		if parseErr != nil {
			return nil, parseErr
		}
		session, err = s.Identities.RevokeSession(ctx, caller, ids[0].UUID, ids[1].UUID)
	default:
		return nil, apierr.InvalidArgument("target is required: a name or a refresh_token")
	}
	if err != nil {
		return nil, err
	}
	return emailauthnv1.RevokeSessionResponse_builder{Session: wire.Session(session)}.Build(), nil
}

func (s *SessionServer) AuthenticateSession(ctx context.Context, req *emailauthnv1.AuthenticateSessionRequest) (*emailauthnv1.AuthenticateSessionResponse, error) {
	if req.GetAccessToken() == "" {
		return nil, apierr.InvalidArgument("access_token is required")
	}
	session, user, err := s.Identities.AuthenticateSession(ctx, callerFrom(ctx), req.GetAccessToken())
	if err != nil {
		return nil, err
	}
	out, err := s.Identities.UserView(ctx, user)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.AuthenticateSessionResponse_builder{Session: wire.Session(session), User: out}.Build(), nil
}

func (s *SessionServer) GetSession(ctx context.Context, req *emailauthnv1.GetSessionRequest) (*emailauthnv1.GetSessionResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.UserSession, "name", req.GetName())
	if err != nil {
		return nil, err
	}
	session, err := s.Identities.GetSession(ctx, caller, ids[0].UUID, ids[1].UUID)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.GetSessionResponse_builder{Session: current(caller, session)}.Build(), nil
}

func (s *SessionServer) ListSessions(ctx context.Context, req *emailauthnv1.ListSessionsRequest) (*emailauthnv1.ListSessionsResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "parent", req.GetParent())
	if err != nil {
		return nil, err
	}
	rows, next, err := s.Identities.ListSessions(ctx, caller, ids[0].UUID, req.GetPageSize(), req.GetPageToken(), req.GetShowInactive())
	if err != nil {
		return nil, err
	}
	sessions := make([]*emailauthnv1.Session, len(rows))
	for i, row := range rows {
		sessions[i] = current(caller, row)
	}
	return emailauthnv1.ListSessionsResponse_builder{Sessions: sessions, NextPageToken: proto.String(next)}.Build(), nil
}

func (s *SessionServer) RevokeUserSessions(ctx context.Context, req *emailauthnv1.RevokeUserSessionsRequest) (*emailauthnv1.RevokeUserSessionsResponse, error) {
	caller, err := endUserCaller(ctx, req)
	if err != nil {
		return nil, err
	}
	ids, err := named(caller, resource.User, "user", req.GetUser())
	if err != nil {
		return nil, err
	}
	revoked, err := s.Identities.RevokeUserSessions(ctx, caller, ids[0].UUID, req.GetKeepCurrent())
	if err != nil {
		return nil, err
	}
	return emailauthnv1.RevokeUserSessionsResponse_builder{RevokedCount: proto.Int32(int32(revoked))}.Build(), nil
}

func current(c identity.Caller, session sqlc.Session) *emailauthnv1.Session {
	out := wire.Session(session)
	out.SetCurrent(c.Session != nil && c.Session.ID == session.ID)
	return out
}
