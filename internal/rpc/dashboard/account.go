package dashboard

import (
	"context"
	"fmt"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/totp"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type AccountServer struct {
	*Deps
}

var _ dashboardv1connect.AccountServiceHandler = (*AccountServer)(nil)

func AccountTarget(a sqlc.Account, email string) securitylog.Target {
	return securitylog.Target{Type: "account", ID: &a.ID, Label: email, Resource: resource.Format(resource.Account, a.ID)}
}

func (s *AccountServer) GetAccount(ctx context.Context, _ *dashboardv1.GetAccountRequest) (*dashboardv1.GetAccountResponse, error) {
	principal := principalFrom(ctx)
	invitations, err := s.invitations(ctx, sqlc.ListInvitationsParams{Email: &principal.Email, Now: s.Identities.Now()})
	if err != nil {
		return nil, err
	}
	system, err := s.System(ctx)
	if err != nil {
		return nil, err
	}
	credentials, err := s.Identities.CredentialSummary(ctx, system.ID, principal.Account.EndUserID)
	if err != nil {
		return nil, err
	}
	return dashboardv1.GetAccountResponse_builder{
		Account:     wire.Account(principal.Account, principal.Email),
		Invitations: invitations,
		Credentials: wire.UserCredentials(credentials),
	}.Build(), nil
}

func displayName(raw, path string) (string, error) {
	return field.DisplayName(raw, path)
}

func requiredDisplayName(raw, path string) (string, error) {
	return field.RequiredDisplayName(raw, path)
}

func (s *AccountServer) UpdateAccount(ctx context.Context, req *dashboardv1.UpdateAccountRequest) (*dashboardv1.UpdateAccountResponse, error) {
	principal := principalFrom(ctx)
	if err := requireMask(req.GetUpdateMask().GetPaths(), "display_name"); err != nil {
		return nil, err
	}
	name, err := displayName(req.GetAccount().GetDisplayName(), "account.display_name")
	if err != nil {
		return nil, err
	}
	var account sqlc.Account
	err = s.DB.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		account, err = q.UpdateAccount(ctx, sqlc.UpdateAccountParams{ID: principal.Account.ID, DisplayName: name})
		if err != nil {
			return fmt.Errorf("update account: %w", err)
		}
		return securitylog.Write(ctx, q, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_ACCOUNT_UPDATED,
			Origin: principal.Origin(),
			Target: AccountTarget(account, principal.Email),
			Detail: map[string]any{"fields": []string{"display_name"}},
		})
	})
	if err != nil {
		return nil, err
	}
	return dashboardv1.UpdateAccountResponse_builder{Account: wire.Account(account, principal.Email)}.Build(), nil
}

func (s *AccountServer) DeleteAccount(ctx context.Context, _ *dashboardv1.DeleteAccountRequest) (*dashboardv1.DeleteAccountResponse, error) {
	if err := s.Admin.Accounts.DeleteOwnAccount(ctx); err != nil {
		return nil, err
	}
	s.Sessions.clearCookies(requestFrom(ctx).writer)
	return &dashboardv1.DeleteAccountResponse{}, nil
}

func (s *AccountServer) DeleteTotpFactor(ctx context.Context, _ *dashboardv1.DeleteTotpFactorRequest) (*dashboardv1.DeleteTotpFactorResponse, error) {
	principal := principalFrom(ctx)
	caller, err := s.accountCaller(ctx, principal)
	if err != nil {
		return nil, err
	}
	if err := totp.New(s.Identities).Remove(ctx, caller, principal.Account.EndUserID); err != nil {
		return nil, err
	}
	return &dashboardv1.DeleteTotpFactorResponse{}, nil
}

func (s *AccountServer) BeginTotpEnrollment(ctx context.Context, _ *dashboardv1.BeginTotpEnrollmentRequest) (*dashboardv1.BeginTotpEnrollmentResponse, error) {
	principal := principalFrom(ctx)
	caller, err := s.accountCaller(ctx, principal)
	if err != nil {
		return nil, err
	}
	e, err := totp.New(s.Identities).BeginEnrollment(ctx, caller, principal.Account.EndUserID)
	if err != nil {
		return nil, err
	}
	return dashboardv1.BeginTotpEnrollmentResponse_builder{Enrollment: wire.TotpEnrollment(e.Secret, e.URI, e.ExpiresAt)}.Build(), nil
}

func (s *AccountServer) ConfirmTotpEnrollment(ctx context.Context, req *dashboardv1.ConfirmTotpEnrollmentRequest) (*dashboardv1.ConfirmTotpEnrollmentResponse, error) {
	if req.GetCode() == "" {
		return nil, apierr.InvalidArgument("code is required")
	}
	principal := principalFrom(ctx)
	caller, err := s.accountCaller(ctx, principal)
	if err != nil {
		return nil, err
	}
	_, codes, err := totp.New(s.Identities).ConfirmEnrollment(ctx, caller, principal.Account.EndUserID, req.GetCode())
	if err != nil {
		return nil, err
	}
	return dashboardv1.ConfirmTotpEnrollmentResponse_builder{RecoveryCodes: codes}.Build(), nil
}

func (s *AccountServer) RegenerateRecoveryCodes(ctx context.Context, _ *dashboardv1.RegenerateRecoveryCodesRequest) (*dashboardv1.RegenerateRecoveryCodesResponse, error) {
	principal := principalFrom(ctx)
	caller, err := s.accountCaller(ctx, principal)
	if err != nil {
		return nil, err
	}
	codes, err := totp.New(s.Identities).Regenerate(ctx, caller, principal.Account.EndUserID)
	if err != nil {
		return nil, err
	}
	return dashboardv1.RegenerateRecoveryCodesResponse_builder{RecoveryCodes: codes}.Build(), nil
}

func (d *Deps) accountCaller(ctx context.Context, principal Principal) (identity.Caller, error) {
	system, err := d.System(ctx)
	if err != nil {
		return identity.Caller{}, err
	}
	user, err := d.DB.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: system.ID, ID: principal.Account.EndUserID})
	if err != nil {
		return identity.Caller{}, fmt.Errorf("load the account's user: %w", err)
	}
	session, err := d.DB.GetSession(ctx, sqlc.GetSessionParams{ProjectID: system.ID, ID: principal.SessionID})
	if err != nil {
		return identity.Caller{}, fmt.Errorf("load the dashboard session: %w", err)
	}
	return identity.Caller{Project: system, User: &user, Session: &session, Origin: principal.Origin()}, nil
}
