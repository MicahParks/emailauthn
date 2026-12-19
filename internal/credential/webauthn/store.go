package webauthn

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"connectrpc.com/connect/v2"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

func ForProject(issuer string, project sqlc.Project, policy sqlc.SignInPolicy, productName string) RelyingParty {
	origins := make([]string, 0, len(project.AllowedOrigins)+1)
	if u, err := url.Parse(issuer); err == nil && u.Host != "" {
		origins = append(origins, u.Scheme+"://"+u.Host)
	}
	origins = append(origins, project.AllowedOrigins...)
	name := strings.TrimSpace(productName)
	if name == "" {
		name = project.DisplayName
	}
	if name == "" {
		name = policy.PasskeyRpID
	}
	return RelyingParty{ID: policy.PasskeyRpID, Name: name, Origins: origins}
}

func Counts(p sqlc.SignInPolicy) bool {
	return p.PasskeyEnabled && p.Mfa != "off" && p.MfaPasskey
}

func LimitReached() error {
	return apierr.NewWithMetadata(connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_LIMIT_REACHED,
		map[string]string{"limit": "passkeys", "max": strconv.Itoa(MaxPerUser)}, "at most %d passkeys", MaxPerUser)
}

func alreadyRegistered() error {
	return apierr.New(connect.CodeAlreadyExists, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_ALREADY_REGISTERED,
		"this passkey is already registered in this project")
}

func DisplayName(raw string, aaguid *uuid.UUID) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		name = AuthenticatorName(aaguid)
	}
	if name == "" {
		name = "Passkey"
	}
	if n := utf8.RuneCountInString(name); n > 64 || !utf8.ValidString(name) {
		return "", apierr.InvalidArgument("display_name is 1 to 64 characters")
	}
	return name, nil
}

func Target(p sqlc.Passkey) securitylog.Target {
	return securitylog.Target{Type: "passkey", ID: &p.ID, Label: p.DisplayName, Resource: resource.Format(resource.Passkey, p.ProjectID, p.UserID, p.ID)}
}

func Register(ctx context.Context, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser, rpID string, cred NewCredential, displayName string, now time.Time) (sqlc.Passkey, error) {
	name, err := DisplayName(displayName, cred.AAGUID)
	if err != nil {
		return sqlc.Passkey{}, err
	}
	owned, err := q.ListUserPasskeys(ctx, sqlc.ListUserPasskeysParams{ProjectID: user.ProjectID, UserID: user.ID})
	if err != nil {
		return sqlc.Passkey{}, fmt.Errorf("list passkeys: %w", err)
	}
	if len(owned) >= MaxPerUser {
		return sqlc.Passkey{}, LimitReached()
	}
	_, err = q.GetPasskeyByCredentialIDForUpdate(ctx, sqlc.GetPasskeyByCredentialIDForUpdateParams{ProjectID: user.ProjectID, CredentialID: cred.ID})
	if err == nil {
		return sqlc.Passkey{}, alreadyRegistered()
	}
	if !postgres.IsNotFound(err) {
		return sqlc.Passkey{}, fmt.Errorf("look up credential: %w", err)
	}
	p, err := q.CreatePasskey(ctx, sqlc.CreatePasskeyParams{
		ID:             uuid.NewV7(),
		ProjectID:      user.ProjectID,
		UserID:         user.ID,
		RpID:           rpID,
		CredentialID:   cred.ID,
		PublicKey:      cred.PublicKey,
		Algorithm:      cred.Algorithm,
		Aaguid:         cred.AAGUID,
		Transports:     cred.Transports,
		BackupEligible: cred.BackupEligible,
		BackedUp:       cred.BackedUp,
		DisplayName:    name,
		CreatedAt:      now,
	})
	if postgres.IsUniqueViolation(err) {
		return sqlc.Passkey{}, alreadyRegistered()
	}
	if err != nil {
		return sqlc.Passkey{}, fmt.Errorf("store passkey: %w", err)
	}
	detail := map[string]any{"backup_eligible": p.BackupEligible, "user_verified": cred.UserVerified}
	if p.Aaguid != nil {
		detail["aaguid"] = p.Aaguid.String()
	}
	if err := securitylog.Write(ctx, q, c.Event(securitylog.Event{
		Type:   emailauthnv1.EventType_EVENT_TYPE_PASSKEY_REGISTERED,
		User:   &user,
		Target: Target(p),
		Detail: detail,
	})); err != nil {
		return sqlc.Passkey{}, err
	}
	return p, nil
}

func QueueAddedNotice(ctx context.Context, id *identity.Service, q *sqlc.Queries, c identity.Caller, user sqlc.EndUser, locale string, p sqlc.Passkey) (*identity.Outbound, error) {
	return id.QueuePasskeyAddedNotice(ctx, q, c, user, locale, p.DisplayName)
}
