//go:build integration

package app_test

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
)

func tokenKeyID(t *testing.T, token string) string {
	t.Helper()
	header, _, _ := strings.Cut(token, ".")
	raw, err := base64.RawURLEncoding.DecodeString(header)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	return parsed.Kid
}

func TestSigningKeyRotation(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	verified := h.flowSignIn(backend, "a@example.com")
	original := tokenKeyID(t, verified.GetAccessToken())
	signedByOriginal := verified.GetAccessToken()
	refreshToken := verified.GetRefreshToken()
	refresh := func() string {
		t.Helper()
		refreshed, err := backend.sessions.RefreshSession(h.ctx, emailauthnv1.RefreshSessionRequest_builder{RefreshToken: proto.String(refreshToken)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		refreshToken = refreshed.GetRefreshToken()
		return tokenKeyID(t, refreshed.GetAccessToken())
	}
	states := func() map[string]*adminv1.SigningKey {
		t.Helper()
		listed, err := w.owner.signingKeys.ListSigningKeys(h.ctx, adminv1.ListSigningKeysRequest_builder{Parent: proto.String(w.project)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]*adminv1.SigningKey{}
		for _, key := range listed.GetSigningKeys() {
			out[key.GetKeyId()] = key
		}
		return out
	}
	rotate := func(algorithm adminv1.SigningKeyAlgorithm) *adminv1.SigningKey {
		t.Helper()
		rotated, err := w.owner.signingKeys.RotateSigningKey(h.ctx, adminv1.RotateSigningKeyRequest_builder{
			Parent: proto.String(w.project), Algorithm: algorithm.Enum(),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return rotated.GetSigningKey()
	}
	published := func() []string {
		t.Helper()
		project, err := w.owner.projects.GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(w.project)}.Build())
		if err != nil {
			t.Fatal(err)
		}
		var set struct {
			Keys []struct {
				Kid string `json:"kid"`
			} `json:"keys"`
		}
		if err := json.Unmarshal(h.get(project.GetProject().GetJwksUri()), &set); err != nil {
			t.Fatal(err)
		}
		var kids []string
		for _, key := range set.Keys {
			kids = append(kids, key.Kid)
		}
		return kids
	}

	start := h.clock.Now()
	waiting := rotate(adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_EDDSA)
	if waiting.GetState() != adminv1.SigningKeyState_SIGNING_KEY_STATE_PENDING || !waiting.GetActivateTime().AsTime().Equal(start.Add(5*time.Minute).Truncate(time.Microsecond)) {
		t.Fatalf("a rotation made %v", waiting)
	}
	if kids := published(); len(kids) != 2 || kids[0] != waiting.GetKeyId() || kids[1] != original {
		t.Fatalf("the key set after a rotation is %v", kids)
	}
	if kid := refresh(); kid != original {
		t.Fatalf("a pending key signed a token: %s", kid)
	}

	h.clock.Advance(time.Minute)
	replacement := rotate(adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_RS256)
	keys := states()
	if keys[waiting.GetKeyId()].GetState() != adminv1.SigningKeyState_SIGNING_KEY_STATE_RETIRED ||
		keys[replacement.GetKeyId()].GetState() != adminv1.SigningKeyState_SIGNING_KEY_STATE_PENDING ||
		keys[original].GetState() != adminv1.SigningKeyState_SIGNING_KEY_STATE_ACTIVE {
		t.Fatalf("a second rotation left %v", keys)
	}
	if kids := published(); len(kids) != 2 || kids[0] != replacement.GetKeyId() || kids[1] != original {
		t.Fatalf("the key set after a second rotation is %v", kids)
	}

	h.clock.Advance(5*time.Minute - time.Second)
	if kid := refresh(); kid != original {
		t.Fatalf("the replacement signed a second early: %s", kid)
	}
	h.clock.Advance(time.Second)
	if kid := refresh(); kid != replacement.GetKeyId() {
		t.Fatalf("the replacement did not sign at its activate time: %s", kid)
	}
	project, err := w.owner.projects.GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(w.project)}.Build())
	if err != nil {
		t.Fatal(err)
	}
	lifetime := project.GetProject().GetAccessTokenLifetime().AsDuration()
	keys = states()
	wantRetire := replacement.GetActivateTime().AsTime().Add(lifetime + 10*time.Minute)
	if keys[replacement.GetKeyId()].GetState() != adminv1.SigningKeyState_SIGNING_KEY_STATE_ACTIVE ||
		keys[original].GetState() != adminv1.SigningKeyState_SIGNING_KEY_STATE_RETIRING ||
		!keys[original].GetRetireTime().AsTime().Equal(wantRetire) {
		t.Fatalf("after activation the keys are %v, want the original retiring at %s", keys, wantRetire)
	}
	if _, err := backend.sessions.AuthenticateSession(h.ctx, emailauthnv1.AuthenticateSessionRequest_builder{AccessToken: proto.String(signedByOriginal)}.Build()); err != nil {
		t.Fatalf("a token signed by the retiring key stopped verifying: %v", err)
	}

	third := rotate(adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_UNSPECIFIED)
	if third.GetAlgorithm() != adminv1.SigningKeyAlgorithm_SIGNING_KEY_ALGORITHM_RS256 {
		t.Fatalf("a rotation with no algorithm made %v, not the active key's RS256", third.GetAlgorithm())
	}
	h.clock.Advance(6 * time.Minute)
	if due, err := h.db.ListProjectsWithDueSigningKeys(h.ctx, h.clock.Now()); err != nil || len(due) != 1 {
		t.Fatalf("%d projects with a due key before the janitor ran (%v)", len(due), err)
	}
	h.app.Janitor.Sweep(h.ctx)
	if due, err := h.db.ListProjectsWithDueSigningKeys(h.ctx, h.clock.Now()); err != nil || len(due) != 0 {
		t.Fatalf("%d projects with a due key after the janitor ran (%v)", len(due), err)
	}
	keys = states()
	if keys[third.GetKeyId()].GetState() != adminv1.SigningKeyState_SIGNING_KEY_STATE_ACTIVE ||
		keys[replacement.GetKeyId()].GetState() != adminv1.SigningKeyState_SIGNING_KEY_STATE_RETIRING ||
		keys[original].GetState() != adminv1.SigningKeyState_SIGNING_KEY_STATE_RETIRING {
		t.Fatalf("after the janitor promoted the third key the keys are %v", keys)
	}

	h.clock.Advance(lifetime + 5*time.Minute)
	h.app.Janitor.Sweep(h.ctx)
	keys = states()
	if keys[replacement.GetKeyId()].GetState() != adminv1.SigningKeyState_SIGNING_KEY_STATE_RETIRING ||
		keys[original].GetState() != adminv1.SigningKeyState_SIGNING_KEY_STATE_RETIRED {
		t.Fatalf("after the original's retire time the keys are %v", keys)
	}
	if kids := published(); len(kids) != 2 || kids[0] != third.GetKeyId() || kids[1] != replacement.GetKeyId() {
		t.Fatalf("the key set after the original retired is %v", kids)
	}
	if kid := refresh(); kid != third.GetKeyId() {
		t.Fatalf("the janitor's promotion did not reach signing: %s", kid)
	}
}
