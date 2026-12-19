package abuse

import (
	"bufio"
	"context"
	_ "embed"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/captcha"
	"github.com/MicahParks/emailauthn/internal/clientip"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/secret"
)

//go:embed disposable.txt
var disposableList string

const CaptchaPurpose = secret.PurposeCaptchaSecret

type Guard struct {
	keys       *secret.Keyring
	captcha    *captcha.Verifier
	disposable map[string]struct{}
}

func NewGuard(keys *secret.Keyring, verifier *captcha.Verifier) *Guard {
	disposable := map[string]struct{}{}
	scanner := bufio.NewScanner(strings.NewReader(disposableList))
	for scanner.Scan() {
		if domain := strings.TrimSpace(scanner.Text()); domain != "" {
			disposable[domain] = struct{}{}
		}
	}
	return &Guard{keys: keys, captcha: verifier, disposable: disposable}
}

// CountChallenge spends one of the hourly emails an IP address and an address may ask for.
func (g *Guard) CountChallenge(ctx context.Context, q *sqlc.Queries, rules sqlc.AbuseRule, ip *netip.Addr, email string, now time.Time) error {
	now = now.UTC()
	window := now.Truncate(time.Hour)
	limited := func(what string, limit int32) error {
		return apierr.WithRetryDelay(apierr.New(connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED,
			"too many challenges for %s this hour; the limit is %d", what, limit), window.Add(time.Hour).Sub(now))
	}
	var ipKey string
	if ip != nil && rules.ChallengesPerIpPerHour > 0 {
		ipKey = "ip:" + clientip.Key(*ip)
		counted, err := q.ReserveRateWindow(ctx, sqlc.ReserveRateWindowParams{ProjectID: rules.ProjectID, Key: ipKey, WindowStart: window, MaxCount: rules.ChallengesPerIpPerHour})
		if err != nil {
			return fmt.Errorf("count challenges for this IP address: %w", err)
		}
		if counted == 0 {
			return limited("this IP address", rules.ChallengesPerIpPerHour)
		}
	}
	if rules.ChallengesPerEmailPerHour == 0 {
		return nil
	}
	counted, err := q.ReserveRateWindow(ctx, sqlc.ReserveRateWindowParams{ProjectID: rules.ProjectID, Key: "email:" + email, WindowStart: window, MaxCount: rules.ChallengesPerEmailPerHour})
	if err != nil {
		return fmt.Errorf("count challenges for this address: %w", err)
	}
	if counted > 0 {
		return nil
	}
	if ipKey != "" {
		if err := q.RefundRateWindow(ctx, sqlc.RefundRateWindowParams{ProjectID: rules.ProjectID, Key: ipKey, WindowStart: window}); err != nil {
			return fmt.Errorf("refund the IP address's challenge: %w", err)
		}
	}
	return limited("this address", rules.ChallengesPerEmailPerHour)
}

func (g *Guard) CheckDomain(rules sqlc.AbuseRule, email string) error {
	domain := mail.AddressDomain(email)
	notAllowed := func(why string) error {
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_NOT_ALLOWED, "%s %s", domain, why)
	}
	if len(rules.AllowedEmailDomains) > 0 && !mail.InDomains(domain, rules.AllowedEmailDomains) {
		return notAllowed("is not on this project's list of allowed email domains")
	}
	if mail.InDomains(domain, rules.BlockedEmailDomains) {
		return notAllowed("is blocked by this project")
	}
	if rules.BlockDisposableEmails && g.Disposable(domain) {
		return notAllowed("is a disposable email domain")
	}
	return nil
}

func (g *Guard) Disposable(domain string) bool {
	for {
		if _, ok := g.disposable[domain]; ok {
			return true
		}
		_, parent, found := strings.Cut(domain, ".")
		if !found || !strings.Contains(parent, ".") {
			return false
		}
		domain = parent
	}
}

// CheckCaptcha spends a CAPTCHA token at its provider, so it runs with no transaction open.
func (g *Guard) CheckCaptcha(ctx context.Context, rules sqlc.AbuseRule, ip *netip.Addr, token string) error {
	if token == "" {
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CAPTCHA_REQUIRED,
			"this project requires a %s token with publishable-key challenges", rules.CaptchaProvider)
	}
	secretBytes, err := g.keys.Open(CaptchaPurpose, rules.CaptchaSecretEncrypted)
	if err != nil {
		return fmt.Errorf("open CAPTCHA secret: %w", err)
	}
	ok, err := g.captcha.Verify(ctx, captcha.Provider(rules.CaptchaProvider), string(secretBytes), token, ip)
	if err != nil {
		return err
	}
	if !ok {
		return apierr.New(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_CAPTCHA_FAILED, "the CAPTCHA token was not accepted")
	}
	return nil
}
