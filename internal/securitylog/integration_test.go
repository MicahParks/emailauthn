//go:build integration

package securitylog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestStdoutWritesCommittedEventsOnly(t *testing.T) {
	ctx := context.Background()
	db := postgrestest.New(t)
	if _, err := db.CreateProject(ctx, sqlc.CreateProjectParams{DisplayName: "System", System: true}); err != nil {
		t.Fatal(err)
	}
	project, err := db.CreateProject(ctx, sqlc.CreateProjectParams{DisplayName: "Storefront"})
	if err != nil {
		t.Fatal(err)
	}
	out := &lockedBuffer{}
	sink := &securitylog.Stdout{Logger: slog.New(slog.DiscardHandler), DB: db, Out: out}
	running, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		sink.Run(running)
		close(done)
	}()
	write := func(q *sqlc.Queries, email string) error {
		return securitylog.Write(ctx, q, securitylog.Event{
			Project: project,
			Type:    emailauthnv1.EventType_EVENT_TYPE_USER_CREATED,
			Email:   email,
			Detail:  map[string]any{"source": "test"},
		})
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "warm@example.com") {
		if time.Now().After(deadline) {
			t.Fatal("the sink never started")
		}
		if err := db.Tx(ctx, func(q *sqlc.Queries) error { return write(q, "warm@example.com") }); err != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
	}

	rollback := errors.New("roll back")
	err = db.Tx(ctx, func(q *sqlc.Queries) error {
		if err := write(q, "gone@example.com"); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	for _, email := range []string{"first@example.com", "second@example.com"} {
		if err := db.Tx(ctx, func(q *sqlc.Queries) error { return write(q, email) }); err != nil {
			t.Fatal(err)
		}
	}
	deadline = time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "second@example.com") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	stop()
	<-done

	var emails []string
	for line := range strings.Lines(out.String()) {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("not a JSON line: %q", line)
		}
		if record["msg"] != "security_event" || record["type"] != "EVENT_TYPE_USER_CREATED" || record["project"] != "projects/"+project.ID.String() {
			t.Fatalf("unexpected record %v", record)
		}
		if detail, _ := record["detail"].(map[string]any); detail["source"] != "test" {
			t.Fatalf("the record's detail is %v", record["detail"])
		}
		if email := record["email"].(string); email != "warm@example.com" {
			emails = append(emails, email)
		}
	}
	if strings.Join(emails, ",") != "first@example.com,second@example.com" {
		t.Fatalf("stdout carried %v", emails)
	}
}
