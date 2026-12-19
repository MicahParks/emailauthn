package upstream

import (
	"context"
	"errors"
)

type oidc struct{}

func (oidc) authorization(p Provider) (authorization, error) {
	if p.Settings.AuthorizationEndpoint == "" {
		return authorization{}, errors.New("the provider has no authorization endpoint; save it again so its discovery document is read")
	}
	return authorization{endpoint: p.Settings.AuthorizationEndpoint, scopes: oidcScopes(p.Settings.Scopes), nonce: true}, nil
}

func oidcScopes(extra []string) []string {
	scopes := []string{"openid", "email"}
	for _, s := range extra {
		if s != "openid" && s != "email" {
			scopes = append(scopes, s)
		}
	}
	return scopes
}

func (oidc) exchange(ctx context.Context, s *Service, p Provider, callback, code string, secrets Secrets) (Identity, error) {
	claims, err := s.oidcCode(ctx, p, callback, code, secrets, oidcExchange{client: s.issuers, issuer: p.Settings.Issuer})
	if err != nil {
		return Identity{}, err
	}
	return identityOf(claims, claimTrue(claims, "email_verified") || p.Settings.TrustUnverifiedEmail), nil
}
