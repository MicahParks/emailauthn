package apikey

import (
	"math/big"
	"strings"

	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	Secret      = "secret"
	Publishable = "publishable"

	randomBytes   = 24
	prefixVisible = 4
	alphabet      = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

func Generate(kind string) (key, prefix string) {
	h := "ea_sk_"
	if kind == Publishable {
		h = "ea_pk_"
	}
	body := base62(secret.Bytes(randomBytes))
	return h + body, h + body[:prefixVisible]
}

func LooksLikeKey(s string) bool {
	return strings.HasPrefix(s, "ea_sk_") || strings.HasPrefix(s, "ea_pk_")
}

func base62(raw []byte) string {
	n := new(big.Int).SetBytes(raw)
	base := big.NewInt(int64(len(alphabet)))
	mod := new(big.Int)
	var out []byte
	for n.Sign() > 0 {
		n.DivMod(n, base, mod)
		out = append(out, alphabet[mod.Int64()])
	}
	for len(out) < 32 {
		out = append(out, alphabet[0])
	}
	return string(out)
}
