package identity

import (
	"context"
	"fmt"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/page"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	MaxMetadataBytes     = 8 << 10
	MaxCustomClaimsBytes = 2 << 10
	maxExternalIDLength  = 255
	maxDisplayNameLength = 200

	SourceSignIn = "sign_in"
	SourceAPI    = "api"
	SourceSelf   = "self"
)

func UserNotFound(id uuid.UUID) error {
	return apierr.NotFound("user %s does not exist", id)
}

func UserBlocked() error {
	return apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_USER_BLOCKED, "this user is blocked")
}

func LoadUser(ctx context.Context, q *sqlc.Queries, c Caller, id uuid.UUID) (sqlc.EndUser, error) {
	if !c.MayName(id) {
		return sqlc.EndUser{}, UserNotFound(id)
	}
	user, err := q.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: c.Project.ID, ID: id})
	if postgres.IsNotFound(err) {
		return sqlc.EndUser{}, UserNotFound(id)
	}
	if err != nil {
		return sqlc.EndUser{}, fmt.Errorf("load user: %w", err)
	}
	return user, nil
}

// LockUser takes the user's row, which a transaction takes before any other row of theirs, their flows and
// sessions included. A user's own token is refused when its session was revoked while this waited.
func LockUser(ctx context.Context, q *sqlc.Queries, c Caller, id uuid.UUID) (sqlc.EndUser, error) {
	if !c.MayName(id) {
		return sqlc.EndUser{}, UserNotFound(id)
	}
	if _, err := q.GetEndUserForUpdate(ctx, sqlc.GetEndUserForUpdateParams{ProjectID: c.Project.ID, ID: id}); postgres.IsNotFound(err) {
		return sqlc.EndUser{}, UserNotFound(id)
	} else if err != nil {
		return sqlc.EndUser{}, fmt.Errorf("lock user: %w", err)
	}
	if c.User != nil && c.Session != nil {
		session, err := q.GetSession(ctx, sqlc.GetSessionParams{ProjectID: c.Project.ID, ID: c.Session.ID})
		if err != nil && !postgres.IsNotFound(err) {
			return sqlc.EndUser{}, fmt.Errorf("load the caller's session: %w", err)
		}
		if err != nil || session.RevokedAt != nil {
			return sqlc.EndUser{}, sessionRevoked()
		}
	}
	return LoadUser(ctx, q, c, id)
}

func (s *Service) GetUser(ctx context.Context, c Caller, id uuid.UUID) (sqlc.EndUser, error) {
	return LoadUser(ctx, s.db.Queries, c, id)
}

func (s *Service) LookupUser(ctx context.Context, c Caller, email, externalID string) (sqlc.EndUser, error) {
	var user sqlc.EndUser
	var err error
	if email != "" {
		email, err = NormalizeEmail(email)
		if err != nil {
			return sqlc.EndUser{}, err
		}
		user, err = s.db.GetEndUserByAddress(ctx, sqlc.GetEndUserByAddressParams{ProjectID: c.Project.ID, Address: email})
	} else {
		user, err = s.db.GetEndUserByExternalID(ctx, sqlc.GetEndUserByExternalIDParams{ProjectID: c.Project.ID, ExternalID: &externalID})
	}
	if postgres.IsNotFound(err) {
		return sqlc.EndUser{}, apierr.NotFound("no user matches")
	}
	if err != nil {
		return sqlc.EndUser{}, fmt.Errorf("look up user: %w", err)
	}
	return user, nil
}

// UserFilter narrows a list of users; its zero value keeps them all.
type UserFilter struct {
	EmailContains  string
	MultipleEmails bool
}

