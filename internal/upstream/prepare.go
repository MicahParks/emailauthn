package upstream

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/MicahParks/emailauthn/internal/egress"
)

const (
	maxClientID     = 255
	maxClientSecret = 8 << 10
	maxScopes       = 20
)

var (
	appleID = regexp.MustCompile(`^[A-Z0-9]{10}$`)
	scope   = regexp.MustCompile(`^[\x21\x23-\x5B\x5D-\x7E]{1,128}$`)
)

type SettingsError struct {
	msg string
}

func (e *SettingsError) Error() string {
	return e.msg
}

func badSettings(format string, args ...any) error {
	return &SettingsError{msg: fmt.Sprintf(format, args...)}
}

type IssuerError struct {
	err error
}

func (e *IssuerError) Error() string {
	if errors.Is(e.err, egress.ErrPrivateAddress) {
		return "the issuer is not at a public address (it is private, loopback, link-local, shared, or another special-purpose range); set EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS=true on the server to allow it"
	}
	return "the issuer's discovery document could not be used: " + e.err.Error()
}

func (e *IssuerError) Unwrap() error {
	return e.err
}

func (s *Service) Prepare(ctx context.Context, p Provider) (Settings, error) {
	if p.ClientID == "" || len(p.ClientID) > maxClientID {
		return Settings{}, badSettings("client_id is required, at most %d characters", maxClientID)
	}
	if p.ClientSecret == "" || len(p.ClientSecret) > maxClientSecret {
		return Settings{}, badSettings("client_secret is required, at most %d bytes", maxClientSecret)
	}
	in := p.Settings
	switch p.Kind {
	case KindGoogle, KindGitHub, KindDiscord:
		return Settings{}, nil
	case KindApple:
		if !appleID.MatchString(in.TeamID) || !appleID.MatchString(in.KeyID) {
			return Settings{}, badSettings("apple.team_id and apple.key_id are the 10-character IDs from Apple's developer account")
		}
		if _, err := ParseAppleKey(p.ClientSecret); err != nil {
			return Settings{}, badSettings("%v", err)
		}
		return Settings{TeamID: in.TeamID, KeyID: in.KeyID}, nil
	case KindMicrosoft:
		out := Settings{Tenant: tenantOf(p)}
		if !microsoftTenant.MatchString(out.Tenant) {
			return Settings{}, badSettings("microsoft.tenant %q is not a tenant ID, a domain, common, organizations, or consumers", out.Tenant)
		}
		return out, nil
	case KindGitLab:
		out := Settings{BaseURI: baseOf(p)}
		if err := s.issuerURL(out.BaseURI); err != nil {
			return Settings{}, badSettings("gitlab.base_uri: %v", err)
		}
		if _, err := s.discover(ctx, s.issuers, out.BaseURI, true); err != nil {
			return Settings{}, &IssuerError{err: err}
		}
		return out, nil
	case KindOIDC:
		out := Settings{Issuer: in.Issuer, TrustUnverifiedEmail: in.TrustUnverifiedEmail}
		if err := s.issuerURL(in.Issuer); err != nil {
			return Settings{}, badSettings("oidc.issuer: %v", err)
		}
		for _, sc := range in.Scopes {
			if !scope.MatchString(sc) {
				return Settings{}, badSettings("oidc.scopes: %q is not a scope", sc)
			}
			if sc != "openid" && sc != "email" && !slices.Contains(out.Scopes, sc) {
				out.Scopes = append(out.Scopes, sc)
			}
		}
		if len(out.Scopes) > maxScopes {
			return Settings{}, badSettings("oidc.scopes: at most %d", maxScopes)
		}
		doc, err := s.discover(ctx, s.issuers, in.Issuer, true)
		if err != nil {
			return Settings{}, &IssuerError{err: err}
		}
		out.AuthorizationEndpoint = doc.AuthorizationEndpoint
		return out, nil
	}
	return Settings{}, badSettings("kind %q is not a social provider kind", p.Kind)
}

func (s *Service) issuerURL(raw string) error {
	if err := s.checkURL(raw); err != nil {
		return err
	}
	u, _ := url.Parse(raw)
	if u.RawQuery != "" || strings.HasSuffix(raw, "?") {
		return fmt.Errorf("%q has a query; an issuer cannot", raw)
	}
	return nil
}
