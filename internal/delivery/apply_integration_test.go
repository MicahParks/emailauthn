//go:build integration

package delivery_test

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"testing"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/delivery"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func sent(t *testing.T, db *postgres.DB, projectID uuid.UUID, to, providerID string) sqlc.EmailMessage {
	t.Helper()
	message, err := db.CreateEmailMessage(context.Background(), sqlc.CreateEmailMessageParams{
		ID:                uuid.NewV7(),
		ProjectID:         projectID,
		ToAddress:         to,
		Subject:           "Your sign-in code",
		Purpose:           "sign_in",
		Preset:            "code",
		Locale:            "en",
		Status:            "sent",
		ProviderKind:      "postmark",
		ProviderMessageID: providerID,
	})
	if err != nil {
		t.Fatal(err)
	}
	return message
}

func reload(t *testing.T, db *postgres.DB, message sqlc.EmailMessage) sqlc.EmailMessage {
	t.Helper()
	message, err := db.GetEmailMessage(context.Background(), sqlc.GetEmailMessageParams{ProjectID: message.ProjectID, ID: message.ID})
	if err != nil {
		t.Fatal(err)
	}
	return message
}

func eventsOf(t *testing.T, db *postgres.DB, projectID uuid.UUID) map[string][]sqlc.SecurityEvent {
	t.Helper()
	rows, err := db.ListSecurityEvents(context.Background(), sqlc.ListSecurityEventsParams{ProjectIds: []uuid.UUID{projectID}, RowLimit: 100})
	if err != nil {
		t.Fatal(err)
	}
	byType := map[string][]sqlc.SecurityEvent{}
	for _, e := range rows {
		byType[e.Type] = append(byType[e.Type], e)
	}
	return byType
}

func TestApplySuppresses(t *testing.T) {
	ctx := context.Background()
	db := postgrestest.New(t)
	type send struct {
		to         string
		providerID string
		status     string
		permanent  bool
		byProvider bool
	}
	tests := map[string]struct {
		sends       []send
		wantStatus  []string
		wantEmail   string
		wantReason  string
		wantEmailed map[string]int
	}{
		"a permanent bounce": {
			sends:       []send{{to: "Bounce@Example.COM", status: delivery.Bounced, permanent: true}},
			wantStatus:  []string{delivery.Bounced},
			wantEmail:   "bounce@example.com",
			wantReason:  "bounce",
			wantEmailed: map[string]int{"email.bounced": 1},
		},
		"a complaint": {
			sends:       []send{{to: "Complains@Example.com", status: delivery.Complained, permanent: true}},
			wantStatus:  []string{delivery.Complained},
			wantEmail:   "complains@example.com",
			wantReason:  "complaint",
			wantEmailed: map[string]int{"email.complained": 1},
		},
		"a bounce found by the provider's ID": {
			sends:       []send{{to: "provider@example.com", providerID: "pm-provider-1", status: delivery.Bounced, permanent: true, byProvider: true}},
			wantStatus:  []string{delivery.Bounced},
			wantEmail:   "provider@example.com",
			wantReason:  "bounce",
			wantEmailed: map[string]int{"email.bounced": 1},
		},
		"a transient bounce": {
			sends:       []send{{to: "soft@example.com", status: delivery.Bounced}},
			wantStatus:  []string{delivery.Bounced},
			wantEmailed: map[string]int{"email.bounced": 1},
		},
		"a second permanent bounce for a suppressed address": {
			sends: []send{
				{to: "twice@example.com", status: delivery.Bounced, permanent: true},
				{to: "TWICE@example.com", status: delivery.Bounced, permanent: true},
			},
			wantStatus:  []string{delivery.Bounced, delivery.Bounced},
			wantEmail:   "twice@example.com",
			wantReason:  "bounce",
			wantEmailed: map[string]int{"email.bounced": 2},
		},
		"a complaint after a bounce": {
			sends: []send{
				{to: "both@example.com", status: delivery.Bounced, permanent: true},
				{to: "both@example.com", status: delivery.Complained, permanent: true},
			},
			wantStatus:  []string{delivery.Bounced, delivery.Complained},
			wantEmail:   "both@example.com",
			wantReason:  "bounce",
			wantEmailed: map[string]int{"email.bounced": 1, "email.complained": 1},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			project, err := db.CreateProject(ctx, sqlc.CreateProjectParams{DisplayName: name})
			if err != nil {
				t.Fatal(err)
			}
			var ids []uuid.UUID
			for _, s := range tc.sends {
				message := sent(t, db, project.ID, s.to, s.providerID)
				update := delivery.Update{MessageID: message.ID.String(), Recipient: s.to, Status: s.status, Permanent: s.permanent, Detail: "mailbox does not exist"}
				if s.byProvider {
					update.MessageID, update.ProviderMessageID = "", s.providerID
				}
				if err := delivery.Apply(ctx, db, project.ID, []delivery.Update{update}); err != nil {
					t.Fatal(err)
				}
				ids = append(ids, message.ID)
			}
			for i, id := range ids {
				if message := reload(t, db, sqlc.EmailMessage{ProjectID: project.ID, ID: id}); message.Status != tc.wantStatus[i] {
					t.Fatalf("message %d is %q, want %q", i, message.Status, tc.wantStatus[i])
				}
			}

			events := eventsOf(t, db, project.ID)
			created := events["suppression.created"]
			delete(events, "suppression.created")
			emailed := map[string]int{}
			for typ, rows := range events {
				emailed[typ] = len(rows)
			}
			if !maps.Equal(emailed, tc.wantEmailed) {
				t.Fatalf("delivery events %v, want %v", emailed, tc.wantEmailed)
			}

			suppressions, err := db.ListSuppressions(ctx, sqlc.ListSuppressionsParams{ProjectID: project.ID, RowLimit: 10})
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantEmail == "" {
				if len(created) != 0 || len(suppressions) != 0 {
					t.Fatalf("%d suppression.created events and suppressions %v, want none", len(created), suppressions)
				}
				return
			}
			if len(suppressions) != 1 || suppressions[0].Email != tc.wantEmail || suppressions[0].Reason != tc.wantReason {
				t.Fatalf("suppressions %v, want one of %s for %s", suppressions, tc.wantEmail, tc.wantReason)
			}
			if len(created) != 1 {
				t.Fatalf("%d suppression.created events, want 1", len(created))
			}
			e := created[0]
			suppression := suppressions[0]
			if e.ProjectID == nil || *e.ProjectID != project.ID {
				t.Fatalf("project %v, want %s", e.ProjectID, project.ID)
			}
			if e.ActorKind != "system" || e.ActorID != nil || e.Source != "system" || e.Outcome != "success" {
				t.Fatalf("actor %s %v, source %s, outcome %s", e.ActorKind, e.ActorID, e.Source, e.Outcome)
			}
			if e.Email != tc.wantEmail {
				t.Fatalf("email %q, want %q", e.Email, tc.wantEmail)
			}
			wantResource := resource.Format(resource.Suppression, project.ID, suppression.ID)
			if e.TargetType != "suppression" || e.TargetID == nil || *e.TargetID != suppression.ID || e.TargetLabel != tc.wantEmail || e.TargetResource != wantResource {
				t.Fatalf("target %s %v %q %q, want suppression %s %q %q", e.TargetType, e.TargetID, e.TargetLabel, e.TargetResource, suppression.ID, tc.wantEmail, wantResource)
			}
			var detail map[string]any
			if err := json.Unmarshal(e.Detail, &detail); err != nil {
				t.Fatal(err)
			}
			if len(detail) != 1 || detail["reason"] != tc.wantReason {
				t.Fatalf("detail %v, want reason %s", detail, tc.wantReason)
			}
		})
	}
}

