package wire

import (
	"slices"
	"uuid"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func Group(g sqlc.UserGroup, memberCount int32) *emailauthnv1.Group {
	return emailauthnv1.Group_builder{
		Name:            proto.String(resource.Format(resource.Group, g.ProjectID, g.ID)),
		DisplayName:     proto.String(g.DisplayName),
		Description:     proto.String(g.Description),
		AutoJoin:        EnumOf[emailauthnv1.GroupAutoJoin](g.AutoJoin).Enum(),
		AutoJoinDomains: slices.Clone(g.AutoJoinDomains),
		MemberCount:     proto.Int32(memberCount),
		CreateTime:      timestamppb.New(g.CreatedAt),
		UpdateTime:      timestamppb.New(g.UpdatedAt),
		Etag:            proto.String(Etag(g.UpdatedAt)),
	}.Build()
}

func GroupNames(projectID uuid.UUID, ids []uuid.UUID) []string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = resource.Format(resource.Group, projectID, id)
	}
	return names
}
