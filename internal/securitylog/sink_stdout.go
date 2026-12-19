package securitylog

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"sync"
	"time"
	"uuid"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

const (
	stdoutPoll       = 250 * time.Millisecond
	stdoutLastDrain  = 10 * time.Second
	stdoutSettle     = 2 * time.Minute
	stdoutBatch      = 500
	stdoutPendingMax = 100_000
	stdoutMessage    = "security_event"
)

var stdoutSinks struct {
	sync.Mutex
	sinks []*Stdout
}

func written(id uuid.UUID) {
	stdoutSinks.Lock()
	defer stdoutSinks.Unlock()
	for _, s := range stdoutSinks.sinks {
		s.add(id)
	}
}

type pendingEvent struct {
	id   uuid.UUID
	seen time.Time
}

type Stdout struct {
	Logger *slog.Logger
	DB     *postgres.DB
	Out    io.Writer

	mu      sync.Mutex
	pending []pendingEvent
	dropped int
}

func NewStdout(l *slog.Logger, db *postgres.DB, out io.Writer) *Stdout {
	s := &Stdout{Logger: l, DB: db, Out: out}
	s.register()
	return s
}

func (s *Stdout) Run(ctx context.Context) {
	s.register()
	defer s.unregister()
	system, err := s.DB.GetSystemProject(ctx)
	if err != nil {
		s.Logger.ErrorContext(ctx, "the security event stdout sink could not load the system project",
			"error", err,
		)
		return
	}
	out := slog.New(slog.NewJSONHandler(s.Out, nil))
	ticker := time.NewTicker(stdoutPoll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			last, cancel := context.WithTimeout(context.WithoutCancel(ctx), stdoutLastDrain)
			defer cancel()
			s.drain(last, out, system.ID)
			return
		case <-ticker.C:
			s.drain(ctx, out, system.ID)
		}
	}
}

func (s *Stdout) register() {
	stdoutSinks.Lock()
	defer stdoutSinks.Unlock()
	if !slices.Contains(stdoutSinks.sinks, s) {
		stdoutSinks.sinks = append(stdoutSinks.sinks, s)
	}
}

func (s *Stdout) unregister() {
	stdoutSinks.Lock()
	defer stdoutSinks.Unlock()
	stdoutSinks.sinks = slices.DeleteFunc(stdoutSinks.sinks, func(other *Stdout) bool { return other == s })
}

func (s *Stdout) add(id uuid.UUID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pending) >= stdoutPendingMax {
		s.dropped++
		return
	}
	s.pending = append(s.pending, pendingEvent{id: id, seen: time.Now()})
}

func (s *Stdout) take() ([]pendingEvent, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	taken, dropped := s.pending, s.dropped
	s.pending, s.dropped = nil, 0
	return taken, dropped
}

func (s *Stdout) keep(waiting []pendingEvent) {
	if len(waiting) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending = append(waiting, s.pending...)
}

func (s *Stdout) drain(ctx context.Context, out *slog.Logger, systemProject uuid.UUID) {
	taken, dropped := s.take()
	if dropped > 0 {
		s.Logger.WarnContext(ctx, "the security event stdout sink fell behind and skipped events",
			"skipped", dropped,
		)
	}
	var waiting []pendingEvent
	for batch := range slices.Chunk(taken, stdoutBatch) {
		ids := make([]uuid.UUID, len(batch))
		for i, p := range batch {
			ids[i] = p.id
		}
		rows, err := s.DB.ListSecurityEventsByID(ctx, ids)
		if err != nil {
			if ctx.Err() == nil {
				s.Logger.ErrorContext(ctx, "the security event stdout sink could not read events",
					"error", err,
				)
			}
			waiting = append(waiting, batch...)
			continue
		}
		found := make(map[uuid.UUID]bool, len(rows))
		for _, row := range rows {
			found[row.ID] = true
			if err := emit(ctx, out, Proto(row, systemProject)); err != nil {
				s.Logger.ErrorContext(ctx, "the security event stdout sink could not encode an event",
					"error", err,
				)
			}
		}
		for _, p := range batch {
			if !found[p.id] && time.Since(p.seen) < stdoutSettle {
				waiting = append(waiting, p)
			}
		}
	}
	s.keep(waiting)
}

func emit(ctx context.Context, out *slog.Logger, event *emailauthnv1.Event) error {
	raw, err := JSON(event)
	if err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fmt.Errorf("decode event %s: %w", event.GetName(), err)
	}
	descriptors := event.ProtoReflect().Descriptor().Fields()
	attrs := make([]slog.Attr, 0, len(fields))
	for i := range descriptors.Len() {
		name := descriptors.Get(i).JSONName()
		if value, ok := fields[name]; ok {
			attrs = append(attrs, slog.Any(name, value))
		}
	}
	out.LogAttrs(ctx, slog.LevelInfo, stdoutMessage, attrs...)
	return nil
}
