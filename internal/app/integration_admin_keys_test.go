//go:build integration

package app_test

import (
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func (h *harness) adminTokens(c *connect.Client) adminv1connect.PersonalAccessTokenServiceClient {
	return adminv1connect.NewPersonalAccessTokenServiceClient(c)
}

func TestPersonalAccessTokens(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	b := h.signedIn("dev@example.com")
	h.join(b, w.project, developerRole)
	account := resource.Format(resource.Account, b.accountID())
	issue := func(token *adminv1.PersonalAccessToken) (*dashboardv1.CreatePersonalAccessTokenResponse, error) {
		return dashboardv1connect.NewPersonalAccessTokenServiceClient(b.rpc()).CreatePersonalAccessToken(h.ctx, dashboardv1.CreatePersonalAccessTokenRequest_builder{
			Parent:              proto.String(account),
			PersonalAccessToken: token,
		}.Build())
	}

	refusals := map[string]struct {
		parent string
		token  *adminv1.PersonalAccessToken
		code   connect.Code
		reason emailauthnv1.ErrorReason
	}{
		"no name":           {token: &adminv1.PersonalAccessToken{}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"an expiry past":    {token: adminv1.PersonalAccessToken_builder{DisplayName: proto.String("x"), ExpireTime: timestamppb.New(h.clock.Now().Add(-time.Minute))}.Build(), code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"an expiry too far": {token: adminv1.PersonalAccessToken_builder{DisplayName: proto.String("x"), ExpireTime: timestamppb.New(h.clock.Now().AddDate(1, 1, 0))}.Build(), code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT},
		"another's account": {parent: resource.Format(resource.Account, w.owner.accountID()), token: adminv1.PersonalAccessToken_builder{DisplayName: proto.String("x")}.Build(), code: connect.CodePermissionDenied, reason: emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED},
	}
	for name, tc := range refusals {
		t.Run(name, func(t *testing.T) {
			parent := account
			if tc.parent != "" {
				parent = tc.parent
			}
			_, err := dashboardv1connect.NewPersonalAccessTokenServiceClient(b.rpc()).CreatePersonalAccessToken(h.ctx, dashboardv1.CreatePersonalAccessTokenRequest_builder{
				Parent:              proto.String(parent),
				PersonalAccessToken: tc.token,
			}.Build())
			wantReason(t, err, tc.code, tc.reason)
		})
	}

	expires := h.clock.Now().Add(48 * time.Hour)
	created, err := issue(adminv1.PersonalAccessToken_builder{DisplayName: proto.String("deploy"), ExpireTime: timestamppb.New(expires)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	pat := created.GetPersonalAccessToken()
	if !strings.HasPrefix(pat.GetSecret(), "ea_pat_") || !strings.HasPrefix(pat.GetSecret(), pat.GetPrefix()) || pat.GetReadOnly() {
		t.Fatalf("created %v", pat)
	}
	if got := h.events("personal_token.created"); len(got) != 1 || got[0].actorLabel != "dev@example.com" || got[0].project != "" || got[0].source != "dashboard" {
		t.Fatalf("personal_token.created events = %v, want one by the account, instance-wide", got)
	}

	token := h.bearer(pat.GetSecret())
	listed, err := h.adminTokens(token).ListPersonalAccessTokens(h.ctx, adminv1.ListPersonalAccessTokensRequest_builder{Parent: proto.String(account)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.GetPersonalAccessTokens()) != 1 || listed.GetPersonalAccessTokens()[0].GetSecret() != "" || !listed.GetPersonalAccessTokens()[0].HasLastUseTime() {
		t.Fatalf("listed %v, want the one token, used, without its secret", listed.GetPersonalAccessTokens())
	}
	keys := adminv1connect.NewApiKeyServiceClient(token)
	if _, err := keys.ListApiKeys(h.ctx, adminv1.ListApiKeysRequest_builder{Parent: proto.String(w.project)}.Build()); err != nil {
		t.Fatal(err)
	}

	_, err = issue(adminv1.PersonalAccessToken_builder{DisplayName: proto.String("x")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	others, err := h.adminTokens(h.bearer(w.owner.token("admin", false))).ListPersonalAccessTokens(h.ctx, adminv1.ListPersonalAccessTokensRequest_builder{Parent: proto.String(account)}.Build())
	if err != nil || len(others.GetPersonalAccessTokens()) != 2 {
		t.Fatalf("an instance admin listed %v (%v), want both of the account's tokens", others.GetPersonalAccessTokens(), err)
	}
	_, err = h.adminTokens(token).ListPersonalAccessTokens(h.ctx, adminv1.ListPersonalAccessTokensRequest_builder{Parent: proto.String(resource.Format(resource.Account, w.owner.accountID()))}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	h.clock.Advance(49 * time.Hour)
	_, err = keys.ListApiKeys(h.ctx, adminv1.ListApiKeysRequest_builder{Parent: proto.String(w.project)}.Build())
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_TOKEN_INVALID)

	reauth := h.signedIn("late@example.com")
	h.clock.Advance(11 * time.Minute)
	_, err = dashboardv1connect.NewPersonalAccessTokenServiceClient(reauth.rpc()).CreatePersonalAccessToken(h.ctx, dashboardv1.CreatePersonalAccessTokenRequest_builder{
		Parent:              proto.String(resource.Format(resource.Account, reauth.accountID())),
		PersonalAccessToken: adminv1.PersonalAccessToken_builder{DisplayName: proto.String("late")}.Build(),
	}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED)

	b.signIn("dev@example.com")
	for range 19 {
		if _, err := issue(adminv1.PersonalAccessToken_builder{DisplayName: proto.String("bulk")}.Build()); err != nil {
			t.Fatal(err)
		}
	}
	_, err = issue(adminv1.PersonalAccessToken_builder{DisplayName: proto.String("one too many")}.Build())
	wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_LIMIT_REACHED)

	_, err = adminv1connect.NewApiKeyServiceClient(h.bearer("ea_pat_nonsense")).ListApiKeys(h.ctx, adminv1.ListApiKeysRequest_builder{Parent: proto.String(w.project)}.Build())
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_TOKEN_INVALID)
	_, err = adminv1connect.NewApiKeyServiceClient(h.bearer("ea_bt_nonsense")).ListApiKeys(h.ctx, adminv1.ListApiKeysRequest_builder{Parent: proto.String(w.project)}.Build())
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_TOKEN_INVALID)
}

func TestNoBootstrapToken(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	_, err := adminv1connect.NewApiKeyServiceClient(h.bearer(bootstrapToken)).ListApiKeys(h.ctx, adminv1.ListApiKeysRequest_builder{Parent: proto.String(w.project)}.Build())
	wantReason(t, err, connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_TOKEN_INVALID)
	instance, err := w.owner.instance.GetInstance(h.ctx, &dashboardv1.GetInstanceRequest{})
	if err != nil || instance.GetInstance().GetBootstrapTokenSet() {
		t.Fatalf("GetInstance = %v (%v), want no bootstrap warning", instance, err)
	}
	h.restart(bootstrapped)
	instance, err = w.owner.instance.GetInstance(h.ctx, &dashboardv1.GetInstanceRequest{})
	if err != nil || !instance.GetInstance().GetBootstrapTokenSet() {
		t.Fatalf("GetInstance = %v (%v), want the bootstrap warning for an instance admin", instance, err)
	}
}

func TestAdminApiKeys(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	keys := func(c *connect.Client) adminv1connect.ApiKeyServiceClient {
		return adminv1connect.NewApiKeyServiceClient(c)
	}
	seeded, err := keys(callers.bootstrap).CreateApiKey(h.ctx, adminv1.CreateApiKeyRequest_builder{
		Parent: proto.String(w.project),
		ApiKey: adminv1.ApiKey_builder{DisplayName: proto.String("seeded"), Kind: adminv1.ApiKeyKind_API_KEY_KIND_SECRET.Enum()}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if seeded.GetApiKey().GetCreator() != "bootstrap" || !strings.HasPrefix(seeded.GetApiKey().GetSecret(), "ea_sk_") {
		t.Fatalf("created %v", seeded.GetApiKey())
	}
	if used := h.log.lines("bootstrap token used"); len(used) == 0 || used[0]["procedure"] != "/emailauthn.admin.v1.ApiKeyService/CreateApiKey" {
		t.Fatalf("bootstrap uses logged: %v", used)
	}
	runGates(t, callers, map[string]gate{
		"list": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := keys(c).ListApiKeys(h.ctx, adminv1.ListApiKeysRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"get": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := keys(c).GetApiKey(h.ctx, adminv1.GetApiKeyRequest_builder{Name: proto.String(seeded.GetApiKey().GetName())}.Build())
			return err
		}},
		"create": {min: developerRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := keys(c).CreateApiKey(h.ctx, adminv1.CreateApiKeyRequest_builder{
				Parent: proto.String(w.project),
				ApiKey: adminv1.ApiKey_builder{DisplayName: proto.String(label), Kind: adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE.Enum()}.Build(),
			}.Build())
			return err
		}},
		"rename": {min: developerRole, write: true, call: func(c *connect.Client, label string) error {
			_, err := keys(c).UpdateApiKey(h.ctx, adminv1.UpdateApiKeyRequest_builder{
				ApiKey:     adminv1.ApiKey_builder{Name: proto.String(seeded.GetApiKey().GetName()), DisplayName: proto.String("renamed by " + label)}.Build(),
				UpdateMask: mask("display_name"),
			}.Build())
			return err
		}},
		"revoke": {min: developerRole, write: true, call: func(c *connect.Client, label string) error {
			created, err := keys(callers.bootstrap).CreateApiKey(h.ctx, adminv1.CreateApiKeyRequest_builder{
				Parent: proto.String(w.project),
				ApiKey: adminv1.ApiKey_builder{DisplayName: proto.String("to revoke"), Kind: adminv1.ApiKeyKind_API_KEY_KIND_SECRET.Enum()}.Build(),
			}.Build())
			if err != nil {
				t.Fatal(err)
			}
			_, err = keys(c).RevokeApiKey(h.ctx, adminv1.RevokeApiKeyRequest_builder{Name: proto.String(created.GetApiKey().GetName())}.Build())
			return err
		}},
	})
	h.wantActors("api_key.created", callers, developerRole)
	h.wantActors("api_key.revoked", callers, developerRole)
	h.wantActors("api_key.updated", callers, developerRole)

	t.Run("rename", func(t *testing.T) {
		rename := func(name, displayName string, paths ...string) (*adminv1.ApiKey, error) {
			r, err := keys(callers.bootstrap).UpdateApiKey(h.ctx, adminv1.UpdateApiKeyRequest_builder{
				ApiKey:     adminv1.ApiKey_builder{Name: proto.String(name), DisplayName: proto.String(displayName)}.Build(),
				UpdateMask: mask(paths...),
			}.Build())
			return r.GetApiKey(), err
		}
		renamed, err := rename(seeded.GetApiKey().GetName(), "  Production  ", "display_name")
		if err != nil || renamed.GetDisplayName() != "Production" || renamed.GetSecret() != "" || renamed.GetPrefix() != seeded.GetApiKey().GetPrefix() {
			t.Fatalf("renamed %v (%v)", renamed, err)
		}
		if detail := lastDetail(t, h, "api_key.updated"); detail["prefix"] != seeded.GetApiKey().GetPrefix() {
			t.Fatalf("the rename's event detail is %v", detail)
		}
		_, err = rename(seeded.GetApiKey().GetName(), "x")
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		_, err = rename(seeded.GetApiKey().GetName(), "x", "kind")
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		_, err = rename(seeded.GetApiKey().GetName(), " ", "display_name")
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		_, err = rename(w.project+"/apiKeys/00000000-0000-7000-8000-000000000000", "x", "display_name")
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	})

	again := func(id, displayName string) (*adminv1.CreateApiKeyResponse, error) {
		return keys(callers.bootstrap).CreateApiKey(h.ctx, adminv1.CreateApiKeyRequest_builder{
			Parent:    proto.String(w.project),
			RequestId: proto.String(id),
			ApiKey:    adminv1.ApiKey_builder{DisplayName: proto.String(displayName), Kind: adminv1.ApiKeyKind_API_KEY_KIND_SECRET.Enum()}.Build(),
		}.Build())
	}
	first, err := again("7c1f1d4e-0b52-4b1e-9d1a-0f3e2b1c9a77", "terraform")
	if err != nil {
		t.Fatal(err)
	}
	second, err := again("7c1f1d4e-0b52-4b1e-9d1a-0f3e2b1c9a77", "terraform")
	if err != nil || !proto.Equal(first, second) {
		t.Fatalf("a retry got %v (%v), want the first response %v", second, err, first)
	}
	_, err = again("7c1f1d4e-0b52-4b1e-9d1a-0f3e2b1c9a77", "other")
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	listed, err := keys(callers.bootstrap).ListApiKeys(h.ctx, adminv1.ListApiKeysRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	terraform := 0
	for _, k := range listed.GetApiKeys() {
		if k.GetDisplayName() == "terraform" {
			terraform++
		}
	}
	if terraform != 1 {
		t.Fatalf("%d keys named terraform, want 1", terraform)
	}
}
