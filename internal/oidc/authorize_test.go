package oidc

import (
	"slices"
	"testing"

	"github.com/MicahParks/emailauthn/gen/sqlc"
)

func TestNative(t *testing.T) {
	for name, tc := range map[string]struct {
		kind     string
		redirect string
		want     bool
	}{
		"public, custom scheme":       {kind: KindPublic, redirect: "com.example.app:/callback", want: true},
		"public, 127.0.0.1":           {kind: KindPublic, redirect: "http://127.0.0.1:8765/callback", want: true},
		"public, 127.0.0.1, no port":  {kind: KindPublic, redirect: "http://127.0.0.1/callback", want: true},
		"public, [::1]":               {kind: KindPublic, redirect: "http://[::1]:8765/callback", want: true},
		"public, localhost":           {kind: KindPublic, redirect: "http://localhost:3000/callback", want: true},
		"public, a localhost name":    {kind: KindPublic, redirect: "http://app.localhost:3000/callback", want: true},
		"public, unparsable":          {kind: KindPublic, redirect: "http://[::1", want: true},
		"public, https":               {kind: KindPublic, redirect: "https://app.example.com/callback"},
		"public, https on loopback":   {kind: KindPublic, redirect: "https://localhost:3000/callback"},
		"confidential, 127.0.0.1":     {kind: KindConfidential, redirect: "http://127.0.0.1:8765/callback"},
		"confidential, custom scheme": {kind: KindConfidential, redirect: "com.example.app:/callback"},
		"confidential, https":         {kind: KindConfidential, redirect: "https://app.example.com/callback"},
	} {
		a := &authorization{client: sqlc.OidcClient{Kind: tc.kind}, redirectURI: tc.redirect}
		if got := a.native(); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

func TestAcceptedLanguages(t *testing.T) {
	for name, tc := range map[string]struct {
		header string
		want   []string
	}{
		"empty":              {header: "", want: []string{}},
		"one tag":            {header: "fr-CA", want: []string{"fr-CA"}},
		"ordered by quality": {header: "en;q=0.5, ja, de;q=0.8", want: []string{"ja", "de", "en"}},
		"ties keep order":    {header: "nl;q=0.7,it;q=0.7", want: []string{"nl", "it"}},
		"wildcard and zero":  {header: "*, es;q=0, pt-BR;q=0.1", want: []string{"pt-BR"}},
		"bad quality":        {header: "fr;q=high, de", want: []string{"de"}},
		"unknown tags kept":  {header: "xx-YY, it;q=0.4", want: []string{"xx-YY", "it"}},
	} {
		if got := acceptedLanguages(tc.header); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}
