package identity

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const MaxUserEmails = 10

func userEmailNotFound(id uuid.UUID) error {
	return apierr.NotFound("address %s does not exist", id)
}

func EmailInUse() error {
	return apierr.New(connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_ALREADY_IN_USE, "another user already has this address")
}

func AddressHeld() error {
	return apierr.New(connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_ALREADY_IN_USE, "the user already has this address")
}

func OneEmailPerUser() error {
	return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_ONE_EMAIL_PER_USER,
		"this project allows one address per user; replace it with a CHANGE_EMAIL flow or ChangeUserEmail")
}

func limitReached(limit string, maximum int) error {
	return apierr.NewWithMetadata(connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_LIMIT_REACHED,
		map[string]string{"limit": strings.ReplaceAll(limit, " ", "_"), "max": strconv.Itoa(maximum)},
		"at most %d %s", maximum, limit)
}

func emailTarget(e sqlc.UserEmail) securitylog.Target {
	return securitylog.Target{Type: "user_email", ID: &e.ID, Label: e.Address, Resource: resource.Format(resource.UserEmail, e.ProjectID, e.UserID, e.ID)}
}

func (s *Service) emailEvent(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, e sqlc.UserEmail, kind emailauthnv1.EventType, detail map[string]any) error {
	return securitylog.Write(ctx, q, c.Event(securitylog.Event{Type: kind, User: &user, Target: emailTarget(e), Detail: detail}))
}

func (s *Service) UserEmails(ctx context.Context, userID uuid.UUID) ([]sqlc.UserEmail, error) {
	rows, err := s.db.ListUserEmails(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list addresses: %w", err)
	}
	return rows, nil
}

func (s *Service) ListUserEmails(ctx context.Context, c Caller, userID uuid.UUID) ([]sqlc.UserEmail, error) {
	if _, err := s.GetUser(ctx, c, userID); err != nil {
		return nil, err
	}
	return s.UserEmails(ctx, userID)
}

// AddAddress is the one way a user gains an address beside the primary. It holds the policy row for share,
// so one_email_per_user cannot turn on between the check and the insert.
func (s *Service) AddAddress(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, address, source string) (sqlc.UserEmail, error) {
	if _, err := q.GetEndUserForUpdate(ctx, sqlc.GetEndUserForUpdateParams{ProjectID: c.Project.ID, ID: user.ID}); err != nil {
		return sqlc.UserEmail{}, fmt.Errorf("lock user: %w", err)
	}
	one, err := q.GetOneEmailPerUserForShare(ctx, c.Project.ID)
	if err != nil {
		return sqlc.UserEmail{}, fmt.Errorf("load sign-in policy: %w", err)
	}
	if one {
		return sqlc.UserEmail{}, OneEmailPerUser()
	}
	count, err := q.CountUserEmails(ctx, user.ID)
	if err != nil {
		return sqlc.UserEmail{}, fmt.Errorf("count addresses: %w", err)
	}
	if count >= MaxUserEmails {
		return sqlc.UserEmail{}, limitReached("addresses per user", MaxUserEmails)
	}
	return s.insertAddress(ctx, q, c, user, address, source, false)
}

func (s *Service) insertAddress(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, address, source string, primary bool) (sqlc.UserEmail, error) {
	row, err := q.CreateUserEmail(ctx, sqlc.CreateUserEmailParams{
		ProjectID:  c.Project.ID,
		UserID:     user.ID,
		Address:    address,
		VerifiedAt: new(s.now()),
		IsPrimary:  primary,
		Source:     source,
	})
	if postgres.IsUniqueViolation(err) {
		return sqlc.UserEmail{}, EmailInUse()
	}
	if err != nil {
		return sqlc.UserEmail{}, fmt.Errorf("store address: %w", err)
	}
	return row, s.emailEvent(ctx, q, c, user, row, emailauthnv1.EventType_EVENT_TYPE_USER_EMAIL_ADDED, map[string]any{"source": source})
}

// held answers the user's own row for an address, nil when no one has it, and EmailInUse when another user does.
func (s *Service) held(ctx context.Context, q *sqlc.Queries, c Caller, userID uuid.UUID, address string) (*sqlc.UserEmail, error) {
	row, err := q.GetUserEmailByAddress(ctx, sqlc.GetUserEmailByAddressParams{ProjectID: c.Project.ID, Address: address})
	switch {
	case postgres.IsNotFound(err):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("look up address: %w", err)
	case row.UserID != userID:
		return nil, EmailInUse()
	}
	return &row, nil
}

