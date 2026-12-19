package oauth

import (
	"context"
	"crypto"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/signing"
)

const (
	assertionType        = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"
	maxAssertionLifetime = 5 * time.Minute
	assertionLeeway      = 30 * time.Second
	maxJTILength         = 256
	maxKeySetBytes       = 64 << 10
	keySetRefetchAfter   = time.Minute
)

var assertionAlgorithms = []string{"RS256", "PS256", "ES256", "EdDSA"}

type verifierKey struct {
	public crypto.PublicKey
	alg    string
}

type keySet map[string]verifierKey

func parseKeySet(raw []byte) (keySet, error) {
	var set struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal(raw, &set); err != nil {
		return nil, fmt.Errorf("parse key set: %w", err)
	}
	keys := keySet{}
	for _, key := range set.Keys {
		var meta struct {
			Kid string `json:"kid"`
			Use string `json:"use"`
			Alg string `json:"alg"`
		}
		if err := json.Unmarshal(key, &meta); err != nil || (meta.Use != "" && meta.Use != "sig") {
			continue
		}
		public, err := signing.ParsePublicJWK(key)
		if err != nil {
			continue
		}
		keys[meta.Kid] = verifierKey{public: public, alg: meta.Alg}
	}
	if len(keys) == 0 {
		return nil, errors.New("the key set has no RSA, P-256, or Ed25519 signing key")
	}
	return keys, nil
}

func (k keySet) lookup(kid string) (verifierKey, bool) {
	if key, ok := k[kid]; ok {
		return key, true
	}
	if kid == "" && len(k) == 1 {
		for _, key := range k {
			return key, true
		}
	}
	return verifierKey{}, false
}

func (k keySet) verifier(kid, alg string) (crypto.PublicKey, error) {
	key, ok := k.lookup(kid)
	if !ok {
		return nil, fmt.Errorf("the client's key set has no key %q", kid)
	}
	if key.alg != "" && key.alg != alg {
		return nil, fmt.Errorf("the client's key %q is for %s, not %s", kid, key.alg, alg)
	}
	return key.public, nil
}

func (c *Clients) keys(ctx context.Context, client Client, kid string) (keySet, error) {
	if client.JWKSURI == "" {
		return parseKeySet(client.JWKS)
	}
	now := c.Now()
	c.mu.Lock()
	cached, ok := c.keySets[client.JWKSURI]
	c.mu.Unlock()
	if ok && cached.expires.After(now) {
		if _, found := cached.keys.lookup(kid); found || now.Sub(cached.fetched) < keySetRefetchAfter {
			return cached.keys, nil
		}
	}
	body, ttl, err := c.getJSON(ctx, "key set", client.JWKSURI, maxKeySetBytes)
	if err != nil {
		return nil, err
	}
	keys, err := parseKeySet(body)
	if err != nil {
		return nil, &ClientError{Message: "the client's key set at " + client.JWKSURI + " is not usable", Cause: err}
	}
	c.mu.Lock()
	store(c.keySets, client.JWKSURI, cachedKeys{keys: keys, fetched: now, expires: now.Add(max(ttl, keySetRefetchAfter))}, now,
		func(e cachedKeys) time.Time { return e.expires })
	c.mu.Unlock()
	return keys, nil
}

func invalidClient(description string) *tokenError {
	return &tokenError{code: "invalid_client", description: description}
}

func (s *Server) TokenEndpoint() string {
	return s.PublicURL + "/api" + tokenPath
}

func (s *Server) assertionAudiences() []string {
	return []string{s.Issuer(), s.TokenEndpoint(), s.PublicURL + "/api" + revokePath}
}

func (s *Server) authenticateClient(ctx context.Context, r *http.Request, method, clientID string) error {
	assertion := r.PostFormValue("client_assertion")
	if method != AuthPrivateKeyJWT {
		if assertion != "" {
			return invalidClient("this client is public: send no client_assertion")
		}
		return nil
	}
	client, err := s.Clients.Get(ctx, clientID)
	if clientErr, ok := errors.AsType[*ClientError](err); ok {
		return invalidClient(clientErr.Message)
	}
	if err != nil {
		return err
	}
	if client.AuthMethod != AuthPrivateKeyJWT {
		return invalidClient("this client connected with private_key_jwt, and its metadata document no longer names it")
	}
	if r.PostFormValue("client_assertion_type") != assertionType || assertion == "" {
		return invalidClient("this client authenticates with private_key_jwt: send client_assertion_type " + assertionType + " and a client_assertion")
	}
	now := s.Now()
	var claims jwt.RegisteredClaims
	_, err = jwt.NewParser(
		jwt.WithValidMethods(assertionAlgorithms),
		jwt.WithIssuer(client.ID),
		jwt.WithSubject(client.ID),
		jwt.WithAudience(s.assertionAudiences()...),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(assertionLeeway),
		jwt.WithTimeFunc(func() time.Time { return now }),
	).ParseWithClaims(assertion, &claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		keys, err := s.Clients.keys(ctx, client, kid)
		if err != nil {
			return nil, err
		}
		return keys.verifier(kid, t.Method.Alg())
	})
	if clientErr, ok := errors.AsType[*ClientError](err); ok {
		return invalidClient(clientErr.Message)
	}
	if err != nil {
		return invalidClient("the client_assertion is invalid: " + err.Error())
	}
	expires := claims.ExpiresAt.Time
	switch {
	case expires.Sub(now) > maxAssertionLifetime:
		return invalidClient("the client_assertion must expire within 5 minutes")
	case claims.ID == "" || len(claims.ID) > maxJTILength:
		return invalidClient("the client_assertion needs a jti of at most 256 characters")
	}
	fresh, err := s.DB.UseOauthAssertion(ctx, sqlc.UseOauthAssertionParams{ClientID: client.ID, Jti: claims.ID, ExpiresAt: expires.Add(assertionLeeway)})
	if err != nil {
		return fmt.Errorf("record client assertion: %w", err)
	}
	if fresh == 0 {
		return invalidClient("this client_assertion was already used")
	}
	return nil
}
