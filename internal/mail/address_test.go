package mail

import (
	"strings"
	"testing"
)

func TestNormalizeDomain(t *testing.T) {
	tests := map[string]struct {
		raw  string
		want string
	}{
		"already normal":           {raw: "example.com", want: "example.com"},
		"case":                     {raw: "Example.COM", want: "example.com"},
		"spaces and an at sign":    {raw: "  @example.com ", want: "example.com"},
		"the root's trailing dot":  {raw: "example.com.", want: "example.com"},
		"a unicode label":          {raw: "Bücher.de", want: "xn--bcher-kva.de"},
		"its punycode":             {raw: "xn--bcher-kva.de", want: "xn--bcher-kva.de"},
		"uppercase punycode":       {raw: "XN--BCHER-KVA.DE", want: "xn--bcher-kva.de"},
		"a fullwidth dot":          {raw: "example。com", want: "example.com"},
		"a subdomain":              {raw: "eu.example.com", want: "eu.example.com"},
		"double hyphens":           {raw: "r3--sn-abc.example.com", want: "r3--sn-abc.example.com"},
		"a digit label":            {raw: "123.example.com", want: "123.example.com"},
		"no dot":                   {raw: "localhost"},
		"empty":                    {raw: ""},
		"an address":               {raw: "a@example.com"},
		"a wildcard":               {raw: "*.example.com"},
		"a leading dot":            {raw: ".example.com"},
		"two trailing dots":        {raw: "example.com.."},
		"an empty label":           {raw: "example..com"},
		"an underscore":            {raw: "exa_mple.com"},
		"a leading hyphen":         {raw: "-example.com"},
		"a trailing hyphen":        {raw: "example-.com"},
		"a slash":                  {raw: "example.com/path"},
		"a port":                   {raw: "example.com:25"},
		"punycode that is invalid": {raw: "xn--a.com"},
		"a label of 64":            {raw: strings.Repeat("a", 64) + ".com"},
		"a label of 63":            {raw: strings.Repeat("a", 63) + ".com", want: strings.Repeat("a", 63) + ".com"},
		"longer than 253":          {raw: strings.Repeat("a.", 127) + "com"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, ok := NormalizeDomain(tc.raw)
			if got != tc.want || ok != (tc.want != "") {
				t.Fatalf("NormalizeDomain(%q) = %q, %v; want %q", tc.raw, got, ok, tc.want)
			}
		})
	}
}

func TestInDomains(t *testing.T) {
	tests := map[string]struct {
		listed []string
		email  string
		want   bool
	}{
		"the domain":                    {listed: []string{"example.com"}, email: "a@example.com", want: true},
		"a subdomain":                   {listed: []string{"example.com"}, email: "a@eu.example.com", want: true},
		"a lookalike":                   {listed: []string{"example.com"}, email: "a@badexample.com"},
		"a parent":                      {listed: []string{"eu.example.com"}, email: "a@example.com"},
		"the domain in the local part":  {listed: []string{"example.com"}, email: "example.com@other.test"},
		"one of several":                {listed: []string{"example.org", "example.com"}, email: "a@example.com", want: true},
		"none listed":                   {email: "a@example.com"},
		"no address":                    {listed: []string{"example.com"}, email: "example.com"},
		"a unicode address":             {listed: []string{"xn--bcher-kva.de"}, email: "a@bücher.de", want: true},
		"a punycode address":            {listed: []string{"xn--bcher-kva.de"}, email: "a@xn--bcher-kva.de", want: true},
		"a unicode subdomain":           {listed: []string{"xn--bcher-kva.de"}, email: "a@shop.bücher.de", want: true},
		"a unicode value stored before": {listed: []string{"bücher.de"}, email: "a@xn--bcher-kva.de", want: true},
		"a value no rule accepts":       {listed: []string{"exa_mple.com"}, email: "a@exa_mple.com", want: true},
		"another value no rule accepts": {listed: []string{"exa_mple.com"}, email: "a@example.com"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := InDomains(AddressDomain(tc.email), tc.listed); got != tc.want {
				t.Fatalf("InDomains(AddressDomain(%q), %v) = %v, want %v", tc.email, tc.listed, got, tc.want)
			}
		})
	}
}
