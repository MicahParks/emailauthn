package oauth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	accessPrefix  = "ea_at_"
	refreshPrefix = "ea_ort_"
	accessKind    = 'a'
	refreshKind   = 'r'
	tokenBytes    = 16 + 8 + sha256.Size
	realm         = `Basic realm="MCP"`
)

var ErrInvalidToken = errors.New("the access token is invalid, expired, or revoked")

type Identity struct {
	Connection sqlc.OauthConnection
	Account    sqlc.Account
	Email      string
	Expires    time.Time
}

func (i Identity) Scopes() []string {
	return strings.Fields(i.Connection.Scope)
}

func (i Identity) Has(scope string) bool {
	return slices.Contains(i.Scopes(), scope)
}

func tokenMAC(seed []byte, kind byte, n uint64) []byte {
	h := hmac.New(sha256.New, seed)
	h.Write([]byte{kind})
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], n)
	h.Write(b[:])
	return h.Sum(nil)
}

func encodeToken(prefix string, kind byte, id uuid.UUID, seed []byte, n uint64) string {
	raw := make([]byte, 0, tokenBytes)
	raw = append(raw, id[:]...)
	raw = binary.BigEndian.AppendUint64(raw, n)
	raw = append(raw, tokenMAC(seed, kind, n)...)
	return prefix + base64.RawURLEncoding.EncodeToString(raw)
}

func decodeToken(prefix, token string) (id uuid.UUID, n uint64, tag []byte, ok bool) {
	body, found := strings.CutPrefix(token, prefix)
	if !found {
		return uuid.UUID{}, 0, nil, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil || len(raw) != tokenBytes {
		return uuid.UUID{}, 0, nil, false
	}
	return uuid.UUID(raw[:16]), binary.BigEndian.Uint64(raw[16:24]), raw[24:], true
}

func (s *Server) seed(connection sqlc.OauthConnection) ([]byte, error) {
	seed, err := s.Keys.Open(SeedPurpose, connection.SeedEncrypted)
	if err != nil {
		return nil, fmt.Errorf("open connection seed: %w", err)
	}
	return seed, nil
}

func (s *Server) Authenticate(ctx context.Context, token string) (Identity, error) {
	id, expiry, tag, ok := decodeToken(accessPrefix, token)
	now := s.Now()
	expires := time.Unix(int64(expiry), 0)
	if !ok || !expires.After(now) {
		return Identity{}, ErrInvalidToken
	}
	row, err := s.DB.GetOauthConnectionAccount(ctx, id)
	if postgres.IsNotFound(err) {
		return Identity{}, ErrInvalidToken
	}
	if err != nil {
		return Identity{}, fmt.Errorf("load connection: %w", err)
	}
	seed, err := s.seed(row.OauthConnection)
	if errors.Is(err, secret.ErrUnknownKey) {
		return Identity{}, ErrInvalidToken
	}
	if err != nil {
		return Identity{}, err
	}
	if !hmac.Equal(tag, tokenMAC(seed, accessKind, expiry)) || !row.OauthConnection.ExpiresAt.After(now) {
		return Identity{}, ErrInvalidToken
	}
	if last := row.OauthConnection.LastUsedAt; last == nil || now.Sub(*last) >= touchInterval {
		if err := s.DB.TouchOauthConnection(ctx, sqlc.TouchOauthConnectionParams{ID: id, Now: &now}); err != nil {
			return Identity{}, fmt.Errorf("touch connection: %w", err)
		}
	}
	return Identity{Connection: row.OauthConnection, Account: row.Account, Email: row.Email, Expires: expires}, nil
}

func (s *Server) Connections(ctx context.Context, accountID uuid.UUID) ([]sqlc.OauthConnection, error) {
	rows, err := s.DB.ListOauthConnections(ctx, sqlc.ListOauthConnectionsParams{AccountID: accountID, Now: s.Now()})
	if err != nil {
		return nil, fmt.Errorf("list connections: %w", err)
	}
	return rows, nil
}

func (s *Server) Disconnect(ctx context.Context, accountID, id uuid.UUID, record func(*sqlc.Queries, sqlc.OauthConnection) error) error {
	return s.DB.Tx(ctx, func(q *sqlc.Queries) error {
		removed, err := q.DeleteAccountOauthConnection(ctx, sqlc.DeleteAccountOauthConnectionParams{ID: id, AccountID: accountID})
		if postgres.IsNotFound(err) {
			return apierr.NotFound("connection %s does not exist", id)
		}
		if err != nil {
			return fmt.Errorf("delete connection: %w", err)
		}
		return record(q, removed)
	})
}

func clientID(r *http.Request) string {
	if id, _, ok := r.BasicAuth(); ok {
		if decoded, err := url.QueryUnescape(id); err == nil {
			return decoded
		}
	}
	if id := r.PostFormValue("client_id"); id != "" {
		return id
	}
	var claims jwt.RegisteredClaims
	if _, _, err := jwt.NewParser().ParseUnverified(r.PostFormValue("client_assertion"), &claims); err == nil {
		return claims.Subject
	}
	return ""
}

type tokenError struct {
	code        string
	description string
}

func (e *tokenError) Error() string {
	return e.code + ": " + e.description
}

var unidentifiedClient = invalidClient("send client_id, HTTP Basic, or a client_assertion whose sub is the client ID")

func invalidGrant(description string) *tokenError {
	return &tokenError{code: "invalid_grant", description: description}
}

func readForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		writeError(w, &tokenError{code: "invalid_request", description: "the body must be a URL-encoded form"})
		return false
	}
	for _, name := range slices.Sorted(maps.Keys(r.PostForm)) {
		if len(r.PostForm[name]) > 1 {
			writeError(w, &tokenError{code: "invalid_request", description: name + " is repeated; send each parameter once"})
			return false
		}
	}
	return true
}

