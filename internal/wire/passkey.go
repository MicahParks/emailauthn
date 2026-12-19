package wire

import (
	"encoding/base64"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func Passkey(p sqlc.Passkey) *emailauthnv1.Passkey {
	aaguid := ""
	if p.Aaguid != nil {
		aaguid = p.Aaguid.String()
	}
	transports := p.Transports
	if transports == nil {
		transports = []string{}
	}
	return emailauthnv1.Passkey_builder{
		Name:           proto.String(resource.Format(resource.Passkey, p.ProjectID, p.UserID, p.ID)),
		DisplayName:    proto.String(p.DisplayName),
		CredentialId:   proto.String(base64.RawURLEncoding.EncodeToString(p.CredentialID)),
		Aaguid:         proto.String(aaguid),
		Transports:     transports,
		BackupEligible: proto.Bool(p.BackupEligible),
		BackedUp:       proto.Bool(p.BackedUp),
		CreateTime:     timestamppb.New(p.CreatedAt),
		LastUseTime:    Time(p.LastUsedAt),
		RpId:           proto.String(p.RpID),
	}.Build()
}
