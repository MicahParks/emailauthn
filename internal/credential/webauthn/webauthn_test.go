package webauthn_test

import (
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/credential/webauthn"
	"github.com/MicahParks/emailauthn/internal/credential/webauthn/webauthntest"
)

const origin = "https://auth.example.com"

var (
	rp     = webauthn.RelyingParty{ID: "example.com", Name: "Acme", Origins: []string{origin, "https://app.example.org"}}
	b64    = base64.RawURLEncoding
	icloud = uuid.MustParse("fbfc3007-154e-4ecc-8c0b-6e020557d7bd")
)

func testUser() webauthn.User {
	return webauthn.User{ID: uuid.NewV7(), Email: "ada@example.com"}
}

func reason(err error) emailauthnv1.ErrorReason {
	return apierr.ReasonOf(err)
}

func register(t *testing.T, a *webauthntest.Authenticator, u webauthn.User) sqlc.Passkey {
	t.Helper()
	challenge := webauthn.NewChallenge()
	raw, err := a.Register(rp.CreationOptions(challenge, u, nil), origin)
	if err != nil {
		t.Fatal(err)
	}
	r, err := webauthn.ParseRegistration(raw)
	if err != nil {
		t.Fatal(err)
	}
	cred, err := rp.VerifyRegistration(challenge, r, u)
	if err != nil {
		t.Fatal(err)
	}
	return sqlc.Passkey{
		ID:             uuid.NewV7(),
		UserID:         u.ID,
		RpID:           rp.ID,
		CredentialID:   cred.ID,
		PublicKey:      cred.PublicKey,
		Algorithm:      cred.Algorithm,
		Aaguid:         cred.AAGUID,
		Transports:     cred.Transports,
		BackupEligible: cred.BackupEligible,
		BackedUp:       cred.BackedUp,
	}
}

func TestVerifyRegistration(t *testing.T) {
	tests := map[string]struct {
		setup      func(a *webauthntest.Authenticator)
		rpID       string
		origin     string
		challenge  func(issued []byte) string
		wantReason emailauthnv1.ErrorReason
		check      func(t *testing.T, c webauthn.NewCredential)
	}{
		"a synced passkey": {
			setup: func(a *webauthntest.Authenticator) { a.BE, a.BS = true, true },
			check: func(t *testing.T, c webauthn.NewCredential) {
				if !c.BackupEligible || !c.BackedUp || !c.UserVerified || c.Algorithm != -7 {
					t.Fatalf("flags or algorithm: %+v", c)
				}
				if c.AAGUID == nil || *c.AAGUID != icloud {
					t.Fatalf("AAGUID: %v", c.AAGUID)
				}
				if !slices.Equal(c.Transports, []string{"internal", "hybrid"}) {
					t.Fatalf("transports: %v", c.Transports)
				}
			},
		},
		"a hardware key without user verification": {
			setup: func(a *webauthntest.Authenticator) { a.UV, a.AAGUID = false, uuid.UUID{} },
			check: func(t *testing.T, c webauthn.NewCredential) {
				if c.UserVerified || c.BackupEligible || c.AAGUID != nil {
					t.Fatalf("got %+v", c)
				}
			},
		},
		"an allowed origin of another site": {
			origin: "https://app.example.org",
		},
		"an origin the project does not allow": {
			origin:     "https://evil.example.net",
			wantReason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_ORIGIN_NOT_ALLOWED,
		},
		"another relying party": {
			rpID:       "evil.example.net",
			wantReason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_REGISTRATION_INVALID,
		},
		"another challenge": {
			challenge:  func([]byte) string { return b64.EncodeToString(webauthn.NewChallenge()) },
			wantReason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_REGISTRATION_INVALID,
		},
		"backed up but not backup eligible": {
			setup:      func(a *webauthntest.Authenticator) { a.BS = true },
			wantReason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_REGISTRATION_INVALID,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			a := webauthntest.New(icloud)
			if tc.setup != nil {
				tc.setup(a)
			}
			u := testUser()
			issued := webauthn.NewChallenge()
			rpID, from, challenge := rp.ID, origin, b64.EncodeToString(issued)
			if tc.rpID != "" {
				rpID = tc.rpID
			}
			if tc.origin != "" {
				from = tc.origin
			}
			if tc.challenge != nil {
				challenge = tc.challenge(issued)
			}
			raw, err := a.RegisterFor(rpID, b64.EncodeToString(u.ID[:]), challenge, from)
			if err != nil {
				t.Fatal(err)
			}
			r, err := webauthn.ParseRegistration(raw)
			if err != nil {
				t.Fatal(err)
			}
			cred, err := rp.VerifyRegistration(issued, r, u)
			if got := reason(err); got != tc.wantReason {
				t.Fatalf("reason %v, want %v (%v)", got, tc.wantReason, err)
			}
			if err == nil && tc.check != nil {
				tc.check(t, cred)
			}
		})
	}
}

