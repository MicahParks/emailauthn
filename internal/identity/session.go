package identity

import (
	"context"
	"crypto"
	"crypto/hmac"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/page"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/securitylog"
	"github.com/MicahParks/emailauthn/internal/signing"
)

const (
	RefreshSeedPurpose = secret.PurposeRefreshSeed

	CauseSignOut         = "sign_out"
	CauseUser            = "user"
	CauseAdmin           = "admin"
	CauseSecretKey       = "secret_key"
	CauseUserBlocked     = "user_blocked"
	CauseReuse           = "reuse_detected"
	CauseLogout          = "logout"
	CausePasswordChanged = "password_changed"
	CauseAddressProven   = "address_proven"
)

type SessionClient struct {
	ID               uuid.UUID
	Scope            []string
	BrowserSessionID *uuid.UUID
}

type Auth struct {
	AMR  []string
	AAL  int16
	Time time.Time
}

type Tokens struct {
	AccessToken   string
	AccessExpires time.Time
	RefreshToken  string
}

func invalidRefreshToken() error {
	return apierr.New(connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_REFRESH_TOKEN_INVALID, "this refresh token is not valid")
}

func sessionRevoked() error {
	return apierr.New(connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_SESSION_REVOKED, "this session was revoked")
}

func sessionTarget(s sqlc.Session) securitylog.Target {
	return securitylog.Target{Type: "session", ID: &s.ID, Resource: resource.Format(resource.UserSession, s.ProjectID, s.EndUserID, s.ID)}
}

func (s *Service) InsertSession(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, client *SessionClient, auth Auth) (sqlc.Session, []byte, error) {
	seed := secret.Bytes(refreshSeedSize)
	sealed, err := s.keys.Seal(RefreshSeedPurpose, seed)
	if err != nil {
		return sqlc.Session{}, nil, err
	}
	if auth.Time.IsZero() {
		auth.Time = s.now()
	}
	if auth.AAL == 0 {
		auth.AAL = 1
	}
	if auth.AMR == nil {
		auth.AMR = []string{}
	}
	params := sqlc.CreateSessionParams{
		ID:                   uuid.NewV7(),
		ProjectID:            c.Project.ID,
		EndUserID:            user.ID,
		Amr:                  auth.AMR,
		Aal:                  auth.AAL,
		AuthTime:             auth.Time,
		RefreshSeedEncrypted: sealed,
		IpAddress:            c.Origin.IP,
		UserAgent:            c.Origin.UserAgent,
		ExpiresAt:            s.now().Add(c.Project.SessionLifetime),
	}
	kind := "api"
	if client != nil {
		params.OidcClientID = &client.ID
		params.BrowserSessionID = client.BrowserSessionID
		params.Scope = strings.Join(client.Scope, " ")
		kind = "oidc"
	} else if c.Project.System {
		kind = "dashboard"
	}
	session, err := q.CreateSession(ctx, params)
	if err != nil {
		return sqlc.Session{}, nil, fmt.Errorf("create session: %w", err)
	}
	return session, seed, securitylog.Write(ctx, q, c.Event(securitylog.Event{
		Type:    emailauthnv1.EventType_EVENT_TYPE_SESSION_CREATED,
		User:    &user,
		Session: &session,
		Target:  sessionTarget(session),
		Detail:  map[string]any{"kind": kind, "amr": auth.AMR, "aal": auth.AAL},
	}))
}

func (s *Service) IssueTokens(ctx context.Context, project sqlc.Project, user sqlc.EndUser, session sqlc.Session, seed []byte) (Tokens, error) {
	tokens, err := s.AccessToken(ctx, project, user, session)
	if err != nil {
		return Tokens{}, err
	}
	if seed != nil {
		tokens.RefreshToken = encodeRefreshToken(session.ID, seed, uint32(session.RefreshCounter))
	}
	return tokens, nil
}

func (s *Service) AccessToken(ctx context.Context, project sqlc.Project, user sqlc.EndUser, session sqlc.Session) (Tokens, error) {
	now := s.now()
	claims, err := s.AccessClaims(ctx, s.db.Queries, project, user, session, now)
	if err != nil {
		return Tokens{}, err
	}
	access, err := s.Sign(ctx, project.ID, signing.TypeAccess, claims)
	if err != nil {
		return Tokens{}, err
	}
	return Tokens{AccessToken: access, AccessExpires: now.Add(project.AccessTokenLifetime)}, nil
}

