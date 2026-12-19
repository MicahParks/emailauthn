package upstream

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

const (
	microsoftHost           = "https://login.microsoftonline.com/"
	microsoftConsumerTenant = "9188040d-6c67-4c5b-b112-36a304b66dad"
	microsoftDefaultTenant  = "common"
)

var (
	microsoftTenant = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,62}[A-Za-z0-9]$`)
	guid            = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

type microsoft struct{}

func tenantOf(p Provider) string {
	if p.Settings.Tenant == "" {
		return microsoftDefaultTenant
	}
	return strings.ToLower(p.Settings.Tenant)
}

func (microsoft) authorization(p Provider) (authorization, error) {
	tenant := tenantOf(p)
	if !microsoftTenant.MatchString(tenant) {
		return authorization{}, fmt.Errorf("the tenant %q is not a tenant ID, a domain, common, organizations, or consumers", tenant)
	}
	return authorization{
		endpoint: microsoftHost + tenant + "/oauth2/v2.0/authorize",
		scopes:   []string{"openid", "email", "profile"},
		nonce:    true,
	}, nil
}

func (microsoft) exchange(ctx context.Context, s *Service, p Provider, callback, code string, secrets Secrets) (Identity, error) {
	tenant := tenantOf(p)
	tok, err := s.token(ctx, tokenRequest{
		client:   s.fixed,
		endpoint: microsoftHost + tenant + "/oauth2/v2.0/token",
		auth:     authPost,
		clientID: p.ClientID,
		secret:   p.ClientSecret,
		callback: callback,
		code:     code,
		verifier: secrets.Verifier,
	})
	if err != nil {
		return Identity{}, err
	}
	claims, err := s.idToken(ctx, tok.IDToken, idTokenCheck{
		client:   s.fixed,
		keys:     microsoftHost + tenant + "/discovery/v2.0/keys",
		audience: p.ClientID,
		nonce:    secrets.Nonce,
		issuer:   microsoftIssuer(tenant),
	})
	if err != nil {
		return Identity{}, err
	}
	tid, oid := claimString(claims, "tid"), claimString(claims, "oid")
	if oid == "" {
		return Identity{}, invalid("the ID token has no oid; the profile scope carries it")
	}
	id := identityOf(claims, tid == microsoftConsumerTenant || claimTrue(claims, "xms_edov"))
	id.Subject = tid + ":" + oid
	return id, nil
}

func microsoftIssuer(tenant string) func(jwt.MapClaims) error {
	return func(claims jwt.MapClaims) error {
		tid := claimString(claims, "tid")
		if !guid.MatchString(tid) {
			return invalid("the ID token's tid %q is not a tenant ID", tid)
		}
		if iss := claimString(claims, "iss"); iss != microsoftHost+tid+"/v2.0" {
			return invalid("the ID token's issuer %q does not match its tenant %s", iss, tid)
		}
		switch {
		case guid.MatchString(tenant) && tid != tenant:
			return invalid("the ID token is from tenant %s, not %s", tid, tenant)
		case tenant == "consumers" && tid != microsoftConsumerTenant:
			return invalid("the ID token is from tenant %s, not a personal Microsoft account", tid)
		case tenant == "organizations" && tid == microsoftConsumerTenant:
			return invalid("the ID token is from a personal Microsoft account; this provider takes work and school accounts")
		}
		return nil
	}
}
