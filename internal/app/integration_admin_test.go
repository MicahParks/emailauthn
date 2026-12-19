//go:build integration

package app_test

import (
	"encoding/hex"
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apikey"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/secret"
)

var bootstrapToken, bootstrapSum = apikey.GenerateBootstrapToken()

func bootstrapped(cfg *config.Config) {
	sum, err := hex.DecodeString(bootstrapSum)
	if err != nil {
		panic(err)
	}
	cfg.BootstrapToken = sum
}

type bearerTransport struct {
	token string
}

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func (h *harness) bearer(token string) *connect.Client {
	return rpcClient(&http.Client{Transport: bearerTransport{token: token}}, h.api)
}

func (b *browser) rpc() *connect.Client {
	return rpcClient(b.client, b.h.api)
}

func (b *browser) issueToken(name string, readOnly bool, expires *time.Time) *adminv1.PersonalAccessToken {
	b.h.t.Helper()
	t := adminv1.PersonalAccessToken_builder{DisplayName: proto.String(name), ReadOnly: proto.Bool(readOnly)}
	if expires != nil {
		t.ExpireTime = timestamppb.New(*expires)
	}
	created, err := dashboardv1connect.NewPersonalAccessTokenServiceClient(b.rpc()).CreatePersonalAccessToken(b.h.ctx, dashboardv1.CreatePersonalAccessTokenRequest_builder{
		Parent:              proto.String(resource.Format(resource.Account, b.accountID())),
		PersonalAccessToken: t.Build(),
	}.Build())
	if err != nil {
		b.h.t.Fatal(err)
	}
	return created.GetPersonalAccessToken()
}

func (b *browser) token(name string, readOnly bool) string {
	b.h.t.Helper()
	return b.issueToken(name, readOnly, nil).GetSecret()
}

func (h *harness) expiredToken(b *browser) string {
	h.t.Helper()
	token, prefix := apikey.GeneratePersonalAccessToken()
	past := h.clock.Now().Add(-time.Hour)
	if _, err := h.db.CreatePersonalAccessToken(h.ctx, sqlc.CreatePersonalAccessTokenParams{
		AccountID:   b.accountID(),
		DisplayName: "expired",
		Prefix:      prefix,
		SecretHash:  secret.Hash(token),
		CreatedAt:   past.Add(-time.Hour),
		ExpiresAt:   &past,
	}); err != nil {
		h.t.Fatal(err)
	}
	return token
}

type adminCaller struct {
	label         string
	client        *connect.Client
	role          adminv1.MemberRole
	instanceAdmin bool
	readOnly      bool
	invalid       bool
	actorKind     string
	actorLabel    string
	source        string
}

type adminCallers struct {
	all       []adminCaller
	owner     *browser
	bootstrap *connect.Client
}

func (c adminCallers) named(label string) adminCaller {
	for _, caller := range c.all {
		if caller.label == label {
			return caller
		}
	}
	panic("no caller " + label)
}

// adminCallersFor seats one account per role in the workspace's project and issues the owner
// member's tokens. The harness must be bootstrapped.
func (h *harness) adminCallersFor(w workspace) adminCallers {
	h.t.Helper()
	seat := func(label string, role adminv1.MemberRole) *browser {
		b := h.signedIn(strings.ReplaceAll(label, "-", "") + "@example.com")
		if role != noRole {
			h.join(b, w.project, role)
		}
		return b
	}
	cookie := func(label string, role adminv1.MemberRole) adminCaller {
		b := seat(label, role)
		return adminCaller{label: label, client: b.rpc(), role: role, actorKind: "account", actorLabel: strings.ReplaceAll(label, "-", "") + "@example.com", source: "dashboard"}
	}
	owner := seat("owner-member", ownerRole)
	revoked := owner.issueToken("revoked", false, nil)
	if _, err := h.adminTokens(owner.rpc()).DeletePersonalAccessToken(h.ctx, adminv1.DeletePersonalAccessTokenRequest_builder{Name: proto.String(revoked.GetName())}.Build()); err != nil {
		h.t.Fatal(err)
	}
	full := owner.issueToken("ci", false, nil)
	bootstrap := h.bearer(bootstrapToken)
	return adminCallers{
		owner:     owner,
		bootstrap: bootstrap,
		all: []adminCaller{
			cookie("non-member", noRole),
			{label: "revoked token", client: h.bearer(revoked.GetSecret()), invalid: true},
			{label: "expired token", client: h.bearer(h.expiredToken(owner)), invalid: true},
			cookie("viewer", viewerRole),
			cookie("developer", developerRole),
			{label: "read-only token", client: h.bearer(owner.token("read-only", true)), role: ownerRole, readOnly: true},
			cookie("admin", adminRole),
			{label: "owner", client: owner.rpc(), role: ownerRole, actorKind: "account", actorLabel: "ownermember@example.com", source: "dashboard"},
			{label: "owner token", client: h.bearer(full.GetSecret()), role: ownerRole, actorKind: "personal_token", actorLabel: "ownermember@example.com via ci (" + full.GetPrefix() + "…)", source: "admin_api"},
			{label: "instance admin", client: w.owner.rpc(), role: ownerRole, instanceAdmin: true, actorKind: "account", actorLabel: "owner@example.com", source: "dashboard"},
			{label: "bootstrap", client: bootstrap, role: ownerRole, instanceAdmin: true, actorKind: "bootstrap_token", actorLabel: "bootstrap", source: "admin_api"},
		},
	}
}

