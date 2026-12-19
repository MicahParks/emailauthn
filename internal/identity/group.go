package identity

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/page"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	MaxGroupsPerUser          = 25
	MaxGroupsPerProject       = 1000
	MaxGroupMembersPerCall    = 100
	maxGroupNameLength        = 100
	maxGroupDescriptionLength = 500
	maxAutoJoinDomains        = 50

	autoJoinOff      = "off"
	autoJoinEveryone = "everyone"
	autoJoinDomains  = "domains"
)

type Group struct {
	Row         sqlc.UserGroup
	MemberCount int32
}

type GroupFields struct {
	DisplayName     *string
	Description     *string
	AutoJoin        *string
	AutoJoinDomains *[]string
	Check           func(updated time.Time) error
}

func NewGroupFields(g *emailauthnv1.Group) GroupFields {
	f, _ := groupFields(g, []string{"display_name", "description", "auto_join", "auto_join_domains"})
	return f
}

func GroupFieldsFromProto(g *emailauthnv1.Group, mask *fieldmaskpb.FieldMask) (GroupFields, error) {
	if len(mask.GetPaths()) == 0 {
		return GroupFields{}, apierr.InvalidArgument("update_mask is required")
	}
	return groupFields(g, mask.GetPaths())
}

func groupFields(g *emailauthnv1.Group, paths []string) (GroupFields, error) {
	var f GroupFields
	for _, path := range paths {
		switch path {
		case "display_name":
			name := g.GetDisplayName()
			f.DisplayName = &name
		case "description":
			description := g.GetDescription()
			f.Description = &description
		case "auto_join":
			mode := wire.EnumText(g.GetAutoJoin())
			if mode == "" {
				mode = autoJoinOff
			}
			f.AutoJoin = &mode
		case "auto_join_domains":
			domains := slices.Clone(g.GetAutoJoinDomains())
			f.AutoJoinDomains = &domains
		default:
			return GroupFields{}, apierr.InvalidArgument("update_mask path %q cannot be written", path)
		}
	}
	return f, nil
}

func (f GroupFields) names() []string {
	var out []string
	if f.DisplayName != nil {
		out = append(out, "display_name")
	}
	if f.Description != nil {
		out = append(out, "description")
	}
	if f.AutoJoin != nil {
		out = append(out, "auto_join")
	}
	if f.AutoJoinDomains != nil {
		out = append(out, "auto_join_domains")
	}
	return out
}

func (f GroupFields) apply(g sqlc.UserGroup) (sqlc.UserGroup, error) {
	if f.DisplayName != nil {
		g.DisplayName = strings.TrimSpace(*f.DisplayName)
	}
	if f.Description != nil {
		g.Description = strings.TrimSpace(*f.Description)
	}
	if f.AutoJoin != nil {
		if *f.AutoJoin != g.AutoJoin && f.AutoJoinDomains == nil {
			g.AutoJoinDomains = nil
		}
		g.AutoJoin = *f.AutoJoin
	}
	if f.AutoJoinDomains != nil {
		domains, err := normalizeDomains(*f.AutoJoinDomains)
		if err != nil {
			return sqlc.UserGroup{}, err
		}
		g.AutoJoinDomains = domains
	}
	if g.AutoJoinDomains == nil {
		g.AutoJoinDomains = []string{}
	}
	switch name := []rune(g.DisplayName); {
	case len(name) == 0:
		return sqlc.UserGroup{}, apierr.InvalidArgument("display_name is required")
	case len(name) > maxGroupNameLength:
		return sqlc.UserGroup{}, apierr.InvalidArgument("display_name is longer than %d characters", maxGroupNameLength)
	case len([]rune(g.Description)) > maxGroupDescriptionLength:
		return sqlc.UserGroup{}, apierr.InvalidArgument("description is longer than %d characters", maxGroupDescriptionLength)
	case !slices.Contains([]string{autoJoinOff, autoJoinEveryone, autoJoinDomains}, g.AutoJoin):
		return sqlc.UserGroup{}, apierr.InvalidArgument("auto_join %q is not a mode", g.AutoJoin)
	case g.AutoJoin == autoJoinDomains && len(g.AutoJoinDomains) == 0:
		return sqlc.UserGroup{}, apierr.InvalidArgument("GROUP_AUTO_JOIN_DOMAINS needs at least one domain in auto_join_domains")
	case g.AutoJoin != autoJoinDomains && len(g.AutoJoinDomains) > 0:
		return sqlc.UserGroup{}, apierr.InvalidArgument("auto_join_domains is only for GROUP_AUTO_JOIN_DOMAINS")
	}
	return g, nil
}

