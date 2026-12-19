package signing

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Algorithm string

const (
	RS256 Algorithm = "RS256"
	ES256 Algorithm = "ES256"
	EdDSA Algorithm = "EdDSA"
)

const (
	TypeAccess  = "at+jwt"
	TypeIDToken = "JWT"
)

var Algorithms = []Algorithm{RS256, ES256, EdDSA}

var ErrInvalidToken = errors.New("token is invalid")

type Key struct {
	ID        string
	Algorithm Algorithm
	Signer    crypto.Signer
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	Crv string `json:"crv,omitempty"`
	X   string `json:"x,omitempty"`
	Y   string `json:"y,omitempty"`
	N   string `json:"n,omitempty"`
	E   string `json:"e,omitempty"`
}

func Generate(alg Algorithm, kid string) (privateDER, publicJWK []byte, err error) {
	var signer crypto.Signer
	switch alg {
	case RS256:
		signer, err = rsa.GenerateKey(rand.Reader, 2048)
	case ES256:
		signer, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case EdDSA:
		_, signer, err = ed25519.GenerateKey(rand.Reader)
	default:
		return nil, nil, fmt.Errorf("signing algorithm %q is not RS256, ES256, or EdDSA", alg)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("generate %s key: %w", alg, err)
	}
	privateDER, err = x509.MarshalPKCS8PrivateKey(signer)
	if err != nil {
		return nil, nil, fmt.Errorf("encode %s key: %w", alg, err)
	}
	publicJWK, err = marshalJWK(alg, kid, signer.Public())
	return privateDER, publicJWK, err
}

func marshalJWK(alg Algorithm, kid string, public crypto.PublicKey) ([]byte, error) {
	out := jwk{Kid: kid, Use: "sig", Alg: string(alg)}
	switch pub := public.(type) {
	case *rsa.PublicKey:
		out.Kty = "RSA"
		out.N = base64.RawURLEncoding.EncodeToString(pub.N.Bytes())
		out.E = base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes())
	case ed25519.PublicKey:
		out.Kty = "OKP"
		out.Crv = "Ed25519"
		out.X = base64.RawURLEncoding.EncodeToString(pub)
	case *ecdsa.PublicKey:
		if pub.Curve != elliptic.P256() {
			return nil, errors.New("ECDSA key is not on P-256")
		}
		point, err := pub.Bytes()
		if err != nil {
			return nil, fmt.Errorf("encode ECDSA public key: %w", err)
		}
		out.Kty = "EC"
		out.Crv = "P-256"
		out.X = base64.RawURLEncoding.EncodeToString(point[1:33])
		out.Y = base64.RawURLEncoding.EncodeToString(point[33:])
	default:
		return nil, fmt.Errorf("public key type %T has no JWK form here", public)
	}
	return json.Marshal(out)
}

func ParsePrivate(kid string, alg Algorithm, der []byte) (Key, error) {
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return Key{}, fmt.Errorf("parse signing key %s: %w", kid, err)
	}
	signer, ok := parsed.(crypto.Signer)
	if !ok {
		return Key{}, fmt.Errorf("signing key %s is a %T, which cannot sign", kid, parsed)
	}
	return Key{ID: kid, Algorithm: alg, Signer: signer}, nil
}

func ParsePublicJWK(raw []byte) (crypto.PublicKey, error) {
	var in jwk
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("parse JWK: %w", err)
	}
	switch in.Kty {
	case "RSA":
		n, errN := base64.RawURLEncoding.DecodeString(in.N)
		e, errE := base64.RawURLEncoding.DecodeString(in.E)
		if err := errors.Join(errN, errE); err != nil {
			return nil, fmt.Errorf("decode RSA JWK: %w", err)
		}
		return &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}, nil
	case "OKP":
		x, err := base64.RawURLEncoding.DecodeString(in.X)
		if err != nil || in.Crv != "Ed25519" || len(x) != ed25519.PublicKeySize {
			return nil, errors.New("decode Ed25519 JWK: malformed x or a curve other than Ed25519")
		}
		return ed25519.PublicKey(x), nil
	case "EC":
		x, errX := base64.RawURLEncoding.DecodeString(in.X)
		y, errY := base64.RawURLEncoding.DecodeString(in.Y)
		if err := errors.Join(errX, errY); err != nil || in.Crv != "P-256" || len(x) != 32 || len(y) != 32 {
			return nil, errors.New("decode EC JWK: malformed x or y, or a curve other than P-256")
		}
		public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
		if err != nil {
			return nil, fmt.Errorf("decode EC JWK: %w", err)
		}
		return public, nil
	default:
		return nil, fmt.Errorf("JWK key type %q is not RSA, OKP, or EC", in.Kty)
	}
}

func method(alg Algorithm) (jwt.SigningMethod, error) {
	switch alg {
	case RS256:
		return jwt.SigningMethodRS256, nil
	case ES256:
		return jwt.SigningMethodES256, nil
	case EdDSA:
		return jwt.SigningMethodEdDSA, nil
	}
	return nil, fmt.Errorf("signing algorithm %q is not RS256, ES256, or EdDSA", alg)
}

func Sign(key Key, typ string, claims map[string]any) (string, error) {
	m, err := method(key.Algorithm)
	if err != nil {
		return "", err
	}
	token := jwt.NewWithClaims(m, jwt.MapClaims(claims))
	token.Header["kid"] = key.ID
	token.Header["typ"] = typ
	signed, err := token.SignedString(key.Signer)
	if err != nil {
		return "", fmt.Errorf("sign token with %s: %w", key.ID, err)
	}
	return signed, nil
}

func Verify(token, issuer, typ string, now time.Time, lookup func(kid string) (crypto.PublicKey, bool)) (map[string]any, error) {
	return verify(token, typ, lookup, jwt.WithIssuer(issuer), jwt.WithExpirationRequired(), jwt.WithTimeFunc(func() time.Time { return now }))
}

func VerifyIgnoringExpiry(token, issuer, typ string, lookup func(kid string) (crypto.PublicKey, bool)) (map[string]any, error) {
	claims, err := verify(token, typ, lookup, jwt.WithoutClaimsValidation())
	if err != nil {
		return nil, err
	}
	if got, _ := claims["iss"].(string); got != issuer {
		return nil, fmt.Errorf("%w: issuer %q is not %q", ErrInvalidToken, got, issuer)
	}
	return claims, nil
}

func verify(token, typ string, lookup func(kid string) (crypto.PublicKey, bool), options ...jwt.ParserOption) (map[string]any, error) {
	claims := jwt.MapClaims{}
	methods := make([]string, len(Algorithms))
	for i, alg := range Algorithms {
		methods[i] = string(alg)
	}
	parsed, err := jwt.NewParser(append(options, jwt.WithValidMethods(methods))...).ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		if got, _ := t.Header["typ"].(string); !strings.EqualFold(got, typ) {
			return nil, fmt.Errorf("type %q is not %q", got, typ)
		}
		kid, _ := t.Header["kid"].(string)
		public, ok := lookup(kid)
		if !ok {
			return nil, fmt.Errorf("no published key %q", kid)
		}
		return public, nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	if !parsed.Valid {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
