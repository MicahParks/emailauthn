package upstream

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	appleIssuer      = "https://appleid.apple.com"
	appleAuthorize   = "https://appleid.apple.com/auth/authorize"
	appleToken       = "https://appleid.apple.com/auth/token"
	appleKeys        = "https://appleid.apple.com/auth/keys"
	appleRelayDomain = "@privaterelay.appleid.com"
	appleSecretLife  = 5 * time.Minute
)

type apple struct{}

func (apple) authorization(Provider) (authorization, error) {
	return authorization{
		endpoint: appleAuthorize,
		scopes:   []string{"email"},
		nonce:    true,
		noPKCE:   true,
		extra:    url.Values{"response_mode": {"form_post"}},
	}, nil
}

func (apple) exchange(ctx context.Context, s *Service, p Provider, callback, code string, secrets Secrets) (Identity, error) {
	clientSecret, err := AppleClientSecret(p, s.now())
	if err != nil {
		return Identity{}, err
	}
	tok, err := s.token(ctx, tokenRequest{
		client:   s.fixed,
		endpoint: appleToken,
		auth:     authPost,
		clientID: p.ClientID,
		secret:   clientSecret,
		callback: callback,
		code:     code,
	})
	if err != nil {
		return Identity{}, err
	}
	claims, err := s.idToken(ctx, tok.IDToken, idTokenCheck{
		client:   s.fixed,
		keys:     appleKeys,
		audience: p.ClientID,
		nonce:    secrets.Nonce,
		issuer:   exactIssuer(appleIssuer),
	})
	if err != nil {
		return Identity{}, err
	}
	email := claimString(claims, "email")
	verified := claimTrue(claims, "email_verified") || strings.HasSuffix(strings.ToLower(email), appleRelayDomain)
	return identityOf(claims, verified), nil
}

func ParseAppleKey(pemText string) (*ecdsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(strings.TrimSpace(pemText)))
	if block == nil {
		return nil, errors.New("the client secret is not a PEM block; paste the whole .p8 file Apple gave you")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("the .p8 key does not parse: %w", err)
	}
	ec, ok := key.(*ecdsa.PrivateKey)
	if !ok || ec.Curve != elliptic.P256() {
		return nil, errors.New("the .p8 key is not a P-256 key")
	}
	return ec, nil
}

func AppleClientSecret(p Provider, now time.Time) (string, error) {
	key, err := ParseAppleKey(p.ClientSecret)
	if err != nil {
		return "", err
	}
	token := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.RegisteredClaims{
		Issuer:    p.Settings.TeamID,
		Subject:   p.ClientID,
		Audience:  jwt.ClaimStrings{appleIssuer},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(appleSecretLife)),
	})
	token.Header["kid"] = p.Settings.KeyID
	signed, err := token.SignedString(key)
	if err != nil {
		return "", fmt.Errorf("sign the Apple client secret: %w", err)
	}
	return signed, nil
}
