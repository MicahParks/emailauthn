package wire

import (
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func TotpFactor(f sqlc.TotpFactor) *emailauthnv1.TotpFactor {
	out := emailauthnv1.TotpFactor_builder{
		Name: proto.String(resource.Format(resource.UserTotpFactor, f.ProjectID, f.UserID)),
	}.Build()
	if f.ConfirmedAt != nil {
		out.SetConfirmTime(timestamppb.New(*f.ConfirmedAt))
	}
	if f.LastUsedAt != nil {
		out.SetLastUseTime(timestamppb.New(*f.LastUsedAt))
	}
	return out
}

func TotpEnrollment(secret, uri string, expires time.Time) *emailauthnv1.TotpEnrollment {
	return emailauthnv1.TotpEnrollment_builder{
		Secret:     proto.String(secret),
		OtpauthUri: proto.String(uri),
		ExpireTime: timestamppb.New(expires),
	}.Build()
}