func (s *Service) SessionTokens(ctx context.Context, project sqlc.Project, user sqlc.EndUser, session sqlc.Session) (Tokens, error) {
	seed, err := s.keys.Open(RefreshSeedPurpose, session.RefreshSeedEncrypted)
	if err != nil {
		return Tokens{}, err
	}
	return s.IssueTokens(ctx, project, user, session, seed)
}

func (s *Service) sessionActive(project sqlc.Project, session sqlc.Session) error {
	now := s.now()
	idle := project.SessionIdleLifetime
	switch {
	case session.RevokedAt != nil:
		return sessionRevoked()
	case !now.Before(session.ExpiresAt), idle > 0 && now.Sub(session.RefreshedAt) > idle:
		return apierr.New(connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_SESSION_EXPIRED, "this session expired")
	}
	return nil
}

func (s *Service) lockSessionByRefreshToken(ctx context.Context, q *sqlc.Queries, project sqlc.Project, token string) (sqlc.Session, []byte, uint32, error) {
	return s.sessionByRefreshToken(ctx, project, token, q.GetSessionForUpdate)
}

func (s *Service) sessionByRefreshToken(ctx context.Context, project sqlc.Project, token string, load func(context.Context, uuid.UUID) (sqlc.Session, error)) (sqlc.Session, []byte, uint32, error) {
	invalid := invalidRefreshToken()
	sessionID, counter, mac, ok := decodeRefreshToken(token)
	if !ok {
		return sqlc.Session{}, nil, 0, invalid
	}
	session, err := load(ctx, sessionID)
	if postgres.IsNotFound(err) {
		return sqlc.Session{}, nil, 0, invalid
	}
	if err != nil {
		return sqlc.Session{}, nil, 0, fmt.Errorf("load session: %w", err)
	}
	if session.ProjectID != project.ID {
		return sqlc.Session{}, nil, 0, invalid
	}
	seed, err := s.keys.Open(RefreshSeedPurpose, session.RefreshSeedEncrypted)
	if err != nil {
		if errors.Is(err, secret.ErrUnknownKey) {
			return sqlc.Session{}, nil, 0, invalid
		}
		return sqlc.Session{}, nil, 0, err
	}
	if !hmac.Equal(mac, refreshMAC(seed, counter)) {
		return sqlc.Session{}, nil, 0, invalid
	}
	return session, seed, counter, nil
}

func (s *Service) RefreshSession(ctx context.Context, c Caller, refreshToken string, client *uuid.UUID) (sqlc.Session, Tokens, error) {
	var session sqlc.Session
	var user sqlc.EndUser
	var seed []byte
	var denied error
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		var counter uint32
		var err error
		session, seed, counter, err = s.lockSessionByRefreshToken(ctx, q, c.Project, refreshToken)
		if err != nil {
			return err
		}
		if (client == nil) != (session.OidcClientID == nil) || (client != nil && *session.OidcClientID != *client) {
			return invalidRefreshToken()
		}
		if denied = s.sessionActive(c.Project, session); denied != nil {
			return nil
		}
		user, err = q.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: c.Project.ID, ID: session.EndUserID})
		if err != nil {
			return fmt.Errorf("load session user: %w", err)
		}
		if user.BlockedAt != nil {
			denied = UserBlocked()
			return nil
		}
		current := uint32(session.RefreshCounter)
		switch {
		case counter == current:
			session, err = q.RotateSession(ctx, sqlc.RotateSessionParams{ID: session.ID, RefreshedAt: s.now()})
			if err != nil {
				return fmt.Errorf("rotate session: %w", err)
			}
			return nil
		case counter+1 == current && s.now().Sub(session.RefreshedAt) <= refreshGrace:
			return nil
		}
		session, err = q.RevokeSession(ctx, sqlc.RevokeSessionParams{ID: session.ID, Now: new(s.now()), Cause: new(CauseReuse)})
		if err != nil {
			return fmt.Errorf("revoke session: %w", err)
		}
		if session.BrowserSessionID != nil {
			if _, err := q.RevokeBrowserSession(ctx, sqlc.RevokeBrowserSessionParams{ID: *session.BrowserSessionID, Now: new(s.now())}); err != nil {
				return fmt.Errorf("revoke browser session: %w", err)
			}
		}
		denied = apierr.New(connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_REFRESH_TOKEN_REUSED,
			"this refresh token was already used, so the session was revoked")
		return securitylog.Write(ctx, q, c.Event(securitylog.Event{
			Type:    emailauthnv1.EventType_EVENT_TYPE_SESSION_REUSE_DETECTED,
			Failure: true,
			Reason:  emailauthnv1.ErrorReason_ERROR_REASON_REFRESH_TOKEN_REUSED,
			User:    &user,
			Session: &session,
			Target:  sessionTarget(session),
		}))
	})
	if err != nil {
		return sqlc.Session{}, Tokens{}, err
	}
	if denied != nil {
		return sqlc.Session{}, Tokens{}, denied
	}
	tokens, err := s.IssueTokens(ctx, c.Project, user, session, seed)
	return session, tokens, err
}

