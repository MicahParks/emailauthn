package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"

	licensev1 "github.com/MicahParks/emailauthn/gen/emailauthn/license/v1"
)

const KeyPrefix = "EMAILAUTHN-1."

var ErrInvalid = errors.New("the license key is not valid")

var productionKey = mustDecodeKey("5U+amJTWsX0MWs+e0LhNUhqea6q66qGUcJVfVinZmWA=")

func mustDecodeKey(b64 string) ed25519.PublicKey {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		panic("license: embedded public key is malformed")
	}
	return ed25519.PublicKey(raw)
}

type Signer struct {
	key ed25519.PrivateKey
}

func NewSigner(seed string) (*Signer, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(seed))
	if err != nil || len(raw) != ed25519.SeedSize {
		return nil, errors.New("license.signingKey must be a base64 Ed25519 seed of 32 bytes")
	}
	return &Signer{key: ed25519.NewKeyFromSeed(raw)}, nil
}

func (s *Signer) Production() bool {
	return productionKey.Equal(s.key.Public())
}

func (s *Signer) Sign(l *licensev1.License) (string, error) {
	payload, err := proto.MarshalOptions{Deterministic: true}.Marshal(l)
	if err != nil {
		return "", fmt.Errorf("marshal the license: %w", err)
	}
	signature := ed25519.Sign(s.key, append([]byte(KeyPrefix), payload...))
	encoding := base64.RawURLEncoding
	return KeyPrefix + encoding.EncodeToString(payload) + "." + encoding.EncodeToString(signature), nil
}

func Verify(public ed25519.PublicKey, key string) (*licensev1.License, error) {
	parts := strings.Split(strings.TrimSpace(key), ".")
	if len(public) != ed25519.PublicKeySize || len(parts) != 3 || parts[0]+"." != KeyPrefix {
		return nil, ErrInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalid
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, ErrInvalid
	}
	if !ed25519.Verify(public, append([]byte(KeyPrefix), payload...), signature) {
		return nil, ErrInvalid
	}
	l := &licensev1.License{}
	if err := proto.Unmarshal(payload, l); err != nil || !l.HasUpdateEndTime() {
		return nil, ErrInvalid
	}
	return l, nil
}
