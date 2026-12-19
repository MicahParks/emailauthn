package dashboard

import (
	"context"

	"google.golang.org/protobuf/proto"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/emaillog"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type EmailMessageServer struct {
	*Deps
}

var _ dashboardv1connect.EmailMessageServiceHandler = (*EmailMessageServer)(nil)

func (s *EmailMessageServer) systemProject(ctx context.Context) (sqlc.Project, error) {
	if !principalFrom(ctx).Account.InstanceAdmin {
		return sqlc.Project{}, apierr.PermissionDenied("only an instance admin reads the dashboard's own email")
	}
	return s.System(ctx)
}

func systemEmailMessage(m sqlc.EmailMessage) (*dashboardv1.EmailMessage, error) {
	return convert[*dashboardv1.EmailMessage](wire.AdminEmailMessage(m))
}

func (s *EmailMessageServer) ListSystemEmailMessages(ctx context.Context, req *dashboardv1.ListSystemEmailMessagesRequest) (*dashboardv1.ListSystemEmailMessagesResponse, error) {
	system, err := s.systemProject(ctx)
	if err != nil {
		return nil, err
	}
	filter := emaillog.Filter{PageSize: req.GetPageSize(), PageToken: req.GetPageToken(), ToContains: req.GetToContains()}
	for _, status := range req.GetStatuses() {
		filter.Statuses = append(filter.Statuses, wire.EnumText(status))
	}
	rows, next, err := emaillog.List(ctx, s.DB, system.ID, filter)
	if err != nil {
		return nil, err
	}
	messages := make([]*dashboardv1.EmailMessage, len(rows))
	for i, row := range rows {
		if messages[i], err = systemEmailMessage(row); err != nil {
			return nil, err
		}
	}
	return dashboardv1.ListSystemEmailMessagesResponse_builder{EmailMessages: messages, NextPageToken: proto.String(next)}.Build(), nil
}

func (s *EmailMessageServer) GetSystemEmailMessage(ctx context.Context, req *dashboardv1.GetSystemEmailMessageRequest) (*dashboardv1.GetSystemEmailMessageResponse, error) {
	system, err := s.systemProject(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := resource.Parse(resource.EmailMessage, req.GetName())
	if err != nil {
		return nil, apierr.InvalidArgument("%v", err)
	}
	if ids[0].UUID != system.ID {
		return nil, apierr.NotFound("email message %s does not exist", ids[1].Text)
	}
	message, err := emaillog.Get(ctx, s.DB, system.ID, ids[1])
	if err != nil {
		return nil, err
	}
	err = s.DB.Tx(ctx, func(q *sqlc.Queries) error {
		return securitylog.Write(ctx, q, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_EMAIL_MESSAGE_VIEWED,
			Origin: principalFrom(ctx).Origin(),
			Email:  message.ToAddress,
			Target: securitylog.Target{Type: "email_message", ID: &message.ID, Label: message.Purpose, Resource: req.GetName()},
		})
	})
	if err != nil {
		return nil, err
	}
	out, err := systemEmailMessage(message)
	if err != nil {
		return nil, err
	}
	return dashboardv1.GetSystemEmailMessageResponse_builder{EmailMessage: out}.Build(), nil
}
