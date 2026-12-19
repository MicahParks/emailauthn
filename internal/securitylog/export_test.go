package securitylog

import (
	"bytes"
	"flag"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func id(text string) *uuid.UUID {
	parsed := uuid.MustParse(text)
	return &parsed
}

func addr(text string) *netip.Addr {
	parsed := netip.MustParseAddr(text)
	return &parsed
}

var (
	systemProject = uuid.MustParse("01900000-0000-7000-8000-000000000001")
	exportRows    = []sqlc.SecurityEvent{
		{
			ID:             *id("01900000-0000-7000-8000-0000000000a1"),
			ProjectID:      id("01900000-0000-7000-8000-000000000002"),
			Type:           "sign_in.succeeded",
			Outcome:        "success",
			Source:         "api",
			ActorKind:      "api_key",
			ActorID:        id("01900000-0000-7000-8000-000000000003"),
			ActorLabel:     "Storefront (ea_pk_abcd…)",
			TargetType:     "user",
			TargetID:       id("01900000-0000-7000-8000-000000000004"),
			TargetLabel:    "ada@example.com",
			TargetResource: "projects/01900000-0000-7000-8000-000000000002/users/01900000-0000-7000-8000-000000000004",
			UserID:         id("01900000-0000-7000-8000-000000000004"),
			Email:          "ada@example.com",
			SessionID:      id("01900000-0000-7000-8000-000000000005"),
			FlowID:         id("01900000-0000-7000-8000-000000000006"),
			IpAddress:      addr("203.0.113.7"),
			UserAgent:      "Mozilla/5.0",
			RequestID:      "req-1",
			Detail:         []byte(`{"factors": ["email_code"], "new_device": true}`),
			CreatedAt:      time.Date(2026, 12, 1, 9, 30, 0, 123456000, time.UTC),
		},
		{
			ID:             *id("01900000-0000-7000-8000-0000000000a2"),
			Type:           "member.updated",
			Outcome:        "success",
			Source:         "mcp",
			ActorKind:      "account",
			ActorID:        id("01900000-0000-7000-8000-000000000007"),
			ActorLabel:     "owner@example.com",
			Agent:          "Claude",
			TargetType:     "member",
			TargetID:       id("01900000-0000-7000-8000-000000000008"),
			TargetLabel:    "dev@example.com",
			TargetResource: "projects/01900000-0000-7000-8000-000000000002/members/01900000-0000-7000-8000-000000000008",
			IpAddress:      addr("2001:db8::1"),
			Detail:         []byte(`{"from": "viewer", "role": "developer"}`),
			CreatedAt:      time.Date(2026, 12, 1, 10, 0, 0, 0, time.FixedZone("EST", -5*60*60)),
		},
		{
			ID:          *id("01900000-0000-7000-8000-0000000000a3"),
			ProjectID:   id("01900000-0000-7000-8000-000000000002"),
			Type:        "sign_in.failed",
			Outcome:     "failure",
			Reason:      "code_invalid",
			Source:      "hosted",
			ActorKind:   "anonymous",
			ActorLabel:  "=HYPERLINK(\"http://example.com\")",
			TargetLabel: "-2+3",
			Email:       "+mallory@example.com",
			UserAgent:   "@SUM(1,2)",
			Detail:      []byte(`{"note": "a, \"quoted\" value"}`),
			CreatedAt:   time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
		},
	}
)

func TestExportGolden(t *testing.T) {
	tests := map[string]struct {
		format adminv1.ExportFormat
		header bool
		golden string
	}{
		"csv first page": {format: adminv1.ExportFormat_EXPORT_FORMAT_CSV, header: true, golden: "export.csv"},
		"csv later page": {format: adminv1.ExportFormat_EXPORT_FORMAT_CSV, header: false, golden: "export_page.csv"},
		"jsonl":          {format: adminv1.ExportFormat_EXPORT_FORMAT_JSONL, header: true, golden: "export.jsonl"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var got bytes.Buffer
			encoder, err := NewEncoder(&got, tc.format, systemProject, tc.header)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range exportRows {
				if err := encoder.Encode(row); err != nil {
					t.Fatal(err)
				}
			}
			if err := encoder.Close(); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join("testdata", tc.golden)
			if *update {
				if err := os.WriteFile(path, got.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Fatalf("export differs from %s (go test -run TestExportGolden -update):\n%s", path, got.String())
			}
		})
	}
}

func TestExportFormatRequired(t *testing.T) {
	if _, err := NewEncoder(&bytes.Buffer{}, adminv1.ExportFormat_EXPORT_FORMAT_UNSPECIFIED, systemProject, true); err == nil {
		t.Fatal("an unspecified format was accepted")
	}
}

func TestCSVSafe(t *testing.T) {
	tests := map[string]struct {
		cell string
		want string
	}{
		"empty":      {cell: "", want: ""},
		"plain":      {cell: "ada@example.com", want: "ada@example.com"},
		"formula":    {cell: "=1+1", want: "'=1+1"},
		"plus":       {cell: "+1", want: "'+1"},
		"minus":      {cell: "-1", want: "'-1"},
		"at":         {cell: "@SUM(A1)", want: "'@SUM(A1)"},
		"tab":        {cell: "\tx", want: "'\tx"},
		"return":     {cell: "\rx", want: "'\rx"},
		"inner sign": {cell: "a=b", want: "a=b"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := csvSafe(tc.cell); got != tc.want {
				t.Fatalf("csvSafe(%q) = %q, want %q", tc.cell, got, tc.want)
			}
		})
	}
}

func TestProtoNamesInstanceUsersUnderTheSystemProject(t *testing.T) {
	row := exportRows[1]
	row.UserID = id("01900000-0000-7000-8000-000000000009")
	event := Proto(row, systemProject)
	if event.HasProject() {
		t.Fatalf("an instance event names project %s", event.GetProject())
	}
	if want := "projects/" + systemProject.String() + "/users/01900000-0000-7000-8000-000000000009"; event.GetEndUser() != want {
		t.Fatalf("end_user = %s, want %s", event.GetEndUser(), want)
	}
}
