package admin

import (
	"context"
	"fmt"
	"slices"
	"strings"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/abuse"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/captcha"
	"github.com/MicahParks/emailauthn/internal/mail"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/field"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/wire"
)

const (
	maxDomainRules  = 200
	maxHourlyLimit  = 10000
	maxCaptchaField = 500
)

type AbuseRulesServer struct {
	adminv1connect.UnimplementedAbuseRulesServiceHandler
	Deps *Deps
}

var _ adminv1connect.AbuseRulesServiceHandler = (*AbuseRulesServer)(nil)

func (s *AbuseRulesServer) wire(r sqlc.AbuseRule) (*adminv1.AbuseRules, error) {
	secret := ""
	if len(r.CaptchaSecretEncrypted) > 0 {
		plain, err := s.Deps.Identities.Keys().Open(abuse.CaptchaPurpose, r.CaptchaSecretEncrypted)
		if err != nil {
			return nil, fmt.Errorf("open the CAPTCHA secret: %w", err)
		}
		secret = string(plain)
	}
	return wire.AdminAbuseRules(r, secret), nil
}

func (s *AbuseRulesServer) GetAbuseRules(ctx context.Context, req *adminv1.GetAbuseRulesRequest) (*adminv1.GetAbuseRulesResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.AbuseRules, "name", req.GetName(), Viewer, false)
	if err != nil {
		return nil, err
	}
	rules, err := s.Deps.DB.GetAbuseRules(ctx, scope.Project.ID)
	if err != nil {
		return nil, fmt.Errorf("load abuse rules: %w", err)
	}
	out, err := s.wire(rules)
	if err != nil {
		return nil, err
	}
	return adminv1.GetAbuseRulesResponse_builder{AbuseRules: out}.Build(), nil
}

func abuseRulesTarget(scope Scope) securitylog.Target {
	return securitylog.Target{Type: "abuse_rules", Resource: resource.Format(resource.AbuseRules, scope.Project.ID)}
}

func lockAbuseRules(ctx context.Context, q *sqlc.Queries, scope Scope, etag string) (sqlc.AbuseRule, error) {
	current, err := q.GetAbuseRulesForUpdate(ctx, scope.Project.ID)
	if err != nil {
		return sqlc.AbuseRule{}, fmt.Errorf("lock abuse rules: %w", err)
	}
	return current, checkEtag("abuse rules", etag, current.UpdatedAt)
}

func normalizeDomains(raw []string, path string) ([]string, error) {
	if len(raw) > maxDomainRules {
		return nil, apierr.InvalidArgument("%s hold at most %d domains", field.Label(path), maxDomainRules)
	}
	out := []string{}
	for _, d := range raw {
		if strings.TrimSpace(d) == "" {
			continue
		}
		domain, ok := mail.NormalizeDomain(d)
		if !ok {
			return nil, apierr.InvalidArgument("%q is not a domain", strings.TrimSpace(d))
		}
		if !slices.Contains(out, domain) {
			out = append(out, domain)
		}
	}
	return out, nil
}

func hourly(value int32, what string) (*int32, error) {
	if value < 0 || value > maxHourlyLimit {
		return nil, apierr.InvalidArgument("the hourly limit %s must be between 0, which turns it off, and %d", what, maxHourlyLimit)
	}
	return &value, nil
}

