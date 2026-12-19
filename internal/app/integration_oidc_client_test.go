//go:build integration

package app_test

import (
	"bytes"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
)

const (
	confidentialKind = adminv1.OidcClientKind_OIDC_CLIENT_KIND_CONFIDENTIAL
	publicKind       = adminv1.OidcClientKind_OIDC_CLIENT_KIND_PUBLIC
)

func (b *browser) oidcClientsAdmin() adminv1connect.OidcClientServiceClient {
	return adminv1connect.NewOidcClientServiceClient(rpcClient(b.client, b.h.api))
}

func createAdminClient(b *browser, project string, c *adminv1.OidcClient) (*adminv1.CreateOidcClientResponse, error) {
	return b.oidcClientsAdmin().CreateOidcClient(b.h.ctx, adminv1.CreateOidcClientRequest_builder{Parent: proto.String(project), OidcClient: c}.Build())
}

func updateAdminClient(b *browser, c *adminv1.OidcClient, paths ...string) (*adminv1.OidcClient, error) {
	resp, err := b.oidcClientsAdmin().UpdateOidcClient(b.h.ctx, adminv1.UpdateOidcClientRequest_builder{
		OidcClient: c,
		UpdateMask: &fieldmaskpb.FieldMask{Paths: paths},
	}.Build())
	return resp.GetOidcClient(), err
}