func (s *Service) Revoke(ctx context.Context, q *sqlc.Queries, c Caller, session sqlc.Session, cause string) (sqlc.Session, error) {
	if session.RevokedAt != nil {
		return session, nil
	}
	session, err := q.RevokeSession(ctx, sqlc.RevokeSessionParams{ID: session.ID, Now: new(s.now()), Cause: &cause})
	if err != nil {
		return sqlc.Session{}, fmt.Errorf("revoke session: %w", err)
	}
	user, err := q.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: c.Project.ID, ID: session.EndUserID})
	if err != nil {
		return sqlc.Session{}, fmt.Errorf("load session user: %w", err)
	}
	return session, securitylog.Write(ctx, q, c.Event(securitylog.Event{
		Type:    emailauthnv1.EventType_EVENT_TYPE_SESSION_REVOKED,
		User:    &user,
		Session: &session,
		Target:  sessionTarget(session),
		Detail:  map[string]any{"cause": cause},
	}))
}

func (s *Service) RevokeSessionByRefreshToken(ctx context.Context, c Caller, refreshToken string) (sqlc.Session, error) {
	var session sqlc.Session
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		locked, _, _, err := s.lockSessionByRefreshToken(ctx, q, c.Project, refreshToken)
		if err != nil {
			return err
		}
		session, err = s.Revoke(ctx, q, c, locked, CauseSignOut)
		return err
	})
	return session, err
}

func (s *Service) revokeCause(c Caller) string {
	switch {
	case c.User != nil:
		return CauseUser
	case c.Origin.APIKeyID != nil:
		return CauseSecretKey
	}
	return CauseAdmin
}

func (s *Service) RevokeSession(ctx context.Context, c Caller, userID, sessionID uuid.UUID) (sqlc.Session, error) {
	var session sqlc.Session
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		locked, err := q.GetSessionForUpdate(ctx, sessionID)
		if postgres.IsNotFound(err) || (err == nil && (locked.ProjectID != c.Project.ID || locked.EndUserID != userID || !c.MayName(userID))) {
			return apierr.NotFound("session %s does not exist", sessionID)
		}
		if err != nil {
			return fmt.Errorf("load session: %w", err)
		}
		session, err = s.Revoke(ctx, q, c, locked, s.revokeCause(c))
		return err
	})
	return session, err
}

// Kept names what survives when the rest of a user's access ends: the session and the flow that ended it.
type Kept struct {
	Session *uuid.UUID
	Flow    *uuid.UUID
}

// CancelFlows cancels the user's flows that hold a proof or act on the account, so nothing proven earlier
// completes later. An unproven sign-in or reset stays: it holds nothing, and cancelling it would tell
// whoever started it that the address has a user. The caller holds the user's row.
func (s *Service) CancelFlows(ctx context.Context, q *sqlc.Queries, userID uuid.UUID, keep Kept) error {
	if err := q.CancelUserFlows(ctx, sqlc.CancelUserFlowsParams{UserID: &userID, Now: s.now(), KeepSession: keep.Session, KeepFlow: keep.Flow}); err != nil {
		return fmt.Errorf("cancel the user's flows: %w", err)
	}
	return nil
}

func (s *Service) endSessions(ctx context.Context, q *sqlc.Queries, userID uuid.UUID, cause string, keep Kept) (sessions, browsers int64, err error) {
	if err := s.CancelFlows(ctx, q, userID, keep); err != nil {
		return 0, 0, err
	}
	now := s.now()
	if cause == CauseAddressProven {
		// The column takes no cause of this kind; the event keeps it.
		cause = CausePasswordChanged
	}
	sessions, err = q.RevokeEndUserSessions(ctx, sqlc.RevokeEndUserSessionsParams{Now: &now, Cause: &cause, EndUserID: userID, Keep: keep.Session})
	if err != nil {
		return 0, 0, fmt.Errorf("revoke sessions: %w", err)
	}
	browsers, err = q.RevokeUserBrowserSessions(ctx, sqlc.RevokeUserBrowserSessionsParams{Now: &now, EndUserID: userID})
	if err != nil {
		return 0, 0, fmt.Errorf("revoke browser sessions: %w", err)
	}
	return sessions, browsers, nil
}