func TestApplyStoresAnyDetail(t *testing.T) {
	ctx := context.Background()
	db := postgrestest.New(t)
	tests := map[string]struct {
		detail string
		want   string
	}{
		"as the provider sent it": {detail: "550 5.1.1 no such mailbox", want: "550 5.1.1 no such mailbox"},
		"a NUL":                   {detail: "550\x00 no such mailbox", want: "550 no such mailbox"},
		"long":                    {detail: strings.Repeat("x", 9000), want: strings.Repeat("x", 1024)},
		"long, every byte escaped as six in JSON": {
			detail: strings.Repeat("\x01", 9000),
			want:   strings.Repeat("\x01", 1024),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			project, err := db.CreateProject(ctx, sqlc.CreateProjectParams{DisplayName: name})
			if err != nil {
				t.Fatal(err)
			}
			message := sent(t, db, project.ID, "bounce@example.com", "")
			if err := delivery.Apply(ctx, db, project.ID, []delivery.Update{{MessageID: message.ID.String(), Status: delivery.Bounced, Permanent: true, Detail: tc.detail}}); err != nil {
				t.Fatal(err)
			}
			if message = reload(t, db, message); message.Status != delivery.Bounced || message.StatusDetail != tc.want {
				t.Fatalf("the message is %q with %q", message.Status, message.StatusDetail)
			}
			events := eventsOf(t, db, project.ID)
			if len(events["email.bounced"]) != 1 || len(events["suppression.created"]) != 1 {
				t.Fatalf("%d email.bounced and %d suppression.created events, want one of each", len(events["email.bounced"]), len(events["suppression.created"]))
			}
			var detail map[string]string
			if err := json.Unmarshal(events["email.bounced"][0].Detail, &detail); err != nil || detail["detail"] != tc.want {
				t.Fatalf("the event's detail is %q (%v)", detail["detail"], err)
			}
		})
	}
}

