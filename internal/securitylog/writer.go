package securitylog

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"
	"uuid"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/requestid"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/wire"
)

func Write(ctx context.Context, q *sqlc.Queries, e Event) error {
	typeText := wire.EventTypeText(e.Type)
	now := time.Now()
	id := uuid.NewV7()
	fields := e.Detail
	if e.TimeToVerify != nil {
		fields = maps.Clone(fields)
		if fields == nil {
			fields = map[string]any{}
		}
		fields["time_to_verify_ms"] = float64(e.TimeToVerify.Truncate(time.Microsecond)) / float64(time.Millisecond)
	}
	fields, err := allowedDetail(typeText, fields)
	if err != nil {
		return err
	}
	detail := []byte("{}")
	if len(fields) > 0 {
		detail, err = json.Marshal(fields)
		if err != nil {
			return fmt.Errorf("encode %s detail: %w", typeText, err)
		}
	}
	actor := e.actor()
	params := sqlc.CreateSecurityEventParams{
		ID:             id,
		ProjectID:      e.scope(),
		Type:           typeText,
		Outcome:        e.outcome(),
		Reason:         e.reason(),
		Source:         string(e.source()),
		ActorKind:      string(actor.Kind),
		ActorID:        actor.ID,
		ActorLabel:     actor.Label,
		Agent:          actor.Agent,
		TargetType:     e.Target.Type,
		TargetID:       e.Target.ID,
		TargetLabel:    e.Target.Label,
		TargetResource: e.Target.Resource,
		Email:          e.Email,
		FlowID:         e.FlowID,
		OidcClientID:   e.ClientID,
		IpAddress:      e.Origin.IP,
		UserAgent:      e.Origin.UserAgent,
		RequestID:      requestid.From(ctx),
		Detail:         detail,
		CreatedAt:      now,
	}
	if e.User != nil {
		params.UserID = &e.User.ID
		if params.Email == "" {
			params.Email = e.User.Email
		}
	}
	if e.Session != nil {
		params.SessionID = &e.Session.ID
	}
	if _, err := q.CreateSecurityEvent(ctx, params); err != nil {
		return fmt.Errorf("record %s event: %w", typeText, err)
	}
	if err := queueWebhooks(ctx, q, e, id, typeText, params, now); err != nil {
		return err
	}
	written(id)
	return nil
}

func queueWebhooks(ctx context.Context, q *sqlc.Queries, e Event, id uuid.UUID, typeText string, row sqlc.CreateSecurityEventParams, now time.Time) error {
	endpoints, err := q.ListSubscribedWebhookEndpoints(ctx, sqlc.ListSubscribedWebhookEndpointsParams{
		ProjectID: row.ProjectID,
		EventType: typeText,
	})
	if err != nil {
		return fmt.Errorf("list webhook endpoints for %s: %w", typeText, err)
	}
	if len(endpoints) == 0 {
		return nil
	}
	body, err := protojson.Marshal(Payload(e, id, row, now))
	if err != nil {
		return fmt.Errorf("encode %s webhook event: %w", typeText, err)
	}
	projectID := row.ProjectID
	for _, endpoint := range endpoints {
		if endpoint.Instance {
			projectID = nil
		}
	}
	if _, err := q.CreateWebhookEvent(ctx, sqlc.CreateWebhookEventParams{
		ID:              id,
		ProjectID:       projectID,
		SecurityEventID: id,
		Type:            typeText,
		Payload:         body,
	}); err != nil {
		return fmt.Errorf("store %s webhook event: %w", typeText, err)
	}
	for _, endpoint := range endpoints {
		if _, err := q.CreateWebhookDelivery(ctx, sqlc.CreateWebhookDeliveryParams{
			WebhookEndpointID: endpoint.ID,
			WebhookEventID:    id,
		}); err != nil {
			return fmt.Errorf("queue %s webhook delivery: %w", typeText, err)
		}
	}
	return nil
}

func Payload(e Event, id uuid.UUID, row sqlc.CreateSecurityEventParams, now time.Time) *emailauthnv1.Event {
	actor := e.actor()
	out := emailauthnv1.Event_builder{
		Name:       proto.String(resource.Format(resource.Event, id)),
		Type:       e.Type.Enum(),
		CreateTime: timestamppb.New(now),
		Outcome:    wire.EnumOf[emailauthnv1.EventOutcome](row.Outcome).Enum(),
		Reason:     proto.String(row.Reason),
		Actor: emailauthnv1.EventActor_builder{
			Kind:  wire.EnumOf[emailauthnv1.EventActorKind](string(actor.Kind)).Enum(),
			Id:    proto.String(idText(actor.ID)),
			Label: proto.String(actor.Label),
			Agent: proto.String(actor.Agent),
		}.Build(),
		Email:        proto.String(row.Email),
		UserAgent:    proto.String(row.UserAgent),
		RequestId:    proto.String(row.RequestID),
		Source:       wire.EnumOf[emailauthnv1.EventSource](row.Source).Enum(),
		OidcClientId: proto.String(row.OidcClientID),
		Detail:       wire.Struct(row.Detail),
	}.Build()
	if row.ProjectID != nil {
		out.SetProject(resource.Format(resource.Project, *row.ProjectID))
	}
	if e.Target.Type != "" {
		out.SetTarget(emailauthnv1.EventTarget_builder{
			Type:     proto.String(e.Target.Type),
			Id:       proto.String(idText(e.Target.ID)),
			Label:    proto.String(e.Target.Label),
			Resource: proto.String(e.Target.Resource),
		}.Build())
	}
	if e.User != nil {
		out.SetEndUser(resource.Format(resource.User, e.User.ProjectID, e.User.ID))
		out.SetUser(wire.User(*e.User))
	}
	if e.Session != nil {
		out.SetSession(wire.Session(*e.Session))
	}
	if row.IpAddress != nil {
		out.SetIpAddress(row.IpAddress.String())
	}
	return out
}

func idText(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return strings.ToLower(id.String())
}