// EndSessions ends the user's sessions and open flows but for what is kept. The caller holds the user's row.
func (s *Service) EndSessions(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, cause string, keep Kept) (int64, error) {
	sessions, browsers, err := s.endSessions(ctx, q, user.ID, cause, keep)
	if err != nil || sessions+browsers == 0 {
		return 0, err
	}
	return sessions, securitylog.Write(ctx, q, c.Event(securitylog.Event{
		Type:   emailauthnv1.EventType_EVENT_TYPE_SESSION_REVOKED,
		User:   &user,
		Target: userTarget(user),
		FlowID: keep.Flow,
		Detail: map[string]any{"cause": cause, "count": sessions, "browser_sessions": browsers},
	}))
}

func (s *Service) RevokeUserSessions(ctx context.Context, c Caller, userID uuid.UUID, keepCurrent bool) (int64, error) {
	var keep Kept
	if keepCurrent {
		if c.Session == nil {
			return 0, apierr.InvalidArgument("keep_current needs a user's access token")
		}
		keep.Session = &c.Session.ID
	}
	var revoked int64
	err := s.db.Tx(ctx, func(q *sqlc.Queries) error {
		user, err := LockUser(ctx, q, c, userID)
		if err != nil {
			return err
		}
		revoked, err = s.EndSessions(ctx, q, c, user, s.revokeCause(c), keep)
		return err
	})
	return revoked, err
}

func (s *Service) GetSession(ctx context.Context, c Caller, userID, sessionID uuid.UUID) (sqlc.Session, error) {
	session, err := s.db.GetSession(ctx, sqlc.GetSessionParams{ProjectID: c.Project.ID, ID: sessionID})
	if postgres.IsNotFound(err) || (err == nil && (session.EndUserID != userID || !c.MayName(userID))) {
		return sqlc.Session{}, apierr.NotFound("session %s does not exist", sessionID)
	}
	if err != nil {
		return sqlc.Session{}, fmt.Errorf("load session: %w", err)
	}
	return session, nil
}

func (s *Service) ListSessions(ctx context.Context, c Caller, userID uuid.UUID, pageSize int32, pageToken string, showInactive bool) ([]sqlc.Session, string, error) {
	if _, err := s.GetUser(ctx, c, userID); err != nil {
		return nil, "", err
	}
	before, err := page.Decode(pageToken)
	if err != nil {
		return nil, "", err
	}
	size := page.Size(pageSize)
	rows, err := s.db.ListSessions(ctx, sqlc.ListSessionsParams{EndUserID: userID, Before: before, ShowInactive: showInactive, RowLimit: size + 1})
	if err != nil {
		return nil, "", fmt.Errorf("list sessions: %w", err)
	}
	rows, next := page.Next(rows, size, func(r sqlc.Session) uuid.UUID { return r.ID })
	return rows, next, nil
}

// LockSession locks a user's session, and refuses one that is no longer active.
func (s *Service) LockSession(ctx context.Context, q *sqlc.Queries, project sqlc.Project, userID, sessionID uuid.UUID) (sqlc.Session, error) {
	locked, err := q.GetSessionForUpdate(ctx, sessionID)
	if err != nil {
		return sqlc.Session{}, fmt.Errorf("load session: %w", err)
	}
	if locked.EndUserID != userID {
		return sqlc.Session{}, fmt.Errorf("lock session %s: it is not user %s's", sessionID, userID)
	}
	return locked, s.sessionActive(project, locked)
}

func (s *Service) Reauthenticate(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, sessionID uuid.UUID, auth Auth) (sqlc.Session, error) {
	if _, err := s.LockSession(ctx, q, c.Project, user.ID, sessionID); err != nil {
		return sqlc.Session{}, err
	}
	return s.reauthenticated(ctx, q, c, user, sessionID, auth)
}

func (s *Service) RaiseSession(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, method string) error {
	if c.Session == nil || c.Session.EndUserID != user.ID {
		return nil
	}
	locked, err := s.LockSession(ctx, q, c.Project, user.ID, c.Session.ID)
	if err != nil || locked.Aal >= 2 {
		return err
	}
	amr := slices.Clone(locked.Amr)
	for _, m := range []string{method, AMRMFA} {
		if !slices.Contains(amr, m) {
			amr = append(amr, m)
		}
	}
	_, err = s.reauthenticated(ctx, q, c, user, locked.ID, Auth{AMR: amr, AAL: 2, Time: locked.AuthTime})
	return err
}

