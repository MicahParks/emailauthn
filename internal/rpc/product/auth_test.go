package product

import (
	"encoding/base64"
	"strings"
	"testing"
)

func unsignedToken(payload string) string {
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(`{"alg":"EdDSA","typ":"JWT"}`)) + "." + enc.EncodeToString([]byte(payload)) + "." + enc.EncodeToString([]byte("signature"))
}

func TestTokenAudience(t *testing.T) {
	const project = "0198c2a0-0000-7000-8000-000000000001"
	const other = "0198c2a0-0000-7000-8000-000000000002"
	many := strings.Repeat(`"`+other+`",`, 1000)
	tests := map[string]struct {
		token  string
		want   string
		wantOK bool
	}{
		"a string":                   {token: unsignedToken(`{"aud":"` + project + `","sub":"u"}`), want: project, wantOK: true},
		"an array":                   {token: unsignedToken(`{"aud":["` + project + `","https://api.example.com"]}`), want: project, wantOK: true},
		"an array of one":            {token: unsignedToken(`{"aud":["` + project + `"]}`), want: project, wantOK: true},
		"the project after another":  {token: unsignedToken(`{"aud":["https://api.example.com","` + project + `"]}`), want: "https://api.example.com", wantOK: true},
		"the project after many":     {token: unsignedToken(`{"aud":[` + many + `"` + project + `"]}`), want: other, wantOK: true},
		"a token over the size cap":  {token: unsignedToken(`{"aud":["` + project + `",` + strings.TrimSuffix(strings.Repeat(`"`+other+`",`, 1800), ",") + `]}`)},
		"an empty array":             {token: unsignedToken(`{"aud":[]}`)},
		"no aud":                     {token: unsignedToken(`{"sub":"u"}`)},
		"aud a number":               {token: unsignedToken(`{"aud":42}`)},
		"aud an array of numbers":    {token: unsignedToken(`{"aud":[1,2]}`)},
		"aud an object":              {token: unsignedToken(`{"aud":{"id":"` + project + `"}}`)},
		"payload not JSON":           {token: unsignedToken(`not json`)},
		"payload a JSON array":       {token: unsignedToken(`["` + project + `"]`)},
		"payload not base64url":      {token: "eyJhbGciOiJFZERTQSJ9.!!!.c2ln"},
		"padded base64":              {token: "eyJhbGciOiJFZERTQSJ9." + base64.URLEncoding.EncodeToString([]byte(`{"aud":"a"}`)) + ".c2ln"},
		"two parts":                  {token: "eyJhbGciOiJFZERTQSJ9." + base64.RawURLEncoding.EncodeToString([]byte(`{"aud":"`+project+`"}`))},
		"four parts":                 {token: unsignedToken(`{"aud":"`+project+`"}`) + ".extra"},
		"empty":                      {token: ""},
		"an opaque token":            {token: "ea_at_0123456789abcdef"},
		"a refresh token shape":      {token: "ea_rt_abc.def"},
		"standard base64 characters": {token: "eyJhbGciOiJFZERTQSJ9." + base64.StdEncoding.EncodeToString([]byte(`{"aud":"??>>"}`)) + ".c2ln"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, ok := tokenAudience(tc.token)
			if ok != tc.wantOK || got != tc.want {
				t.Fatalf("got %q, %v; want %q, %v", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
