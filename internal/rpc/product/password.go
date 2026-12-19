package product

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/v1/emailauthnv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/password"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
)

type PasswordServer struct {
	Identities *identity.Service
}

var _ emailauthnv1connect.PasswordServiceHandler = (*PasswordServer)(nil)

func secretOnly(c identity.Caller, what string) error {
	if c.Trusted {
		return nil
	}
	return apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED,
		"%s needs a secret key; call it from your backend", what)
}

func (s *PasswordServer) SetUserPassword(ctx context.Context, req *emailauthnv1.SetUserPasswordRequest) (*emailauthnv1.SetUserPasswordResponse, error) {
	caller := callerFrom(ctx)
	if err := secretOnly(caller, "SetUserPassword"); err != nil {
		return nil, err
	}
	ids, err := named(caller, resource.User, "user", req.GetUser())
	if err != nil {
		return nil, err
	}
	change := password.Change{RequireChange: req.GetRequireChange(), Revoke: req.GetRevokeSessions(), Cause: "secret_key"}
	svc := password.New(s.Identities)
	switch req.WhichSecret() {
	case emailauthnv1.SetUserPasswordRequest_Password_case:
		if req.GetPassword() == "" {
			return nil, apierr.InvalidArgument("password is empty")
		}
		pool := s.Identities.DB().Queries
		user, err := identity.LoadUser(ctx, pool, caller, ids[0].UUID)
		if err != nil {
			return nil, err
		}
		policy, err := s.Identities.Policy(ctx, pool, caller.Project.ID)
		if err != nil {
			return nil, err
		}
		if change.New, err = svc.Prepare(ctx, caller, policy, user, req.GetPassword()); err != nil {
			return nil, err
		}
	case emailauthnv1.SetUserPasswordRequest_PasswordHash_case:
		stored, err := field.PasswordHash(req.GetPasswordHash())
		if err != nil {
			return nil, err
		}
		change.Hash, change.Cause = &stored, "import"
	default:
		return nil, apierr.InvalidArgument("password or password_hash is required")
	}
	var user sqlc.EndUser
	var notice *identity.Outbound
	var denied error
	err = s.Identities.DB().Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		if user, err = identity.LockUser(ctx, q, caller, ids[0].UUID); err != nil {
			return err
		}
		policy, err := s.Identities.Policy(ctx, q, caller.Project.ID)
		if err != nil {
			return err
		}
		existing, err := svc.Credential(ctx, q, caller.Project.ID, user.ID)
		if err != nil {
			return err
		}
		change.User, change.Event, change.Notify = user, emailauthnv1.EventType_EVENT_TYPE_PASSWORD_SET, existing != nil
		if existing != nil {
			change.Event = emailauthnv1.EventType_EVENT_TYPE_PASSWORD_CHANGED
		}
		_, notice, err = svc.Set(ctx, q, caller, policy, change)
		if password.Recorded(err) {
			denied = err
			return nil
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if denied != nil {
		return nil, denied
	}
	s.Identities.SendNotices(ctx, notice)
	out, err := userView(ctx, s.Identities, caller, user)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.SetUserPasswordResponse_builder{User: out}.Build(), nil
}

func (s *PasswordServer) ChangePassword(ctx context.Context, req *emailauthnv1.ChangePasswordRequest) (*emailauthnv1.ChangePasswordResponse, error) {
	began := time.Now()
	caller := callerFrom(ctx)
	if caller.User == nil || caller.Session == nil {
		return nil, apierr.PermissionDenied("ChangePassword needs the user's own access token; a backend sets a password with SetUserPassword")
	}
	ids, err := named(caller, resource.User, "user", req.GetUser())
	if err != nil {
		return nil, err
	}
	if req.GetNewPassword() == "" {
		return nil, apierr.InvalidArgument("new_password is required")
	}
	var user sqlc.EndUser
	var notice *identity.Outbound
	checked := false
	for range 3 {
		var tried bool
		user, notice, tried, err = s.changePassword(ctx, caller, ids[0].UUID, req)
		if checked = checked || tried; !errors.Is(err, password.ErrChanged) {
			break
		}
	}
	if err != nil {
		if checked {
			s.Identities.AwaitPasswordFloor(ctx, began)
		}
		return nil, err
	}
	s.Identities.SendNotices(ctx, notice)
	out, err := userView(ctx, s.Identities, caller, user)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.ChangePasswordResponse_builder{User: out}.Build(), nil
}

// changePassword checks the current password and prepares the new one before its transaction opens, then
// records both in it; a denial that counts (a wrong current password, a breached new one) is committed
// and then returned. checked says the answer may be a failed check of the current password: it reached
// verification, or the user has none, and the new password was not the one refused.
func (s *PasswordServer) changePassword(ctx context.Context, caller identity.Caller, userID uuid.UUID, req *emailauthnv1.ChangePasswordRequest) (_ sqlc.EndUser, _ *identity.Outbound, checked bool, _ error) {
	svc := password.New(s.Identities)
	pool := s.Identities.DB().Queries
	load := func(q *sqlc.Queries, find func(context.Context, *sqlc.Queries, identity.Caller, uuid.UUID) (sqlc.EndUser, error)) (sqlc.EndUser, sqlc.SignInPolicy, *sqlc.PasswordCredential, error) {
		user, err := find(ctx, q, caller, userID)
		if err != nil {
			return sqlc.EndUser{}, sqlc.SignInPolicy{}, nil, err
		}
		policy, err := s.Identities.Policy(ctx, q, caller.Project.ID)
		if err != nil {
			return sqlc.EndUser{}, sqlc.SignInPolicy{}, nil, err
		}
		if !policy.PasswordEnabled {
			return sqlc.EndUser{}, sqlc.SignInPolicy{}, nil, apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_FACTOR_NOT_ENABLED, "password sign-in is not enabled for this project")
		}
		existing, err := svc.Credential(ctx, q, caller.Project.ID, user.ID)
		return user, policy, existing, err
	}
	user, policy, existing, err := load(pool, identity.LoadUser)
	if err != nil {
		return sqlc.EndUser{}, nil, false, err
	}
	if err := svc.Admits(ctx, caller, policy, user, req.GetNewPassword()); err != nil {
		return sqlc.EndUser{}, nil, false, err
	}
	current := req.GetCurrentPassword() != ""
	attempt := password.Attempt{Address: user.Email, User: &user, Password: req.GetCurrentPassword()}
	var rules sqlc.AbuseRule
	var verified *password.Checked
	switch {
	case !current:
		if err := s.Identities.RequireRecent(ctx, pool, caller); err != nil {
			return sqlc.EndUser{}, nil, false, err
		}
	case existing == nil:
		return sqlc.EndUser{}, nil, true, password.NotSet()
	default:
		if rules, err = pool.GetAbuseRules(ctx, caller.Project.ID); err != nil {
			return sqlc.EndUser{}, nil, false, fmt.Errorf("load abuse rules: %w", err)
		}
		if err := s.Identities.CheckFailedProofs(ctx, pool, rules, caller.Origin.IP); err != nil {
			return sqlc.EndUser{}, nil, false, err
		}
		if verified, err = svc.Check(ctx, caller, nil, attempt); err != nil {
			return sqlc.EndUser{}, nil, false, err
		}
	}
	var prepared *password.Prepared
	if !current || verified.Verified() {
		if prepared, err = svc.Prepare(ctx, caller, policy, user, req.GetNewPassword()); err != nil {
			return sqlc.EndUser{}, nil, false, err
		}
	}
	var notice *identity.Outbound
	var denied error
	refusedNew := false
	err = s.Identities.DB().Tx(ctx, func(q *sqlc.Queries) error {
		var existing *sqlc.PasswordCredential
		var err error
		if user, policy, existing, err = load(q, identity.LockUser); err != nil {
			return err
		}
		if !current {
			if err := s.Identities.RequireRecent(ctx, q, caller); err != nil {
				return err
			}
		} else {
			if err := s.Identities.CheckFailedProofs(ctx, q, rules, caller.Origin.IP); err != nil {
				return err
			}
			attempt.User = &user
			cred, err := svc.Record(ctx, q, caller, attempt, verified)
			if err != nil {
				return err
			}
			if cred == nil {
				denied = password.Incorrect()
				return s.Identities.CountFailedProof(ctx, q, rules, caller.Origin.IP)
			}
			if err := s.Identities.RecheckFailedProofs(ctx, q, rules, caller.Origin.IP); err != nil {
				return err
			}
		}
		if prepared == nil {
			return password.ErrChanged
		}
		event := emailauthnv1.EventType_EVENT_TYPE_PASSWORD_SET
		if existing != nil {
			event = emailauthnv1.EventType_EVENT_TYPE_PASSWORD_CHANGED
		}
		_, notice, err = svc.Set(ctx, q, caller, policy, password.Change{
			User:   user,
			New:    prepared,
			Event:  event,
			Cause:  "user",
			Revoke: req.GetRevokeOtherSessions(),
			Keep:   &caller.Session.ID,
			Notify: existing != nil,
		})
		if password.Recorded(err) {
			denied, refusedNew = err, true
			return nil
		}
		return err
	})
	if err == nil {
		err = denied
	}
	return user, notice, current && !refusedNew, err
}