func (s *Service) reauthenticated(ctx context.Context, q *sqlc.Queries, c Caller, user sqlc.EndUser, sessionID uuid.UUID, auth Auth) (sqlc.Session, error) {
	session, err := q.ReauthenticateSession(ctx, sqlc.ReauthenticateSessionParams{ID: sessionID, Amr: auth.AMR, Aal: auth.AAL, AuthTime: auth.Time})
	if err != nil {
		return sqlc.Session{}, fmt.Errorf("reauthenticate session: %w", err)
	}
	return session, securitylog.Write(ctx, q, c.Event(securitylog.Event{
		Type:    emailauthnv1.EventType_EVENT_TYPE_SESSION_REAUTHENTICATED,
		User:    &user,
		Session: &session,
		Target:  sessionTarget(session),
		Detail:  map[string]any{"amr": auth.AMR, "aal": auth.AAL},
	}))
}

func (s *Service) AuthenticateSession(ctx context.Context, c Caller, accessToken string) (sqlc.Session, sqlc.EndUser, error) {
	invalid := apierr.New(connect.CodeUnauthenticated, emailauthnv1.ErrorReason_ERROR_REASON_ACCESS_TOKEN_INVALID, "this access token is not valid")
	keys, err := s.signingKeys(ctx, c.Project.ID)
	if err != nil {
		return sqlc.Session{}, sqlc.EndUser{}, err
	}
	claims, err := signing.Verify(accessToken, s.Issuer(c.Project.ID), signing.TypeAccess, s.now(), func(kid string) (crypto.PublicKey, bool) {
		key, ok := keys.published[kid]
		return key, ok
	})
	if err != nil {
		return sqlc.Session{}, sqlc.EndUser{}, invalid
	}
	sid, _ := claims["sid"].(string)
	sub, _ := claims["sub"].(string)
	sessionID, errSession := uuid.Parse(sid)
	userID, errUser := uuid.Parse(sub)
	if errSession != nil || errUser != nil {
		return sqlc.Session{}, sqlc.EndUser{}, invalid
	}
	session, err := s.db.GetSession(ctx, sqlc.GetSessionParams{ProjectID: c.Project.ID, ID: sessionID})
	if postgres.IsNotFound(err) || (err == nil && session.EndUserID != userID) {
		return sqlc.Session{}, sqlc.EndUser{}, invalid
	}
	if err != nil {
		return sqlc.Session{}, sqlc.EndUser{}, fmt.Errorf("load session: %w", err)
	}
	if err := s.sessionActive(c.Project, session); err != nil {
		return sqlc.Session{}, sqlc.EndUser{}, err
	}
	user, err := s.db.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: c.Project.ID, ID: userID})
	if err != nil {
		return sqlc.Session{}, sqlc.EndUser{}, fmt.Errorf("load session user: %w", err)
	}
	if user.BlockedAt != nil {
		return sqlc.Session{}, sqlc.EndUser{}, UserBlocked()
	}
	return session, user, nil
}

func (s *Service) RequireRecent(ctx context.Context, q *sqlc.Queries, c Caller) error {
	if c.User == nil || c.Session == nil {
		return nil
	}
	policy, err := s.Policy(ctx, q, c.Project.ID)
	if err != nil {
		return err
	}
	factors, err := q.GetUserSecondFactors(ctx, sqlc.GetUserSecondFactorsParams{ProjectID: c.Project.ID, UserID: c.User.ID})
	if err != nil {
		return fmt.Errorf("load second factors: %w", err)
	}
	required := int16(1)
	if HasCountingFactor(policy, factors.Totp, factors.Passkeys > 0) {
		required = 2
	}
	window := policy.ReauthenticationWindow
	if s.now().Sub(c.Session.AuthTime) <= window && c.Session.Aal >= required {
		return nil
	}
	return apierr.NewWithMetadata(connect.CodeFailedPrecondition, emailauthnv1.ErrorReason_ERROR_REASON_REAUTHENTICATION_REQUIRED,
		map[string]string{
			"required_aal":    strconv.Itoa(int(required)),
			"max_age_seconds": strconv.Itoa(int(window / time.Second)),
		},
		"sign in again first: this needs a sign-in within the last %s at assurance level %d", window, required)
}
