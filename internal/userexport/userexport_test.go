package userexport

import (
	"testing"
	"time"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
)

func TestCell(t *testing.T) {
	tests := map[string]struct {
		in, want string
	}{
		"plain":      {in: "ada@example.com", want: "ada@example.com"},
		"empty":      {in: "", want: ""},
		"formula":    {in: "=HYPERLINK(1)", want: "'=HYPERLINK(1)"},
		"plus":       {in: "+1", want: "'+1"},
		"minus":      {in: "-1", want: "'-1"},
		"at":         {in: "@x", want: "'@x"},
		"tab":        {in: "\tx", want: "'\tx"},
		"in the end": {in: "x=1", want: "x=1"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := Cell(tc.in); got != tc.want {
				t.Fatalf("Cell(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestRow(t *testing.T) {
	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.FixedZone("x", 3600))
	external := "=cmd"
	row := Row(sqlc.EndUser{ID: uuid.UUID{1}, Email: "a@example.com", ExternalID: &external, BlockedAt: &created, CreatedAt: created, Metadata: []byte(`{}`), CustomClaims: []byte(`{"a":1}`)})
	if len(row) != len(Columns) || row[3] != "'=cmd" || row[4] != "true" || row[5] != "2026-12-01T09:00:00Z" || row[2] != "" || row[8] != `{"a":1}` {
		t.Fatalf("Row = %q", row)
	}
}
