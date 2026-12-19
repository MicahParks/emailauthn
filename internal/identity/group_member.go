package identity

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"uuid"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/page"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

func groupMemberList(users []uuid.UUID) ([]uuid.UUID, error) {
	if len(users) == 0 || len(users) > MaxGroupMembersPerCall {
		return nil, apierr.InvalidArgument("users names 1 to %d users", MaxGroupMembersPerCall)
	}
	return uniqueIDs(users), nil
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	unique := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	return unique
}

func userNames(projectID uuid.UUID, users []uuid.UUID) []string {
	names := make([]string, len(users))
	for i, u := range users {
		names[i] = resource.Format(resource.User, projectID, u)
	}
	return names
}

func (s *Service) AddGroupMembers(ctx context.Context, c Caller, actor securitylog.Actor, id uuid.UUID, users []uuid.UUID) (Group, error) {
	users, err := groupMemberList(users)
	if err != nil {
		return Group{}, err
	}
	var updated Group
	err = s.db.Tx(ctx, func(q *sqlc.Queries) error {
		group, err := q.GetGroupForUpdate(ctx, sqlc.GetGroupForUpdateParams{ProjectID: c.Project.ID, ID: id})
		if postgres.IsNotFound(err) {
			return groupNotFound(id)
		}
		if err != nil {
			return fmt.Errorf("load group: %w", err)
		}
		found, err := q.LockGroupUsers(ctx, sqlc.LockGroupUsersParams{ProjectID: c.Project.ID, UserIds: users})
		if err != nil {
			return fmt.Errorf("load users: %w", err)
		}
		for _, u := range users {
			if !slices.Contains(found, u) {
				return UserNotFound(u)
			}
		}
		added, err := q.AddGroupMembers(ctx, sqlc.AddGroupMembersParams{ProjectID: c.Project.ID, GroupID: id, UserIds: users})
		if err != nil {
			return fmt.Errorf("add group members: %w", err)
		}
		if err := checkGroupCap(ctx, q, c.Project.ID, added); err != nil {
			return err
		}
		updated, err = s.loadGroup(ctx, q, c.Project.ID, id)
		if err != nil || len(added) == 0 {
			return err
		}
		return securitylog.Write(ctx, q, c.Event(securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_GROUP_MEMBER_ADDED,
			Actor:  actor,
			Target: groupTarget(group),
			Detail: map[string]any{"users": userNames(c.Project.ID, added)},
		}))
	})
	if err != nil {
		return Group{}, err
	}
	return updated, nil
}

func checkGroupCap(ctx context.Context, q *sqlc.Queries, projectID uuid.UUID, users []uuid.UUID) error {
	if len(users) == 0 {
		return nil
	}
	counts, err := q.CountUserGroups(ctx, sqlc.CountUserGroupsParams{ProjectID: projectID, UserIds: users})
	if err != nil {
		return fmt.Errorf("count user groups: %w", err)
	}
	for _, count := range counts {
		if count.Groups > MaxGroupsPerUser {
			return limitReached("groups per user", MaxGroupsPerUser)
		}
	}
	return nil
}

func (s *Service) RemoveGroupMembers(ctx context.Context, c Caller, actor securitylog.Actor, id uuid.UUID, users []uuid.UUID) (Group, error) {
	users, err := groupMemberList(users)
	if err != nil {
		return Group{}, err
	}
	var updated Group
	err = s.db.Tx(ctx, func(q *sqlc.Queries) error {
		group, err := q.GetGroupForUpdate(ctx, sqlc.GetGroupForUpdateParams{ProjectID: c.Project.ID, ID: id})
		if postgres.IsNotFound(err) {
			return groupNotFound(id)
		}
		if err != nil {
			return fmt.Errorf("load group: %w", err)
		}
		removed, err := q.RemoveGroupMembers(ctx, sqlc.RemoveGroupMembersParams{ProjectID: c.Project.ID, GroupID: id, UserIds: users})
		if err != nil {
			return fmt.Errorf("remove group members: %w", err)
		}
		updated, err = s.loadGroup(ctx, q, c.Project.ID, id)
		if err != nil || len(removed) == 0 {
			return err
		}
		return securitylog.Write(ctx, q, c.Event(securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_GROUP_MEMBER_REMOVED,
			Actor:  actor,
			Target: groupTarget(group),
			Detail: map[string]any{"users": userNames(c.Project.ID, removed)},
		}))
	})
	if err != nil {
		return Group{}, err
	}
	return updated, nil
}

func (s *Service) GroupsFor(ctx context.Context, q *sqlc.Queries, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := q.ListGroupIDsOfUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list user groups: %w", err)
	}
	return ids, nil
}

func (s *Service) JoinGroups(ctx context.Context, q *sqlc.Queries, user sqlc.EndUser, named []uuid.UUID) error {
	named = uniqueIDs(named)
	if len(named) > 0 {
		existing, err := q.ListGroupIDs(ctx, sqlc.ListGroupIDsParams{ProjectID: user.ProjectID, Ids: named})
		if err != nil {
			return fmt.Errorf("load groups: %w", err)
		}
		for _, id := range named {
			if !slices.Contains(existing, id) {
				return groupNotFound(id)
			}
		}
		if len(named) > MaxGroupsPerUser {
			return limitReached("groups per user", MaxGroupsPerUser)
		}
	}
	auto, err := q.ListAutoJoinGroups(ctx, user.ProjectID)
	if err != nil {
		return fmt.Errorf("list auto-join groups: %w", err)
	}
	join := named
	skipped := 0
	for _, g := range auto {
		if !autoJoins(g, user.Email) || slices.Contains(join, g.ID) {
			continue
		}
		if len(join) >= MaxGroupsPerUser {
			skipped++
			continue
		}
		join = append(join, g.ID)
	}
	if skipped > 0 {
		s.l.WarnContext(ctx, "a new user matched more auto-join groups than a user may join; the rest were skipped",
			"project", user.ProjectID,
			"user", user.ID,
			"skipped", skipped,
		)
	}
	for _, id := range join {
		if _, err := q.AddGroupMembers(ctx, sqlc.AddGroupMembersParams{ProjectID: user.ProjectID, GroupID: id, UserIds: []uuid.UUID{user.ID}}); err != nil {
			return fmt.Errorf("join group %s: %w", id, err)
		}
	}
	return nil
}

func (s *Service) ListGroupMembers(ctx context.Context, c Caller, groupID uuid.UUID, pageSize int32, pageToken string, filter UserFilter) ([]sqlc.EndUser, string, error) {
	if _, err := s.loadGroup(ctx, s.db.Queries, c.Project.ID, groupID); err != nil {
		return nil, "", err
	}
	before, err := page.Decode(pageToken)
	if err != nil {
		return nil, "", err
	}
	size := page.Size(pageSize)
	rows, err := s.db.ListGroupMembers(ctx, sqlc.ListGroupMembersParams{
		ProjectID:      c.Project.ID,
		GroupID:        groupID,
		Before:         before,
		EmailContains:  strings.ToLower(strings.TrimSpace(filter.EmailContains)),
		MultipleEmails: filter.MultipleEmails,
		RowLimit:       size + 1,
	})
	if err != nil {
		return nil, "", fmt.Errorf("list group members: %w", err)
	}
	rows, next := page.Next(rows, size, func(r sqlc.EndUser) uuid.UUID { return r.ID })
	return rows, next, nil
}