func writeError(w http.ResponseWriter, failure *tokenError) {
	status := http.StatusBadRequest
	if failure.code == "invalid_client" {
		status = http.StatusUnauthorized
		w.Header().Set("WWW-Authenticate", realm)
	}
	writeJSON(w, status, "no-store", map[string]string{"error": failure.code, "error_description": failure.description})
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !readForm(w, r) {
		return
	}
	var connection sqlc.OauthConnection
	var err error
	switch r.PostFormValue("grant_type") {
	case "authorization_code":
		connection, err = s.exchange(ctx, r)
	case "refresh_token":
		connection, err = s.refresh(ctx, r)
	default:
		err = &tokenError{code: "unsupported_grant_type", description: "grant_type must be authorization_code or refresh_token"}
	}
	var seed []byte
	if err == nil {
		seed, err = s.seed(connection)
	}
	if failure, refused := errors.AsType[*tokenError](err); refused {
		writeError(w, failure)
		return
	}
	if err != nil {
		s.Logger.ErrorContext(ctx, "OAuth token request failed",
			"error", err,
		)
		writeJSON(w, http.StatusInternalServerError, "no-store", map[string]string{"error": "server_error", "error_description": "internal error"})
		return
	}
	expires := s.Now().Add(accessLifetime)
	writeJSON(w, http.StatusOK, "no-store", map[string]any{
		"access_token":  encodeToken(accessPrefix, accessKind, connection.ID, seed, uint64(expires.Unix())),
		"token_type":    "Bearer",
		"expires_in":    int(accessLifetime.Seconds()),
		"refresh_token": encodeToken(refreshPrefix, refreshKind, connection.ID, seed, uint64(connection.RefreshCounter)),
		"scope":         connection.Scope,
	})
}

func (s *Server) exchange(ctx context.Context, r *http.Request) (sqlc.OauthConnection, error) {
	now := s.Now()
	authorization, err := s.DB.ConsumeOauthCode(ctx, sqlc.ConsumeOauthCodeParams{CodeHash: secret.Hash(r.PostFormValue("code")), Now: &now})
	if postgres.IsNotFound(err) {
		return sqlc.OauthConnection{}, invalidGrant("the authorization code is invalid, expired, or already used")
	}
	if err != nil {
		return sqlc.OauthConnection{}, fmt.Errorf("consume authorization code: %w", err)
	}
	verifier := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	switch {
	case clientID(r) == "":
		return sqlc.OauthConnection{}, unidentifiedClient
	case authorization.ClientID != clientID(r):
		return sqlc.OauthConnection{}, invalidGrant("the authorization code was issued to another client")
	case r.PostFormValue("redirect_uri") != "" && r.PostFormValue("redirect_uri") != authorization.RedirectUri:
		return sqlc.OauthConnection{}, invalidGrant("redirect_uri does not match the authorization request")
	case subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(verifier[:])), []byte(authorization.CodeChallenge)) != 1:
		return sqlc.OauthConnection{}, invalidGrant("code_verifier does not match the code_challenge")
	case r.PostFormValue("resource") != "" && !s.sameResource(r.PostFormValue("resource")):
		return sqlc.OauthConnection{}, &tokenError{code: "invalid_target", description: "resource must be " + s.Resource()}
	}
	if err := s.authenticateClient(ctx, r, authorization.AuthMethod, authorization.ClientID); err != nil {
		return sqlc.OauthConnection{}, err
	}
	sealed, err := s.Keys.Seal(SeedPurpose, secret.Bytes(seedBytes))
	if err != nil {
		return sqlc.OauthConnection{}, fmt.Errorf("seal connection seed: %w", err)
	}
	connection, err := s.DB.CreateOauthConnection(ctx, sqlc.CreateOauthConnectionParams{
		AccountID:     *authorization.AccountID,
		ClientID:      authorization.ClientID,
		ClientName:    authorization.ClientName,
		AuthMethod:    authorization.AuthMethod,
		Scope:         authorization.GrantedScope,
		SeedEncrypted: sealed,
		Now:           now,
		ExpiresAt:     now.Add(connectionLifetime),
	})
	if err != nil {
		return sqlc.OauthConnection{}, fmt.Errorf("create connection: %w", err)
	}
	return connection, nil
}

