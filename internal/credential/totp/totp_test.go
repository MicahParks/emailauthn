package totp

import (
	"encoding/base32"
	"net/url"
	"regexp"
	"slices"
	"testing"
	"time"
	"uuid"
)

var rfcKey = []byte("12345678901234567890")

func TestRFC6238AppendixB(t *testing.T) {
	tests := map[string]struct {
		unix int64
		want string
	}{
		"59":          {unix: 59, want: "94287082"},
		"1111111109":  {unix: 1111111109, want: "07081804"},
		"1111111111":  {unix: 1111111111, want: "14050471"},
		"1234567890":  {unix: 1234567890, want: "89005924"},
		"2000000000":  {unix: 2000000000, want: "69279037"},
		"20000000000": {unix: 20000000000, want: "65353130"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			step := Step(time.Unix(tc.unix, 0))
			if got := hotp(rfcKey, uint64(step), 8); got != tc.want {
				t.Fatalf("8 digits at %d: got %s, want %s", tc.unix, got, tc.want)
			}
			if got := Code(rfcKey, step); got != tc.want[2:] {
				t.Fatalf("6 digits at %d: got %s, want %s", tc.unix, got, tc.want[2:])
			}
		})
	}
}

func TestVerify(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	current := Step(now)
	code := func(offset int64) string { return Code(rfcKey, current+offset) }
	tests := map[string]struct {
		code     string
		lastUsed int64
		ok       bool
		step     int64
	}{
		"current step":                {code: code(0), ok: true, step: current},
		"one step behind":             {code: code(-1), ok: true, step: current - 1},
		"one step ahead":              {code: code(1), ok: true, step: current + 1},
		"two steps behind":            {code: code(-2)},
		"two steps ahead":             {code: code(2)},
		"spaces":                      {code: code(0)[:3] + " " + code(0)[3:], ok: true, step: current},
		"hyphen":                      {code: code(0)[:3] + "-" + code(0)[3:], ok: true, step: current},
		"replayed step":               {code: code(0), lastUsed: current},
		"earlier step after a use":    {code: code(-1), lastUsed: current},
		"later step after a use":      {code: code(1), lastUsed: current, ok: true, step: current + 1},
		"five digits":                 {code: code(0)[:5]},
		"seven digits":                {code: code(0) + "1"},
		"letters":                     {code: "abcdef"},
		"empty":                       {code: ""},
		"padded far past the maximum": {code: "1 2 3 4 5 6 7 8 9 0 1 2 3"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			step, ok := Verify(rfcKey, tc.code, now, tc.lastUsed)
			if ok != tc.ok || (ok && step != tc.step) {
				t.Fatalf("Verify(%q) = %d %v, want %d %v", tc.code, step, ok, tc.step, tc.ok)
			}
		})
	}
}

func TestVerifyAtStepEdges(t *testing.T) {
	start := time.Unix(Step(time.Unix(1_700_000_000, 0))*30, 0)
	tests := map[string]struct {
		at   time.Time
		ok   bool
		step int64
	}{
		"first second of the step":      {at: start, ok: true, step: Step(start)},
		"last second of the step":       {at: start.Add(29 * time.Second), ok: true, step: Step(start)},
		"first second of the next step": {at: start.Add(30 * time.Second), ok: true, step: Step(start)},
		"last second of the step after": {at: start.Add(59 * time.Second), ok: true, step: Step(start)},
		"two steps later":               {at: start.Add(60 * time.Second)},
		"one second before the step":    {at: start.Add(-time.Second), ok: true, step: Step(start)},
		"a step and a second before":    {at: start.Add(-31 * time.Second)},
	}
	code := Code(rfcKey, Step(start))
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			step, ok := Verify(rfcKey, code, tc.at, 0)
			if ok != tc.ok || (ok && step != tc.step) {
				t.Fatalf("at %v: %d %v, want %d %v", tc.at, step, ok, tc.step, tc.ok)
			}
		})
	}
}

func TestSecret(t *testing.T) {
	key := NewSecret()
	if len(key) != SecretSize {
		t.Fatalf("secret is %d bytes, want %d", len(key), SecretSize)
	}
	if slices.Equal(key, NewSecret()) {
		t.Fatal("two secrets are equal")
	}
	encoded := EncodeSecret(key)
	if len(encoded) != 32 || regexp.MustCompile(`[^A-Z2-7]`).MatchString(encoded) {
		t.Fatalf("encoded secret %q is not 32 unpadded base32 characters", encoded)
	}
	decoded, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(encoded)
	if err != nil || !slices.Equal(decoded, key) {
		t.Fatalf("decoded %x, %v; want %x", decoded, err, key)
	}
}

