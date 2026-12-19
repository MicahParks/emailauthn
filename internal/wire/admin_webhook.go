package wire

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func AdminWebhookEndpoint(e sqlc.WebhookEndpoint, secret string) *adminv1.WebhookEndpoint {
	types := make([]emailauthnv1.EventType, len(e.EventTypes))
	for i, t := range e.EventTypes {
		types[i] = EventTypeOf(t)
	}
	return adminv1.WebhookEndpoint_builder{
		Name:       proto.String(resource.Format(resource.WebhookEndpoint, *e.ProjectID, e.ID)),
		Uri:        proto.String(e.Uri),
		EventTypes: types,
		Disabled:   proto.Bool(e.Disabled),
		Secret:     proto.String(secret),
		CreateTime: timestamppb.New(e.CreatedAt),
		UpdateTime: timestamppb.New(e.UpdatedAt),
		Etag:       proto.String(Etag(e.UpdatedAt)),
	}.Build()
}

func AdminWebhookDelivery(d sqlc.WebhookDelivery, endpointName, eventType string, payload []byte) *adminv1.WebhookDelivery {
	return adminv1.WebhookDelivery_builder{
		Name:            proto.String(endpointName + "/deliveries/" + d.ID.String()),
		Event:           proto.String(resource.Format(resource.Event, d.WebhookEventID)),
		EventType:       EventTypeOf(eventType).Enum(),
		State:           EnumOf[adminv1.WebhookDeliveryState](d.State).Enum(),
		AttemptCount:    proto.Int32(d.AttemptCount),
		ResponseCode:    proto.Int32(d.ResponseCode),
		ResponseExcerpt: proto.String(d.ResponseExcerpt),
		CreateTime:      timestamppb.New(d.CreatedAt),
		LastAttemptTime: Time(d.LastAttemptAt),
		NextAttemptTime: Time(d.NextAttemptAt),
		RequestBody:     proto.String(string(payload)),
	}.Build()
}

func AdminSigningKey(k sqlc.SigningKey) *adminv1.SigningKey {
	return adminv1.SigningKey_builder{
		Name:         proto.String(resource.Format(resource.SigningKey, k.ProjectID, k.ID)),
		KeyId:        proto.String(k.ID.String()),
		Algorithm:    EnumOf[adminv1.SigningKeyAlgorithm](k.Algorithm).Enum(),
		State:        EnumOf[adminv1.SigningKeyState](k.State).Enum(),
		CreateTime:   timestamppb.New(k.CreatedAt),
		RetireTime:   Time(k.RetireAt),
		PublicJwk:    proto.String(string(k.PublicJwk)),
		ActivateTime: timestamppb.New(k.ActivateAt),
	}.Build()
}
