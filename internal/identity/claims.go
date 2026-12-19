package identity

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
)

const (
	AMREmail     = "email"
	AMRPassword  = "pwd"
	AMROTP       = "otp"
	AMRRecovery  = "rec"
	AMRHardware  = "hwk"
	AMRSoftware  = "swk"
	AMRUser      = "user"
	AMRFederated = "fed"
	AMRMFA       = "mfa"
)

func ACR(aal int16) string {
	if aal >= 2 {
		return "aal2"
	}
	return "aal1"
}

func (s *Service) AccessClaims(ctx context.Context, q *sqlc.Queries, project sqlc.Project, user sqlc.EndUser, session sqlc.Session, now time.Time) (map[string]any, error) {
	clientID := project.ID.String()
	if session.OidcClientID != nil {
		clientID = session.OidcClientID.String()
	}
	amr := session.Amr
	if amr == nil {
		amr = []string{}
	}
	var audience any = project.ID.String()
	if session.OidcClientID != nil {
		audience = []string{project.ID.String(), clientID}
	}
	claims := map[string]any{
		"iss":            s.Issuer(project.ID),
		"sub":            user.ID.String(),
		"aud":            audience,
		"client_id":      clientID,
		"sid":            session.ID.String(),
		"jti":            uuid.NewV7().String(),
		"auth_time":      session.AuthTime.Unix(),
		"acr":            ACR(session.Aal),
		"amr":            amr,
		"email":          user.Email,
		"email_verified": user.EmailVerifiedAt != nil,
		"iat":            now.Unix(),
		"exp":            now.Add(project.AccessTokenLifetime).Unix(),
	}
	if session.Scope != "" {
		claims["scope"] = session.Scope
	}
	if user.ExternalID != nil {
		claims["external_id"] = *user.ExternalID
	}
	groups, err := s.GroupsFor(ctx, q, user.ID)
	if err != nil {
		return nil, fmt.Errorf("load groups: %w", err)
	}
	if len(groups) > 0 {
		ids := make([]string, len(groups))
		for i, id := range groups {
			ids[i] = id.String()
		}
		claims["groups"] = ids
	}
	custom := map[string]any{}
	if err := json.Unmarshal(user.CustomClaims, &custom); err == nil && len(custom) > 0 {
		claims["claims"] = custom
	}
	return claims, nil
}
