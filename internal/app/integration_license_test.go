//go:build integration

package app_test

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	licensev1 "github.com/MicahParks/emailauthn/gen/emailauthn/license/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/license"
)

var (
	licenseSeedBytes = bytes.Repeat([]byte{7}, ed25519.SeedSize)
	licensePublic    = ed25519.NewKeyFromSeed(licenseSeedBytes).Public().(ed25519.PublicKey)
)

func testLicenseKey(t *testing.T, licensee string, updateEnd time.Time) string {
	t.Helper()
	signer, err := license.NewSigner(base64.StdEncoding.EncodeToString(licenseSeedBytes))
	if err != nil {
		t.Fatal(err)
	}
	key, err := signer.Sign(licensev1.License_builder{
		Id:            proto.String(uuid.NewV7().String()),
		Licensee:      proto.String(licensee),
		IssueTime:     timestamppb.New(time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)),
		UpdateEndTime: timestamppb.New(updateEnd.UTC().Truncate(24 * time.Hour)),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestLicenseFromConfiguration(t *testing.T) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	tests := map[string]struct {
		license  config.License
		local    bool
		want     dashboardv1.LicenseState
		licensee string
		refused  bool
	}{
		"a license key": {
			license:  config.License{Key: testLicenseKey(t, "Corp, Inc.", today.AddDate(1, 0, 0))},
			want:     dashboardv1.LicenseState_LICENSE_STATE_LICENSED,
			licensee: "Corp, Inc.",
		},
		"a key whose updates ended before this build": {
			license:  config.License{Key: testLicenseKey(t, "Corp, Inc.", today)},
			want:     dashboardv1.LicenseState_LICENSE_STATE_UPDATES_ENDED,
			licensee: "Corp, Inc.",
		},
		"a key that does not verify": {
			license: config.License{Key: "EMAILAUTHN-1.bm90.cmVhbA", Free: "community"},
			refused: true,
		},
		"Community": {
			license: config.License{Free: "community"},
			want:    dashboardv1.LicenseState_LICENSE_STATE_COMMUNITY,
		},
		"Free Trial": {
			license: config.License{Free: "free-trial", TrialStart: today.AddDate(0, 0, -30).Format(time.DateOnly)},
			want:    dashboardv1.LicenseState_LICENSE_STATE_FREE_TRIAL,
		},
		"Free Trial, ended": {
			license: config.License{Free: "free-trial", TrialStart: today.AddDate(0, 0, -31).Format(time.DateOnly)},
			want:    dashboardv1.LicenseState_LICENSE_STATE_FREE_TRIAL_ENDED,
		},
		"none, in local mode": {
			local: true,
			want:  dashboardv1.LicenseState_LICENSE_STATE_UNLICENSED,
		},
	}
	h := newHarness(t, nil)
	w := h.workspace()
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			err := h.boot(func(c *config.Config) {
				c.License, c.Local = test.license, test.local
			})
			if test.refused {
				if !errors.Is(err, license.ErrInvalid) || !strings.Contains(err.Error(), "EMAILAUTHN_LICENSE_KEY") {
					t.Fatalf("got %v, want a refusal that names EMAILAUTHN_LICENSE_KEY", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			resp, err := h.browser().instance.GetInstance(h.ctx, &dashboardv1.GetInstanceRequest{})
			if err != nil {
				t.Fatal(err)
			}
			got := resp.GetInstance().GetLicense()
			if got.GetState() != test.want || got.GetLicense().GetLicensee() != test.licensee || !got.HasReleaseTime() {
				t.Fatalf("got %v, want %v for %q", got, test.want, test.licensee)
			}
			if got.HasTrialStartTime() != (test.license.TrialStart != "") || (got.HasTrialEndTime() && !got.GetTrialEndTime().AsTime().Equal(got.GetTrialStartTime().AsTime().AddDate(0, 0, 31))) {
				t.Fatalf("got Free Trial from %v to %v", got.GetTrialStartTime().AsTime(), got.GetTrialEndTime().AsTime())
			}
			if _, err := w.owner.projects.GetProject(h.ctx, adminv1.GetProjectRequest_builder{Name: proto.String(w.project)}.Build()); err != nil {
				t.Fatalf("the dashboard stopped under this license: %v", err)
			}
			key := w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
			if _, err := h.sdk(key, "").users.ListUsers(h.ctx, &emailauthnv1.ListUsersRequest{}); err != nil {
				t.Fatalf("the API stopped under this license: %v", err)
			}
		})
	}
}