// instanceRole marks a gate only instance admins and the bootstrap token pass.
const instanceRole = adminv1.MemberRole(-1)

type gate struct {
	min   adminv1.MemberRole
	write bool
	call  func(c *connect.Client, label string) error
}

func wantGate(t *testing.T, err error, c adminCaller, g gate) {
	t.Helper()
	switch {
	case c.invalid:
		wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_TOKEN_INVALID)
	case g.min == instanceRole && !c.instanceAdmin:
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
	case g.min != instanceRole && c.role == noRole:
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	case g.min != instanceRole && roleRank[c.role] < roleRank[g.min]:
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
	case g.write && c.readOnly:
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_TOKEN_READ_ONLY)
	case err != nil:
		t.Fatalf("%s was refused: %v", c.label, err)
	}
}

// runGates calls every gate as every caller, in the callers' order, and checks each outcome. A
// gate's call gets the caller's label to keep what it creates apart.
func runGates(t *testing.T, callers adminCallers, gates map[string]gate) {
	t.Helper()
	for _, c := range callers.all {
		for name, g := range gates {
			t.Run(c.label+"/"+name, func(t *testing.T) {
				wantGate(t, g.call(c.client, strings.ReplaceAll(c.label, " ", "-")), c, g)
			})
		}
	}
}

type recorded struct {
	actorKind, actorLabel, source, project string
}

// events returns each event of the type, oldest first.
func (h *harness) events(eventType string) []recorded {
	h.t.Helper()
	h.settle()
	rows, err := postgres.Strings(h.ctx, h.db, `SELECT actor_kind || '|' || actor_label || '|' || source || '|' || COALESCE(project_id::TEXT, '')
		FROM security_event WHERE type = $1 ORDER BY id`, eventType)
	if err != nil {
		h.t.Fatal(err)
	}
	out := make([]recorded, len(rows))
	for i, row := range rows {
		parts := strings.SplitN(row, "|", 4)
		out[i] = recorded{actorKind: parts[0], actorLabel: parts[1], source: parts[2], project: parts[3]}
	}
	return out
}

// wantActors checks that the event type was recorded once by each caller that may write at min,
// with the caller as its actor.
func (h *harness) wantActors(eventType string, callers adminCallers, min adminv1.MemberRole) {
	h.t.Helper()
	got := map[string]recorded{}
	for _, e := range h.events(eventType) {
		got[e.actorKind+" "+e.actorLabel] = e
	}
	for _, c := range callers.all {
		allowed := !c.invalid && !c.readOnly && ((min == instanceRole && c.instanceAdmin) || (min != instanceRole && c.role != noRole && roleRank[c.role] >= roleRank[min]))
		e, ok := got[c.actorKind+" "+c.actorLabel]
		switch {
		case allowed && !ok:
			h.t.Errorf("no %s event by %s (%s %s); got %v", eventType, c.label, c.actorKind, c.actorLabel, got)
		case allowed && e.source != c.source:
			h.t.Errorf("the %s event by %s has source %s, want %s", eventType, c.label, e.source, c.source)
		}
	}
}
