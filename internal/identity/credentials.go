package identity

import (
	"context"
	"fmt"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/wire"
)

func HasCountingFactor(p sqlc.SignInPolicy, totp, passkey bool) bool {
	return p.Mfa != "off" && ((totp && p.MfaTotp) || (passkey && p.PasskeyEnabled && p.MfaPasskey))
}

func (s *Service) CredentialSummaries(ctx context.Context, projectID uuid.UUID, userIDs ...uuid.UUID) (map[uuid.UUID]wire.CredentialSummary, error) {
	out := make(map[uuid.UUID]wire.CredentialSummary, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	policy, err := s.Policy(ctx, s.db.Queries, projectID)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.ListUserCredentials(ctx, sqlc.ListUserCredentialsParams{ProjectID: projectID, UserIds: userIDs})
	if err != nil {
		return nil, fmt.Errorf("list credentials: %w", err)
	}
	for _, row := range rows {
		out[row.UserID] = wire.CredentialSummary{
			ListUserCredentialsRow: row,
			MFAEnrolled:            HasCountingFactor(policy, row.TotpEnrolled, row.PasskeyCount > 0),
		}
	}
	return out, nil
}

func (s *Service) CredentialSummary(ctx context.Context, projectID, userID uuid.UUID) (wire.CredentialSummary, error) {
	summaries, err := s.CredentialSummaries(ctx, projectID, userID)
	if err != nil {
		return wire.CredentialSummary{}, err
	}
	return summaries[userID], nil
}