func TestParseRegistration(t *testing.T) {
	if _, err := webauthn.ParseRegistration(`{"id":"x"}`); reason(err) != emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_REGISTRATION_INVALID {
		t.Fatalf("got %v", err)
	}
	if _, err := webauthn.ParseAssertion("not json"); reason(err) != emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_INVALID {
		t.Fatalf("got %v", err)
	}
}

func TestVerifyAssertion(t *testing.T) {
	invalid := emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_INVALID
	tests := map[string]struct {
		synced     bool
		stored     int64
		setup      func(a *webauthntest.Authenticator)
		allowList  bool
		rpID       string
		origin     string
		otherOwner bool
		otherKey   bool
		wrongChal  bool
		wantReason emailauthnv1.ErrorReason
		want       webauthn.Use
	}{
		"discoverable": {
			want: webauthn.Use{UserVerified: true},
		},
		"named in the allow list": {
			allowList: true,
			want:      webauthn.Use{UserVerified: true},
		},
		"without user verification": {
			setup: func(a *webauthntest.Authenticator) { a.UV = false },
			want:  webauthn.Use{},
		},
		"a counter that advances": {
			stored: 5,
			setup:  func(a *webauthntest.Authenticator) { a.Counter, a.Counting = 5, true },
			want:   webauthn.Use{Presented: 6, SignCount: 6, UserVerified: true},
		},
		"a counter that goes back": {
			stored: 9,
			setup:  func(a *webauthntest.Authenticator) { a.Counter = 3 },
			want:   webauthn.Use{Presented: 3, SignCount: 9, UserVerified: true, Regressed: true},
		},
		"a counter that repeats": {
			stored: 4,
			setup:  func(a *webauthntest.Authenticator) { a.Counter = 4 },
			want:   webauthn.Use{Presented: 4, SignCount: 4, UserVerified: true, Regressed: true},
		},
		"a synced passkey that always says zero": {
			synced: true,
			stored: 0,
			want:   webauthn.Use{UserVerified: true, BackedUp: true},
		},
		"a counter that drops to zero": {
			stored: 7,
			want:   webauthn.Use{SignCount: 7, UserVerified: true, Regressed: true},
		},
		"no user handle when discovered": {
			setup:      func(a *webauthntest.Authenticator) { a.OmitHandle = true },
			wantReason: invalid,
		},
		"no user handle when named": {
			setup:     func(a *webauthntest.Authenticator) { a.OmitHandle = true },
			allowList: true,
			want:      webauthn.Use{UserVerified: true},
		},
		"a user handle of someone else": {
			otherOwner: true,
			wantReason: invalid,
		},
		"another relying party": {
			rpID:       "evil.example.net",
			wantReason: invalid,
		},
		"an origin the project does not allow": {
			origin:     "https://evil.example.net",
			wantReason: emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_ORIGIN_NOT_ALLOWED,
		},
		"an allowed origin": {
			origin: "https://APP.example.org",
			want:   webauthn.Use{UserVerified: true},
		},
		"another challenge": {
			wrongChal:  true,
			wantReason: invalid,
		},
		"a signature from another key": {
			otherKey:   true,
			wantReason: invalid,
		},
		"backup eligibility that changed": {
			setup:      func(a *webauthntest.Authenticator) { a.BE = true },
			wantReason: invalid,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			a := webauthntest.New(icloud)
			a.BE, a.BS = tc.synced, tc.synced
			u := testUser()
			p := register(t, a, u)
			p.SignCount = tc.stored
			if tc.setup != nil {
				tc.setup(a)
			}
			if tc.otherKey {
				other := webauthntest.New(icloud)
				a.Key = other.Key
			}
			challenge := webauthn.NewChallenge()
			signed := challenge
			if tc.wrongChal {
				signed = webauthn.NewChallenge()
			}
			rpID, from := rp.ID, origin
			if tc.rpID != "" {
				rpID = tc.rpID
			}
			if tc.origin != "" {
				from = tc.origin
			}
			raw, err := a.AssertFor(rpID, b64.EncodeToString(signed), from)
			if err != nil {
				t.Fatal(err)
			}
			assertion, err := webauthn.ParseAssertion(raw)
			if err != nil {
				t.Fatal(err)
			}
			if string(assertion.CredentialID) != string(p.CredentialID) {
				t.Fatal("credential ID did not round-trip")
			}
			var allow []sqlc.Passkey
			if tc.allowList {
				allow = []sqlc.Passkey{p}
			}
			owner := u
			if tc.otherOwner {
				owner = testUser()
				p.UserID = owner.ID
			}
			use, err := rp.VerifyAssertion(challenge, assertion, owner, p, allow)
			if got := reason(err); got != tc.wantReason {
				t.Fatalf("reason %v, want %v (%v)", got, tc.wantReason, err)
			}
			if err == nil && use != tc.want {
				t.Fatalf("use %+v, want %+v", use, tc.want)
			}
		})
	}
}

