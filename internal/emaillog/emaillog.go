package emaillog

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/page"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
)

type Filter struct {
	PageSize   int32
	PageToken  string
	ToContains string
	Statuses   []string
}

func List(ctx context.Context, db *postgres.DB, projectID uuid.UUID, f Filter) ([]sqlc.EmailMessage, string, error) {
	before, err := page.Decode(f.PageToken)
	if err != nil {
		return nil, "", err
	}
	size := page.Size(f.PageSize)
	statuses := f.Statuses
	if statuses == nil {
		statuses = []string{}
	}
	rows, err := db.ListEmailMessages(ctx, sqlc.ListEmailMessagesParams{
		ProjectID:  projectID,
		Before:     before,
		ToContains: strings.ToLower(strings.TrimSpace(f.ToContains)),
		Statuses:   statuses,
		RowLimit:   size + 1,
	})
	if err != nil {
		return nil, "", fmt.Errorf("list email messages: %w", err)
	}
	rows, next := page.Next(rows, size, func(r sqlc.ListEmailMessagesRow) uuid.UUID { return r.ID })
	messages := make([]sqlc.EmailMessage, len(rows))
	for i, row := range rows {
		messages[i] = sqlc.EmailMessage{
			ID: row.ID, ProjectID: row.ProjectID, ChallengeID: row.ChallengeID, EndUserID: row.EndUserID, ToAddress: row.ToAddress,
			Subject: row.Subject, Purpose: row.Purpose, Preset: row.Preset, Locale: row.Locale, Status: row.Status,
			ProviderKind: row.ProviderKind, ProviderMessageID: row.ProviderMessageID, StatusDetail: row.StatusDetail,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
	}
	return messages, next, nil
}

func Get(ctx context.Context, db *postgres.DB, projectID uuid.UUID, id resource.ID) (sqlc.EmailMessage, error) {
	message, err := db.GetEmailMessage(ctx, sqlc.GetEmailMessageParams{ProjectID: projectID, ID: id.UUID})
	if postgres.IsNotFound(err) {
		return sqlc.EmailMessage{}, apierr.NotFound("email message %s does not exist", id.Text)
	}
	if err != nil {
		return sqlc.EmailMessage{}, fmt.Errorf("load email message: %w", err)
	}
	return message, nil
}