func (s *Service) CreateUserEmail(ctx context.Context, c Caller, userID uuid.UUID, raw string, primary bool) (sqlc.UserEmail, error) {
	address, err := NormalizeEmail(raw)
	if err != nil {
		return sqlc.UserEmail{}, err
	}
	var out sqlc.UserEmail
	var notice *Outbound
	err = s.db.Tx(ctx, func(q *sqlc.Queries) error {
		user, err := LockUser(ctx, q, c, userID)
		if err != nil {
			return err
		}
		held, err := s.held(ctx, q, c, userID, address)
		if err != nil {
			return err
		}
		if held != nil {
			return AddressHeld()
		}
		out, err = s.AddAddress(ctx, q, c, user, address, SourceAPI)
		if err != nil {
			return err
		}
		if primary {
			out, notice, err = s.makePrimary(ctx, q, c, user, out)
			return err
		}
		notice, err = s.QueueEmailAddedNotice(ctx, q, c, user, "", address)
		return err
	})
	if err != nil {
		return sqlc.UserEmail{}, err
	}
	s.SendNotices(ctx, notice)
	return out, nil
}

func (s *Service) makePrimary(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, e sqlc.UserEmail) (sqlc.UserEmail, *Outbound, error) {
	if e.IsPrimary {
		return e, nil, nil
	}
	if user.EmailVerifiedAt == nil {
		return s.replacePrimary(ctx, q, c, user, &e, e.Address, e.Source, "")
	}
	if err := q.ClearPrimaryUserEmail(ctx, user.ID); err != nil {
		return sqlc.UserEmail{}, nil, fmt.Errorf("clear primary: %w", err)
	}
	e, err := s.setPrimary(ctx, q, c, user, e)
	if err != nil {
		return sqlc.UserEmail{}, nil, err
	}
	notice, err := s.QueuePrimaryEmailChangedNotice(ctx, q, c, user, "", user.Email, e.Address)
	return e, notice, err
}

func (s *Service) setPrimary(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, e sqlc.UserEmail) (sqlc.UserEmail, error) {
	e, err := q.SetPrimaryUserEmail(ctx, e.ID)
	if err != nil {
		return sqlc.UserEmail{}, fmt.Errorf("set primary: %w", err)
	}
	return e, s.primaryChanged(ctx, q, c, user, e)
}

func (s *Service) primaryChanged(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, e sqlc.UserEmail) error {
	return s.emailEvent(ctx, q, c, user, e, emailauthnv1.EventType_EVENT_TYPE_USER_PRIMARY_EMAIL_CHANGED, map[string]any{"previous": user.Email})
}

// replacePrimary removes the primary address and puts another in its place: the user's own row for the new
// address when they have one, else a new row.
func (s *Service) replacePrimary(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, held *sqlc.UserEmail, address, source, locale string) (sqlc.UserEmail, *Outbound, error) {
	old, err := q.DeletePrimaryUserEmail(ctx, user.ID)
	if err != nil {
		return sqlc.UserEmail{}, nil, fmt.Errorf("remove the primary address: %w", err)
	}
	if err := s.emailEvent(ctx, q, c, user, old, emailauthnv1.EventType_EVENT_TYPE_USER_EMAIL_REMOVED, map[string]any{"reason": "replaced"}); err != nil {
		return sqlc.UserEmail{}, nil, err
	}
	var row sqlc.UserEmail
	if held != nil {
		row, err = s.setPrimary(ctx, q, c, user, *held)
	} else {
		row, err = s.insertAddress(ctx, q, c, user, address, source, true)
		if err == nil {
			err = s.primaryChanged(ctx, q, c, user, row)
		}
	}
	if err != nil {
		return sqlc.UserEmail{}, nil, err
	}
	notice, err := s.QueueEmailChangedNotice(ctx, q, c, user, locale, user.Email, row.Address)
	return row, notice, err
}

func (s *Service) ChangeUserEmail(ctx context.Context, c Caller, userID uuid.UUID, raw string) (sqlc.UserEmail, error) {
	address, err := NormalizeEmail(raw)
	if err != nil {
		return sqlc.UserEmail{}, err
	}
	var out sqlc.UserEmail
	var notice *Outbound
	err = s.db.Tx(ctx, func(q *sqlc.Queries) error {
		user, err := LockUser(ctx, q, c, userID)
		if err != nil {
			return err
		}
		held, err := s.held(ctx, q, c, userID, address)
		if err != nil {
			return err
		}
		if held != nil && held.IsPrimary {
			return AddressHeld()
		}
		out, notice, err = s.replacePrimary(ctx, q, c, user, held, address, SourceAPI, "")
		return err
	})
	if err != nil {
		return sqlc.UserEmail{}, err
	}
	s.SendNotices(ctx, notice)
	return out, nil
}

func (s *Service) SetPrimaryUserEmail(ctx context.Context, c Caller, userID, emailID uuid.UUID) (sqlc.UserEmail, error) {
	var out sqlc.UserEmail
	var notice *Outbound
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		user, err := LockUser(ctx, q, c, userID)
		if err != nil {
			return err
		}
		row, err := q.GetUserEmail(ctx, sqlc.GetUserEmailParams{ProjectID: c.Project.ID, UserID: userID, ID: emailID})
		if postgres.IsNotFound(err) {
			return userEmailNotFound(emailID)
		}
		if err != nil {
			return fmt.Errorf("load address: %w", err)
		}
		out, notice, err = s.makePrimary(ctx, q, c, user, row)
		return err
	})
	if err == nil {
		s.SendNotices(ctx, notice)
	}
	return out, err
}