func (s *AbuseRulesServer) abuseRulesChange(in *adminv1.AbuseRules, paths []string, current sqlc.AbuseRule) (sqlc.UpdateAbuseRulesParams, error) {
	params := sqlc.UpdateAbuseRulesParams{ProjectID: current.ProjectID}
	provider := captcha.Provider(current.CaptchaProvider)
	secretSet := len(current.CaptchaSecretEncrypted) > 0
	siteKey := current.CaptchaSiteKey
	var err error
	for _, path := range paths {
		switch path {
		case "challenges_per_email_per_hour":
			params.ChallengesPerEmailPerHour, err = hourly(in.GetChallengesPerEmailPerHour(), "per email address")
		case "challenges_per_ip_per_hour":
			params.ChallengesPerIpPerHour, err = hourly(in.GetChallengesPerIpPerHour(), "per IP address")
		case "failed_sign_ins_per_ip_per_hour":
			params.FailedSignInsPerIpPerHour, err = hourly(in.GetFailedSignInsPerIpPerHour(), "of failed sign-ins per IP address")
		case "allowed_email_domains":
			params.AllowedEmailDomains, err = normalizeDomains(in.GetAllowedEmailDomains(), path)
		case "blocked_email_domains":
			params.BlockedEmailDomains, err = normalizeDomains(in.GetBlockedEmailDomains(), path)
		case "block_disposable_emails":
			params.BlockDisposableEmails = field.Masked(paths, path, in.GetBlockDisposableEmails())
		case "captcha_provider":
			provider = captcha.Provider(wire.EnumText(in.GetCaptchaProvider()))
			if !captcha.Valid(provider) {
				return params, apierr.InvalidArgument("captcha_provider is required: none, turnstile, recaptcha, or hcaptcha")
			}
			text := string(provider)
			params.CaptchaProvider = &text
		case "captcha_site_key":
			siteKey = strings.TrimSpace(in.GetCaptchaSiteKey())
			if len(siteKey) > maxCaptchaField || strings.ContainsAny(siteKey, " \t\r\n") {
				return params, apierr.InvalidArgument("the CAPTCHA site key is one token of at most %d characters", maxCaptchaField)
			}
			params.CaptchaSiteKey = &siteKey
		case "captcha_secret":
			params.SetCaptchaSecret, secretSet, params.CaptchaSecretEncrypted = true, in.GetCaptchaSecret() != "", nil
			if secretSet {
				params.CaptchaSecretEncrypted, err = s.Deps.Identities.Keys().Seal(abuse.CaptchaPurpose, []byte(in.GetCaptchaSecret()))
			}
		}
		if err != nil {
			return params, err
		}
	}
	switch {
	case provider == captcha.None:
		params.SetCaptchaSecret, params.CaptchaSecretEncrypted = true, nil
	case captcha.Provider(current.CaptchaProvider) != provider && secretSet && !params.SetCaptchaSecret:
		return params, apierr.InvalidArgument("captcha_secret is required when captcha_provider changes: a stored CAPTCHA secret is never sent to a provider it was not entered for")
	case !secretSet:
		return params, apierr.InvalidArgument("a CAPTCHA secret is required when a CAPTCHA provider is set")
	case siteKey == "" && slices.ContainsFunc(paths, func(p string) bool { return strings.HasPrefix(p, "captcha_") }):
		return params, apierr.InvalidArgument("a CAPTCHA site key is required when a CAPTCHA provider is set: browsers show the widget with it")
	}
	return params, nil
}

func (s *AbuseRulesServer) UpdateAbuseRules(ctx context.Context, req *adminv1.UpdateAbuseRulesRequest) (*adminv1.UpdateAbuseRulesResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.AbuseRules, "abuse_rules.name", req.GetAbuseRules().GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	paths := req.GetUpdateMask().GetPaths()
	if err := field.RequireMask(paths, "challenges_per_email_per_hour", "challenges_per_ip_per_hour", "allowed_email_domains",
		"blocked_email_domains", "block_disposable_emails", "captcha_provider", "captcha_secret", "captcha_site_key",
		"failed_sign_ins_per_ip_per_hour"); err != nil {
		return nil, err
	}
	var updated sqlc.AbuseRule
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		current, err := lockAbuseRules(ctx, q, scope, req.GetAbuseRules().GetEtag())
		if err != nil {
			return err
		}
		params, err := s.abuseRulesChange(req.GetAbuseRules(), paths, current)
		if err != nil {
			return err
		}
		updated, err = q.UpdateAbuseRules(ctx, params)
		if err != nil {
			return fmt.Errorf("update abuse rules: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_ABUSE_RULES_UPDATED,
			Target: abuseRulesTarget(scope),
			Detail: map[string]any{"fields": paths},
		})
	})
	if err != nil {
		return nil, err
	}
	out, err := s.wire(updated)
	if err != nil {
		return nil, err
	}
	return adminv1.UpdateAbuseRulesResponse_builder{AbuseRules: out}.Build(), nil
}

func (s *AbuseRulesServer) ResetAbuseRules(ctx context.Context, req *adminv1.ResetAbuseRulesRequest) (*adminv1.ResetAbuseRulesResponse, error) {
	scope, _, err := s.Deps.Named(ctx, resource.AbuseRules, "name", req.GetName(), Admin, true)
	if err != nil {
		return nil, err
	}
	var reset sqlc.AbuseRule
	err = s.Deps.DB.Tx(ctx, func(q *sqlc.Queries) error {
		if _, err := lockAbuseRules(ctx, q, scope, req.GetEtag()); err != nil {
			return err
		}
		var err error
		reset, err = q.ResetAbuseRules(ctx, scope.Project.ID)
		if err != nil {
			return fmt.Errorf("reset abuse rules: %w", err)
		}
		return s.Deps.Record(ctx, q, scope, securitylog.Event{
			Type:   emailauthnv1.EventType_EVENT_TYPE_ABUSE_RULES_UPDATED,
			Target: abuseRulesTarget(scope),
			Detail: map[string]any{"change": "reset"},
		})
	})
	if err != nil {
		return nil, err
	}
	out, err := s.wire(reset)
	if err != nil {
		return nil, err
	}
	return adminv1.ResetAbuseRulesResponse_builder{AbuseRules: out}.Build(), nil
}