func TestURI(t *testing.T) {
	tests := map[string]struct {
		issuer  string
		account string
		want    string
	}{
		"plain": {
			issuer:  "Acme",
			account: "ada@example.com",
			want:    "otpauth://totp/Acme:ada%40example.com?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer=Acme&algorithm=SHA1&digits=6&period=30",
		},
		"spaces and reserved characters": {
			issuer:  "Acme & Co: Web",
			account: "a+b@example.com",
			want:    "otpauth://totp/Acme%20%26%20Co%3A%20Web:a%2Bb%40example.com?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer=Acme%20%26%20Co%3A%20Web&algorithm=SHA1&digits=6&period=30",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got := URI(tc.issuer, tc.account, rfcKey)
			if got != tc.want {
				t.Fatalf("got  %s\nwant %s", got, tc.want)
			}
			u, err := url.Parse(got)
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			if u.Scheme != "otpauth" || u.Host != "totp" || q.Get("issuer") != tc.issuer || q.Get("algorithm") != "SHA1" || q.Get("digits") != "6" || q.Get("period") != "30" {
				t.Fatalf("parsed %+v, query %v", u, q)
			}
			if label, _ := url.PathUnescape(u.EscapedPath()); label != "/"+tc.issuer+":"+tc.account {
				t.Fatalf("label %q, want %q", label, "/"+tc.issuer+":"+tc.account)
			}
		})
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes := NewRecoveryCodes()
	if len(codes) != RecoveryCodeCount {
		t.Fatalf("%d codes, want %d", len(codes), RecoveryCodeCount)
	}
	shape := regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{4}(-[0-9a-hjkmnp-tv-z]{4}){3}$`)
	seen := map[string]bool{}
	for _, code := range codes {
		if !shape.MatchString(code) {
			t.Fatalf("code %q is not xxxx-xxxx-xxxx-xxxx in Crockford base32", code)
		}
		if seen[code] {
			t.Fatalf("code %q repeats", code)
		}
		seen[code] = true
		if _, ok := NormalizeRecoveryCode(code); !ok {
			t.Fatalf("a generated code %q does not normalize", code)
		}
	}
}

func TestNormalizeRecoveryCode(t *testing.T) {
	tests := map[string]struct {
		raw  string
		want string
		ok   bool
	}{
		"as shown":            {raw: "abcd-efgh-jkmn-pqrs", want: "ABCDEFGHJKMNPQRS", ok: true},
		"upper case":          {raw: "ABCD-EFGH-JKMN-PQRS", want: "ABCDEFGHJKMNPQRS", ok: true},
		"no hyphens":          {raw: "abcdefghjkmnpqrs", want: "ABCDEFGHJKMNPQRS", ok: true},
		"spaces":              {raw: " abcd efgh jkmn pqrs ", want: "ABCDEFGHJKMNPQRS", ok: true},
		"i and l read as one": {raw: "iIlL-0000-0000-0000", want: "1111000000000000", ok: true},
		"o reads as zero":     {raw: "oOoO-1111-2222-3333", want: "0000111122223333", ok: true},
		"u is not crockford":  {raw: "uuuu-0000-0000-0000"},
		"too short":           {raw: "abcd-efgh-jkmn-pqr"},
		"too long":            {raw: "abcd-efgh-jkmn-pqrst"},
		"punctuation":         {raw: "abcd.efgh.jkmn.pqrs"},
		"empty":               {raw: ""},
		"far too long":        {raw: string(make([]byte, 100))},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, ok := NormalizeRecoveryCode(tc.raw)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("NormalizeRecoveryCode(%q) = %q %v, want %q %v", tc.raw, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestHashRecoveryCode(t *testing.T) {
	alice, bob := uuid.NewV7(), uuid.NewV7()
	shown, _ := NormalizeRecoveryCode("abcd-efgh-jkmn-pqrs")
	typed, _ := NormalizeRecoveryCode("ABCD EFGH JKMN PQRS")
	other, _ := NormalizeRecoveryCode("abcd-efgh-jkmn-pqrt")
	if !slices.Equal(HashRecoveryCode(alice, shown), HashRecoveryCode(alice, typed)) {
		t.Fatal("one code typed two ways hashes differently")
	}
	if slices.Equal(HashRecoveryCode(alice, shown), HashRecoveryCode(bob, shown)) {
		t.Fatal("one code hashes the same for two users")
	}
	if slices.Equal(HashRecoveryCode(alice, shown), HashRecoveryCode(alice, other)) {
		t.Fatal("two codes hash the same")
	}
	if len(HashRecoveryCode(alice, shown)) != 32 {
		t.Fatal("the hash is not SHA-256")
	}
}