func (s *Service) ListUsers(ctx context.Context, c Caller, pageSize int32, pageToken string, filter UserFilter) ([]sqlc.EndUser, string, error) {
	before, err := page.Decode(pageToken)
	if err != nil {
		return nil, "", err
	}
	size := page.Size(pageSize)
	rows, err := s.db.ListEndUsers(ctx, sqlc.ListEndUsersParams{
		ProjectID:      c.Project.ID,
		Before:         before,
		EmailContains:  strings.ToLower(strings.TrimSpace(filter.EmailContains)),
		MultipleEmails: filter.MultipleEmails,
		RowLimit:       size + 1,
	})
	if err != nil {
		return nil, "", fmt.Errorf("list users: %w", err)
	}
	rows, next := page.Next(rows, size, func(r sqlc.EndUser) uuid.UUID { return r.ID })
	return rows, next, nil
}

type UserFields struct {
	DisplayName  *string
	ExternalID   *string
	Metadata     []byte
	CustomClaims []byte
	Blocked      *bool
}

func (f *UserFields) validate() error {
	if f.DisplayName != nil {
		name := strings.TrimSpace(*f.DisplayName)
		if len([]rune(name)) > maxDisplayNameLength {
			return apierr.InvalidArgument("display_name is longer than %d characters", maxDisplayNameLength)
		}
		f.DisplayName = &name
	}
	if f.ExternalID != nil && len(*f.ExternalID) > maxExternalIDLength {
		return apierr.InvalidArgument("external_id is longer than %d characters", maxExternalIDLength)
	}
	if len(f.Metadata) > MaxMetadataBytes {
		return apierr.InvalidArgument("metadata is larger than %d bytes as JSON", MaxMetadataBytes)
	}
	if len(f.CustomClaims) > MaxCustomClaimsBytes {
		return apierr.InvalidArgument("custom_claims is larger than %d bytes as JSON", MaxCustomClaimsBytes)
	}
	return nil
}

func (f UserFields) names() []string {
	var out []string
	if f.DisplayName != nil {
		out = append(out, "display_name")
	}
	if f.ExternalID != nil {
		out = append(out, "external_id")
	}
	if f.Metadata != nil {
		out = append(out, "metadata")
	}
	if f.CustomClaims != nil {
		out = append(out, "custom_claims")
	}
	return out
}

func FieldsFromUser(user *emailauthnv1.User, mask *fieldmaskpb.FieldMask) (UserFields, error) {
	if len(mask.GetPaths()) == 0 {
		return UserFields{}, apierr.InvalidArgument("update_mask is required")
	}
	var f UserFields
	for _, path := range mask.GetPaths() {
		switch path {
		case "display_name":
			name := user.GetDisplayName()
			f.DisplayName = &name
		case "external_id":
			externalID := user.GetExternalId()
			f.ExternalID = &externalID
		case "metadata":
			f.Metadata = wire.StructJSON(user.GetMetadata())
		case "custom_claims":
			f.CustomClaims = wire.StructJSON(user.GetCustomClaims())
		case "blocked":
			blocked := user.GetBlocked()
			f.Blocked = &blocked
		default:
			return UserFields{}, apierr.InvalidArgument("update_mask path %q cannot be written", path)
		}
	}
	return f, nil
}

func emptyToNil(s *string) *string {
	if s == nil || *s == "" {
		return nil
	}
	return s
}

func orEmptyObject(raw []byte) []byte {
	if len(raw) == 0 {
		return []byte("{}")
	}
	return raw
}

type NewUser struct {
	Email         string
	EmailVerified bool
	Source        string
	Fields        UserFields
	Groups        []uuid.UUID
}

