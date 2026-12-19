package identity

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
)

func TestGroupFieldsApply(t *testing.T) {
	staff := sqlc.UserGroup{DisplayName: "Staff", AutoJoin: "domains", AutoJoinDomains: []string{"example.com"}}
	tests := map[string]struct {
		current sqlc.UserGroup
		group   *emailauthnv1.Group
		paths   []string
		want    sqlc.UserGroup
		invalid bool
	}{
		"create with defaults": {
			current: sqlc.UserGroup{AutoJoin: "off"},
			group:   emailauthnv1.Group_builder{DisplayName: proto.String("  Admins ")}.Build(),
			paths:   []string{"display_name", "description", "auto_join", "auto_join_domains"},
			want:    sqlc.UserGroup{DisplayName: "Admins", AutoJoin: "off", AutoJoinDomains: []string{}},
		},
		"create for everyone": {
			current: sqlc.UserGroup{AutoJoin: "off"},
			group:   emailauthnv1.Group_builder{DisplayName: proto.String("All"), AutoJoin: emailauthnv1.GroupAutoJoin_GROUP_AUTO_JOIN_EVERYONE.Enum()}.Build(),
			paths:   []string{"display_name", "description", "auto_join", "auto_join_domains"},
			want:    sqlc.UserGroup{DisplayName: "All", AutoJoin: "everyone", AutoJoinDomains: []string{}},
		},
		"domains normalized and deduplicated": {
			current: sqlc.UserGroup{AutoJoin: "off"},
			group: emailauthnv1.Group_builder{
				DisplayName:     proto.String("Staff"),
				AutoJoin:        emailauthnv1.GroupAutoJoin_GROUP_AUTO_JOIN_DOMAINS.Enum(),
				AutoJoinDomains: []string{" @Example.com", "example.com.", "corp.example.org", "Bücher.de"},
			}.Build(),
			paths: []string{"display_name", "description", "auto_join", "auto_join_domains"},
			want:  sqlc.UserGroup{DisplayName: "Staff", AutoJoin: "domains", AutoJoinDomains: []string{"example.com", "corp.example.org", "xn--bcher-kva.de"}},
		},
		"rename keeps the rest": {
			current: staff,
			group:   emailauthnv1.Group_builder{DisplayName: proto.String("Employees")}.Build(),
			paths:   []string{"display_name"},
			want:    sqlc.UserGroup{DisplayName: "Employees", AutoJoin: "domains", AutoJoinDomains: []string{"example.com"}},
		},
		"leaving domains clears them": {
			current: staff,
			group:   emailauthnv1.Group_builder{AutoJoin: emailauthnv1.GroupAutoJoin_GROUP_AUTO_JOIN_OFF.Enum()}.Build(),
			paths:   []string{"auto_join"},
			want:    sqlc.UserGroup{DisplayName: "Staff", AutoJoin: "off", AutoJoinDomains: []string{}},
		},
		"unspecified is off": {
			current: staff,
			group:   &emailauthnv1.Group{},
			paths:   []string{"auto_join"},
			want:    sqlc.UserGroup{DisplayName: "Staff", AutoJoin: "off", AutoJoinDomains: []string{}},
		},
		"new domains alone": {
			current: staff,
			group:   emailauthnv1.Group_builder{AutoJoinDomains: []string{"example.net"}}.Build(),
			paths:   []string{"auto_join_domains"},
			want:    sqlc.UserGroup{DisplayName: "Staff", AutoJoin: "domains", AutoJoinDomains: []string{"example.net"}},
		},
		"empty name": {
			current: staff, group: emailauthnv1.Group_builder{DisplayName: proto.String("  ")}.Build(), paths: []string{"display_name"}, invalid: true,
		},
		"name of 100 characters": {
			current: staff,
			group:   emailauthnv1.Group_builder{DisplayName: proto.String(strings.Repeat("é", 100))}.Build(),
			paths:   []string{"display_name"},
			want:    sqlc.UserGroup{DisplayName: strings.Repeat("é", 100), AutoJoin: "domains", AutoJoinDomains: []string{"example.com"}},
		},
		"name of 101 characters": {
			current: staff, group: emailauthnv1.Group_builder{DisplayName: proto.String(strings.Repeat("a", 101))}.Build(), paths: []string{"display_name"}, invalid: true,
		},
		"description of 501 characters": {
			current: staff, group: emailauthnv1.Group_builder{Description: proto.String(strings.Repeat("a", 501))}.Build(), paths: []string{"description"}, invalid: true,
		},
		"domains with no domain": {
			current: sqlc.UserGroup{AutoJoin: "off"},
			group:   emailauthnv1.Group_builder{DisplayName: proto.String("Staff"), AutoJoin: emailauthnv1.GroupAutoJoin_GROUP_AUTO_JOIN_DOMAINS.Enum()}.Build(),
			paths:   []string{"display_name", "description", "auto_join", "auto_join_domains"},
			invalid: true,
		},
		"clearing the domains of a domains group": {
			current: staff, group: &emailauthnv1.Group{}, paths: []string{"auto_join_domains"}, invalid: true,
		},
		"domains for everyone": {
			current: sqlc.UserGroup{AutoJoin: "off"},
			group: emailauthnv1.Group_builder{
				DisplayName:     proto.String("All"),
				AutoJoin:        emailauthnv1.GroupAutoJoin_GROUP_AUTO_JOIN_EVERYONE.Enum(),
				AutoJoinDomains: []string{"example.com"},
			}.Build(),
			paths:   []string{"display_name", "description", "auto_join", "auto_join_domains"},
			invalid: true,
		},
		"a domain without a dot": {
			current: staff, group: emailauthnv1.Group_builder{AutoJoinDomains: []string{"localhost"}}.Build(), paths: []string{"auto_join_domains"}, invalid: true,
		},
		"an address for a domain": {
			current: staff, group: emailauthnv1.Group_builder{AutoJoinDomains: []string{"a@example.com"}}.Build(), paths: []string{"auto_join_domains"}, invalid: true,
		},
		"a wildcard": {
			current: staff, group: emailauthnv1.Group_builder{AutoJoinDomains: []string{"*.example.com"}}.Build(), paths: []string{"auto_join_domains"}, invalid: true,
		},
		"51 domains": {
			current: staff,
			group:   emailauthnv1.Group_builder{AutoJoinDomains: slices.Repeat([]string{"example.com"}, 51)}.Build(),
			paths:   []string{"auto_join_domains"},
			invalid: true,
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			f, err := groupFields(tc.group, tc.paths)
			if err != nil {
				t.Fatal(err)
			}
			got, err := f.apply(tc.current)
			if tc.invalid {
				if err == nil {
					t.Fatalf("applied %+v, want an error", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.DisplayName != tc.want.DisplayName || got.Description != tc.want.Description || got.AutoJoin != tc.want.AutoJoin ||
				!slices.Equal(got.AutoJoinDomains, tc.want.AutoJoinDomains) || got.AutoJoinDomains == nil {
				t.Fatalf("applied %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestGroupFieldsFromProto(t *testing.T) {
	if _, err := GroupFieldsFromProto(&emailauthnv1.Group{}, nil); err == nil {
		t.Fatal("no mask was accepted")
	}
	if _, err := GroupFieldsFromProto(&emailauthnv1.Group{}, &fieldmaskpb.FieldMask{Paths: []string{"member_count"}}); err == nil {
		t.Fatal("an output-only path was accepted")
	}
	f, err := GroupFieldsFromProto(&emailauthnv1.Group{}, &fieldmaskpb.FieldMask{Paths: []string{"description"}})
	if err != nil || !slices.Equal(f.names(), []string{"description"}) {
		t.Fatalf("fields %v, %v", f.names(), err)
	}
	if got := NewGroupFields(&emailauthnv1.Group{}).names(); len(got) != 4 {
		t.Fatalf("a new group sets %v", got)
	}
}

func TestAutoJoins(t *testing.T) {
	tests := map[string]struct {
		mode    string
		domains []string
		email   string
		want    bool
	}{
		"everyone":                {mode: "everyone", email: "a@anything.test", want: true},
		"off":                     {mode: "off", email: "a@example.com"},
		"the domain":              {mode: "domains", domains: []string{"example.com"}, email: "a@example.com", want: true},
		"a subdomain":             {mode: "domains", domains: []string{"example.com"}, email: "a@eu.example.com", want: true},
		"a lookalike":             {mode: "domains", domains: []string{"example.com"}, email: "a@badexample.com"},
		"a parent of the domain":  {mode: "domains", domains: []string{"eu.example.com"}, email: "a@example.com"},
		"one of several":          {mode: "domains", domains: []string{"example.org", "example.com"}, email: "a@example.com", want: true},
		"the domain in the local": {mode: "domains", domains: []string{"example.com"}, email: "example.com@other.test"},
		"a unicode address":       {mode: "domains", domains: []string{"xn--bcher-kva.de"}, email: "a@bücher.de", want: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			g := sqlc.ListAutoJoinGroupsRow{AutoJoin: tc.mode, AutoJoinDomains: tc.domains}
			if got := autoJoins(g, tc.email); got != tc.want {
				t.Fatalf("autoJoins(%s %v, %s) = %v, want %v", tc.mode, tc.domains, tc.email, got, tc.want)
			}
		})
	}
}
