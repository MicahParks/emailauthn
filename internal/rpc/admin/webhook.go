package admin

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"uuid"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/page"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/redirect"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/webhook"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type WebhookServer struct {
	adminv1connect.UnimplementedWebhookServiceHandler
	Deps *Deps
}

var _ adminv1connect.WebhookServiceHandler = (*WebhookServer)(nil)

func endpointURI(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || len(raw) > redirect.MaxLength {
		return "", apierr.InvalidArgument("uri must be an absolute URL without credentials")
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", apierr.InvalidArgument("uri must use https or http")
	}
	return raw, nil
}

func eventTypes(types []emailauthnv1.EventType) ([]string, error) {
	out := []string{}
	for _, t := range types {
		text := wire.EventTypeText(t)
		if text == "" {
			return nil, apierr.InvalidArgument("event_types holds an unknown EventType")
		}
		out = append(out, text)
	}
	return out, nil
}

func endpointTarget(e sqlc.WebhookEndpoint) securitylog.Target {
	label := e.Uri
	if u, err := url.Parse(e.Uri); err == nil {
		label = (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: u.Path}).String()
	}
	projectID := uuid.UUID{}
	if e.ProjectID != nil {
		projectID = *e.ProjectID
	}
	return securitylog.Target{Type: "webhook_endpoint", ID: &e.ID, Label: label, Resource: resource.Format(resource.WebhookEndpoint, projectID, e.ID)}
}

func (s *WebhookServer) sealSecret() (string, []byte, error) {
	signingSecret := webhook.NewSecret()
	sealed, err := s.Deps.Identities.Keys().Seal(webhook.SecretPurpose, []byte(signingSecret))
	if err != nil {
		return "", nil, fmt.Errorf("seal webhook secret: %w", err)
	}
	return signingSecret, sealed, nil
}

func (s *WebhookServer) endpoint(ctx context.Context, scope Scope, id resource.ID) (sqlc.WebhookEndpoint, error) {
	endpoint, err := s.Deps.DB.GetWebhookEndpoint(ctx, sqlc.GetWebhookEndpointParams{ProjectID: scope.Project.ID, ID: id.UUID})
	if postgres.IsNotFound(err) {
		return sqlc.WebhookEndpoint{}, apierr.NotFound("webhook endpoint %s does not exist", id.Text)
	}
	if err != nil {
		return sqlc.WebhookEndpoint{}, fmt.Errorf("load webhook endpoint: %w", err)
	}
	return endpoint, nil
}

func (s *WebhookServer) CreateWebhookEndpoint(ctx context.Context, req *adminv1.CreateWebhookEndpointRequest) (*adminv1.CreateWebhookEndpointResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Developer, true)
	if err != nil {
		return nil, err
	}
	uri, err := endpointURI(req.GetWebhookEndpoint().GetUri())
	if err != nil {
		return nil, err
	}
	types, err := eventTypes(req.GetWebhookEndpoint().GetEventTypes())
	if err != nil {
		return nil, err
	}
	resp, _, err := create(ctx, s.Deps, scope.Caller, req, func(q *sqlc.Queries) (*adminv1.CreateWebhookEndpointResponse, error) {
		signingSecret, sealed, err := s.sealSecret()
		if err != nil {
			return nil, err
		}
		created, err := q.CreateWebhookEndpoint(ctx, sqlc.CreateWebhookEndpointParams{
			ProjectID:       scope.Project.ID,
			Uri:             uri,
			EventTypes:      types,
			Disabled:        req.GetWebhookEndpoint().GetDisabled(),
			SecretEncrypted: sealed,
		})
		if err != nil {
			return nil, fmt.Errorf("create webhook endpoint: %w", err)
		}
		if err := s.Deps.Record(ctx, q, scope, securitylog.Event{Type: emailauthnv1.EventType_EVENT_TYPE_WEBHOOK_ENDPOINT_CREATED, Target: endpointTarget(created)}); err != nil {
			return nil, err
		}
		return adminv1.CreateWebhookEndpointResponse_builder{WebhookEndpoint: wire.AdminWebhookEndpoint(created, signingSecret)}.Build(), nil
	})
	return resp, err
}

func (s *WebhookServer) GetWebhookEndpoint(ctx context.Context, req *adminv1.GetWebhookEndpointRequest) (*adminv1.GetWebhookEndpointResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.WebhookEndpoint, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	endpoint, err := s.endpoint(ctx, scope, ids[1])
	if err != nil {
		return nil, err
	}
	return adminv1.GetWebhookEndpointResponse_builder{WebhookEndpoint: wire.AdminWebhookEndpoint(endpoint, "")}.Build(), nil
}

func (s *WebhookServer) ListWebhookEndpoints(ctx context.Context, req *adminv1.ListWebhookEndpointsRequest) (*adminv1.ListWebhookEndpointsResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.Project, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	rows, err := s.Deps.DB.ListWebhookEndpoints(ctx, scope.Project.ID)
	if err != nil {
		return nil, fmt.Errorf("list webhook endpoints: %w", err)
	}
	endpoints := make([]*adminv1.WebhookEndpoint, len(rows))
	for i, row := range rows {
		endpoints[i] = wire.AdminWebhookEndpoint(row, "")
	}
	return adminv1.ListWebhookEndpointsResponse_builder{WebhookEndpoints: endpoints}.Build(), nil
}