func (s *Server) refresh(ctx context.Context, r *http.Request) (sqlc.OauthConnection, error) {
	invalid := invalidGrant("the refresh token is invalid, expired, or revoked")
	id, counter, tag, ok := decodeToken(refreshPrefix, r.PostFormValue("refresh_token"))
	if !ok {
		return sqlc.OauthConnection{}, invalid
	}
	presented, err := s.verifyToken(ctx, id, refreshKind, counter, tag)
	if err != nil {
		return sqlc.OauthConnection{}, err
	}
	if presented == nil {
		return sqlc.OauthConnection{}, invalid
	}
	switch clientID(r) {
	case "":
		return sqlc.OauthConnection{}, unidentifiedClient
	case presented.ClientID:
	default:
		return sqlc.OauthConnection{}, invalidGrant("the refresh token was issued to another client")
	}
	if err := s.authenticateClient(ctx, r, presented.AuthMethod, presented.ClientID); err != nil {
		return sqlc.OauthConnection{}, err
	}
	var connection sqlc.OauthConnection
	var denied error
	err = s.DB.Tx(ctx, func(q *sqlc.Queries) error {
		var err error
		connection, err = q.LockOauthConnection(ctx, id)
		if postgres.IsNotFound(err) {
			denied = invalid
			return nil
		}
		if err != nil {
			return fmt.Errorf("lock connection: %w", err)
		}
		now := s.Now()
		current := uint64(connection.RefreshCounter)
		switch {
		case !connection.ExpiresAt.After(now):
			denied = invalid
		case counter == current:
			connection, err = q.RotateOauthConnection(ctx, sqlc.RotateOauthConnectionParams{ID: id, Now: now, ExpiresAt: now.Add(connectionLifetime)})
			if err != nil {
				return fmt.Errorf("rotate connection: %w", err)
			}
		case counter+1 == current && now.Sub(connection.RefreshedAt) <= refreshGrace:
		default:
			if _, err := q.DeleteOauthConnection(ctx, id); err != nil {
				return fmt.Errorf("delete connection: %w", err)
			}
			denied = invalidGrant("this refresh token was already used, so the connection was removed")
		}
		return nil
	})
	if err != nil {
		return sqlc.OauthConnection{}, err
	}
	if denied != nil {
		return sqlc.OauthConnection{}, denied
	}
	return connection, nil
}

func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if !readForm(w, r) {
		return
	}
	token := r.PostFormValue("token")
	id, n, tag, ok := decodeToken(refreshPrefix, token)
	kind := byte(refreshKind)
	if !ok {
		id, n, tag, ok = decodeToken(accessPrefix, token)
		kind = accessKind
	}
	if ok {
		err := s.revokeConnection(ctx, r, id, kind, n, tag)
		if failure, refused := errors.AsType[*tokenError](err); refused {
			writeError(w, failure)
			return
		}
		if err != nil {
			s.Logger.ErrorContext(ctx, "OAuth revocation failed",
				"error", err,
			)
			writeJSON(w, http.StatusInternalServerError, "no-store", map[string]string{"error": "server_error", "error_description": "internal error"})
			return
		}
	}
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
}

func (s *Server) verifyToken(ctx context.Context, id uuid.UUID, kind byte, n uint64, tag []byte) (*sqlc.OauthConnection, error) {
	row, err := s.DB.GetOauthConnectionAccount(ctx, id)
	if postgres.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load connection: %w", err)
	}
	seed, err := s.seed(row.OauthConnection)
	if errors.Is(err, secret.ErrUnknownKey) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !hmac.Equal(tag, tokenMAC(seed, kind, n)) {
		return nil, nil
	}
	return &row.OauthConnection, nil
}

func (s *Server) revokeConnection(ctx context.Context, r *http.Request, id uuid.UUID, kind byte, n uint64, tag []byte) error {
	connection, err := s.verifyToken(ctx, id, kind, n, tag)
	if err != nil || connection == nil {
		return err
	}
	if err := s.authenticateClient(ctx, r, connection.AuthMethod, connection.ClientID); err != nil {
		return err
	}
	if _, err := s.DB.DeleteOauthConnection(ctx, id); err != nil {
		return fmt.Errorf("delete connection: %w", err)
	}
	return nil
}
