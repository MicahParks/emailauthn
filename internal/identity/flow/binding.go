package flow

import (
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strings"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	tokenPrefix   = "ea_ft_"
	CookieName    = "__Host-flow"
	DevCookieName = "flow"
	cookieBytes   = 32
)

type Surface string

const (
	SurfaceAPI       Surface = "api"
	SurfaceHosted    Surface = "hosted"
	SurfaceDashboard Surface = "dashboard"
)

type Binding struct {
	Token      string
	CookieHash []byte
	// SessionHash is the hash of the token of the browser's session on the hosted page, empty without one.
	SessionHash []byte
}

func Cookie(secure bool, value string) *http.Cookie {
	if !secure {
		return &http.Cookie{Name: DevCookieName, Value: value, Path: "/api", HttpOnly: true, SameSite: http.SameSiteLaxMode}
	}
	return &http.Cookie{Name: CookieName, Value: value, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}
}

func CookieValue(r *http.Request, secure bool) string {
	name := CookieName
	if !secure {
		name = DevCookieName
	}
	cookie, err := r.Cookie(name)
	if err != nil || len(cookie.Value) < cookieBytes {
		return ""
	}
	return cookie.Value
}

func NewCookieValue() string {
	return secret.Token(cookieBytes)
}

func EnsureCookie(w http.ResponseWriter, r *http.Request, secure bool) string {
	value := CookieValue(r, secure)
	if value == "" {
		value = NewCookieValue()
		http.SetCookie(w, Cookie(secure, value))
	}
	return value
}

func CookieHash(value string) []byte {
	if value == "" {
		return nil
	}
	return secret.Hash(value)
}

func (e *Engine) Token(id uuid.UUID) string {
	raw := append(id[:len(id):len(id)], e.keys.MAC(secret.PurposeFlowToken, id[:])...)
	return tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
}

func (e *Engine) tokenFlow(token string) (uuid.UUID, bool) {
	body, found := strings.CutPrefix(token, tokenPrefix)
	if !found {
		return uuid.UUID{}, false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(body)
	if err != nil || len(raw) <= 16 {
		return uuid.UUID{}, false
	}
	id := uuid.UUID(raw[:16])
	if !e.keys.VerifyMAC(secret.PurposeFlowToken, raw[16:], id[:]) {
		return uuid.UUID{}, false
	}
	return id, true
}

func (e *Engine) bound(f sqlc.Flow, c identity.Caller, b Binding) bool {
	if f.Surface == string(SurfaceAPI) {
		if c.Trusted && b.Token == "" {
			return true
		}
		id, ok := e.tokenFlow(b.Token)
		return ok && id == f.ID
	}
	return len(b.CookieHash) > 0 && subtle.ConstantTimeCompare(b.CookieHash, f.BrowserHash) == 1
}
