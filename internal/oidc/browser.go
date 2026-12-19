package oidc

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/identity/flow"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const (
	ssoCookiePrefix    = "__Host-sso-"
	devSSOCookiePrefix = "sso-"
	maxBrowserLifetime = 30 * 24 * time.Hour
)

type Browser struct {
	Request *http.Request
	Writer  http.ResponseWriter
	Origin  securitylog.Origin
}

type liveSession struct {
	row  sqlc.BrowserSession
	user sqlc.EndUser
}

func SSOCookieName(secure bool, projectID uuid.UUID) string {
	id := strings.ReplaceAll(projectID.String(), "-", "")
	if secure {
		return ssoCookiePrefix + id
	}
	return devSSOCookiePrefix + id
}

func (p *Provider) ssoCookie(projectID uuid.UUID, value string, expires time.Time) *http.Cookie {
	c := &http.Cookie{Name: SSOCookieName(p.Secure(), projectID), Value: value, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}
	if !p.Secure() {
		c.Path, c.Secure = "/api", false
	}
	if value == "" {
		c.MaxAge = -1
	} else {
		c.Expires = expires
		c.MaxAge = int(time.Until(expires).Seconds())
	}
	return c
}

func (p *Provider) bindingHash(r *http.Request) []byte {
	return flow.CookieHash(flow.CookieValue(r, p.Secure()))
}

// sessionHash is the hash of the token of the browser's session, or nil when it sent none.
func (p *Provider) sessionHash(r *http.Request, projectID uuid.UUID) []byte {
	c, err := r.Cookie(SSOCookieName(p.Secure(), projectID))
	if err != nil || len(c.Value) < 32 {
		return nil
	}
	return secret.Hash(c.Value)
}

func (p *Provider) browserSession(ctx context.Context, r *http.Request, project sqlc.Project) (*liveSession, error) {
	hash := p.sessionHash(r, project.ID)
	if hash == nil {
		return nil, nil
	}
	row, err := p.DB.GetBrowserSessionByToken(ctx, sqlc.GetBrowserSessionByTokenParams{ProjectID: project.ID, TokenHash: hash})
	if postgres.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load browser session: %w", err)
	}
	now := p.Identities.Now()
	if row.RevokedAt != nil || !now.Before(row.ExpiresAt) {
		return nil, nil
	}
	user, err := p.DB.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: project.ID, ID: row.EndUserID})
	if postgres.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load browser session user: %w", err)
	}
	if user.BlockedAt != nil {
		return nil, nil
	}
	return &liveSession{row: row, user: user}, nil
}

func (p *Provider) browserLifetime(project sqlc.Project) time.Duration {
	return min(maxBrowserLifetime, project.SessionLifetime)
}

func (p *Provider) signInBrowser(ctx context.Context, q *sqlc.Queries, b Browser, project sqlc.Project, current *liveSession, userID uuid.UUID, auth identity.Auth) (sqlc.BrowserSession, *http.Cookie, error) {
	now := p.Identities.Now()
	if current != nil && current.row.EndUserID == userID {
		row, err := q.ReauthenticateBrowserSession(ctx, sqlc.ReauthenticateBrowserSessionParams{ID: current.row.ID, Amr: auth.AMR, Aal: auth.AAL, AuthTime: auth.Time, LastSeenAt: now})
		if err != nil {
			return sqlc.BrowserSession{}, nil, fmt.Errorf("refresh browser session: %w", err)
		}
		return row, nil, nil
	}
	if current != nil {
		if _, err := q.RevokeBrowserSession(ctx, sqlc.RevokeBrowserSessionParams{ID: current.row.ID, Now: new(now)}); err != nil {
			return sqlc.BrowserSession{}, nil, fmt.Errorf("revoke browser session: %w", err)
		}
	}
	token := secret.Token(tokenBytes)
	row, err := q.CreateBrowserSession(ctx, sqlc.CreateBrowserSessionParams{
		ID:         uuid.NewV7(),
		ProjectID:  project.ID,
		EndUserID:  userID,
		TokenHash:  secret.Hash(token),
		Amr:        auth.AMR,
		Aal:        auth.AAL,
		AuthTime:   auth.Time,
		IpAddress:  b.Origin.IP,
		UserAgent:  b.Origin.UserAgent,
		CreatedAt:  now,
		LastSeenAt: now,
		ExpiresAt:  now.Add(p.browserLifetime(project)),
	})
	if err != nil {
		return sqlc.BrowserSession{}, nil, fmt.Errorf("create browser session: %w", err)
	}
	return row, p.ssoCookie(project.ID, token, row.ExpiresAt), nil
}

func (p *Provider) endBrowserSession(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (int64, error) {
	now := p.Identities.Now()
	if _, err := q.RevokeBrowserSession(ctx, sqlc.RevokeBrowserSessionParams{ID: id, Now: new(now)}); err != nil {
		return 0, fmt.Errorf("revoke browser session: %w", err)
	}
	revoked, err := q.RevokeBrowserSessionSessions(ctx, sqlc.RevokeBrowserSessionSessionsParams{BrowserSessionID: &id, Now: new(now), Cause: new(identity.CauseLogout)})
	if err != nil {
		return 0, fmt.Errorf("revoke browser session's sessions: %w", err)
	}
	return revoked, nil
}
