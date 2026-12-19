package wire

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func AdminApiKey(k sqlc.ApiKey, secret string) *adminv1.ApiKey {
	if k.PublishableSecret != nil {
		secret = *k.PublishableSecret
	}
	return adminv1.ApiKey_builder{
		Name:        proto.String(resource.Format(resource.ApiKey, k.ProjectID, k.ID)),
		DisplayName: proto.String(k.DisplayName),
		Kind:        EnumOf[adminv1.ApiKeyKind](k.Kind).Enum(),
		Prefix:      proto.String(k.Prefix),
		Secret:      proto.String(secret),
		CreateTime:  timestamppb.New(k.CreatedAt),
		LastUseTime: Time(k.LastUsedAt),
		RevokeTime:  Time(k.RevokedAt),
		ExpireTime:  Time(k.ExpiresAt),
		Creator:     proto.String(k.Creator),
	}.Build()
}

func AdminPersonalAccessToken(t sqlc.PersonalAccessToken, secret string) *adminv1.PersonalAccessToken {
	return adminv1.PersonalAccessToken_builder{
		Name:        proto.String(resource.Format(resource.PersonalAccessToken, t.AccountID, t.ID)),
		DisplayName: proto.String(t.DisplayName),
		Prefix:      proto.String(t.Prefix),
		Secret:      proto.String(secret),
		ReadOnly:    proto.Bool(t.ReadOnly),
		CreateTime:  timestamppb.New(t.CreatedAt),
		LastUseTime: Time(t.LastUsedAt),
		ExpireTime:  Time(t.ExpiresAt),
	}.Build()
}
