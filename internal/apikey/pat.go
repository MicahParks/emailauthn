package apikey

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strings"

	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	PersonalAccessTokenPrefix = "ea_pat_"
	BootstrapTokenPrefix      = "ea_bt_"

	tokenBytes = 32
)

func GeneratePersonalAccessToken() (token, prefix string) {
	body := base64.RawURLEncoding.EncodeToString(secret.Bytes(tokenBytes))
	return PersonalAccessTokenPrefix + body, PersonalAccessTokenPrefix + body[:prefixVisible]
}

func GenerateBootstrapToken() (token, sum string) {
	token = BootstrapTokenPrefix + base64.RawURLEncoding.EncodeToString(secret.Bytes(tokenBytes))
	digest := sha256.Sum256([]byte(token))
	return token, hex.EncodeToString(digest[:])
}

func IsPersonalAccessToken(s string) bool {
	return strings.HasPrefix(s, PersonalAccessTokenPrefix)
}

func IsBootstrapToken(s string) bool {
	return strings.HasPrefix(s, BootstrapTokenPrefix)
}

func MatchesBootstrapToken(token string, sum []byte) bool {
	if len(sum) != sha256.Size || !IsBootstrapToken(token) {
		return false
	}
	digest := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(digest[:], sum) == 1
}
