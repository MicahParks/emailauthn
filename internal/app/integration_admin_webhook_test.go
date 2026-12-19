//go:build integration

package app_test

import (
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/webhook"
)

func TestAdminWebhooks(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	hooks := func(c *connect.Client) adminv1connect.WebhookServiceClient {
		return adminv1connect.NewWebhookServiceClient(c)
	}
	newEndpoint := func(c *connect.Client, label, requestID string) (*adminv1.CreateWebhookEndpointResponse, error) {
		return hooks(c).CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
			Parent:    proto.String(w.project),
			RequestId: proto.String(requestID),
			WebhookEndpoint: adminv1.WebhookEndpoint_builder{
				Uri:        proto.String("https://hooks.example.com/" + label),
				EventTypes: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_USER_CREATED},
			}.Build(),
		}.Build())
	}
	seed := func() string {
		t.Helper()
		created, err := newEndpoint(callers.bootstrap, "seed", "")
		if err != nil {
			t.Fatal(err)
		}
		return created.GetWebhookEndpoint().GetName()
	}
	seeded := seed()
	delivery := func() string {
		t.Helper()
		sent, err := hooks(callers.bootstrap).SendTestWebhook(h.ctx, adminv1.SendTestWebhookRequest_builder{Name: proto.String(seeded)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return sent.GetDelivery().GetName()
	}

	runGates(t, callers, map[string]gate{
		"list": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := hooks(c).ListWebhookEndpoints(h.ctx, adminv1.ListWebhookEndpointsRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"get": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := hooks(c).GetWebhookEndpoint(h.ctx, adminv1.GetWebhookEndpointRequest_builder{Name: proto.String(seeded)}.Build())
			return err
		}},
		"list deliveries": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := hooks(c).ListWebhookDeliveries(h.ctx, adminv1.ListWebhookDeliveriesRequest_builder{Parent: proto.String(seeded)}.Build())
			return err
		}},
		"create": {min: developerRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := newEndpoint(c, label, "")
			return err
		}},
		"update": {min: developerRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := hooks(c).UpdateWebhookEndpoint(h.ctx, adminv1.UpdateWebhookEndpointRequest_builder{
				WebhookEndpoint: adminv1.WebhookEndpoint_builder{Name: proto.String(seeded), Disabled: proto.Bool(true)}.Build(),
				UpdateMask:      &fieldmaskpb.FieldMask{Paths: []string{"disabled"}},
			}.Build())
			return err
		}},
		"delete": {min: developerRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := hooks(c).DeleteWebhookEndpoint(h.ctx, adminv1.DeleteWebhookEndpointRequest_builder{Name: proto.String(seed())}.Build())
			return err
		}},
		"rotate": {min: developerRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := hooks(c).RotateWebhookEndpointSecret(h.ctx, adminv1.RotateWebhookEndpointSecretRequest_builder{Name: proto.String(seeded)}.Build())
			return err
		}},
		"send test": {min: developerRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := hooks(c).SendTestWebhook(h.ctx, adminv1.SendTestWebhookRequest_builder{Name: proto.String(seeded)}.Build())
			return err
		}},
		"retry": {min: developerRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := hooks(c).RetryWebhookDelivery(h.ctx, adminv1.RetryWebhookDeliveryRequest_builder{Name: proto.String(delivery())}.Build())
			return err
		}},
	})
	h.wantActors("webhook_endpoint.created", callers, developerRole)
	h.wantActors("webhook_endpoint.updated", callers, developerRole)
	h.wantActors("webhook_endpoint.deleted", callers, developerRole)
	h.wantActors("webhook_endpoint.secret_rotated", callers, developerRole)

	const requestID = "3f7d2c1a-9e4b-4a6f-8c2d-1b0e5f7a9d31"
	first, err := newEndpoint(callers.bootstrap, "terraform", requestID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first.GetWebhookEndpoint().GetSecret(), webhook.SecretPrefix) {
		t.Fatalf("create returned no secret: %v", first.GetWebhookEndpoint())
	}
	again, err := newEndpoint(callers.bootstrap, "terraform", requestID)
	if err != nil || !proto.Equal(first, again) {
		t.Fatalf("the retry got %v (%v), want the first response with its secret", again, err)
	}
	_, err = newEndpoint(callers.bootstrap, "other", requestID)
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	got, err := hooks(callers.bootstrap).GetWebhookEndpoint(h.ctx, adminv1.GetWebhookEndpointRequest_builder{Name: proto.String(first.GetWebhookEndpoint().GetName())}.Build())
	if err != nil || got.GetWebhookEndpoint().GetSecret() != "" || got.GetWebhookEndpoint().GetUri() != "https://hooks.example.com/terraform" {
		t.Fatalf("GetWebhookEndpoint = %v (%v), want the endpoint without its secret", got, err)
	}

	refusals := map[string]struct {
		uri  string
		code connect.Code
	}{
		"credentials":    {uri: "https://user:pass@hooks.example.com/x", code: connect.CodeInvalidArgument},
		"not absolute":   {uri: "/hooks", code: connect.CodeInvalidArgument},
		"another scheme": {uri: "ftp://hooks.example.com/x", code: connect.CodeInvalidArgument},
	}
	for name, tc := range refusals {
		t.Run(name, func(t *testing.T) {
			_, err := hooks(callers.bootstrap).CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
				Parent:          proto.String(w.project),
				WebhookEndpoint: adminv1.WebhookEndpoint_builder{Uri: proto.String(tc.uri)}.Build(),
			}.Build())
			wantReason(t, err, tc.code, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		})
	}

	deliveries, err := hooks(callers.bootstrap).ListWebhookDeliveries(h.ctx, adminv1.ListWebhookDeliveriesRequest_builder{Parent: proto.String(seeded), PageSize: proto.Int32(1)}.Build())
	if err != nil || len(deliveries.GetDeliveries()) != 1 || deliveries.GetNextPageToken() == "" {
		t.Fatalf("ListWebhookDeliveries = %v (%v), want one delivery and a next page", deliveries, err)
	}
}
