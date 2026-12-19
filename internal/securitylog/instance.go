package securitylog

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

const (
	stateVersion = "version"
	stateConfig  = "config_fingerprint"
	stateLicense = "license_fingerprint"
)

type Boot struct {
	Version      string
	Fingerprints map[string]string
	Unchanged    func(name, fingerprint string) bool
	License      string
	LicenseID    string
}

func (b Boot) license() string {
	if b.LicenseID == "" {
		return b.License
	}
	return b.License + ":" + b.LicenseID
}

func RecordBoot(ctx context.Context, db *postgres.DB, b Boot) error {
	system := Event{Origin: Origin{Source: SourceSystem}, Actor: Actor{Kind: ActorSystem}}
	return db.Tx(ctx, func(q *sqlc.Queries) error {
		rows, err := q.ListInstanceState(ctx)
		if err != nil {
			return fmt.Errorf("load instance state: %w", err)
		}
		state := make(map[string]string, len(rows))
		for _, row := range rows {
			state[row.Key] = row.Value
		}
		started := system
		started.Type = emailauthnv1.EventType_EVENT_TYPE_INSTANCE_STARTED
		started.Detail = map[string]any{"version": b.Version}
		if previous, ok := state[stateVersion]; ok && previous != b.Version {
			started.Detail["previous_version"] = previous
		}
		if err := Write(ctx, q, started); err != nil {
			return err
		}
		if raw, ok := state[stateConfig]; ok {
			var previous map[string]string
			if err := json.Unmarshal([]byte(raw), &previous); err != nil {
				return fmt.Errorf("decode the last boot's settings: %w", err)
			}
			if changed := b.changed(previous); len(changed) > 0 {
				event := system
				event.Type = emailauthnv1.EventType_EVENT_TYPE_INSTANCE_CONFIG_CHANGED
				event.Detail = map[string]any{"variables": changed}
				if err := Write(ctx, q, event); err != nil {
					return err
				}
			}
		}
		if previous, ok := state[stateLicense]; ok && previous != b.license() {
			event := system
			event.Type = emailauthnv1.EventType_EVENT_TYPE_LICENSE_CHANGED
			event.Detail = map[string]any{"license": b.License, "previous_license": previousKind(previous)}
			if b.LicenseID != "" {
				event.Detail["license_id"] = b.LicenseID
			}
			if err := Write(ctx, q, event); err != nil {
				return err
			}
		}
		fingerprints, err := json.Marshal(b.Fingerprints)
		if err != nil {
			return fmt.Errorf("encode settings: %w", err)
		}
		now := time.Now()
		for key, value := range map[string]string{stateVersion: b.Version, stateConfig: string(fingerprints), stateLicense: b.license()} {
			if err := q.SetInstanceState(ctx, sqlc.SetInstanceStateParams{Key: key, Value: value, UpdatedAt: now}); err != nil {
				return fmt.Errorf("record instance state: %w", err)
			}
		}
		return nil
	})
}

func (b Boot) changed(previous map[string]string) []string {
	var changed []string
	for name, fingerprint := range previous {
		if _, still := b.Fingerprints[name]; !still || !b.Unchanged(name, fingerprint) {
			changed = append(changed, name)
		}
	}
	for name := range b.Fingerprints {
		if _, before := previous[name]; !before {
			changed = append(changed, name)
		}
	}
	slices.Sort(changed)
	return changed
}

func previousKind(fingerprint string) string {
	kind, _, _ := strings.Cut(fingerprint, ":")
	return kind
}
