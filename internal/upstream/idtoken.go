package upstream

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
)

var signingMethods = []string{"RS256", "RS384", "RS512", "PS256", "PS384", "PS512", "ES256", "ES384", "ES512", "EdDSA"}

type discovery struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	JWKSURI               string   `json:"jwks_uri"`
	TokenAuthMethods      []string `json:"token_endpoint_auth_methods_supported"`
}

func (d discovery) auth() clientAuth {
	if len(d.TokenAuthMethods) == 0 || slices.Contains(d.TokenAuthMethods, "client_secret_basic") || !slices.Contains(d.TokenAuthMethods, "client_secret_post") {
		return authBasic
	}
	return authPost
}

func (d discovery) size() int {
	n := len(d.Issuer) + len(d.AuthorizationEndpoint) + len(d.TokenEndpoint) + len(d.JWKSURI)
	for _, m := range d.TokenAuthMethods {
		n += len(m) + 16
	}
	return n
}

func (s *Service) checkURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("%q is not an absolute URL", raw)
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !s.allowPrivate) {
		return fmt.Errorf("%q must use https", raw)
	}
	return nil
}

func (s *Service) discover(ctx context.Context, client *http.Client, issuer string, fresh bool) (discovery, error) {
	s.mu.Lock()
	cached, ok := s.discovery.get(issuer)
	s.mu.Unlock()
	if ok && !fresh && s.now().Sub(cached.at) < cacheFor {
		return cached.value, nil
	}
	var doc discovery
	if err := s.getJSON(ctx, client, strings.TrimSuffix(issuer, "/")+"/.well-known/openid-configuration", "", &doc); err != nil {
		return discovery{}, err
	}
	if doc.Issuer != issuer {
		return discovery{}, invalid("the discovery document names the issuer %q, not %q", doc.Issuer, issuer)
	}
	for _, endpoint := range []string{doc.AuthorizationEndpoint, doc.TokenEndpoint, doc.JWKSURI} {
		if err := s.checkURL(endpoint); err != nil {
			return discovery{}, invalid("the discovery document's endpoint %v", err)
		}
	}
	s.mu.Lock()
	s.discovery.put(issuer, doc, doc.size(), s.now())
	s.mu.Unlock()
	return doc, nil
}

func (s *Service) keys(ctx context.Context, client *http.Client, uri, kid string) (keyfunc.Keyfunc, error) {
	s.mu.Lock()
	cached, ok := s.keySets.get(uri)
	s.mu.Unlock()
	if ok {
		age := s.now().Sub(cached.at)
		_, missing := cached.value.Storage().KeyRead(ctx, kid)
		if age < cacheFor && (kid == "" || missing == nil || age < refetchAfter) {
			return cached.value, nil
		}
	}
	var raw json.RawMessage
	if err := s.getJSON(ctx, client, uri, "", &raw); err != nil {
		return nil, err
	}
	keys, err := keyfunc.NewJWKSetJSON(raw)
	if err != nil {
		return nil, invalid("the JWK Set at %s: %v", uri, err)
	}
	s.mu.Lock()
	s.keySets.put(uri, keys, len(raw), s.now())
	s.mu.Unlock()
	return keys, nil
}

type idTokenCheck struct {
	client   *http.Client
	keys     string
	audience string
	nonce    string
	issuer   func(claims jwt.MapClaims) error
}

func exactIssuer(issuers ...string) func(jwt.MapClaims) error {
	return func(claims jwt.MapClaims) error {
		iss, _ := claims["iss"].(string)
		if !slices.Contains(issuers, iss) {
			return invalid("the ID token's issuer is %q", iss)
		}
		return nil
	}
}

func (s *Service) idToken(ctx context.Context, raw string, c idTokenCheck) (jwt.MapClaims, error) {
	if raw == "" {
		return nil, invalid("the token response carried no id_token")
	}
	header, _, err := jwt.NewParser().ParseUnverified(raw, jwt.MapClaims{})
	if err != nil {
		return nil, invalid("the ID token does not parse: %v", err)
	}
	kid, _ := header.Header["kid"].(string)
	keys, err := s.keys(ctx, c.client, c.keys, kid)
	if err != nil {
		return nil, err
	}
	parser := jwt.NewParser(
		jwt.WithValidMethods(signingMethods),
		jwt.WithAudience(c.audience),
		jwt.WithExpirationRequired(),
		jwt.WithIssuedAt(),
		jwt.WithLeeway(time.Minute),
		jwt.WithTimeFunc(s.now),
	)
	claims := jwt.MapClaims{}
	if _, err := parser.ParseWithClaims(raw, claims, keys.KeyfuncCtx(ctx)); err != nil {
		return nil, invalid("the ID token is not valid: %v", err)
	}
	if err := c.issuer(claims); err != nil {
		return nil, err
	}
	if _, ok := claims["iat"]; !ok {
		return nil, invalid("the ID token has no iat")
	}
	if c.nonce != "" {
		if nonce, _ := claims["nonce"].(string); nonce != c.nonce {
			return nil, invalid("the ID token's nonce is not this flow's")
		}
	}
	if azp, ok := claims["azp"].(string); ok && azp != c.audience {
		return nil, invalid("the ID token was issued to %q", azp)
	}
	return claims, nil
}

func claimString(claims map[string]any, key string) string {
	switch v := claims[key].(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case float64:
		return fmt.Sprintf("%.0f", v)
	}
	return ""
}

func claimTrue(claims map[string]any, key string) bool {
	switch v := claims[key].(type) {
	case bool:
		return v
	case string:
		return v == "true"
	}
	return false
}

func identityOf(claims jwt.MapClaims, verified bool) Identity {
	return Identity{
		Subject:       claimString(claims, "sub"),
		Email:         claimString(claims, "email"),
		EmailVerified: verified,
		Claims:        claims,
	}
}

type oidcExchange struct {
	client  *http.Client
	issuer  string
	issuers []string
}

func (s *Service) oidcCode(ctx context.Context, p Provider, callback, code string, secrets Secrets, x oidcExchange) (jwt.MapClaims, error) {
	doc, err := s.discover(ctx, x.client, x.issuer, false)
	if err != nil {
		return nil, err
	}
	tok, err := s.token(ctx, tokenRequest{
		client:   x.client,
		endpoint: doc.TokenEndpoint,
		auth:     doc.auth(),
		clientID: p.ClientID,
		secret:   p.ClientSecret,
		callback: callback,
		code:     code,
		verifier: secrets.Verifier,
	})
	if err != nil {
		return nil, err
	}
	issuers := x.issuers
	if len(issuers) == 0 {
		issuers = []string{x.issuer}
	}
	return s.idToken(ctx, tok.IDToken, idTokenCheck{
		client:   x.client,
		keys:     doc.JWKSURI,
		audience: p.ClientID,
		nonce:    secrets.Nonce,
		issuer:   exactIssuer(issuers...),
	})
}
