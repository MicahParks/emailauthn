//go:build integration

package app_test

import (
	"net/http"
	"uuid"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/wire"
)

func rpcClient(httpClient *http.Client, baseURL string) *connect.Client {
	return connect.NewClient(connecthttp.NewTransport(httpClient, baseURL))
}

func (b *browser) accountID() uuid.UUID {
	b.h.t.Helper()
	account, err := b.accounts.GetAccount(b.h.ctx, &dashboardv1.GetAccountRequest{})
	if err != nil {
		b.h.t.Fatal(err)
	}
	ids, err := resource.Parse(resource.Account, account.GetAccount().GetName())
	if err != nil {
		b.h.t.Fatal(err)
	}
	return ids[0].UUID
}

func (h *harness) join(b *browser, project string, role adminv1.MemberRole) {
	h.t.Helper()
	if err := h.db.CreateProjectMember(h.ctx, sqlc.CreateProjectMemberParams{
		ProjectID: mustID(h.t, project),
		AccountID: b.accountID(),
		Role:      wire.EnumText(role),
	}); err != nil {
		h.t.Fatal(err)
	}
}