func TestVerifyAssertionOwnership(t *testing.T) {
	a := webauthntest.New(icloud)
	u := testUser()
	p := register(t, a, u)
	challenge := webauthn.NewChallenge()
	raw, err := a.AssertFor(rp.ID, b64.EncodeToString(challenge), origin)
	if err != nil {
		t.Fatal(err)
	}
	assertion, err := webauthn.ParseAssertion(raw)
	if err != nil {
		t.Fatal(err)
	}
	other := register(t, webauthntest.New(icloud), u)
	tests := map[string]struct {
		passkey sqlc.Passkey
		allow   []sqlc.Passkey
	}{
		"a passkey under another relying party": {passkey: func() sqlc.Passkey { q := p; q.RpID = "other.example"; return q }()},
		"an allow list without it":              {passkey: p, allow: []sqlc.Passkey{other}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := rp.VerifyAssertion(challenge, assertion, u, tc.passkey, tc.allow); reason(err) != emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_INVALID {
				t.Fatalf("got %v", err)
			}
		})
	}
}

func TestOptions(t *testing.T) {
	challenge := webauthn.NewChallenge()
	existing := sqlc.Passkey{CredentialID: []byte("existing-credential"), Transports: []string{"usb"}}
	u := testUser()
	var creation struct {
		RP        struct{ ID, Name string }
		User      struct{ ID, Name, DisplayName string }
		Challenge string
		Params    []struct {
			Type string
			Alg  int
		} `json:"pubKeyCredParams"`
		Timeout   int
		Exclude   []struct{ ID string } `json:"excludeCredentials"`
		Selection struct {
			ResidentKey        string
			RequireResidentKey bool
			UserVerification   string
		} `json:"authenticatorSelection"`
		Attestation string
	}
	if err := json.Unmarshal([]byte(rp.CreationOptions(challenge, u, []sqlc.Passkey{existing})), &creation); err != nil {
		t.Fatal(err)
	}
	algs := []int{}
	for _, p := range creation.Params {
		algs = append(algs, p.Alg)
	}
	switch {
	case creation.RP.ID != "example.com" || creation.RP.Name != "Acme":
		t.Fatalf("rp: %+v", creation.RP)
	case creation.User.ID != b64.EncodeToString(u.ID[:]) || creation.User.Name != u.Email || creation.User.DisplayName != u.Email:
		t.Fatalf("user: %+v", creation.User)
	case creation.Challenge != b64.EncodeToString(challenge):
		t.Fatalf("challenge: %s", creation.Challenge)
	case !slices.Equal(algs, []int{-7, -8, -257}):
		t.Fatalf("algorithms: %v", algs)
	case creation.Timeout != 300000:
		t.Fatalf("timeout: %d", creation.Timeout)
	case len(creation.Exclude) != 1 || creation.Exclude[0].ID != b64.EncodeToString(existing.CredentialID):
		t.Fatalf("exclude: %+v", creation.Exclude)
	case creation.Selection.ResidentKey != "required" || !creation.Selection.RequireResidentKey || creation.Selection.UserVerification != "preferred":
		t.Fatalf("selection: %+v", creation.Selection)
	case creation.Attestation != "none":
		t.Fatalf("attestation: %s", creation.Attestation)
	}

	tests := map[string]struct {
		allow     []sqlc.Passkey
		wantAllow int
	}{
		"discoverable":    {},
		"a second factor": {allow: []sqlc.Passkey{existing}, wantAllow: 1},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var request struct {
				Challenge string
				Timeout   int
				RPID      string `json:"rpId"`
				Allow     []struct {
					ID         string
					Transports []string
				} `json:"allowCredentials"`
				UserVerification string
			}
			if err := json.Unmarshal([]byte(rp.RequestOptions(challenge, tc.allow)), &request); err != nil {
				t.Fatal(err)
			}
			if request.RPID != "example.com" || request.UserVerification != "preferred" || request.Timeout != 300000 || request.Challenge != b64.EncodeToString(challenge) {
				t.Fatalf("request: %+v", request)
			}
			if len(request.Allow) != tc.wantAllow {
				t.Fatalf("allow: %+v", request.Allow)
			}
		})
	}
}

