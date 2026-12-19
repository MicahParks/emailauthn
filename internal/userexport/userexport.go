package userexport

import (
	"strings"
	"time"

	"github.com/MicahParks/emailauthn/gen/sqlc"
)

var Columns = []string{"id", "email", "email_verified_at", "external_id", "blocked", "created_at", "last_sign_in_at", "metadata", "custom_claims"}

func Cell(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}

func Time(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func Row(u sqlc.EndUser) []string {
	externalID := ""
	if u.ExternalID != nil {
		externalID = *u.ExternalID
	}
	blocked := "false"
	if u.BlockedAt != nil {
		blocked = "true"
	}
	return []string{
		u.ID.String(), Cell(u.Email), Time(u.EmailVerifiedAt), Cell(externalID), blocked,
		Time(&u.CreatedAt), Time(u.LastSignInAt), string(u.Metadata), string(u.CustomClaims),
	}
}
