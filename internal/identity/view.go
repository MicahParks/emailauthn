package identity

import (
	"context"
	"fmt"
	"uuid"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/wire"
)

func (s *Service) UserViews(ctx context.Context, projectID uuid.UUID, rows ...sqlc.EndUser) ([]*emailauthnv1.User, error) {
	out := make([]*emailauthnv1.User, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	credentials, err := s.CredentialSummaries(ctx, projectID, ids...)
	if err != nil {
		return nil, err
	}
	emailRows, err := s.db.ListUserEmailsForUsers(ctx, sqlc.ListUserEmailsForUsersParams{ProjectID: projectID, UserIds: ids})
	if err != nil {
		return nil, fmt.Errorf("list addresses: %w", err)
	}
	emails := make(map[uuid.UUID][]sqlc.UserEmail, len(rows))
	for _, e := range emailRows {
		emails[e.UserID] = append(emails[e.UserID], e)
	}
	groupRows, err := s.db.ListGroupIDsOfUsers(ctx, sqlc.ListGroupIDsOfUsersParams{ProjectID: projectID, UserIds: ids})
	if err != nil {
		return nil, fmt.Errorf("list group memberships: %w", err)
	}
	groups := make(map[uuid.UUID][]uuid.UUID, len(rows))
	for _, g := range groupRows {
		groups[g.UserID] = append(groups[g.UserID], g.GroupID)
	}
	for i, row := range rows {
		out[i] = wire.FullUser(row, emails[row.ID], groups[row.ID], credentials[row.ID])
	}
	return out, nil
}

func (s *Service) UserView(ctx context.Context, user sqlc.EndUser) (*emailauthnv1.User, error) {
	views, err := s.UserViews(ctx, user.ProjectID, user)
	if err != nil {
		return nil, err
	}
	return views[0], nil
}