func (s *Service) DeleteUserEmail(ctx context.Context, c Caller, userID, emailID uuid.UUID) error {
	var notice *Outbound
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		user, err := LockUser(ctx, q, c, userID)
		if err != nil {
			return err
		}
		row, err := q.GetUserEmail(ctx, sqlc.GetUserEmailParams{ProjectID: c.Project.ID, UserID: userID, ID: emailID})
		if postgres.IsNotFound(err) {
			return userEmailNotFound(emailID)
		}
		if err != nil {
			return fmt.Errorf("load address: %w", err)
		}
		if row.IsPrimary {
			return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_PRIMARY_EMAIL_REQUIRED,
				"the primary address cannot be removed; replace it, or make another address primary first")
		}
		if _, err := q.DeleteUserEmail(ctx, row.ID); err != nil {
			return fmt.Errorf("delete address: %w", err)
		}
		if err := s.emailEvent(ctx, q, c, user, row, emailauthnv1.EventType_EVENT_TYPE_USER_EMAIL_REMOVED, nil); err != nil {
			return err
		}
		notice, err = s.QueueEmailRemovedNotice(ctx, q, c, user, "", row.Address)
		return err
	})
	if err == nil {
		s.SendNotices(ctx, notice)
	}
	return err
}

// ProvenAddress is a user after they proved an address, and the notice the change calls for.
type ProvenAddress struct {
	User   sqlc.EndUser
	Notice *Outbound
}

func (s *Service) proven(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, row sqlc.UserEmail) error {
	return s.emailEvent(ctx, q, c, user, row, emailauthnv1.EventType_EVENT_TYPE_USER_EMAIL_VERIFIED, nil)
}

// VerifyAddress records that the user proved an address: one they have, else a new one added beside the primary.
func (s *Service) VerifyAddress(ctx context.Context, q *sqlc.Queries, c Caller, userID uuid.UUID, address, locale string) (ProvenAddress, error) {
	user, err := LockUser(ctx, q, Caller{Project: c.Project}, userID)
	if err != nil {
		return ProvenAddress{}, err
	}
	held, err := s.held(ctx, q, c, userID, address)
	if err != nil {
		return ProvenAddress{}, err
	}
	var notice *Outbound
	switch {
	case held == nil:
		row, err := s.AddAddress(ctx, q, c, user, address, SourceSelf)
		if err != nil {
			return ProvenAddress{}, err
		}
		if err := s.proven(ctx, q, c, user, row); err != nil {
			return ProvenAddress{}, err
		}
		notice, err = s.QueueEmailAddedNotice(ctx, q, c, user, locale, address)
		if err != nil {
			return ProvenAddress{}, err
		}
	case held.VerifiedAt == nil:
		row, err := q.VerifyUserEmail(ctx, sqlc.VerifyUserEmailParams{ID: held.ID, Now: new(s.now())})
		if err != nil {
			return ProvenAddress{}, fmt.Errorf("verify address: %w", err)
		}
		if err := s.proven(ctx, q, c, user, row); err != nil {
			return ProvenAddress{}, err
		}
	}
	return provenAddress(ctx, q, user, notice)
}

// ReplaceAddress records that the user proved an address and puts it in their primary address's place.
func (s *Service) ReplaceAddress(ctx context.Context, q *sqlc.Queries, c Caller, userID uuid.UUID, address, locale string) (ProvenAddress, error) {
	user, err := LockUser(ctx, q, Caller{Project: c.Project}, userID)
	if err != nil {
		return ProvenAddress{}, err
	}
	held, err := s.held(ctx, q, c, userID, address)
	if err != nil {
		return ProvenAddress{}, err
	}
	if held != nil && held.IsPrimary {
		return s.VerifyAddress(ctx, q, c, userID, address, locale)
	}
	row, notice, err := s.replacePrimary(ctx, q, c, user, held, address, SourceSelf, locale)
	if err != nil {
		return ProvenAddress{}, err
	}
	if held == nil {
		if err := s.proven(ctx, q, c, user, row); err != nil {
			return ProvenAddress{}, err
		}
	}
	return provenAddress(ctx, q, user, notice)
}

func provenAddress(ctx context.Context, q *sqlc.Queries, user sqlc.EndUser, notice *Outbound) (ProvenAddress, error) {
	user, err := q.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: user.ProjectID, ID: user.ID})
	if err != nil {
		return ProvenAddress{}, fmt.Errorf("load user: %w", err)
	}
	return ProvenAddress{User: user, Notice: notice}, nil
}
