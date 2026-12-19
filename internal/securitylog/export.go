package securitylog

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
	"uuid"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/wire"
)

var csvColumns = []string{
	"id", "project_id", "type", "outcome", "reason", "source", "actor_kind", "actor_id", "actor_label", "agent",
	"target_type", "target_id", "target_label", "target_resource", "user_id", "email", "session_id", "flow_id",
	"oidc_client_id", "ip_address", "user_agent", "request_id", "detail", "created_at",
}

func Proto(row sqlc.SecurityEvent, systemProject uuid.UUID) *emailauthnv1.Event {
	out := emailauthnv1.Event_builder{
		Name:       proto.String(resource.Format(resource.Event, row.ID)),
		Type:       wire.EventTypeOf(row.Type).Enum(),
		CreateTime: timestamppb.New(row.CreatedAt),
		Outcome:    wire.EnumOf[emailauthnv1.EventOutcome](row.Outcome).Enum(),
		Reason:     proto.String(row.Reason),
		Actor: emailauthnv1.EventActor_builder{
			Kind:  wire.EnumOf[emailauthnv1.EventActorKind](row.ActorKind).Enum(),
			Id:    proto.String(idText(row.ActorID)),
			Label: proto.String(row.ActorLabel),
			Agent: proto.String(row.Agent),
		}.Build(),
		Email:        proto.String(row.Email),
		UserAgent:    proto.String(row.UserAgent),
		RequestId:    proto.String(row.RequestID),
		Source:       wire.EnumOf[emailauthnv1.EventSource](row.Source).Enum(),
		OidcClientId: proto.String(row.OidcClientID),
		Detail:       wire.Struct(row.Detail),
	}.Build()
	project := systemProject
	if row.ProjectID != nil {
		project = *row.ProjectID
		out.SetProject(resource.Format(resource.Project, project))
	}
	if row.TargetType != "" {
		out.SetTarget(emailauthnv1.EventTarget_builder{
			Type:     proto.String(row.TargetType),
			Id:       proto.String(idText(row.TargetID)),
			Label:    proto.String(row.TargetLabel),
			Resource: proto.String(row.TargetResource),
		}.Build())
	}
	if row.UserID != nil {
		out.SetEndUser(resource.Format(resource.User, project, *row.UserID))
	}
	if row.IpAddress != nil {
		out.SetIpAddress(row.IpAddress.String())
	}
	return out
}

func JSON(event *emailauthnv1.Event) ([]byte, error) {
	raw, err := protojson.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("encode event %s: %w", event.GetName(), err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return nil, fmt.Errorf("compact event %s: %w", event.GetName(), err)
	}
	return compact.Bytes(), nil
}

type Encoder struct {
	w             io.Writer
	csv           *csv.Writer
	systemProject uuid.UUID
}

func NewEncoder(w io.Writer, format adminv1.ExportFormat, systemProject uuid.UUID, header bool) (*Encoder, error) {
	e := &Encoder{w: w, systemProject: systemProject}
	switch format {
	case adminv1.ExportFormat_EXPORT_FORMAT_JSONL:
		return e, nil
	case adminv1.ExportFormat_EXPORT_FORMAT_CSV:
		e.csv = csv.NewWriter(w)
		if header {
			if err := e.csv.Write(csvColumns); err != nil {
				return nil, fmt.Errorf("write CSV header: %w", err)
			}
		}
		return e, nil
	default:
		return nil, fmt.Errorf("export format %v is not CSV or JSONL", format)
	}
}

func (e *Encoder) Encode(row sqlc.SecurityEvent) error {
	if e.csv != nil {
		if err := e.csv.Write(csvRecord(row)); err != nil {
			return fmt.Errorf("write CSV row: %w", err)
		}
		return nil
	}
	line, err := JSON(Proto(row, e.systemProject))
	if err != nil {
		return err
	}
	if _, err := e.w.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("write JSON line: %w", err)
	}
	return nil
}

func (e *Encoder) Close() error {
	if e.csv == nil {
		return nil
	}
	e.csv.Flush()
	if err := e.csv.Error(); err != nil {
		return fmt.Errorf("write CSV: %w", err)
	}
	return nil
}

func csvRecord(row sqlc.SecurityEvent) []string {
	ip := ""
	if row.IpAddress != nil {
		ip = row.IpAddress.String()
	}
	var detail bytes.Buffer
	if err := json.Compact(&detail, row.Detail); err != nil {
		detail.Reset()
		detail.WriteString("{}")
	}
	record := []string{
		idText(&row.ID), idText(row.ProjectID), row.Type, row.Outcome, row.Reason, row.Source, row.ActorKind,
		idText(row.ActorID), row.ActorLabel, row.Agent, row.TargetType, idText(row.TargetID), row.TargetLabel,
		row.TargetResource, idText(row.UserID), row.Email, idText(row.SessionID), idText(row.FlowID), row.OidcClientID,
		ip, row.UserAgent, row.RequestID, detail.String(), row.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	for i, cell := range record {
		record[i] = csvSafe(cell)
	}
	return record
}

func csvSafe(cell string) string {
	if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
		return "'" + cell
	}
	return cell
}