func normalizeDomains(raw []string) ([]string, error) {
	if len(raw) > maxAutoJoinDomains {
		return nil, apierr.InvalidArgument("auto_join_domains holds at most %d domains", maxAutoJoinDomains)
	}
	domains := []string{}
	for _, d := range raw {
		domain, ok := mail.NormalizeDomain(d)
		if !ok {
			return nil, apierr.InvalidArgument("auto_join_domains: %q is not a domain", d)
		}
		if !slices.Contains(domains, domain) {
			domains = append(domains, domain)
		}
	}
	return domains, nil
}

func autoJoins(g sqlc.ListAutoJoinGroupsRow, email string) bool {
	switch g.AutoJoin {
	case autoJoinEveryone:
		return true
	case autoJoinDomains:
		return mail.InDomains(mail.AddressDomain(email), g.AutoJoinDomains)
	default:
		return false
	}
}

func groupNotFound(id uuid.UUID) error {
	return apierr.NotFound("group %s does not exist", id)
}

func groupTarget(g sqlc.UserGroup) securitylog.Target {
	return securitylog.Target{Type: "group", ID: &g.ID, Label: g.DisplayName, Resource: resource.Format(resource.Group, g.ProjectID, g.ID)}
}

func nameTaken(err error, name string) error {
	if postgres.IsUniqueViolation(err) {
		return apierr.AlreadyExists("a group named %q already exists", name)
	}
	return err
}

func (s *Service) loadGroup(ctx context.Context, q *sqlc.Queries, projectID, id uuid.UUID) (Group, error) {
	row, err := q.GetGroup(ctx, sqlc.GetGroupParams{ProjectID: projectID, ID: id})
	if postgres.IsNotFound(err) {
		return Group{}, groupNotFound(id)
	}
	if err != nil {
		return Group{}, fmt.Errorf("load group: %w", err)
	}
	return Group{Row: row.UserGroup, MemberCount: row.MemberCount}, nil
}

func (s *Service) CreateGroup(ctx context.Context, c Caller, actor securitylog.Actor, f GroupFields) (Group, error) {
	row, err := f.apply(sqlc.UserGroup{AutoJoin: autoJoinOff})
	if err != nil {
		return Group{}, err
	}
	var created Group
	err = s.db.Tx(ctx, func(q *sqlc.Queries) error {
		count, err := q.CountGroups(ctx, c.Project.ID)
		if err != nil {
			return fmt.Errorf("count groups: %w", err)
		}
		if count >= MaxGroupsPerProject {
			return limitReached("groups per project", MaxGroupsPerProject)
		}
		inserted, err := q.CreateGroup(ctx, sqlc.CreateGroupParams{
			ProjectID:       c.Project.ID,
			DisplayName:     row.DisplayName,
			Description:     row.Description,
			AutoJoin:        row.AutoJoin,
			AutoJoinDomains: row.AutoJoinDomains,
		})
		if err != nil {
			return nameTaken(err, row.DisplayName)
		}
		created = Group{Row: inserted}
		return securitylog.Write(ctx, q, c.Event(securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_GROUP_CREATED,
			Actor:  actor,
			Target: groupTarget(inserted),
		}))
	})
	if err != nil {
		return Group{}, err
	}
	return created, nil
}

func (s *Service) GetGroup(ctx context.Context, c Caller, id uuid.UUID) (Group, error) {
	return s.loadGroup(ctx, s.db.Queries, c.Project.ID, id)
}

