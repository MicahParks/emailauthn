package dashboard

import (
	"context"
	"uuid"

	"google.golang.org/protobuf/proto"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type ConnectionServer struct {
	*Deps
}

var _ dashboardv1connect.ConnectionServiceHandler = (*ConnectionServer)(nil)

func named(pattern, name string) (uuid.UUID, error) {
	ids, err := resource.Parse(pattern, name)
	if err != nil {
		return uuid.UUID{}, apierr.InvalidArgument("%v", err)
	}
	return ids[0].UUID, nil
}

func (s *ConnectionServer) GetAuthorization(ctx context.Context, req *dashboardv1.GetAuthorizationRequest) (*dashboardv1.GetAuthorizationResponse, error) {
	id, err := named(resource.Authorization, req.GetName())
	if err != nil {
		return nil, err
	}
	authorization, err := s.OAuth.Authorization(ctx, id)
	if err != nil {
		return nil, err
	}
	return dashboardv1.GetAuthorizationResponse_builder{Authorization: wire.Authorization(authorization)}.Build(), nil
}

func (s *ConnectionServer) ApproveAuthorization(ctx context.Context, req *dashboardv1.ApproveAuthorizationRequest) (*dashboardv1.ApproveAuthorizationResponse, error) {
	id, err := named(resource.Authorization, req.GetName())
	if err != nil {
		return nil, err
	}
	scopes := make([]string, len(req.GetScopes()))
	for i, scope := range req.GetScopes() {
		scopes[i] = wire.EnumText(scope)
	}
	// A request that is gone says so before anyone signs in again for it.
	if _, err := s.OAuth.Authorization(ctx, id); err != nil {
		return nil, err
	}
	principal := principalFrom(ctx)
	caller, err := s.accountCaller(ctx, principal)
	if err != nil {
		return nil, err
	}
	if err := s.Identities.RequireRecent(ctx, s.DB.Queries, caller); err != nil {
		return nil, err
	}
	target, err := s.OAuth.Approve(ctx, id, principal.Account.ID, scopes, func(q *sqlc.Queries, a sqlc.OauthAuthorization) error {
		return securitylog.Write(ctx, q, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_MCP_CONNECTION_APPROVED,
			Origin: principal.Origin(),
			Target: securitylog.Target{Type: "mcp_connection", ID: &a.ID, Label: a.ClientName, Resource: resource.Format(resource.Authorization, a.ID)},
			Detail: map[string]any{"client_id": a.ClientID, "scope": a.GrantedScope},
		})
	})
	if err != nil {
		return nil, err
	}
	return dashboardv1.ApproveAuthorizationResponse_builder{RedirectUri: proto.String(target)}.Build(), nil
}

func (s *ConnectionServer) DenyAuthorization(ctx context.Context, req *dashboardv1.DenyAuthorizationRequest) (*dashboardv1.DenyAuthorizationResponse, error) {
	id, err := named(resource.Authorization, req.GetName())
	if err != nil {
		return nil, err
	}
	target, err := s.OAuth.Deny(ctx, id)
	if err != nil {
		return nil, err
	}
	return dashboardv1.DenyAuthorizationResponse_builder{RedirectUri: proto.String(target)}.Build(), nil
}

func (s *ConnectionServer) ListConnections(ctx context.Context, _ *dashboardv1.ListConnectionsRequest) (*dashboardv1.ListConnectionsResponse, error) {
	rows, err := s.OAuth.Connections(ctx, principalFrom(ctx).Account.ID)
	if err != nil {
		return nil, err
	}
	connections := make([]*dashboardv1.Connection, len(rows))
	for i, row := range rows {
		connections[i] = wire.Connection(row)
	}
	return dashboardv1.ListConnectionsResponse_builder{Connections: connections}.Build(), nil
}

func (s *ConnectionServer) DeleteConnection(ctx context.Context, req *dashboardv1.DeleteConnectionRequest) (*dashboardv1.DeleteConnectionResponse, error) {
	id, err := named(resource.Connection, req.GetName())
	if err != nil {
		return nil, err
	}
	principal := principalFrom(ctx)
	err = s.OAuth.Disconnect(ctx, principal.Account.ID, id, func(q *sqlc.Queries, removed sqlc.OauthConnection) error {
		return securitylog.Write(ctx, q, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_MCP_CONNECTION_DELETED,
			Origin: principal.Origin(),
			Target: securitylog.Target{Type: "mcp_connection", ID: &id, Label: removed.ClientName, Resource: resource.Format(resource.Connection, id)},
		})
	})
	if err != nil {
		return nil, err
	}
	return &dashboardv1.DeleteConnectionResponse{}, nil
}
