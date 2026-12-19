package secret

import (
	"bytes"
	"errors"
	"testing"
)

func ring(t *testing.T, ids ...string) *Keyring {
	t.Helper()
	keys := make([]Key, len(ids))
	for i, id := range ids {
		keys[i] = Key{ID: id, Bytes: Hash(id)}
	}
	r, err := NewKeyring(keys)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSealOpen(t *testing.T) {
	old := ring(t, "2025")
	rotated := ring(t, "2026", "2025")
	sealed, err := old.Seal("provider", []byte("api-key"))
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		ring    *Keyring
		purpose string
		sealed  []byte
		want    string
		wantErr error
	}{
		"same ring":          {ring: old, purpose: "provider", sealed: sealed, want: "api-key"},
		"after rotation":     {ring: rotated, purpose: "provider", sealed: sealed, want: "api-key"},
		"key dropped":        {ring: ring(t, "2027"), purpose: "provider", sealed: sealed, wantErr: ErrUnknownKey},
		"truncated":          {ring: old, purpose: "provider", sealed: sealed[:3], wantErr: errAny},
		"wrong purpose":      {ring: old, purpose: "webhook", sealed: sealed, wantErr: errAny},
		"tampered":           {ring: old, purpose: "provider", sealed: flip(sealed), wantErr: errAny},
		"empty":              {ring: old, purpose: "provider", sealed: nil, wantErr: errAny},
		"length past buffer": {ring: old, purpose: "provider", sealed: []byte{200, 1}, wantErr: errAny},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := tc.ring.Open(tc.purpose, tc.sealed)
			switch {
			case tc.wantErr == nil && err != nil:
				t.Fatalf("Open: %v", err)
			case tc.wantErr != nil && err == nil:
				t.Fatalf("Open succeeded with %q", got)
			case tc.wantErr != nil && tc.wantErr != errAny && !errors.Is(err, tc.wantErr):
				t.Fatalf("Open error %v, want %v", err, tc.wantErr)
			case tc.wantErr == nil && string(got) != tc.want:
				t.Fatalf("Open = %q, want %q", got, tc.want)
			}
		})
	}
}

var errAny = errors.New("any error")

func flip(b []byte) []byte {
	out := bytes.Clone(b)
	out[len(out)-1] ^= 1
	return out
}

func TestMAC(t *testing.T) {
	old := ring(t, "2025")
	rotated := ring(t, "2026", "2025")
	tag := old.MAC("code", []byte("challenge"), []byte("123456"))
	tests := map[string]struct {
		ring    *Keyring
		purpose string
		parts   [][]byte
		want    bool
	}{
		"match":          {ring: old, purpose: "code", parts: [][]byte{[]byte("challenge"), []byte("123456")}, want: true},
		"after rotation": {ring: rotated, purpose: "code", parts: [][]byte{[]byte("challenge"), []byte("123456")}, want: true},
		"wrong code":     {ring: old, purpose: "code", parts: [][]byte{[]byte("challenge"), []byte("123457")}},
		"wrong purpose":  {ring: old, purpose: "link", parts: [][]byte{[]byte("challenge"), []byte("123456")}},
		"shifted parts":  {ring: old, purpose: "code", parts: [][]byte{[]byte("challenge1"), []byte("23456")}},
		"key dropped":    {ring: ring(t, "2027"), purpose: "code", parts: [][]byte{[]byte("challenge"), []byte("123456")}},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := tc.ring.VerifyMAC(tc.purpose, tag, tc.parts...); got != tc.want {
				t.Fatalf("VerifyMAC = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDigits(t *testing.T) {
	for _, n := range []int{6, 8, 10} {
		d := Digits(n)
		if len(d) != n {
			t.Fatalf("Digits(%d) has length %d", n, len(d))
		}
		for _, c := range d {
			if c < '0' || c > '9' {
				t.Fatalf("Digits(%d) = %q", n, d)
			}
		}
	}
}
