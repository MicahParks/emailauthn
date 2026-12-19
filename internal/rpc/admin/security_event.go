package admin

import (
	"bytes"
	"context"
	"fmt"
	"net/netip"
	"strings"
	"uuid"

	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/page"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	listDefault   = 100
	listMax       = 500
	exportDefault = 5000
	exportMax     = 5000
	everyProject  = "projects/-"
	instanceScope = "instance"
)

type SecurityEventServer struct {
	Deps *Deps
}

var _ adminv1connect.SecurityEventServiceHandler = (*SecurityEventServer)(nil)

type eventScope struct {
	params  sqlc.ListSecurityEventsParams
	caller  Caller
	project sqlc.Project
}

func size(requested, fallback, most int32) int32 {
	switch {
	case requested <= 0:
		return fallback
	case requested > most:
		return most
	default:
		return requested
	}
}

func (s *SecurityEventServer) scope(ctx context.Context, parent string) (eventScope, error) {
	switch parent {
	case "":
		return eventScope{}, apierr.InvalidArgument("parent is required: projects/{project}, projects/-, or instance")
	case instanceScope:
		caller, err := s.Deps.Caller(ctx)
		if err != nil {
			return eventScope{}, err
		}
		if !caller.InstanceAdmin() {
			return eventScope{}, apierr.PermissionDenied("only an instance admin reads the instance's security events")
		}
		return eventScope{caller: caller, params: sqlc.ListSecurityEventsParams{Instance: true}}, nil
	case everyProject:
		caller, err := s.Deps.Caller(ctx)
		if err != nil {
			return eventScope{}, err
		}
		if caller.InstanceAdmin() {
			return eventScope{caller: caller, params: sqlc.ListSecurityEventsParams{EveryProject: true}}, nil
		}
		rows, err := s.Deps.DB.ListProjectsForAccount(ctx, caller.Account.ID)
		if err != nil {
			return eventScope{}, fmt.Errorf("list projects: %w", err)
		}
		ids := make([]uuid.UUID, len(rows))
		for i, row := range rows {
			ids[i] = row.Project.ID
		}
		return eventScope{caller: caller, params: sqlc.ListSecurityEventsParams{ProjectIds: ids}}, nil
	}
	ids, err := resource.Parse(resource.Project, parent)
	if err != nil {
		return eventScope{}, apierr.InvalidArgument("parent: %v", err)
	}
	scope, err := s.Deps.Read(ctx, ids[0].UUID, Viewer)
	if err != nil {
		return eventScope{}, err
	}
	return eventScope{caller: scope.Caller, project: scope.Project, params: sqlc.ListSecurityEventsParams{ProjectIds: []uuid.UUID{scope.Project.ID}}}, nil
}

func filter(params *sqlc.ListSecurityEventsParams, f *adminv1.SecurityEventFilter) error {
	for _, t := range f.GetTypes() {
		if t == emailauthnv1.EventType_EVENT_TYPE_UNSPECIFIED {
			return apierr.InvalidArgument("filter.types holds an unspecified type")
		}
		params.Types = append(params.Types, wire.EventTypeText(t))
	}
	for _, source := range f.GetSources() {
		if source == emailauthnv1.EventSource_EVENT_SOURCE_UNSPECIFIED {
			return apierr.InvalidArgument("filter.sources holds an unspecified source")
		}
		params.Sources = append(params.Sources, wire.EnumText(source))
	}
	params.Outcome = wire.EnumText(f.GetOutcome())
	params.ActorKind = wire.EnumText(f.GetActorKind())
	params.RequestID = strings.TrimSpace(f.GetRequestId())
	if text := strings.TrimSpace(f.GetActorId()); text != "" {
		id, err := uuid.Parse(text)
		if err != nil {
			return apierr.InvalidArgument("filter.actor_id is not a UUID")
		}
		params.ActorID = &id
	}
	if f.GetEndUser() != "" {
		ids, err := resource.Parse(resource.User, f.GetEndUser())
		if err != nil {
			return apierr.InvalidArgument("filter.end_user: %v", err)
		}
		params.UserID = &ids[1].UUID
	}
	if f.GetEmail() != "" {
		email, err := identity.NormalizeEmail(f.GetEmail())
		if err != nil {
			return apierr.InvalidArgument("filter.email is not an email address")
		}
		params.Email = email
	}
	if text := strings.TrimSpace(f.GetIpAddress()); text != "" {
		ip, err := netip.ParseAddr(text)
		if err != nil {
			return apierr.InvalidArgument("filter.ip_address is not an IP address")
		}
		ip = ip.Unmap()
		params.IpAddress = &ip
	}
	if f.HasStartTime() {
		start := f.GetStartTime().AsTime()
		params.StartTime = &start
	}
	if f.HasEndTime() {
		end := f.GetEndTime().AsTime()
		params.EndTime = &end
	}
	if params.StartTime != nil && params.EndTime != nil && !params.EndTime.After(*params.StartTime) {
		return apierr.InvalidArgument("filter.end_time must be after filter.start_time")
	}
	return nil
}

func (s *SecurityEventServer) query(ctx context.Context, parent string, f *adminv1.SecurityEventFilter, token string, rows int32) (eventScope, []sqlc.SecurityEvent, string, error) {
	scope, err := s.scope(ctx, parent)
	if err != nil {
		return eventScope{}, nil, "", err
	}
	if err := filter(&scope.params, f); err != nil {
		return eventScope{}, nil, "", err
	}
	scope.params.Before, err = page.Decode(token)
	if err != nil {
		return eventScope{}, nil, "", err
	}
	scope.params.RowLimit = rows + 1
	found, err := s.Deps.DB.ListSecurityEvents(ctx, scope.params)
	if err != nil {
		return eventScope{}, nil, "", fmt.Errorf("list security events: %w", err)
	}
	found, next := page.Next(found, rows, func(r sqlc.SecurityEvent) uuid.UUID { return r.ID })
	return scope, found, next, nil
}