func (s *WebhookServer) UpdateWebhookEndpoint(ctx context.Context, req *adminv1.UpdateWebhookEndpointRequest) (*adminv1.UpdateWebhookEndpointResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.WebhookEndpoint, "webhook_endpoint.name", req.GetWebhookEndpoint().GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	paths := req.GetUpdateMask().GetPaths()
	if err := field.RequireMask(paths, "uri", "event_types", "disabled"); err != nil {
		return nil, err
	}
	in := req.GetWebhookEndpoint()
	params := sqlc.UpdateWebhookEndpointParams{ProjectID: scope.Project.ID, ID: ids[1].UUID}
	for _, path := range paths {
		switch path {
		case "uri":
			uri, err := endpointURI(in.GetUri())
			if err != nil {
				return nil, err
			}
			params.Uri = &uri
		case "event_types":
			if params.EventTypes, err = eventTypes(in.GetEventTypes()); err != nil {
				return nil, err
			}
		case "disabled":
			params.Disabled = field.Masked(paths, path, in.GetDisabled())
		}
	}
	var updated sqlc.WebhookEndpoint
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := lockEndpoint(ctx, q, scope, ids[1], in.GetEtag()); err != nil {
			return err
		}
		var err error
		updated, err = q.UpdateWebhookEndpoint(ctx, params)
		if postgres.IsNotFound(err) {
			return apierr.NotFound("webhook endpoint %s does not exist", ids[1].Text)
		}
		if err != nil {
			return fmt.Errorf("update webhook endpoint: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_WEBHOOK_ENDPOINT_UPDATED,
			Target: endpointTarget(updated),
			Detail: map[string]any{"fields": paths},
		})
	})
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateWebhookEndpointResponse_builder{WebhookEndpoint: wire.AdminWebhookEndpoint(updated, "")}.Build(), nil
}

func lockEndpoint(ctx context.Context, q *sqlc.Queries, scope Scope, id resource.ID, etag string) (sqlc.WebhookEndpoint, error) {
	current, err := q.GetWebhookEndpointForUpdate(ctx, sqlc.GetWebhookEndpointForUpdateParams{ProjectID: scope.Project.ID, ID: id.UUID})
	if postgres.IsNotFound(err) {
		return sqlc.WebhookEndpoint{}, apierr.NotFound("webhook endpoint %s does not exist", id.Text)
	}
	if err != nil {
		return sqlc.WebhookEndpoint{}, fmt.Errorf("lock webhook endpoint: %w", err)
	}
	return current, checkEtag("webhook endpoint", etag, current.UpdatedAt)
}

func (s *WebhookServer) DeleteWebhookEndpoint(ctx context.Context, req *adminv1.DeleteWebhookEndpointRequest) (*adminv1.DeleteWebhookEndpointResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.WebhookEndpoint, "name", req.GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		current, err := lockEndpoint(ctx, q, scope, ids[1], req.GetEtag())
		if err != nil {
			return err
		}
		if _, err := q.DeleteWebhookEndpoint(ctx, sqlc.DeleteWebhookEndpointParams{ProjectID: scope.Project.ID, ID: ids[1].UUID}); err != nil {
			return fmt.Errorf("delete webhook endpoint: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_WEBHOOK_ENDPOINT_DELETED,
			Target: endpointTarget(current),
		})
	})
	if err != nil {
		return nil, err
	}
	return &adminv1.DeleteWebhookEndpointResponse{}, nil
}

func (s *WebhookServer) RotateWebhookEndpointSecret(ctx context.Context, req *adminv1.RotateWebhookEndpointSecretRequest) (*adminv1.RotateWebhookEndpointSecretResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.WebhookEndpoint, "name", req.GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	signingSecret, sealed, err := s.sealSecret()
	if err != nil {
		return nil, err
	}
	var updated sqlc.WebhookEndpoint
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		updated, err = q.UpdateWebhookEndpoint(ctx, sqlc.UpdateWebhookEndpointParams{ProjectID: scope.Project.ID, ID: ids[1].UUID, SecretEncrypted: sealed})
		if postgres.IsNotFound(err) {
			return apierr.NotFound("webhook endpoint %s does not exist", ids[1].Text)
		}
		if err != nil {
			return fmt.Errorf("rotate webhook secret: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{Type: emailauthnv1.EventType_EVENT_TYPE_WEBHOOK_ENDPOINT_SECRET_ROTATED, Target: endpointTarget(updated)})
	})
	if err != nil {
		return nil, err
	}
	return adminv1.RotateWebhookEndpointSecretResponse_builder{WebhookEndpoint: wire.AdminWebhookEndpoint(updated, signingSecret)}.Build(), nil
}

