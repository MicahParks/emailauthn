//go:build integration

package app_test

import (
	"testing"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
)

func TestAdminSigningKeys(t *testing.T) {
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	callers := h.adminCallersFor(w)
	keys := func(c *connect.Client) adminv1connect.SigningKeyServiceClient {
		return adminv1connect.NewSigningKeyServiceClient(c)
	}
	runGates(t, callers, map[string]gate{
		"list": {min: viewerRole, call: func(c *connect.Client, _ string) error {
			_, err := keys(c).ListSigningKeys(h.ctx, adminv1.ListSigningKeysRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
		"rotate": {min: adminRole, write: true, call: func(c *connect.Client, _ string) error {
			_, err := keys(c).RotateSigningKey(h.ctx, adminv1.RotateSigningKeyRequest_builder{Parent: proto.String(w.project)}.Build())
			return err
		}},
	})
	h.wantActors("signing_key.rotated", callers, adminRole)

	es256, err := keys(callers.bootstrap).RotateSigningKey(h.ctx, adminv1.RotateSigningKeyRequest_builder{
		Parent:    proto.String(w.project),
		Algorithm: adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_ES256.Enum(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if got := es256.GetSigningKey().GetAlgorithm(); got != adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_ES256 {
		t.Fatalf("algorithm = %v, want ES256", got)
	}

	rotated, err := keys(callers.bootstrap).RotateSigningKey(h.ctx, adminv1.RotateSigningKeyRequest_builder{
		Parent:    proto.String(w.project),
		Algorithm: adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_EDDSA.Enum(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	key := rotated.GetSigningKey()
	if key.GetAlgorithm() != adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_EDDSA || key.GetState() != adminv1.SigningKeyState_SIGNING_KEY_STATE_PENDING || key.GetPublicJwk() == "" {
		t.Fatalf("rotated %v, want a pending EdDSA key", key)
	}

	listed, err := w.owner.signingKeys.ListSigningKeys(h.ctx, adminv1.ListSigningKeysRequest_builder{Parent: proto.String(w.project)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, k := range listed.GetSigningKeys() {
		if k.GetName() == key.GetName() {
			found = k.GetAlgorithm() == adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_EDDSA && k.GetState() == adminv1.SigningKeyState_SIGNING_KEY_STATE_PENDING
		}
	}
	if !found {
		t.Fatalf("listed %v, want the pending EdDSA key", listed.GetSigningKeys())
	}
	again, err := w.owner.signingKeys.RotateSigningKey(h.ctx, adminv1.RotateSigningKeyRequest_builder{
		Parent:    proto.String(w.project),
		Algorithm: adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_RS256.Enum(),
	}.Build())
	if err != nil || again.GetSigningKey().GetAlgorithm() != adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_RS256 {
		t.Fatalf("rotating again gave %v (%v), want an RS256 key replacing the pending one", again, err)
	}
}
