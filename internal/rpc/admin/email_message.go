package admin

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/emaillog"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/page"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type EmailMessageServer struct {
	adminv1connect.UnimplementedEmailMessageServiceHandler
	Deps *Deps
}

var _ adminv1connect.EmailMessageServiceHandler = (*EmailMessageServer)(nil)

func (s *EmailMessageServer) ListEmailMessages(ctx context.Context, req *adminv1.ListEmailMessagesRequest) (*adminv1.ListEmailMessagesResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	filter := emaillog.Filter{PageSize: req.GetPageSize(), PageToken: req.GetPageToken(), ToContains: req.GetToContains()}
	for _, status := range req.GetStatuses() {
		filter.Statuses = append(filter.Statuses, wire.EnumText(status))
	}
	rows, next, err := emaillog.List(ctx, s.Deps.DB, scope.Project.ID, filter)
	if err != nil {
		return nil, err
	}
	messages := make([]*adminv1.EmailMessage, len(rows))
	for i, row := range rows {
		messages[i] = wire.AdminEmailMessage(row)
	}
	return adminv1.ListEmailMessagesResponse_builder{EmailMessages: messages, NextPageToken: proto.String(next)}.Build(), nil
}

func (s *EmailMessageServer) GetEmailMessage(ctx context.Context, req *adminv1.GetEmailMessageRequest) (*adminv1.GetEmailMessageResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.EmailMessage, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	message, err := emaillog.Get(ctx, s.Deps.DB, scope.Project.ID, ids[1])
	if err != nil {
		return nil, err
	}
	if scope.Require(Developer) != nil {
		message.Html, message.TextBody, message.Code, message.Link = nil, nil, nil, nil
		return adminv1.GetEmailMessageResponse_builder{EmailMessage: wire.AdminEmailMessage(message)}.Build(), nil
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_EMAIL_MESSAGE_VIEWED,
			Email:  message.ToAddress,
			Target: securitylog.Target{Type: "email_message", ID: &message.ID, Label: message.Purpose, Resource: req.GetName()},
		})
	})
	if err != nil {
		return nil, err
	}
	return adminv1.GetEmailMessageResponse_builder{EmailMessage: wire.AdminEmailMessage(message)}.Build(), nil
}

func (s *EmailMessageServer) ListSuppressions(ctx context.Context, req *adminv1.ListSuppressionsRequest) (*adminv1.ListSuppressionsResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	before, err := page.Decode(req.GetPageToken())
	if err != nil {
		return nil, err
	}
	size := page.Size(req.GetPageSize())
	rows, err := s.Deps.DB.ListSuppressions(ctx, sqlc.ListSuppressionsParams{
		ProjectID:     scope.Project.ID,
		Before:        before,
		EmailContains: strings.ToLower(strings.TrimSpace(req.GetEmailContains())),
		RowLimit:      size + 1,
	})
	if err != nil {
		return nil, fmt.Errorf("list suppressions: %w", err)
	}
	rows, next := page.Next(rows, size, func(r sqlc.Suppression) uuid.UUID { return r.ID })
	suppressions := make([]*adminv1.Suppression, len(rows))
	for i, row := range rows {
		suppressions[i] = wire.AdminSuppression(row)
	}
	return adminv1.ListSuppressionsResponse_builder{Suppressions: suppressions, NextPageToken: proto.String(next)}.Build(), nil
}

func (s *EmailMessageServer) CreateSuppression(ctx context.Context, req *adminv1.CreateSuppressionRequest) (*adminv1.CreateSuppressionResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Admin, true)
	if err != nil {
		return nil, err
	}
	email, err := identity.NormalizeEmail(req.GetSuppression().GetEmail())
	if err != nil {
		return nil, err
	}
	resp, _, err := create(ctx, s.Deps, scope.Caller, req, func(q *sqlc.Queries) (*adminv1.CreateSuppressionResponse, error) {
		suppression, err := q.UpsertSuppression(ctx, sqlc.UpsertSuppressionParams{ProjectID: scope.Project.ID, Email: email, Reason: "manual"})
		if err != nil {
			return nil, fmt.Errorf("create suppression: %w", err)
		}
		err = s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_SUPPRESSION_CREATED,
			Email:  email,
			Target: suppressionTarget(suppression),
		})
		if err != nil {
			return nil, err
		}
		return adminv1.CreateSuppressionResponse_builder{Suppression: wire.AdminSuppression(suppression)}.Build(), nil
	})
	return resp, err
}

func (s *EmailMessageServer) DeleteSuppression(ctx context.Context, req *adminv1.DeleteSuppressionRequest) (*adminv1.DeleteSuppressionResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.Suppression, "name", req.GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		deleted, err := q.DeleteSuppression(ctx, sqlc.DeleteSuppressionParams{ProjectID: scope.Project.ID, ID: ids[1].UUID})
		if postgres.IsNotFound(err) {
			return apierr.NotFound("suppression %s does not exist", ids[1].Text)
		}
		if err != nil {
			return fmt.Errorf("delete suppression: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_SUPPRESSION_DELETED,
			Email:  deleted.Email,
			Target: suppressionTarget(deleted),
		})
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.DeleteSuppressionResponse{}, nil
}

func suppressionTarget(s sqlc.Suppression) securitylog.Target {
	return securitylog.Target{Type: "suppression", ID: &s.ID, Label: s.Email, Resource: resource.Format(resource.Suppression, s.ProjectID, s.ID)}
}