func (s *WebhookServer) SendTestWebhook(ctx context.Context, req *adminv1.SendTestWebhookRequest) (*adminv1.SendTestWebhookResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.WebhookEndpoint, "name", req.GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	endpoint, err := s.endpoint(ctx, scope, ids[1])
	if err != nil {
		return nil, err
	}
	now := s.Deps.Identities.Now()
	eventID, userID := uuid.NewV7(), uuid.NewV7()
	payload, err := protojson.Marshal(emailauthnv1.Event_builder{
		Name:       proto.String(resource.Format(resource.Event, eventID)),
		Type:       emailauthnv1.EventType_EVENT_TYPE_USER_CREATED.Enum(),
		CreateTime: timestamppb.New(now),
		Email:      proto.String("test@example.com"),
		User: emailauthnv1.User_builder{
			Name:            proto.String(resource.Format(resource.User, scope.Project.ID, userID)),
			Email:           proto.String("test@example.com"),
			EmailVerifyTime: timestamppb.New(now),
			CreateTime:      timestamppb.New(now),
			UpdateTime:      timestamppb.New(now),
		}.Build(),
	}.Build())
	if err != nil {
		return nil, fmt.Errorf("encode test event: %w", err)
	}
	const eventType = "user.created"
	var delivery sqlc.WebhookDelivery
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := q.CreateWebhookEvent(ctx, sqlc.CreateWebhookEventParams{ID: eventID, ProjectID: &scope.Project.ID, SecurityEventID: eventID, Type: eventType, Payload: payload}); err != nil {
			return fmt.Errorf("store test event: %w", err)
		}
		var err error
		delivery, err = q.CreateWebhookDelivery(ctx, sqlc.CreateWebhookDeliveryParams{WebhookEndpointID: endpoint.ID, WebhookEventID: eventID})
		if err != nil {
			return fmt.Errorf("queue test delivery: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return adminv1.SendTestWebhookResponse_builder{Delivery: wire.AdminWebhookDelivery(delivery, req.GetName(), eventType, payload)}.Build(), nil
}

func (s *WebhookServer) ListWebhookDeliveries(ctx context.Context, req *adminv1.ListWebhookDeliveriesRequest) (*adminv1.ListWebhookDeliveriesResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.WebhookEndpoint, "parent", req.GetParent(), Viewer, false)
	if err != nil {
		return nil, err
	}
	endpoint, err := s.endpoint(ctx, scope, ids[1])
	if err != nil {
		return nil, err
	}
	before, err := page.Decode(req.GetPageToken())
	if err != nil {
		return nil, err
	}
	size := page.Size(req.GetPageSize())
	rows, err := s.Deps.DB.ListWebhookDeliveries(ctx, sqlc.ListWebhookDeliveriesParams{WebhookEndpointID: endpoint.ID, Before: before, RowLimit: size + 1})
	if err != nil {
		return nil, fmt.Errorf("list webhook deliveries: %w", err)
	}
	rows, next := page.Next(rows, size, func(r sqlc.ListWebhookDeliveriesRow) uuid.UUID { return r.WebhookDelivery.ID })
	deliveries := make([]*adminv1.WebhookDelivery, len(rows))
	for i, row := range rows {
		deliveries[i] = wire.AdminWebhookDelivery(row.WebhookDelivery, req.GetParent(), row.Type, row.Payload)
	}
	return adminv1.ListWebhookDeliveriesResponse_builder{Deliveries: deliveries, NextPageToken: proto.String(next)}.Build(), nil
}

func (s *WebhookServer) RetryWebhookDelivery(ctx context.Context, req *adminv1.RetryWebhookDeliveryRequest) (*adminv1.RetryWebhookDeliveryResponse, error) {
	scope, ids, err := s.Deps.Named(ctx, resource.WebhookDelivery, "name", req.GetName(), Developer, true)
	if err != nil {
		return nil, err
	}
	endpoint, err := s.endpoint(ctx, scope, ids[1])
	if err != nil {
		return nil, err
	}
	row, err := s.Deps.DB.GetWebhookDelivery(ctx, sqlc.GetWebhookDeliveryParams{WebhookEndpointID: endpoint.ID, ID: ids[2].UUID})
	if postgres.IsNotFound(err) {
		return nil, apierr.NotFound("delivery %s does not exist", ids[2].Text)
	}
	if err != nil {
		return nil, fmt.Errorf("load webhook delivery: %w", err)
	}
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if err := q.RetryWebhookDelivery(ctx, row.WebhookDelivery.ID); err != nil {
			return fmt.Errorf("retry webhook delivery: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_WEBHOOK_ENDPOINT_UPDATED,
			Target: endpointTarget(endpoint),
			Detail: map[string]any{"change": "delivery_retried", "delivery": row.WebhookDelivery.ID.String()},
		})
	})
	if err != nil {
		return nil, err
	}
	now := s.Deps.Identities.Now()
	row.WebhookDelivery.State, row.WebhookDelivery.NextAttemptAt = "retrying", &now
	endpointName := resource.Format(resource.WebhookEndpoint, *endpoint.ProjectID, endpoint.ID)
	return adminv1.RetryWebhookDeliveryResponse_builder{
		Delivery: wire.AdminWebhookDelivery(row.WebhookDelivery, endpointName, row.Type, row.Payload),
	}.Build(), nil
}