func (s *SecurityEventServer) ListSecurityEvents(ctx context.Context, req *adminv1.ListSecurityEventsRequest) (*adminv1.ListSecurityEventsResponse, error) {
	_, rows, next, err := s.query(ctx, req.GetParent(), req.GetFilter(), req.GetPageToken(), size(req.GetPageSize(), listDefault, listMax))
	if err != nil {
		return nil, err
	}
	system, err := s.Deps.System(ctx)
	if err != nil {
		return nil, err
	}
	events := make([]*emailauthnv1.Event, len(rows))
	for i, row := range rows {
		events[i] = securitylog.Proto(row, system.ID)
	}
	return adminv1.ListSecurityEventsResponse_builder{Events: events, NextPageToken: proto.String(next)}.Build(), nil
}

func (s *SecurityEventServer) GetSecurityEvent(ctx context.Context, req *adminv1.GetSecurityEventRequest) (*adminv1.GetSecurityEventResponse, error) {
	ids, err := resource.Parse(resource.Event, req.GetName())
	if err != nil {
		return nil, apierr.InvalidArgument("name: %v", err)
	}
	caller, err := s.Deps.Caller(ctx)
	if err != nil {
		return nil, err
	}
	notFound := apierr.NotFound("event %s does not exist", ids[0].Text)
	row, err := s.Deps.DB.GetSecurityEvent(ctx, ids[0].UUID)
	if postgres.IsNotFound(err) {
		return nil, notFound
	}
	if err != nil {
		return nil, fmt.Errorf("load security event: %w", err)
	}
	switch {
	case caller.InstanceAdmin():
	case row.ProjectID == nil:
		return nil, notFound
	default:
		_, err := s.Deps.DB.GetProjectMemberRole(ctx, sqlc.GetProjectMemberRoleParams{ProjectID: *row.ProjectID, AccountID: caller.Account.ID})
		if postgres.IsNotFound(err) {
			return nil, notFound
		}
		if err != nil {
			return nil, fmt.Errorf("load membership: %w", err)
		}
	}
	system, err := s.Deps.System(ctx)
	if err != nil {
		return nil, err
	}
	return adminv1.GetSecurityEventResponse_builder{Event: securitylog.Proto(row, system.ID)}.Build(), nil
}

func (s *SecurityEventServer) ExportSecurityEvents(ctx context.Context, req *adminv1.ExportSecurityEventsRequest) (*adminv1.ExportSecurityEventsResponse, error) {
	format := req.GetFormat()
	if format != adminv1.ExportFormat_EXPORT_FORMAT_CSV && format != adminv1.ExportFormat_EXPORT_FORMAT_JSONL {
		return nil, apierr.InvalidArgument("format is required: csv or jsonl")
	}
	first := req.GetPageToken() == ""
	scope, rows, next, err := s.query(ctx, req.GetParent(), req.GetFilter(), req.GetPageToken(), size(req.GetPageSize(), exportDefault, exportMax))
	if err != nil {
		return nil, err
	}
	system, err := s.Deps.System(ctx)
	if err != nil {
		return nil, err
	}
	var content bytes.Buffer
	encoder, err := securitylog.NewEncoder(&content, format, system.ID, first)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if err := encoder.Encode(row); err != nil {
			return nil, err
		}
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	if first {
		if err := s.recordExport(ctx, scope, req.GetParent(), format); err != nil {
			return nil, err
		}
	}
	return adminv1.ExportSecurityEventsResponse_builder{Content: content.Bytes(), NextPageToken: proto.String(next)}.Build(), nil
}

func (s *SecurityEventServer) recordExport(ctx context.Context, scope eventScope, parent string, format adminv1.ExportFormat) error {
	target := securitylog.Target{Type: "security_events", Label: parent, Resource: parent}
	if scope.project.ID != (uuid.UUID{}) {
		target = securitylog.Target{Type: "project", ID: &scope.project.ID, Label: scope.project.DisplayName, Resource: parent}
	}
	return securitylog.Write(ctx, s.Deps.DB.Queries, securitylog.Event{
		Project: scope.project,
		Type:    emailauthnv1.EventType_EVENT_TYPE_SECURITY_EVENTS_EXPORTED,
		Origin:  scope.caller.origin(),
		Target:  target,
		Detail:  map[string]any{"format": wire.EnumText(format), "parent": parent},
	})
}

func (s *SecurityEventServer) ListEventTypes(ctx context.Context, _ *adminv1.ListEventTypesRequest) (*adminv1.ListEventTypesResponse, error) {
	if _, err := s.Deps.Caller(ctx); err != nil {
		return nil, err
	}
	values := emailauthnv1.EventType_EVENT_TYPE_UNSPECIFIED.Descriptor().Values()
	types := make([]*adminv1.EventTypeName, 0, values.Len()-1)
	for i := range values.Len() {
		t := emailauthnv1.EventType(values.Get(i).Number())
		if t == emailauthnv1.EventType_EVENT_TYPE_UNSPECIFIED {
			continue
		}
		types = append(types, adminv1.EventTypeName_builder{Type: t.Enum(), DottedName: proto.String(wire.EventTypeText(t))}.Build())
	}
	return adminv1.ListEventTypesResponse_builder{EventTypes: types}.Build(), nil
}
