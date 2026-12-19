package license

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	licensev1 "github.com/MicahParks/emailauthn/gen/emailauthn/license/v1"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func newSigner(t *testing.T) (*Signer, ed25519.PublicKey) {
	t.Helper()
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		t.Fatal(err)
	}
	signer, err := NewSigner(base64.StdEncoding.EncodeToString(seed))
	if err != nil {
		t.Fatal(err)
	}
	return signer, signer.key.Public().(ed25519.PublicKey)
}

var updateEnd = time.Date(2027, 11, 19, 0, 0, 0, 0, time.UTC)

func sign(t *testing.T, signer *Signer, licensee string) string {
	t.Helper()
	return signLicense(t, signer, licensev1.License_builder{
		Id:            proto.String("019a7c2e-0000-7000-8000-000000000001"),
		Licensee:      proto.String(licensee),
		IssueTime:     timestamppb.New(time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)),
		UpdateEndTime: timestamppb.New(updateEnd),
	}.Build())
}

func signLicense(t *testing.T, signer *Signer, l *licensev1.License) string {
	t.Helper()
	key, err := signer.Sign(l)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestVerify(t *testing.T) {
	signer, public := newSigner(t)
	stranger, _ := newSigner(t)
	valid := sign(t, signer, "Example Corp")
	parts := strings.Split(valid, ".")
	tests := map[string]struct {
		key      string
		licensee string
	}{
		"valid":                   {key: valid, licensee: "Example Corp"},
		"valid with whitespace":   {key: "  " + valid + "\n", licensee: "Example Corp"},
		"empty":                   {key: ""},
		"signed by another key":   {key: sign(t, stranger, "Example Corp")},
		"another format version":  {key: "EMAILAUTHN-2." + parts[1] + "." + parts[2]},
		"the previous format":     {key: "ealic1." + parts[1] + "." + parts[2]},
		"payload swapped":         {key: parts[0] + "." + strings.Split(sign(t, signer, "Someone Else"), ".")[1] + "." + parts[2]},
		"signature missing":       {key: parts[0] + "." + parts[1]},
		"signature not base64url": {key: parts[0] + "." + parts[1] + ".!!"},
		"no update end date": {key: signLicense(t, signer, licensev1.License_builder{
			Id:       proto.String("019a7c2e-0000-7000-8000-000000000002"),
			Licensee: proto.String("Example Corp"),
		}.Build())},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			license, err := Verify(public, test.key)
			if test.licensee == "" {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("got %v, want ErrInvalid", err)
				}
				return
			}
			if err != nil || license.GetLicensee() != test.licensee {
				t.Fatalf("got %v (%v), want licensee %q", license, err, test.licensee)
			}
		})
	}
	if _, err := Verify(productionKey, valid); !errors.Is(err, ErrInvalid) {
		t.Fatal("a key signed by a test seed verified against the production key")
	}
	if signer.Production() {
		t.Fatal("a test seed reports itself as the production key")
	}
}

func TestCovers(t *testing.T) {
	signer, public := newSigner(t)
	held, err := Verify(public, sign(t, signer, "Example Corp"))
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		released time.Time
		covered  bool
	}{
		"unknown release":                      {covered: true},
		"released the day before":              {released: time.Date(2027, 11, 18, 23, 59, 0, 0, time.UTC), covered: true},
		"released on the day":                  {released: time.Date(2027, 11, 19, 0, 0, 0, 0, time.UTC)},
		"released after":                       {released: time.Date(2028, 1, 2, 0, 0, 0, 0, time.UTC)},
		"the day before locally, on it in UTC": {released: time.Date(2027, 11, 18, 20, 0, 0, 0, time.FixedZone("EST", -5*3600))},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := Covers(held, test.released); got != test.covered {
				t.Fatalf("got %v, want %v", got, test.covered)
			}
		})
	}
}

func TestStore(t *testing.T) {
	signer, public := newSigner(t)
	valid := sign(t, signer, "Example Corp")
	revokedID := "019a7c2e-0000-7000-8000-000000000003"
	revoked := signLicense(t, signer, licensev1.License_builder{
		Id:            proto.String(revokedID),
		Licensee:      proto.String("Refunded Corp"),
		UpdateEndTime: timestamppb.New(updateEnd),
	}.Build())
	start := time.Date(2026, 11, 19, 15, 0, 0, 0, time.UTC)
	trialStart := time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)
	tests := map[string]struct {
		choice   Choice
		released time.Time
		after    time.Duration
		want     State
		licensee string
		invalid  bool
	}{
		"nothing chosen":                {want: Unchosen},
		"a key that does not verify":    {choice: Choice{Key: "EMAILAUTHN-1.bm90.cmVhbA"}, invalid: true},
		"an invalid key and a free one": {choice: Choice{Key: "EMAILAUTHN-1.bm90.cmVhbA", Free: Community}, invalid: true},
		"a key covering the build":      {choice: Choice{Key: valid}, released: start, want: Licensed, licensee: "Example Corp"},
		"a key, release date unknown":   {choice: Choice{Key: valid}, want: Licensed, licensee: "Example Corp"},
		"a key whose updates ended":     {choice: Choice{Key: valid}, released: updateEnd, want: UpdatesEnded, licensee: "Example Corp"},
		"a key wins over a free choice": {choice: Choice{Key: valid, Free: Community}, want: Licensed, licensee: "Example Corp"},
		"Community":                     {choice: Choice{Free: Community}, want: CommunityLicensed},
		"a revoked key":                 {choice: Choice{Key: revoked}, want: Revoked, licensee: "Refunded Corp"},
		"a revoked key and a free one":  {choice: Choice{Key: revoked, Free: Community}, want: CommunityLicensed},
		"Free Trial, its last day":      {choice: Choice{Free: FreeTrial, TrialStart: trialStart}, after: 30 * 24 * time.Hour, want: FreeTrialLicensed},
		"Free Trial, ended":             {choice: Choice{Free: FreeTrial, TrialStart: trialStart}, after: 31 * 24 * time.Hour, want: FreeTrialEnded},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			store, err := Open(Options{
				Choice:    test.choice,
				PublicKey: public,
				Revoked:   []string{revokedID},
				Released:  test.released,
				Now:       func() time.Time { return start.Add(test.after) },
			})
			if test.invalid {
				if !errors.Is(err, ErrInvalid) {
					t.Fatalf("got %v, want ErrInvalid", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			status := store.Status()
			if status.State != test.want || status.License.GetLicensee() != test.licensee {
				t.Fatalf("got %v for %q, want %v for %q", status.State, status.License.GetLicensee(), test.want, test.licensee)
			}
			if !status.TrialStart.Equal(test.choice.TrialStart) || !status.TrialEnd.Equal(test.choice.TrialEnd()) {
				t.Fatalf("got Free Trial from %v to %v", status.TrialStart, status.TrialEnd)
			}
		})
	}
}

func TestRevokedList(t *testing.T) {
	for id := range revokedIDs(revokedList) {
		if u, err := resource.ParseID(id); err != nil || u[6]>>4 != 7 {
			t.Errorf("revoked.txt: %q is not a license ID, a lowercase UUIDv7 (%v)", id, err)
		}
	}
	if got := revokedIDs(" a\n\n b \n"); len(got) != 2 || !got["a"] || !got["b"] {
		t.Fatalf("got %v", got)
	}
}
