package totp

import (
	"crypto/sha256"
	"encoding/base32"
	"strings"
	"uuid"

	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	RecoveryCodeCount  = 10
	recoveryCodeBytes  = 10
	recoveryCodeLength = 16
	recoveryGroup      = 4
	crockford          = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
)

var recoveryEncoding = base32.NewEncoding(crockford).WithPadding(base32.NoPadding)

func NewRecoveryCodes() []string {
	codes := make([]string, RecoveryCodeCount)
	for i := range codes {
		codes[i] = formatRecoveryCode(recoveryEncoding.EncodeToString(secret.Bytes(recoveryCodeBytes)))
	}
	return codes
}

func formatRecoveryCode(normalized string) string {
	groups := make([]string, 0, recoveryCodeLength/recoveryGroup)
	for i := 0; i < len(normalized); i += recoveryGroup {
		groups = append(groups, normalized[i:i+recoveryGroup])
	}
	return strings.ToLower(strings.Join(groups, "-"))
}

func NormalizeRecoveryCode(raw string) (string, bool) {
	if len(raw) > 64 {
		return "", false
	}
	var b strings.Builder
	for _, r := range strings.ToUpper(raw) {
		switch r {
		case '-', ' ':
			continue
		case 'I', 'L':
			r = '1'
		case 'O':
			r = '0'
		}
		if !strings.ContainsRune(crockford, r) {
			return "", false
		}
		b.WriteRune(r)
	}
	if b.Len() != recoveryCodeLength {
		return "", false
	}
	return b.String(), true
}

func HashRecoveryCode(userID uuid.UUID, normalized string) []byte {
	h := sha256.New()
	h.Write(userID[:])
	h.Write([]byte(normalized))
	return h.Sum(nil)
}