func (s *Service) InsertUser(ctx context.Context, q *sqlc.Queries, c Caller, n NewUser) (sqlc.EndUser, error) {
	now := s.now()
	params := sqlc.CreateEndUserParams{
		ProjectID:    c.Project.ID,
		ExternalID:   emptyToNil(n.Fields.ExternalID),
		Metadata:     orEmptyObject(n.Fields.Metadata),
		CustomClaims: orEmptyObject(n.Fields.CustomClaims),
	}
	if n.Fields.DisplayName != nil {
		params.DisplayName = *n.Fields.DisplayName
	}
	if n.Fields.Blocked != nil && *n.Fields.Blocked {
		params.BlockedAt = &now
	}
	row, err := q.CreateEndUser(ctx, params)
	if err != nil {
		return sqlc.EndUser{}, fmt.Errorf("store user: %w", err)
	}
	email := sqlc.CreateUserEmailParams{
		ProjectID: c.Project.ID,
		UserID:    row.ID,
		Address:   n.Email,
		IsPrimary: true,
		Source:    n.Source,
	}
	if n.EmailVerified {
		email.VerifiedAt = &now
	}
	if _, err := q.CreateUserEmail(ctx, email); err != nil {
		return sqlc.EndUser{}, fmt.Errorf("store primary address: %w", err)
	}
	user, err := q.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: c.Project.ID, ID: row.ID})
	if err != nil {
		return sqlc.EndUser{}, fmt.Errorf("load created user: %w", err)
	}
	if err := s.JoinGroups(ctx, q, user, n.Groups); err != nil {
		return sqlc.EndUser{}, err
	}
	return user, securitylog.Write(ctx, q, c.Event(securitylog.Event{
		Type:   emailauthnv1.EventType_EVENT_TYPE_USER_CREATED,
		User:   &user,
		Target: userTarget(user),
		Detail: map[string]any{"source": n.Source},
	}))
}

func userTarget(u sqlc.EndUser) securitylog.Target {
	return securitylog.Target{Type: "user", ID: &u.ID, Label: u.Email, Resource: resource.Format(resource.User, u.ProjectID, u.ID)}
}

const externalIDConstraint = "end_user_project_id_external_id_key"

func externalIDInUse() error {
	return apierr.AlreadyExists("another user already has this external_id")
}

func (s *Service) CreateUser(ctx context.Context, c Caller, f UserFields, rawEmail string, emailVerified bool, groups ...uuid.UUID) (sqlc.EndUser, error) {
	return s.createUser(ctx, c, f, rawEmail, emailVerified, "", groups)
}

func (s *Service) createUser(ctx context.Context, c Caller, f UserFields, rawEmail string, emailVerified bool, invitationURI string, groups []uuid.UUID) (sqlc.EndUser, error) {
	if rawEmail == "" {
		return sqlc.EndUser{}, apierr.InvalidArgument("email is required")
	}
	email, err := NormalizeEmail(rawEmail)
	if err != nil {
		return sqlc.EndUser{}, err
	}
	if err := f.validate(); err != nil {
		return sqlc.EndUser{}, err
	}
	var user sqlc.EndUser
	var invitation *Outbound
	err = s.db.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		user, err = s.InsertUser(ctx, q, c, NewUser{Email: email, EmailVerified: emailVerified, Source: SourceAPI, Fields: f, Groups: groups})
		if err != nil || invitationURI == "" {
			return err
		}
		invitation, err = s.queueInvitation(ctx, q, c, user, invitationURI)
		return err
	})
	if postgres.IsUniqueViolationOf(err, externalIDConstraint) {
		return sqlc.EndUser{}, externalIDInUse()
	}
	if postgres.IsUniqueViolation(err) {
		return sqlc.EndUser{}, EmailInUse()
	}
	if err != nil {
		return sqlc.EndUser{}, err
	}
	if invitation != nil {
		return user, s.Send(ctx, c, invitation)
	}
	return user, nil
}

