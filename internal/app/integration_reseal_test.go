//go:build integration

package app_test

import (
	"encoding/base64"
	"log/slog"
	"strings"
	"testing"
	"uuid"

	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/reseal"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/secret"
)

func keyring(t *testing.T, ids ...string) *secret.Keyring {
	t.Helper()
	keys := make([]secret.Key, len(ids))
	for i, id := range ids {
		raw := []byte(strings.Repeat(id, 32)[:32])
		if id == "test" {
			raw, _ = base64.StdEncoding.DecodeString("dGVzdC1vbmx5LWtleS10ZXN0LW9ubHkta2V5LTMyYiE=")
		}
		keys[i] = secret.Key{ID: id, Bytes: raw}
	}
	ring, err := secret.NewKeyring(keys)
	if err != nil {
		t.Fatal(err)
	}
	return ring
}

func TestLocalModeKeyStaysInLocalMode(t *testing.T) {
	h := newHarness(t, localMode)
	w := h.workspace()
	sealed, err := reseal.Check(h.ctx, h.db, keyring(t, "test", config.LocalKeyID))
	if err != nil || sealed[config.LocalKeyID] == 0 || sealed["test"] != 0 {
		t.Fatalf("local mode sealed %v (%v), want only its own key", sealed, err)
	}

	err = h.boot(nil)
	if err == nil || !strings.Contains(err.Error(), `by key "local"`) || !strings.Contains(err.Error(), "emailauthn forget-key local") {
		t.Fatalf("a start outside local mode on what local mode sealed: %v", err)
	}
	if err := reseal.Forget(h.ctx, slog.New(slog.DiscardHandler), h.db, keyring(t, "test"), config.LocalKeyID); err != nil {
		t.Fatal(err)
	}
	h.restart(nil)
	owner := h.browser()
	owner.signIn("owner@example.com")
	if _, err := owner.projects.GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(w.project)}.Build()); err != nil {
		t.Fatalf("the project did not survive leaving local mode: %v", err)
	}
}

func TestResealUnderTheCurrentKey(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	name := w.project + "/emailProvider"
	if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(name, "pm-server-token")}.Build()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.console.webhooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
		Parent:          proto.String(w.project),
		WebhookEndpoint: adminv1.WebhookEndpoint_builder{Uri: proto.String("https://hooks.example.com/reseal")}.Build(),
	}.Build()); err != nil {
		t.Fatal(err)
	}

	rotated := keyring(t, "next", "test")
	before, err := reseal.Check(h.ctx, h.db, rotated)
	if err != nil || before["test"] < 3 || before["next"] != 0 {
		t.Fatalf("before the re-seal: %v (%v)", before, err)
	}
	if _, err := reseal.Check(h.ctx, h.db, keyring(t, "next")); err == nil || !strings.Contains(err.Error(), `by key "test"`) {
		t.Fatalf("dropping the key that sealed the values was accepted: %v", err)
	}
	if err := reseal.Run(h.ctx, slog.New(slog.DiscardHandler), h.db, rotated, before); err != nil {
		t.Fatal(err)
	}

	only := keyring(t, "next")
	after, err := reseal.Check(h.ctx, h.db, only)
	if err != nil || after["test"] != 0 || after["next"] != before["test"] {
		t.Fatalf("after the re-seal: %v (%v), before %v", after, err, before)
	}
	providers, err := h.db.ListEmailProvidersSealedWithout(h.ctx, sqlc.ListEmailProvidersSealedWithoutParams{KeyID: "none", RowLimit: 10})
	if err != nil || len(providers) == 0 {
		t.Fatalf("%d providers (%v)", len(providers), err)
	}
	for _, p := range providers {
		if plaintext, err := only.Open(identity.ProviderPurpose, p.Sealed); err != nil || !strings.Contains(string(plaintext), "pm-server-token") {
			t.Fatalf("a re-sealed provider does not open under the new key alone (%v)", err)
		}
	}
	if err := reseal.Run(h.ctx, slog.New(slog.DiscardHandler), h.db, only, after); err != nil {
		t.Fatal(err)
	}
}

func TestForgetALostKey(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	name := w.project + "/emailProvider"
	if _, err := w.console.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(name, "pm-server-token")}.Build()); err != nil {
		t.Fatal(err)
	}
	endpoint, err := w.console.webhooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
		Parent:          proto.String(w.project),
		WebhookEndpoint: adminv1.WebhookEndpoint_builder{Uri: proto.String("https://hooks.example.com/forget")}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	h.flowSignIn(backend, "lost@example.com")

	lost := keyring(t, "next")
	quiet := slog.New(slog.DiscardHandler)
	if err := reseal.Forget(h.ctx, quiet, h.db, keyring(t, "test"), "test"); err == nil || !strings.Contains(err.Error(), "nothing it sealed is lost") {
		t.Fatalf("forgetting a key the instance holds: %v", err)
	}
	if _, err := reseal.Check(h.ctx, h.db, lost); err == nil {
		t.Fatal("the instance would start with values it cannot open")
	}
	if err := reseal.Forget(h.ctx, quiet, h.db, lost, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.owner.projects.GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(w.project)}.Build()); err == nil {
		t.Fatal("a dashboard session sealed by the lost key still works")
	}
	after, err := reseal.Check(h.ctx, h.db, lost)
	if err != nil || after["test"] != 0 || after["next"] == 0 {
		t.Fatalf("after forgetting: %v (%v)", after, err)
	}
	if _, err := h.db.GetEmailProvider(h.ctx, mustID(t, w.project)); err == nil {
		t.Fatal("a provider sealed by the lost key survived")
	}
	endpoints, err := h.db.ListWebhookSecretsSealedWith(h.ctx, "next")
	if err != nil || len(endpoints) != 1 || endpoints[0].ID != mustID(t, endpoint.GetWebhookEndpoint().GetName()) {
		t.Fatalf("webhook secrets under the new key: %v (%v)", endpoints, err)
	}
	keys, err := h.db.ListSigningKeys(h.ctx, mustID(t, w.project))
	if err != nil || len(keys) != 1 || keys[0].State != "active" {
		t.Fatalf("the project's signing keys: %v (%v)", keys, err)
	}
	if _, err := lost.Open(identity.SigningKeyPurpose, keys[0].PrivateKeyEncrypted); err != nil {
		t.Fatalf("the replacement signing key does not open: %v", err)
	}
}

func mustID(t *testing.T, name string) uuid.UUID {
	t.Helper()
	id, err := resource.ParseID(name[strings.LastIndex(name, "/")+1:])
	if err != nil {
		t.Fatal(err)
	}
	return id
}
