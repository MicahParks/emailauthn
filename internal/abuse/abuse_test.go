package abuse

import (
	"testing"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
)

func TestCheckDomain(t *testing.T) {
	g := NewGuard(nil, nil)
	tests := map[string]struct {
		rules   sqlc.AbuseRule
		email   string
		blocked bool
	}{
		"no rules":                    {email: "a@example.com"},
		"allowlist match":             {rules: sqlc.AbuseRule{AllowedEmailDomains: []string{"example.com"}}, email: "a@example.com"},
		"allowlist subdomain":         {rules: sqlc.AbuseRule{AllowedEmailDomains: []string{"example.com"}}, email: "a@eu.example.com"},
		"allowlist miss":              {rules: sqlc.AbuseRule{AllowedEmailDomains: []string{"example.com"}}, email: "a@other.com", blocked: true},
		"allowlist suffix lookalike":  {rules: sqlc.AbuseRule{AllowedEmailDomains: []string{"example.com"}}, email: "a@notexample.com", blocked: true},
		"blocklist match":             {rules: sqlc.AbuseRule{BlockedEmailDomains: []string{"spam.test"}}, email: "a@spam.test", blocked: true},
		"blocklist subdomain":         {rules: sqlc.AbuseRule{BlockedEmailDomains: []string{"spam.test"}}, email: "a@mx.spam.test", blocked: true},
		"blocklist wins over allow":   {rules: sqlc.AbuseRule{AllowedEmailDomains: []string{"example.com"}, BlockedEmailDomains: []string{"bad.example.com"}}, email: "a@bad.example.com", blocked: true},
		"disposable off":              {email: "a@mailinator.com"},
		"disposable on":               {rules: sqlc.AbuseRule{BlockDisposableEmails: true}, email: "a@mailinator.com", blocked: true},
		"disposable subdomain":        {rules: sqlc.AbuseRule{BlockDisposableEmails: true}, email: "a@inbox.mailinator.com", blocked: true},
		"disposable on, real address": {rules: sqlc.AbuseRule{BlockDisposableEmails: true}, email: "a@example.com"},
		"blocklist unicode address":   {rules: sqlc.AbuseRule{BlockedEmailDomains: []string{"xn--bcher-kva.de"}}, email: "a@bücher.de", blocked: true},
		"allowlist punycode address":  {rules: sqlc.AbuseRule{AllowedEmailDomains: []string{"bücher.de"}}, email: "a@xn--bcher-kva.de"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			err := g.CheckDomain(tc.rules, tc.email)
			if (err != nil) != tc.blocked {
				t.Fatalf("CheckDomain error = %v, blocked want %v", err, tc.blocked)
			}
			if err != nil && apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_NOT_ALLOWED {
				t.Fatalf("reason = %v", apierr.ReasonOf(err))
			}
		})
	}
}