func (s *PasswordServer) DeleteUserPassword(ctx context.Context, req *emailauthnv1.DeleteUserPasswordRequest) (*emailauthnv1.DeleteUserPasswordResponse, error) {
	caller := callerFrom(ctx)
	ids, err := named(caller, resource.User, "user", req.GetUser())
	if err != nil {
		return nil, err
	}
	if req.GetForce() {
		if err := secretOnly(caller, "force"); err != nil {
			return nil, err
		}
	}
	if err := s.Identities.RequireRecent(ctx, s.Identities.DB().Queries, caller); err != nil {
		return nil, err
	}
	svc := password.New(s.Identities)
	var user sqlc.EndUser
	var notice *identity.Outbound
	err = s.Identities.DB().Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		if user, err = identity.LockUser(ctx, q, caller, ids[0].UUID); err != nil {
			return err
		}
		policy, err := s.Identities.Policy(ctx, q, caller.Project.ID)
		if err != nil {
			return err
		}
		notice, err = svc.Delete(ctx, q, caller, policy, identity.Removal{User: user, Force: req.GetForce()})
		return err
	})
	if err != nil {
		return nil, err
	}
	s.Identities.SendNotices(ctx, notice)
	out, err := userView(ctx, s.Identities, caller, user)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.DeleteUserPasswordResponse_builder{User: out}.Build(), nil
}

func (s *PasswordServer) RequireUserPasswordChange(ctx context.Context, req *emailauthnv1.RequireUserPasswordChangeRequest) (*emailauthnv1.RequireUserPasswordChangeResponse, error) {
	caller := callerFrom(ctx)
	if err := secretOnly(caller, "RequireUserPasswordChange"); err != nil {
		return nil, err
	}
	ids, err := named(caller, resource.User, "user", req.GetUser())
	if err != nil {
		return nil, err
	}
	svc := password.New(s.Identities)
	var user sqlc.EndUser
	err = s.Identities.DB().Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		if user, err = identity.LockUser(ctx, q, caller, ids[0].UUID); err != nil {
			return err
		}
		_, err = svc.RequireChange(ctx, q, caller, user)
		return err
	})
	if err != nil {
		return nil, err
	}
	out, err := userView(ctx, s.Identities, caller, user)
	if err != nil {
		return nil, err
	}
	return emailauthnv1.RequireUserPasswordChangeResponse_builder{User: out}.Build(), nil
}
