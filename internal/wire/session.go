package wire

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func Session(s sqlc.Session) *emailauthnv1.Session {
	ip := ""
	if s.IpAddress != nil {
		ip = s.IpAddress.String()
	}
	clientID := ""
	if s.OidcClientID != nil {
		clientID = s.OidcClientID.String()
	}
	cause := ""
	if s.RevokeCause != nil {
		cause = *s.RevokeCause
	}
	return emailauthnv1.Session_builder{
		Name:            proto.String(resource.Format(resource.UserSession, s.ProjectID, s.EndUserID, s.ID)),
		CreateTime:      timestamppb.New(s.CreatedAt),
		LastRefreshTime: timestamppb.New(s.RefreshedAt),
		ExpireTime:      timestamppb.New(s.ExpiresAt),
		RevokeTime:      Time(s.RevokedAt),
		IpAddress:       proto.String(ip),
		UserAgent:       proto.String(s.UserAgent),
		Amr:             s.Amr,
		Aal:             proto.Int32(int32(s.Aal)),
		AuthTime:        timestamppb.New(s.AuthTime),
		OidcClientId:    proto.String(clientID),
		RevokeCause:     EnumOf[emailauthnv1.SessionRevokeCause](cause).Enum(),
	}.Build()
}