func getAdminClient(t *testing.T, b *browser, name string) *adminv1.OidcClient {
	t.Helper()
	resp, err := b.oidcClientsAdmin().GetOidcClient(b.h.ctx, adminv1.GetOidcClientRequest_builder{Name: proto.String(name)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	return resp.GetOidcClient()
}

func oidcClientEvent(t *testing.T, h *harness, since uuid.UUID, eventType, client string) sqlc.SecurityEvent {
	t.Helper()
	events := h.eventsSince(since)
	if len(events) != 1 {
		types := make([]string, len(events))
		for i, e := range events {
			types[i] = e.Type
		}
		t.Fatalf("%d events %v, want one %s", len(events), types, eventType)
	}
	e := events[0]
	id := mustID(t, client)
	if e.Type != eventType || e.Source != "dashboard" || e.ActorKind != "account" || e.TargetType != "oidc_client" ||
		e.TargetResource != client || e.TargetID == nil || *e.TargetID != id || e.OidcClientID != id.String() {
		t.Fatalf("the event is %+v, want %s on %s", e, eventType, client)
	}
	if bytes.Contains(e.Detail, []byte("ea_cs_")) {
		t.Fatalf("the event's detail %s carries a secret", e.Detail)
	}
	return e
}

func noEvent(t *testing.T, h *harness, since uuid.UUID) {
	t.Helper()
	if events := h.eventsSince(since); len(events) != 0 {
		t.Fatalf("a refused write recorded %d events: %s", len(events), events[0].Type)
	}
}

func TestOidcClientLifecycle(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	owner := w.owner
	admin := owner.oidcClientsAdmin()
	projectID := mustID(t, w.project)
	issuer := h.api + "/projects/" + projectID.String()

	since := h.newestEvent()
	created, err := createAdminClient(owner, w.project, adminv1.OidcClient_builder{
		DisplayName:  proto.String("  Web  "),
		Kind:         confidentialKind.Enum(),
		RedirectUris: []string{"https://app.example.com/callback", "https://app.example.com/callback", "http://localhost:3000/callback"},
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	web := created.GetOidcClient()
	first := created.GetSecret()
	if web.GetDisplayName() != "Web" || web.GetKind() != confidentialKind || web.GetClientId() != mustID(t, web.GetName()).String() ||
		!strings.HasPrefix(web.GetName(), w.project+"/oidcClients/") || web.GetLogoUri() != "" || web.GetIntrospectionAllowed() {
		t.Fatalf("created %v", web)
	}
	if !slices.Equal(web.GetRedirectUris(), []string{"https://app.example.com/callback", "http://localhost:3000/callback"}) {
		t.Fatalf("redirect URIs %v", web.GetRedirectUris())
	}
	plaintext := first.GetSecret()
	if !strings.HasPrefix(plaintext, "ea_cs_") || first.GetHint() != plaintext[len(plaintext)-4:] || !strings.HasPrefix(first.GetName(), web.GetName()+"/secrets/") {
		t.Fatalf("the first secret is %v", first)
	}
	if len(web.GetSecrets()) != 1 || web.GetSecrets()[0].HasSecret() || web.GetSecrets()[0].GetName() != first.GetName() || web.GetSecrets()[0].GetHint() != first.GetHint() {
		t.Fatalf("the client's secrets are %v", web.GetSecrets())
	}
	e := oidcClientEvent(t, h, since, "oidc_client.created", web.GetName())
	if bytes.Contains(e.Detail, []byte(plaintext)) || bytes.Contains(e.Detail, []byte(first.GetHint())) {
		t.Fatalf("the created event's detail %s names the secret", e.Detail)
	}

	since = h.newestEvent()
	createdPublic, err := createAdminClient(owner, w.project, adminv1.OidcClient_builder{
		DisplayName:  proto.String("Mobile"),
		Kind:         publicKind.Enum(),
		RedirectUris: []string{"com.example.app:/callback"},
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	mobile := createdPublic.GetOidcClient()
	if createdPublic.HasSecret() || len(mobile.GetSecrets()) != 0 || mobile.GetKind() != publicKind {
		t.Fatalf("the public client came with a secret: %v", createdPublic)
	}
	oidcClientEvent(t, h, since, "oidc_client.created", mobile.GetName())

	got := getAdminClient(t, owner, web.GetName())
	if got.GetSecrets()[0].HasSecret() || got.GetDisplayName() != "Web" || len(got.GetSecrets()) != 1 {
		t.Fatalf("got %v", got)
	}
	listed, err := admin.ListOidcClients(h.ctx, adminv1.ListOidcClientsRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if listed.GetDiscoveryUri() != issuer+"/.well-known/openid-configuration" || len(listed.GetOidcClients()) != 2 {
		t.Fatalf("listed %d clients, discovery %s", len(listed.GetOidcClients()), listed.GetDiscoveryUri())
	}
	for _, c := range listed.GetOidcClients() {
		for _, s := range c.GetSecrets() {
			if s.HasSecret() {
				t.Fatalf("the list shows %s's secret", c.GetName())
			}
		}
	}
	h.get(listed.GetDiscoveryUri())

	staff, err := owner.projectGroups().CreateProjectGroup(h.ctx, adminv1.CreateProjectGroupRequest_builder{
		Parent: proto.String(w.project),
		Group:  emailauthnv1.Group_builder{DisplayName: proto.String("Staff")}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	beta, err := owner.projectGroups().CreateProjectGroup(h.ctx, adminv1.CreateProjectGroupRequest_builder{
		Parent: proto.String(w.project),
		Group:  emailauthnv1.Group_builder{DisplayName: proto.String("Beta")}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	other := owner.createProject("Other")
	foreign, err := owner.projectGroups().CreateProjectGroup(h.ctx, adminv1.CreateProjectGroupRequest_builder{
		Parent: proto.String(other),
		Group:  emailauthnv1.Group_builder{DisplayName: proto.String("Staff")}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	staffName, betaName := staff.GetGroup().GetName(), beta.GetGroup().GetName()

	updates := map[string]struct {
		in    *adminv1.OidcClient
		check func(*adminv1.OidcClient) bool
	}{
		"display_name": {
			in:    adminv1.OidcClient_builder{DisplayName: proto.String(" Storefront web ")}.Build(),
			check: func(c *adminv1.OidcClient) bool { return c.GetDisplayName() == "Storefront web" },
		},
		"redirect_uris": {
			in: adminv1.OidcClient_builder{RedirectUris: []string{"https://shop.example.com/oidc"}}.Build(),
			check: func(c *adminv1.OidcClient) bool {
				return slices.Equal(c.GetRedirectUris(), []string{"https://shop.example.com/oidc"})
			},
		},
		"post_logout_redirect_uris": {
			in: adminv1.OidcClient_builder{PostLogoutRedirectUris: []string{"https://shop.example.com/"}}.Build(),
			check: func(c *adminv1.OidcClient) bool {
				return slices.Equal(c.GetPostLogoutRedirectUris(), []string{"https://shop.example.com/"})
			},
		},
		"allowed_groups": {
			in: adminv1.OidcClient_builder{AllowedGroups: []string{staffName, betaName, staffName}}.Build(),
			check: func(c *adminv1.OidcClient) bool {
				return slices.Equal(slices.Sorted(slices.Values(c.GetAllowedGroups())), slices.Sorted(slices.Values([]string{staffName, betaName})))
			},
		},
		"always_reauthenticate": {
			in:    adminv1.OidcClient_builder{AlwaysReauthenticate: proto.Bool(true)}.Build(),
			check: func(c *adminv1.OidcClient) bool { return c.GetAlwaysReauthenticate() },
		},
		"introspection_allowed": {
			in:    adminv1.OidcClient_builder{IntrospectionAllowed: proto.Bool(true)}.Build(),
			check: func(c *adminv1.OidcClient) bool { return c.GetIntrospectionAllowed() },
		},
	}
	for path, tc := range updates {
		t.Run("update "+path, func(t *testing.T) {
			tc.in.SetName(web.GetName())
			since := h.newestEvent()
			updated, err := updateAdminClient(owner, tc.in, path)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.check(updated) || !tc.check(getAdminClient(t, owner, web.GetName())) {
				t.Fatalf("after updating %s the client is %v", path, updated)
			}
			if updated.GetUpdateTime().AsTime().Before(updated.GetCreateTime().AsTime()) {
				t.Fatalf("update_time %v is before create_time %v", updated.GetUpdateTime(), updated.GetCreateTime())
			}
			e := oidcClientEvent(t, h, since, "oidc_client.updated", web.GetName())
			if !bytes.Contains(e.Detail, []byte(`"`+path+`"`)) {
				t.Fatalf("the update event's detail %s does not name %s", e.Detail, path)
			}
		})
	}

	replaced, err := updateAdminClient(owner, adminv1.OidcClient_builder{Name: proto.String(web.GetName()), AllowedGroups: []string{betaName}}.Build(), "allowed_groups")
	if err != nil || !slices.Equal(replaced.GetAllowedGroups(), []string{betaName}) {
		t.Fatalf("replacing the allowed groups gave %v (%v)", replaced.GetAllowedGroups(), err)
	}
	_, err = owner.projectGroups().DeleteProjectGroup(h.ctx, adminv1.DeleteProjectGroupRequest_builder{Name: proto.String(betaName)}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_GROUP_IN_USE)

	refusals := map[string]struct {
		in     *adminv1.OidcClient
		paths  []string
		code   connect.Code
		reason emailauthnv1.ErrorReason
	}{
		"a group of another project": {
			in:    adminv1.OidcClient_builder{Name: proto.String(web.GetName()), AllowedGroups: []string{staffName, foreign.GetGroup().GetName()}}.Build(),
			paths: []string{"allowed_groups"}, code: connect.CodeNotFound, reason: emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND,
		},
		"a group that does not exist": {
			in:    adminv1.OidcClient_builder{Name: proto.String(web.GetName()), AllowedGroups: []string{w.project + "/groups/" + uuid.NewV7().String()}}.Build(),
			paths: []string{"allowed_groups"}, code: connect.CodeNotFound, reason: emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND,
		},
		"introspection on a public client": {
			in:    adminv1.OidcClient_builder{Name: proto.String(mobile.GetName()), IntrospectionAllowed: proto.Bool(true)}.Build(),
			paths: []string{"introspection_allowed"}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT,
		},
		"an empty display name": {
			in:    adminv1.OidcClient_builder{Name: proto.String(web.GetName()), DisplayName: proto.String("  ")}.Build(),
			paths: []string{"display_name"}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT,
		},
		"a custom scheme on a confidential client": {
			in:    adminv1.OidcClient_builder{Name: proto.String(web.GetName()), RedirectUris: []string{"com.example.app:/callback"}}.Build(),
			paths: []string{"redirect_uris"}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT,
		},
		"the kind": {
			in:    adminv1.OidcClient_builder{Name: proto.String(web.GetName()), Kind: publicKind.Enum()}.Build(),
			paths: []string{"kind"}, code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT,
		},
		"no mask": {
			in:   adminv1.OidcClient_builder{Name: proto.String(web.GetName()), DisplayName: proto.String("Nothing")}.Build(),
			code: connect.CodeInvalidArgument, reason: emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT,
		},
	}
	for name, tc := range refusals {
		t.Run("update refuses "+name, func(t *testing.T) {
			since := h.newestEvent()
			_, err := updateAdminClient(owner, tc.in, tc.paths...)
			wantReason(t, err, tc.code, tc.reason)
			noEvent(t, h, since)
		})
	}
	if groups := getAdminClient(t, owner, web.GetName()).GetAllowedGroups(); !slices.Equal(groups, []string{betaName}) {
		t.Fatalf("a refused update changed the allowed groups to %v", groups)
	}

	since = h.newestEvent()
	_, err = admin.CreateOidcClientSecret(h.ctx, adminv1.CreateOidcClientSecretRequest_builder{Parent: proto.String(mobile.GetName())}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	noEvent(t, h, since)

	since = h.newestEvent()
	second, err := admin.CreateOidcClientSecret(h.ctx, adminv1.CreateOidcClientSecretRequest_builder{Parent: proto.String(web.GetName())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(second.GetSecret().GetSecret(), "ea_cs_") || second.GetSecret().GetSecret() == plaintext {
		t.Fatalf("the second secret is %v", second.GetSecret())
	}
	oidcClientEvent(t, h, since, "oidc_client.secret_created", web.GetName())
	if secrets := getAdminClient(t, owner, web.GetName()).GetSecrets(); len(secrets) != 2 || secrets[0].HasSecret() || secrets[1].HasSecret() {
		t.Fatalf("after a second secret the client holds %v", secrets)
	}

	since = h.newestEvent()
	_, err = admin.CreateOidcClientSecret(h.ctx, adminv1.CreateOidcClientSecretRequest_builder{Parent: proto.String(web.GetName())}.Build())
	wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_LIMIT_REACHED)
	if meta := metadataOf(t, err); meta["limit"] != "oidc_client_secrets" || meta["max"] != "2" {
		t.Fatalf("LIMIT_REACHED metadata %v", meta)
	}
	noEvent(t, h, since)

	deleteSecret := func(name string) error {
		_, err := admin.DeleteOidcClientSecret(h.ctx, adminv1.DeleteOidcClientSecretRequest_builder{Name: proto.String(name)}.Build())
		return err
	}
	wantReason(t, deleteSecret(web.GetName()+"/secrets/"+uuid.NewV7().String()), connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	since = h.newestEvent()
	if err := deleteSecret(first.GetName()); err != nil {
		t.Fatal(err)
	}
	oidcClientEvent(t, h, since, "oidc_client.secret_deleted", web.GetName())
	if secrets := getAdminClient(t, owner, web.GetName()).GetSecrets(); len(secrets) != 1 || secrets[0].GetName() != second.GetSecret().GetName() {
		t.Fatalf("after deleting the first secret the client holds %v", secrets)
	}
	since = h.newestEvent()
	wantReason(t, deleteSecret(second.GetSecret().GetName()), connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_LAST_SIGN_IN_METHOD)
	noEvent(t, h, since)

	upload := func(content []byte, contentType string) (*adminv1.OidcClient, error) {
		resp, err := admin.UploadOidcClientLogo(h.ctx, adminv1.UploadOidcClientLogoRequest_builder{
			Name:        proto.String(web.GetName()),
			Content:     content,
			ContentType: proto.String(contentType),
		}.Build())
		return resp.GetOidcClient(), err
	}
	logoRefusals := map[string]struct {
		content     []byte
		contentType string
	}{
		"bytes that are no image":     {content: []byte("<svg xmlns='http://www.w3.org/2000/svg'/>")},
		"no bytes":                    {},
		"a side over 4000 pixels":     {content: logoPNG(t, 4001, 1)},
		"a content type that differs": {content: logoPNG(t, 40, 40), contentType: "image/jpeg"},
	}
	for name, tc := range logoRefusals {
		t.Run("logo refuses "+name, func(t *testing.T) {
			since := h.newestEvent()
			_, err := upload(tc.content, tc.contentType)
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
			noEvent(t, h, since)
		})
	}

	logo := logoPNG(t, 200, 80)
	since = h.newestEvent()
	withLogo, err := upload(logo, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(withLogo.GetLogoUri(), issuer+"/clients/"+web.GetClientId()+"/logo?v=") {
		t.Fatalf("logo_uri %q", withLogo.GetLogoUri())
	}
	if got := getAdminClient(t, owner, web.GetName()).GetLogoUri(); got != withLogo.GetLogoUri() {
		t.Fatalf("GetOidcClient's logo_uri %q, the upload's %q", got, withLogo.GetLogoUri())
	}
	e = oidcClientEvent(t, h, since, "oidc_client.updated", web.GetName())
	if !bytes.Contains(e.Detail, []byte(`"uploaded"`)) {
		t.Fatalf("the logo event's detail is %s", e.Detail)
	}
	resp, err := http.Get(withLogo.GetLogoUri())
	if err != nil {
		t.Fatal(err)
	}
	served, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" || !bytes.Equal(served, logo) {
		t.Fatalf("GET %s: %d %s, %d bytes (%v)", withLogo.GetLogoUri(), resp.StatusCode, resp.Header.Get("Content-Type"), len(served), err)
	}

	deleteLogo := func() (*adminv1.OidcClient, error) {
		resp, err := admin.DeleteOidcClientLogo(h.ctx, adminv1.DeleteOidcClientLogoRequest_builder{Name: proto.String(web.GetName())}.Build())
		return resp.GetOidcClient(), err
	}
	since = h.newestEvent()
	withoutLogo, err := deleteLogo()
	if err != nil {
		t.Fatal(err)
	}
	if withoutLogo.GetLogoUri() != "" || getAdminClient(t, owner, web.GetName()).GetLogoUri() != "" {
		t.Fatalf("after deleting the logo, logo_uri is %q", withoutLogo.GetLogoUri())
	}
	e = oidcClientEvent(t, h, since, "oidc_client.updated", web.GetName())
	if !bytes.Contains(e.Detail, []byte(`"removed"`)) {
		t.Fatalf("the logo event's detail is %s", e.Detail)
	}
	_, err = deleteLogo()
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)

	since = h.newestEvent()
	if _, err := admin.DeleteOidcClient(h.ctx, adminv1.DeleteOidcClientRequest_builder{Name: proto.String(web.GetName())}.Build()); err != nil {
		t.Fatal(err)
	}
	oidcClientEvent(t, h, since, "oidc_client.deleted", web.GetName())
	_, err = admin.GetOidcClient(h.ctx, adminv1.GetOidcClientRequest_builder{Name: proto.String(web.GetName())}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = admin.DeleteOidcClient(h.ctx, adminv1.DeleteOidcClientRequest_builder{Name: proto.String(web.GetName())}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	if _, err := owner.projectGroups().DeleteProjectGroup(h.ctx, adminv1.DeleteProjectGroupRequest_builder{Name: proto.String(betaName)}.Build()); err != nil {
		t.Fatalf("a group no client admits any more could not be deleted: %v", err)
	}
}

func TestOidcClientCreateRefusals(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()

	tests := map[string]*adminv1.OidcClient{
		"no display name":                    adminv1.OidcClient_builder{DisplayName: proto.String(" "), Kind: confidentialKind.Enum()}.Build(),
		"a display name over 100 characters": adminv1.OidcClient_builder{DisplayName: proto.String(strings.Repeat("x", 101)), Kind: confidentialKind.Enum()}.Build(),
		"no kind":                            adminv1.OidcClient_builder{DisplayName: proto.String("Web")}.Build(),
		"http off loopback":                  adminv1.OidcClient_builder{DisplayName: proto.String("Web"), Kind: confidentialKind.Enum(), RedirectUris: []string{"http://app.example.com/cb"}}.Build(),
		"a fragment":                         adminv1.OidcClient_builder{DisplayName: proto.String("Web"), Kind: confidentialKind.Enum(), RedirectUris: []string{"https://app.example.com/cb#x"}}.Build(),
		"a custom scheme on a confidential client": adminv1.OidcClient_builder{
			DisplayName: proto.String("Web"), Kind: confidentialKind.Enum(), RedirectUris: []string{"com.example.app:/callback"},
		}.Build(),
		"a bad post-logout URI": adminv1.OidcClient_builder{
			DisplayName: proto.String("Web"), Kind: confidentialKind.Enum(), PostLogoutRedirectUris: []string{"ftp://app.example.com/"},
		}.Build(),
		"introspection on a public client": adminv1.OidcClient_builder{
			DisplayName: proto.String("SPA"), Kind: publicKind.Enum(), IntrospectionAllowed: proto.Bool(true),
		}.Build(),
		"a malformed group": adminv1.OidcClient_builder{
			DisplayName: proto.String("Web"), Kind: confidentialKind.Enum(), AllowedGroups: []string{"groups/staff"},
		}.Build(),
	}
	for name, in := range tests {
		t.Run(name, func(t *testing.T) {
			since := h.newestEvent()
			_, err := createAdminClient(w.owner, w.project, in)
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
			noEvent(t, h, since)
		})
	}
	listed, err := w.owner.oidcClientsAdmin().ListOidcClients(h.ctx, adminv1.ListOidcClientsRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil || len(listed.GetOidcClients()) != 0 {
		t.Fatalf("refused creates left %d clients (%v)", len(listed.GetOidcClients()), err)
	}

	withGroup, err := createAdminClient(w.owner, w.project, adminv1.OidcClient_builder{
		DisplayName: proto.String("Web"), Kind: confidentialKind.Enum(), AllowedGroups: []string{w.project + "/groups/" + uuid.NewV7().String()},
	}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	if withGroup != nil {
		t.Fatalf("created %v", withGroup)
	}
}

func TestOidcClientRoles(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	created, err := createAdminClient(w.owner, w.project, adminv1.OidcClient_builder{
		DisplayName: proto.String("Web"), Kind: confidentialKind.Enum(), RedirectUris: []string{"https://app.example.com/callback"},
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	name := created.GetOidcClient().GetName()
	viewer := h.signedIn("viewer@example.com")
	h.join(viewer, w.project, viewerRole)
	developer := h.signedIn("developer@example.com")
	h.join(developer, w.project, developerRole)
	outsider := h.signedIn("outsider@example.com")

	reads := func(b *browser) []error {
		_, getErr := b.oidcClientsAdmin().GetOidcClient(h.ctx, adminv1.GetOidcClientRequest_builder{Name: proto.String(name)}.Build())
		_, listErr := b.oidcClientsAdmin().ListOidcClients(h.ctx, adminv1.ListOidcClientsRequest_builder{Parent: proto.String(w.project)}.Build())
		return []error{getErr, listErr}
	}
	writes := func(b *browser) []error {
		c := b.oidcClientsAdmin()
		_, createErr := createAdminClient(b, w.project, adminv1.OidcClient_builder{DisplayName: proto.String("By role"), Kind: publicKind.Enum()}.Build())
		_, updateErr := updateAdminClient(b, adminv1.OidcClient_builder{Name: proto.String(name), DisplayName: proto.String("Renamed")}.Build(), "display_name")
		_, secretErr := c.CreateOidcClientSecret(h.ctx, adminv1.CreateOidcClientSecretRequest_builder{Parent: proto.String(name)}.Build())
		_, logoErr := c.UploadOidcClientLogo(h.ctx, adminv1.UploadOidcClientLogoRequest_builder{Name: proto.String(name), Content: logoPNG(t, 20, 20)}.Build())
		_, deleteLogoErr := c.DeleteOidcClientLogo(h.ctx, adminv1.DeleteOidcClientLogoRequest_builder{Name: proto.String(name)}.Build())
		_, deleteErr := c.DeleteOidcClient(h.ctx, adminv1.DeleteOidcClientRequest_builder{Name: proto.String(name)}.Build())
		return []error{createErr, updateErr, secretErr, logoErr, deleteLogoErr, deleteErr}
	}

	for _, err := range reads(viewer) {
		if err != nil {
			t.Fatalf("a viewer could not read: %v", err)
		}
	}
	since := h.newestEvent()
	for _, err := range writes(viewer) {
		wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)
	}
	noEvent(t, h, since)
	for _, err := range append(reads(outsider), writes(outsider)...) {
		wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	}
	noEvent(t, h, since)
	for i, err := range writes(developer) {
		if err != nil {
			t.Fatalf("a developer's write %d failed: %v", i, err)
		}
	}
	if events := h.eventsSince(since); len(events) != 6 {
		t.Fatalf("six writes recorded %d events", len(events))
	}
}

func TestDeleteProjectWithAllowedGroups(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	owner := w.owner
	project := owner.createProject("Gated")
	group, err := owner.projectGroups().CreateProjectGroup(h.ctx, adminv1.CreateProjectGroupRequest_builder{
		Parent: proto.String(project),
		Group:  emailauthnv1.Group_builder{DisplayName: proto.String("Staff")}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	created, err := createAdminClient(owner, project, adminv1.OidcClient_builder{
		DisplayName:   proto.String("Wiki"),
		Kind:          confidentialKind.Enum(),
		RedirectUris:  []string{"https://wiki.example.com/callback"},
		AllowedGroups: []string{group.GetGroup().GetName()},
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	_, err = owner.projectGroups().DeleteProjectGroup(h.ctx, adminv1.DeleteProjectGroupRequest_builder{Name: proto.String(group.GetGroup().GetName())}.Build())
	wantReason(t, err, connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_GROUP_IN_USE)
	if _, err := adminProjects(owner.rpc()).DeleteProject(h.ctx, adminv1.DeleteProjectRequest_builder{Name: proto.String(project)}.Build()); err != nil {
		t.Fatalf("deleting a project whose client lists a group: %v", err)
	}
	_, err = owner.oidcClientsAdmin().GetOidcClient(h.ctx, adminv1.GetOidcClientRequest_builder{Name: proto.String(created.GetOidcClient().GetName())}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
}
