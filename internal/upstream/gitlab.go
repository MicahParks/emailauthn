package upstream

import (
	"context"
	"strings"
)

const gitlabDefault = "https://gitlab.com"

type gitlab struct{}

func baseOf(p Provider) string {
	if p.Settings.BaseURI == "" {
		return gitlabDefault
	}
	return strings.TrimSuffix(p.Settings.BaseURI, "/")
}

func (gitlab) authorization(p Provider) (authorization, error) {
	return authorization{endpoint: baseOf(p) + "/oauth/authorize", scopes: []string{"openid", "email"}, nonce: true}, nil
}

func (gitlab) exchange(ctx context.Context, s *Service, p Provider, callback, code string, secrets Secrets) (Identity, error) {
	claims, err := s.oidcCode(ctx, p, callback, code, secrets, oidcExchange{client: s.issuers, issuer: baseOf(p)})
	if err != nil {
		return Identity{}, err
	}
	return identityOf(claims, claimTrue(claims, "email_verified")), nil
}
