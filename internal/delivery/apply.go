package delivery

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"uuid"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

var rank = map[string]int{"pending": 0, "failed": 0, "sent": 1, Delivered: 2, Bounced: 3, Complained: 4}

var eventTypes = map[string]emailauthnv1.EventType{
	Delivered:  emailauthnv1.EventType_EVENT_TYPE_EMAIL_DELIVERED,
	Bounced:    emailauthnv1.EventType_EVENT_TYPE_EMAIL_BOUNCED,
	Complained: emailauthnv1.EventType_EVENT_TYPE_EMAIL_COMPLAINED,
}

func Apply(ctx context.Context, db *postgres.DB, projectID uuid.UUID, updates []Update) error {
	var errs []error
	for _, update := range updates {
		if err := apply(ctx, db, projectID, update); err != nil {
			errs = append(errs, err)
		}
		if ctx.Err() != nil {
			break
		}
	}
	return errors.Join(errs...)
}

func find(ctx context.Context, q *sqlc.Queries, projectID uuid.UUID, update Update) (sqlc.EmailMessage, bool, error) {
	if id, err := uuid.Parse(update.MessageID); err == nil {
		message, err := q.GetEmailMessageForUpdate(ctx, sqlc.GetEmailMessageForUpdateParams{ProjectID: projectID, ID: id})
		if err == nil {
			return message, true, nil
		}
		if !postgres.IsNotFound(err) {
			return sqlc.EmailMessage{}, false, fmt.Errorf("load email message: %w", err)
		}
	}
	if update.ProviderMessageID == "" {
		return sqlc.EmailMessage{}, false, nil
	}
	message, err := q.GetEmailMessageByProviderIDForUpdate(ctx, sqlc.GetEmailMessageByProviderIDForUpdateParams{ProjectID: projectID, ProviderMessageID: update.ProviderMessageID})
	if postgres.IsNotFound(err) {
		return sqlc.EmailMessage{}, false, nil
	}
	if err != nil {
		return sqlc.EmailMessage{}, false, fmt.Errorf("load email message by provider ID: %w", err)
	}
	return message, true, nil
}

func apply(ctx context.Context, db *postgres.DB, projectID uuid.UUID, update Update) error {
	return db.Tx(ctx, func(q *sqlc.Queries) error {
		message, found, err := find(ctx, q, projectID, update)
		if err != nil || !found || rank[update.Status] <= rank[message.Status] {
			return err
		}
		detail := securitylog.DetailText(update.Detail)
		message, err = q.UpdateEmailMessageStatus(ctx, sqlc.UpdateEmailMessageStatusParams{ID: message.ID, Status: update.Status, StatusDetail: detail})
		if err != nil {
			return fmt.Errorf("update email message status: %w", err)
		}
		project, err := q.GetProject(ctx, message.ProjectID)
		if err != nil {
			return fmt.Errorf("load email project: %w", err)
		}
		if update.Permanent && update.Status != Delivered {
			if err := suppress(ctx, q, project, strings.ToLower(message.ToAddress), update.Status); err != nil {
				return err
			}
		}
		record := securitylog.Event{
			Project: project,
			Type:    eventTypes[update.Status],
			Failure: update.Status != Delivered,
			Origin:  securitylog.Origin{Source: securitylog.SourceSystem},
			Actor:   securitylog.Actor{Kind: securitylog.ActorSystem},
			Email:   strings.ToLower(message.ToAddress),
			Target:  securitylog.Target{Type: "email_message", ID: &message.ID},
			Detail:  map[string]any{"status": update.Status, "detail": detail},
		}
		if message.EndUserID != nil {
			user, err := q.GetEndUser(ctx, sqlc.GetEndUserParams{ProjectID: message.ProjectID, ID: *message.EndUserID})
			if err == nil {
				record.User = &user
			} else if !postgres.IsNotFound(err) {
				return fmt.Errorf("load email recipient: %w", err)
			}
		}
		return securitylog.Write(ctx, q, record)
	})
}

func suppress(ctx context.Context, q *sqlc.Queries, project sqlc.Project, email, status string) error {
	reason := "bounce"
	if status == Complained {
		reason = "complaint"
	}
	suppression, err := q.CreateSuppression(ctx, sqlc.CreateSuppressionParams{ProjectID: project.ID, Email: email, Reason: reason})
	if postgres.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("suppress address: %w", err)
	}
	return securitylog.Write(ctx, q, securitylog.Event{
		Project: project,
		Type:    emailauthnv1.EventType_EVENT_TYPE_SUPPRESSION_CREATED,
		Origin:  securitylog.Origin{Source: securitylog.SourceSystem},
		Actor:   securitylog.Actor{Kind: securitylog.ActorSystem},
		Email:   email,
		Target:  securitylog.Target{Type: "suppression", ID: &suppression.ID, Label: email, Resource: resource.Format(resource.Suppression, project.ID, suppression.ID)},
		Detail:  map[string]any{"reason": reason},
	})
}