func TestValidRPID(t *testing.T) {
	tests := map[string]struct {
		id   string
		want bool
	}{
		"a domain":      {id: "example.com", want: true},
		"localhost":     {id: "localhost", want: true},
		"empty":         {id: ""},
		"an IP address": {id: "127.0.0.1"},
		"an origin":     {id: "https://example.com"},
		"a port":        {id: "example.com:443"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := webauthn.ValidRPID(tc.id); got != tc.want {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestDisplayName(t *testing.T) {
	unknown := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	tests := map[string]struct {
		raw    string
		aaguid *uuid.UUID
		want   string
		bad    bool
	}{
		"given":                     {raw: "  Work laptop ", aaguid: &icloud, want: "Work laptop"},
		"from the authenticator":    {aaguid: &icloud, want: "Apple Passwords"},
		"an authenticator unlisted": {aaguid: &unknown, want: "Passkey"},
		"no AAGUID":                 {want: "Passkey"},
		"64 characters":             {raw: strings.Repeat("é", 64), want: strings.Repeat("é", 64)},
		"65 characters":             {raw: strings.Repeat("a", 65), bad: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := webauthn.DisplayName(tc.raw, tc.aaguid)
			if (err != nil) != tc.bad || got != tc.want {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

func TestForProject(t *testing.T) {
	project := sqlc.Project{DisplayName: "Acme staging", AllowedOrigins: []string{"https://app.example.org"}}
	policy := sqlc.SignInPolicy{PasskeyRpID: "example.com"}
	tests := map[string]struct {
		product string
		want    string
	}{
		"the product name":        {product: "Acme", want: "Acme"},
		"the project without one": {product: " ", want: "Acme staging"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := webauthn.ForProject("https://auth.example.com/api/projects/x", project, policy, tc.product)
			if got.Name != tc.want || got.ID != "example.com" || !slices.Equal(got.Origins, []string{"https://auth.example.com", "https://app.example.org"}) {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestChallenge(t *testing.T) {
	a, b := webauthn.NewChallenge(), webauthn.NewChallenge()
	if len(a) != 32 || string(a) == string(b) {
		t.Fatal("challenges are 32 random bytes")
	}
	if webauthn.CeremonyLifetime != 5*time.Minute || webauthn.MaxPerUser != 20 {
		t.Fatal("limits changed")
	}
}
