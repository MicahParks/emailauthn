package admin

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"uuid"

	"connectrpc.com/connect/v2"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/page"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/dashboard"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

type AccountServer struct {
	adminv1connect.UnimplementedAccountServiceHandler
	Deps *Deps
}

var _ adminv1connect.AccountServiceHandler = (*AccountServer)(nil)

func (s *AccountServer) GetAccount(ctx context.Context, req *adminv1.GetAccountRequest) (*adminv1.GetAccountResponse, error) {
	ids, err := resource.Parse(resource.Account, req.GetName())
	if err != nil {
		return nil, apierr.InvalidArgument("name: %v", err)
	}
	caller, err := s.Deps.Caller(ctx)
	if err != nil {
		return nil, err
	}
	if self := caller.Kind != securitylog.ActorBootstrapToken && caller.Account.ID == ids[0].UUID; !self && !caller.InstanceAdmin() {
		return nil, apierr.PermissionDenied("only an instance admin reads another account")
	}
	row, err := s.Deps.DB.GetAccountDetail(ctx, ids[0].UUID)
	if postgres.IsNotFound(err) {
		return nil, apierr.NotFound("account %s does not exist", ids[0].Text)
	}
	if err != nil {
		return nil, fmt.Errorf("load account: %w", err)
	}
	return adminv1.GetAccountResponse_builder{Account: wire.AdminAccount(row.Account, row.Email, row.LastSignInAt, row.MfaEnrolled)}.Build(), nil
}

func (s *AccountServer) ListAccounts(ctx context.Context, req *adminv1.ListAccountsRequest) (*adminv1.ListAccountsResponse, error) {
	if _, err := s.Deps.InstanceAdmin(ctx, false); err != nil {
		return nil, err
	}
	size := page.Size(req.GetPageSize())
	before, err := page.Decode(req.GetPageToken())
	if err != nil {
		return nil, err
	}
	rows, err := s.Deps.DB.ListAccountDetails(ctx, sqlc.ListAccountDetailsParams{Before: before, RowLimit: size + 1})
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	rows, next := page.Next(rows, size, func(row sqlc.ListAccountDetailsRow) uuid.UUID { return row.Account.ID })
	accounts := make([]*adminv1.Account, len(rows))
	for i, row := range rows {
		accounts[i] = wire.AdminAccount(row.Account, row.Email, row.LastSignInAt, row.MfaEnrolled)
	}
	return adminv1.ListAccountsResponse_builder{Accounts: accounts, NextPageToken: &next}.Build(), nil
}

func (s *AccountServer) DeleteAccount(ctx context.Context, req *adminv1.DeleteAccountRequest) (*adminv1.DeleteAccountResponse, error) {
	ids, err := resource.Parse(resource.Account, req.GetName())
	if err != nil {
		return nil, apierr.InvalidArgument("name: %v", err)
	}
	caller, err := s.Deps.InstanceAdmin(ctx, true)
	if err != nil {
		return nil, err
	}
	if err := s.delete(ctx, caller, ids[0].UUID); err != nil {
		return nil, err
	}
	return &adminv1.DeleteAccountResponse{}, nil
}

func (s *AccountServer) DeleteOwnAccount(ctx context.Context) error {
	caller, err := s.Deps.Caller(ctx)
	if err != nil {
		return err
	}
	if caller.Kind != securitylog.ActorAccount || caller.Agent != "" {
		return apierr.PermissionDenied("an account deletes itself only from the dashboard")
	}
	return s.delete(ctx, caller, caller.Account.ID)
}

func requireNotSoleOwner(ctx context.Context, q *sqlc.Queries, account uuid.UUID) error {
	if err := q.LockOwnedProjects(ctx, account); err != nil {
		return fmt.Errorf("lock owned projects: %w", err)
	}
	projects, err := q.ListSoleOwnedProjects(ctx, account)
	if err != nil {
		return fmt.Errorf("list sole-owned projects: %w", err)
	}
	if len(projects) == 0 {
		return nil
	}
	names, labels := make([]string, len(projects)), make([]string, len(projects))
	for i, p := range projects {
		names[i] = resource.Format(resource.Project, p.ID)
		labels[i] = fmt.Sprintf("%q", p.DisplayName)
	}
	return apierr.NewWithMetadata(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_OWNER,
		map[string]string{"projects": strings.Join(names, ",")},
		"this account is the only owner of %s: make another member an owner, or delete the project, first", strings.Join(labels, ", "))
}

func (s *AccountServer) delete(ctx context.Context, caller Caller, id uuid.UUID) error {
	system, err := s.Deps.System(ctx)
	if err != nil {
		return err
	}
	return s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		row, err := q.GetAccount(ctx, id)
		if postgres.IsNotFound(err) {
			return apierr.NotFound("account %s does not exist", id)
		}
		if err != nil {
			return fmt.Errorf("load account: %w", err)
		}
		if row.Account.InstanceAdmin {
			admins, err := q.CountInstanceAdmins(ctx)
			if err != nil {
				return fmt.Errorf("count instance admins: %w", err)
			}
			if admins <= 1 {
				return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_OWNER,
					"an instance keeps at least one instance admin")
			}
		}
		if slices.Contains(s.Deps.Config.Admins, row.Email) {
			return apierr.PermissionDenied("EMAILAUTHN_ADMINS names %s: remove it there first", row.Email)
		}
		if err := requireNotSoleOwner(ctx, q, id); err != nil {
			return err
		}
		if err := s.Deps.RecordInstance(ctx, q, caller, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_ACCOUNT_DELETED,
			Email:  row.Email,
			Target: dashboard.AccountTarget(row.Account, row.Email),
		}); err != nil {
			return err
		}
		if _, err := q.DeleteEndUser(ctx, sqlc.DeleteEndUserParams{ProjectID: system.ID, ID: row.Account.EndUserID}); err != nil {
			return fmt.Errorf("delete account: %w", err)
		}
		return nil
	})
}