func TestApplyContinuesPastAFailure(t *testing.T) {
	ctx := context.Background()
	db := postgrestest.New(t)
	project, err := db.CreateProject(ctx, sqlc.CreateProjectParams{DisplayName: "Batch"})
	if err != nil {
		t.Fatal(err)
	}
	refused, after := sent(t, db, project.ID, "refused@example.com", ""), sent(t, db, project.ID, "after@example.com", "")
	if err := postgres.Exec(ctx, db, "ALTER TABLE suppression ADD CONSTRAINT refused CHECK (email <> 'refused@example.com')"); err != nil {
		t.Fatal(err)
	}
	batch := []delivery.Update{
		{MessageID: refused.ID.String(), Status: delivery.Bounced, Permanent: true},
		{MessageID: after.ID.String(), Status: delivery.Bounced, Permanent: true},
	}
	if err := delivery.Apply(ctx, db, project.ID, batch); err == nil {
		t.Fatal("the failed update was not reported, so the provider would not send it again")
	}
	if refused, after = reload(t, db, refused), reload(t, db, after); refused.Status != "sent" || after.Status != delivery.Bounced {
		t.Fatalf("the failed update left %q and the one after it %q", refused.Status, after.Status)
	}

	if err := postgres.Exec(ctx, db, "ALTER TABLE suppression DROP CONSTRAINT refused"); err != nil {
		t.Fatal(err)
	}
	if err := delivery.Apply(ctx, db, project.ID, batch); err != nil {
		t.Fatal(err)
	}
	events := eventsOf(t, db, project.ID)
	if refused = reload(t, db, refused); refused.Status != delivery.Bounced || len(events["email.bounced"]) != 2 || len(events["suppression.created"]) != 2 {
		t.Fatalf("after the batch was sent again the message is %q, with %d email.bounced and %d suppression.created events", refused.Status, len(events["email.bounced"]), len(events["suppression.created"]))
	}
}

func TestApplyWaitsForAConcurrentUpdate(t *testing.T) {
	ctx := context.Background()
	db := postgrestest.New(t)
	bounce := func(q *sqlc.Queries, message, _ sqlc.EmailMessage) error {
		_, err := q.UpdateEmailMessageStatus(ctx, sqlc.UpdateEmailMessageStatusParams{ID: message.ID, Status: delivery.Bounced})
		return err
	}
	tests := map[string]struct {
		open   func(q *sqlc.Queries, message, other sqlc.EmailMessage) error
		update func(message sqlc.EmailMessage) delivery.Update
	}{
		"delivered after a bounce": {
			open: bounce,
			update: func(message sqlc.EmailMessage) delivery.Update {
				return delivery.Update{MessageID: message.ID.String(), Status: delivery.Delivered}
			},
		},
		"delivered after a bounce, by the provider's ID": {
			open: bounce,
			update: func(message sqlc.EmailMessage) delivery.Update {
				return delivery.Update{ProviderMessageID: message.ProviderMessageID, Status: delivery.Delivered}
			},
		},
		"the same bounce twice": {
			open: bounce,
			update: func(message sqlc.EmailMessage) delivery.Update {
				return delivery.Update{MessageID: message.ID.String(), Status: delivery.Bounced, Permanent: true}
			},
		},
		"another message to the address bounces": {
			open: func(q *sqlc.Queries, _, other sqlc.EmailMessage) error {
				_, err := q.CreateSuppression(ctx, sqlc.CreateSuppressionParams{ProjectID: other.ProjectID, Email: other.ToAddress, Reason: "bounce"})
				return err
			},
			update: func(message sqlc.EmailMessage) delivery.Update {
				return delivery.Update{MessageID: message.ID.String(), Status: delivery.Bounced, Permanent: true}
			},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			project, err := db.CreateProject(ctx, sqlc.CreateProjectParams{DisplayName: name})
			if err != nil {
				t.Fatal(err)
			}
			message := sent(t, db, project.ID, "bounce@example.com", "pm-1")
			other := sent(t, db, project.ID, "bounce@example.com", "pm-2")
			commit := postgrestest.Hold(t, db, func(q *sqlc.Queries) error { return tc.open(q, message, other) })
			applied := postgrestest.Blocked(t, db, func() error {
				return delivery.Apply(ctx, db, project.ID, []delivery.Update{tc.update(message)})
			})
			commit()
			if err := applied(); err != nil {
				t.Fatal(err)
			}
			if message = reload(t, db, message); message.Status != delivery.Bounced {
				t.Fatalf("the message is %q, want %q", message.Status, delivery.Bounced)
			}
			if events := eventsOf(t, db, project.ID); len(events["email.delivered"]) != 0 || len(events["suppression.created"]) != 0 {
				t.Fatalf("%d email.delivered and %d suppression.created events beside the concurrent update's own", len(events["email.delivered"]), len(events["suppression.created"]))
			}
		})
	}
}