func (s *Service) UpdateUser(ctx context.Context, c Caller, id uuid.UUID, f UserFields) (sqlc.EndUser, error) {
	if !c.MayName(id) {
		return sqlc.EndUser{}, UserNotFound(id)
	}
	if c.User != nil && (f.ExternalID != nil || f.Metadata != nil || f.CustomClaims != nil || f.Blocked != nil) {
		return sqlc.EndUser{}, apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED,
			"a user may change only display_name; the rest needs a secret key")
	}
	if err := f.validate(); err != nil {
		return sqlc.EndUser{}, err
	}
	var user sqlc.EndUser
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		row, err := q.UpdateEndUser(ctx, sqlc.UpdateEndUserParams{
			ProjectID:     c.Project.ID,
			ID:            id,
			DisplayName:   f.DisplayName,
			SetExternalID: f.ExternalID != nil,
			ExternalID:    emptyToNil(f.ExternalID),
			Metadata:      f.Metadata,
			CustomClaims:  f.CustomClaims,
			Blocked:       f.Blocked,
		})
		if postgres.IsNotFound(err) {
			return UserNotFound(id)
		}
		if err != nil {
			return fmt.Errorf("update user: %w", err)
		}
		user, err = q.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: c.Project.ID, ID: row.ID})
		if err != nil {
			return fmt.Errorf("load user: %w", err)
		}
		if names := f.names(); len(names) > 0 {
			if err := securitylog.Write(ctx, q, c.Event(securitylog.Event{
				Type:   emailauthnv1.EventType_EVENT_TYPE_USER_UPDATED,
				User:   &user,
				Target: userTarget(user),
				Detail: map[string]any{"fields": names},
			})); err != nil {
				return err
			}
		}
		if f.Blocked == nil {
			return nil
		}
		eventType := emailauthnv1.EventType_EVENT_TYPE_USER_UNBLOCKED
		if *f.Blocked {
			eventType = emailauthnv1.EventType_EVENT_TYPE_USER_BLOCKED
			if _, _, err := s.endSessions(ctx, q, id, CauseUserBlocked, Kept{}); err != nil {
				return err
			}
		}
		return securitylog.Write(ctx, q, c.Event(securitylog.Event{Type: eventType, User: &user, Target: userTarget(user)}))
	})
	if postgres.IsUniqueViolation(err) {
		return sqlc.EndUser{}, externalIDInUse()
	}
	if err != nil {
		return sqlc.EndUser{}, err
	}
	return user, nil
}

const redacted = "[redacted]"

func (s *Service) DeleteUser(ctx context.Context, c Caller, id uuid.UUID) error {
	return s.deleteUser(ctx, c, id, false)
}

func (s *Service) DeleteUserRedacting(ctx context.Context, c Caller, id uuid.UUID) error {
	return s.deleteUser(ctx, c, id, true)
}

func (s *Service) deleteUser(ctx context.Context, c Caller, id uuid.UUID, redact bool) error {
	return s.db.Tx(ctx, func(q *sqlc.Queries) error {
		user, err := LoadUser(ctx, q, c, id)
		if err != nil {
			return err
		}
		emails, err := q.ListUserEmails(ctx, id)
		if err != nil {
			return fmt.Errorf("list addresses: %w", err)
		}
		if err := securitylog.Write(ctx, q, c.Event(securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_USER_DELETED,
			Target: userTarget(user),
			Email:  user.Email,
		})); err != nil {
			return err
		}
		if _, err := q.DeleteEndUser(ctx, sqlc.DeleteEndUserParams{ProjectID: c.Project.ID, ID: id}); err != nil {
			return fmt.Errorf("delete user: %w", err)
		}
		if !redact {
			return nil
		}
		var addresses []string
		for _, e := range emails {
			addresses = append(addresses, e.Address)
		}
		events, err := q.RedactUserEvents(ctx, sqlc.RedactUserEventsParams{Addresses: addresses, UserID: &id, ProjectID: &c.Project.ID})
		if err != nil {
			return fmt.Errorf("redact the user's events: %w", err)
		}
		if err := q.RedactWebhookEvents(ctx, events); err != nil {
			return fmt.Errorf("redact the user's queued webhook events: %w", err)
		}
		return securitylog.Write(ctx, q, c.Event(securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_USER_EVENTS_REDACTED,
			Target: securitylog.Target{Type: "user", ID: &id, Label: redacted, Resource: resource.Format(resource.User, c.Project.ID, id)},
			Detail: map[string]any{"events": len(events)},
		}))
	})
}

func (s *Service) MarkSignedIn(ctx context.Context, q *sqlc.Queries, userID uuid.UUID, now time.Time) error {
	if err := q.MarkEndUserSignedIn(ctx, sqlc.MarkEndUserSignedInParams{ID: userID, LastSignInAt: &now}); err != nil {
		return fmt.Errorf("mark user signed in: %w", err)
	}
	return nil
}