func (s *Service) ListGroups(ctx context.Context, c Caller, pageSize int32, pageToken string) ([]Group, string, error) {
	after, err := page.Decode(pageToken)
	if err != nil {
		return nil, "", err
	}
	size := page.Size(pageSize)
	rows, err := s.db.ListGroups(ctx, sqlc.ListGroupsParams{ProjectID: c.Project.ID, After: after, RowLimit: size + 1})
	if err != nil {
		return nil, "", fmt.Errorf("list groups: %w", err)
	}
	rows, next := page.Next(rows, size, func(r sqlc.ListGroupsRow) uuid.UUID { return r.UserGroup.ID })
	groups := make([]Group, len(rows))
	for i, row := range rows {
		groups[i] = Group{Row: row.UserGroup, MemberCount: row.MemberCount}
	}
	return groups, next, nil
}

func (s *Service) UpdateGroup(ctx context.Context, c Caller, actor securitylog.Actor, id uuid.UUID, f GroupFields) (Group, error) {
	var updated Group
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		current, err := q.GetGroupForUpdate(ctx, sqlc.GetGroupForUpdateParams{ProjectID: c.Project.ID, ID: id})
		if postgres.IsNotFound(err) {
			return groupNotFound(id)
		}
		if err != nil {
			return fmt.Errorf("load group: %w", err)
		}
		if f.Check != nil {
			if err := f.Check(current.UpdatedAt); err != nil {
				return err
			}
		}
		next, err := f.apply(current)
		if err != nil {
			return err
		}
		if _, err := q.UpdateGroup(ctx, sqlc.UpdateGroupParams{
			ProjectID:       c.Project.ID,
			ID:              id,
			DisplayName:     next.DisplayName,
			Description:     next.Description,
			AutoJoin:        next.AutoJoin,
			AutoJoinDomains: next.AutoJoinDomains,
		}); err != nil {
			return nameTaken(err, next.DisplayName)
		}
		updated, err = s.loadGroup(ctx, q, c.Project.ID, id)
		if err != nil {
			return err
		}
		return securitylog.Write(ctx, q, c.Event(securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_GROUP_UPDATED,
			Actor:  actor,
			Target: groupTarget(updated.Row),
			Detail: map[string]any{"fields": f.names()},
		}))
	})
	if err != nil {
		return Group{}, err
	}
	return updated, nil
}

func (s *Service) DeleteGroup(ctx context.Context, c Caller, actor securitylog.Actor, id uuid.UUID) error {
	return s.DeleteGroupIf(ctx, c, actor, id, nil)
}

func (s *Service) DeleteGroupIf(ctx context.Context, c Caller, actor securitylog.Actor, id uuid.UUID, check func(updated time.Time) error) error {
	return s.db.Tx(ctx, func(q *sqlc.Queries) error {
		current, err := q.GetGroupForUpdate(ctx, sqlc.GetGroupForUpdateParams{ProjectID: c.Project.ID, ID: id})
		if postgres.IsNotFound(err) {
			return groupNotFound(id)
		}
		if err != nil {
			return fmt.Errorf("load group: %w", err)
		}
		if check != nil {
			if err := check(current.UpdatedAt); err != nil {
				return err
			}
		}
		clients, err := q.ListOidcClientsAdmittingGroup(ctx, sqlc.ListOidcClientsAdmittingGroupParams{ProjectID: c.Project.ID, GroupID: id})
		if err != nil {
			return fmt.Errorf("list OIDC clients admitting the group: %w", err)
		}
		if len(clients) > 0 {
			names := make([]string, len(clients))
			for i, client := range clients {
				names[i] = resource.Format(resource.OidcClient, c.Project.ID, client)
			}
			return apierr.NewWithMetadata(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_GROUP_IN_USE,
				map[string]string{"oidc_clients": strings.Join(names, ",")},
				"remove the group from the allowed groups of %s first", strings.Join(names, ", "))
		}
		if _, err := q.DeleteGroup(ctx, sqlc.DeleteGroupParams{ProjectID: c.Project.ID, ID: id}); err != nil {
			return fmt.Errorf("delete group: %w", err)
		}
		return securitylog.Write(ctx, q, c.Event(securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_GROUP_DELETED,
			Actor:  actor,
			Target: groupTarget(current),
		}))
	})
}
