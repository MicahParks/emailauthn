package totp

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	Digits             = 6
	Period             = 30 * time.Second
	SecretSize         = 20
	EnrollmentLifetime = 10 * time.Minute
	skew               = 1
)

var secretEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func NewSecret() []byte {
	return secret.Bytes(SecretSize)
}

func EncodeSecret(key []byte) string {
	return secretEncoding.EncodeToString(key)
}

func Step(t time.Time) int64 {
	return t.Unix() / int64(Period/time.Second)
}

func hotp(key []byte, counter uint64, digits int) string {
	mac := hmac.New(sha1.New, key)
	var message [8]byte
	binary.BigEndian.PutUint64(message[:], counter)
	mac.Write(message[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	modulus := uint32(1)
	for range digits {
		modulus *= 10
	}
	return fmt.Sprintf("%0*d", digits, value%modulus)
}

func Code(key []byte, step int64) string {
	return hotp(key, uint64(step), Digits)
}

func normalizeCode(code string) (string, bool) {
	if len(code) > 16 {
		return "", false
	}
	code = strings.NewReplacer(" ", "", "-", "").Replace(code)
	if len(code) != Digits {
		return "", false
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return "", false
		}
	}
	return code, true
}

func Verify(key []byte, code string, now time.Time, lastUsed int64) (int64, bool) {
	code, ok := normalizeCode(code)
	if !ok {
		return 0, false
	}
	current := Step(now)
	var matched int64
	found := false
	for step := current - skew; step <= current+skew; step++ {
		equal := subtle.ConstantTimeCompare([]byte(Code(key, step)), []byte(code)) == 1
		if equal && step > lastUsed && !found {
			matched, found = step, true
		}
	}
	return matched, found
}

func escape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

func URI(issuer, account string, key []byte) string {
	return "otpauth://totp/" + escape(issuer) + ":" + escape(account) +
		"?secret=" + EncodeSecret(key) +
		"&issuer=" + escape(issuer) +
		fmt.Sprintf("&algorithm=SHA1&digits=%d&period=%d", Digits, int(Period/time.Second))
}
