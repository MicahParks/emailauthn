//go:build integration

package app_test

import (
	"bytes"
	"encoding/csv"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/webhook"
)

func (b *browser) securityEvents() adminv1connect.SecurityEventServiceClient {
	return adminv1connect.NewSecurityEventServiceClient(rpcClient(b.client, b.h.api))
}

func (h *harness) everyEvent() []sqlc.SecurityEvent {
	h.t.Helper()
	h.settle()
	rows, err := h.db.ListSecurityEvents(h.ctx, sqlc.ListSecurityEventsParams{Instance: true, EveryProject: true, RowLimit: 10_000})
	if err != nil {
		h.t.Fatal(err)
	}
	return rows
}

func (h *harness) newestEvent() uuid.UUID {
	h.t.Helper()
	rows := h.everyEvent()
	if len(rows) == 0 {
		return uuid.UUID{}
	}
	return rows[0].ID
}

func (h *harness) eventsSince(since uuid.UUID) []sqlc.SecurityEvent {
	h.t.Helper()
	var found []sqlc.SecurityEvent
	for _, row := range h.everyEvent() {
		if bytes.Compare(row.ID[:], since[:]) > 0 && !strings.HasPrefix(row.Type, "email.") {
			found = append(found, row)
		}
	}
	return found
}

func listEvents(t *testing.T, b *browser, parent string, filter *adminv1.SecurityEventFilter) ([]*emailauthnv1.Event, error) {
	t.Helper()
	var events []*emailauthnv1.Event
	token := ""
	for {
		resp, err := b.securityEvents().ListSecurityEvents(b.h.ctx, adminv1.ListSecurityEventsRequest_builder{
			Parent: proto.String(parent), Filter: filter, PageSize: proto.Int32(3), PageToken: proto.String(token),
		}.Build())
		if err != nil {
			return nil, err
		}
		events = append(events, resp.GetEvents()...)
		if token = resp.GetNextPageToken(); token == "" {
			return events, nil
		}
	}
}

func describeEvents(events []*emailauthnv1.Event) string {
	lines := make([]string, len(events))
	for i, e := range events {
		lines[i] = strings.Join([]string{e.GetType().String(), e.GetActor().GetLabel(), e.GetProject(), e.GetEmail()}, " ")
	}
	return strings.Join(lines, "\n")
}

func failCode(h *harness, s sdk, email string) {
	h.t.Helper()
	created := h.returnedFlow(s, email)
	wrong := "000000"
	if created.GetCode() == wrong {
		wrong = "111111"
	}
	if _, err := s.flows.AdvanceFlow(h.ctx, emailCodeRequest(created, wrong)); err == nil {
		h.t.Fatal("a wrong code was accepted")
	}
}

func TestSecurityEventLog(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	ada := h.flowSignIn(backend, "ada@example.com").GetUser().GetName()
	failCode(h, backend, "ada@example.com")
	backOffice := w.owner.createProject("Back office")
	w.owner.key(backOffice, adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	viewer := h.signedIn("viewer@example.com")
	h.join(viewer, w.project, viewerRole)
	outsider := h.signedIn("outsider@example.com")
	ownerID := w.owner.accountID()

	all, err := listEvents(t, w.owner, w.project, nil)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := h.db.ListSecurityEvents(h.ctx, sqlc.ListSecurityEventsParams{ProjectIds: []uuid.UUID{mustID(t, w.project)}, RowLimit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != len(stored) || len(all) < 6 {
		t.Fatalf("paging returned %d of the project's %d events", len(all), len(stored))
	}
	for i := 1; i < len(all); i++ {
		if strings.Compare(all[i-1].GetName(), all[i].GetName()) <= 0 {
			t.Fatalf("events are not newest first:\n%s", describeEvents(all))
		}
	}

	tests := map[string]struct {
		filter *adminv1.SecurityEventFilter
		match  func(*emailauthnv1.Event) bool
		least  int
		most   int
	}{
		"types": {
			filter: adminv1.SecurityEventFilter_builder{Types: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_SUCCEEDED}}.Build(),
			match: func(e *emailauthnv1.Event) bool {
				return e.GetType() == emailauthnv1.EventType_EVENT_TYPE_SIGN_IN_SUCCEEDED
			},
			least: 1, most: 1,
		},
		"outcome": {
			filter: adminv1.SecurityEventFilter_builder{Outcome: emailauthnv1.EventOutcome_EVENT_OUTCOME_FAILURE.Enum()}.Build(),
			match: func(e *emailauthnv1.Event) bool {
				return e.GetOutcome() == emailauthnv1.EventOutcome_EVENT_OUTCOME_FAILURE
			},
			least: 1, most: -1,
		},
		"actor kind": {
			filter: adminv1.SecurityEventFilter_builder{ActorKind: emailauthnv1.EventActorKind_EVENT_ACTOR_KIND_ACCOUNT.Enum()}.Build(),
			match: func(e *emailauthnv1.Event) bool {
				return e.GetActor().GetKind() == emailauthnv1.EventActorKind_EVENT_ACTOR_KIND_ACCOUNT && e.GetActor().GetLabel() == "owner@example.com"
			},
			least: 2, most: -1,
		},
		"actor id": {
			filter: adminv1.SecurityEventFilter_builder{ActorId: proto.String(ownerID.String())}.Build(),
			match:  func(e *emailauthnv1.Event) bool { return e.GetActor().GetId() == ownerID.String() },
			least:  2, most: -1,
		},
		"end user": {
			filter: adminv1.SecurityEventFilter_builder{EndUser: proto.String(ada)}.Build(),
			match:  func(e *emailauthnv1.Event) bool { return e.GetEndUser() == ada },
			least:  2, most: -1,
		},
		"email, normalized": {
			filter: adminv1.SecurityEventFilter_builder{Email: proto.String(" ADA@Example.com ")}.Build(),
			match:  func(e *emailauthnv1.Event) bool { return e.GetEmail() == "ada@example.com" },
			least:  2, most: -1,
		},
		"ip address": {
			filter: adminv1.SecurityEventFilter_builder{IpAddress: proto.String("127.0.0.1")}.Build(),
			match:  func(e *emailauthnv1.Event) bool { return e.GetIpAddress() == "127.0.0.1" },
			least:  2, most: -1,
		},
		"sources": {
			filter: adminv1.SecurityEventFilter_builder{Sources: []emailauthnv1.EventSource{emailauthnv1.EventSource_EVENT_SOURCE_DASHBOARD}}.Build(),
			match: func(e *emailauthnv1.Event) bool {
				return e.GetSource() == emailauthnv1.EventSource_EVENT_SOURCE_DASHBOARD
			},
			least: 2, most: -1,
		},
		"a window in the future": {
			filter: adminv1.SecurityEventFilter_builder{StartTime: timestamppb.New(time.Now().Add(time.Hour))}.Build(),
			match:  func(*emailauthnv1.Event) bool { return false },
			least:  0, most: 0,
		},
		"a window that holds everything": {
			filter: adminv1.SecurityEventFilter_builder{StartTime: timestamppb.New(time.Now().Add(-time.Hour)), EndTime: timestamppb.New(time.Now().Add(time.Hour))}.Build(),
			match:  func(*emailauthnv1.Event) bool { return true },
			least:  len(all), most: len(all),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := listEvents(t, w.owner, w.project, tc.filter)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) < tc.least || tc.most >= 0 && len(got) > tc.most {
				t.Fatalf("%d events, want %d to %d:\n%s", len(got), tc.least, tc.most, describeEvents(got))
			}
			for _, e := range got {
				if !tc.match(e) {
					t.Fatalf("an event outside the filter:\n%s", describeEvents([]*emailauthnv1.Event{e}))
				}
			}
		})
	}

	for name, filter := range map[string]*adminv1.SecurityEventFilter{
		"actor id":        adminv1.SecurityEventFilter_builder{ActorId: proto.String("nope")}.Build(),
		"ip address":      adminv1.SecurityEventFilter_builder{IpAddress: proto.String("nope")}.Build(),
		"email":           adminv1.SecurityEventFilter_builder{Email: proto.String("nope")}.Build(),
		"end user":        adminv1.SecurityEventFilter_builder{EndUser: proto.String("users/nope")}.Build(),
		"reversed window": adminv1.SecurityEventFilter_builder{StartTime: timestamppb.Now(), EndTime: timestamppb.New(time.Now().Add(-time.Hour))}.Build(),
	} {
		t.Run("a bad "+name, func(t *testing.T) {
			_, err := listEvents(t, w.owner, w.project, filter)
			wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		})
	}

	_, err = listEvents(t, outsider, w.project, nil)
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = listEvents(t, w.owner, "", nil)
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	_, err = listEvents(t, viewer, "instance", nil)
	wantReason(t, err, connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PERMISSION_DENIED)

	seen, err := listEvents(t, viewer, "projects/-", nil)
	if err != nil || len(seen) != len(all) {
		t.Fatalf("the viewer's projects/- holds %d events, the project %d (%v)", len(seen), len(all), err)
	}
	every, err := listEvents(t, w.owner, "projects/-", nil)
	if err != nil {
		t.Fatal(err)
	}
	projects := map[string]bool{}
	for _, e := range every {
		projects[e.GetProject()] = true
	}
	if !projects[w.project] || !projects[backOffice] || projects[""] || len(projects) != 2 {
		t.Fatalf("the instance admin's projects/- spans %v", projects)
	}
	instance, err := listEvents(t, w.owner, "instance", nil)
	if err != nil || len(instance) == 0 {
		t.Fatalf("%d instance events (%v)", len(instance), err)
	}
	for _, e := range instance {
		if e.HasProject() {
			t.Fatalf("the instance's log holds a project's event:\n%s", describeEvents([]*emailauthnv1.Event{e}))
		}
	}

	get := func(b *browser, name string) (*emailauthnv1.Event, error) {
		resp, err := b.securityEvents().GetSecurityEvent(h.ctx, adminv1.GetSecurityEventRequest_builder{Name: proto.String(name)}.Build())
		return resp.GetEvent(), err
	}
	if got, err := get(viewer, all[0].GetName()); err != nil || !proto.Equal(got, all[0]) {
		t.Fatalf("the viewer's get answered %v (%v), want %v", got, err, all[0])
	}
	_, err = get(outsider, all[0].GetName())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	_, err = get(viewer, instance[0].GetName())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
	if _, err := get(w.owner, instance[0].GetName()); err != nil {
		t.Fatal(err)
	}
	_, err = get(w.owner, "events/"+uuid.NewV7().String())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
}

func TestSecurityEventExport(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	h.flowSignIn(backend, "ada@example.com")
	before, err := listEvents(t, w.owner, w.project, nil)
	if err != nil {
		t.Fatal(err)
	}

	export := func(format adminv1.ExportFormat, size int32) ([][]byte, error) {
		var pages [][]byte
		token := ""
		for {
			resp, err := w.owner.securityEvents().ExportSecurityEvents(h.ctx, adminv1.ExportSecurityEventsRequest_builder{
				Parent: proto.String(w.project), Format: format.Enum(), PageSize: proto.Int32(size), PageToken: proto.String(token),
			}.Build())
			if err != nil {
				return nil, err
			}
			pages = append(pages, resp.GetContent())
			if token = resp.GetNextPageToken(); token == "" {
				return pages, nil
			}
		}
	}

	pages, err := export(adminv1.ExportFormat_EXPORT_FORMAT_CSV, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) < 3 || !bytes.HasPrefix(pages[0], []byte("id,project_id,type,")) {
		t.Fatalf("%d CSV pages, the first starting %.40q", len(pages), pages[0])
	}
	for _, page := range pages[1:] {
		if bytes.Contains(page, []byte("id,project_id,type,")) {
			t.Fatalf("a later CSV page repeats the header: %q", page)
		}
	}
	records, err := csv.NewReader(bytes.NewReader(bytes.Join(pages, nil))).ReadAll()
	if err != nil || len(records) != len(before)+1 {
		t.Fatalf("%d CSV records for %d events (%v)", len(records), len(before), err)
	}
	for i, record := range records[1:] {
		if record[0] != strings.TrimPrefix(before[i].GetName(), "events/") || record[1] != strings.TrimPrefix(w.project, "projects/") {
			t.Fatalf("CSV row %d is %v, want event %s", i, record, before[i].GetName())
		}
	}

	pages, err = export(adminv1.ExportFormat_EXPORT_FORMAT_JSONL, 0)
	if err != nil || len(pages) != 1 {
		t.Fatalf("%d JSONL pages (%v)", len(pages), err)
	}
	lines := strings.Split(strings.TrimSuffix(string(pages[0]), "\n"), "\n")
	if len(lines) != len(before)+1 {
		t.Fatalf("%d JSON lines for %d events and the first export", len(lines), len(before))
	}
	for _, line := range lines {
		var event emailauthnv1.Event
		if err := protojson.Unmarshal([]byte(line), &event); err != nil || event.GetProject() != w.project {
			t.Fatalf("the line %s is not an event of the project (%v)", line, err)
		}
	}

	exported, err := listEvents(t, w.owner, w.project, adminv1.SecurityEventFilter_builder{
		Types: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_SECURITY_EVENTS_EXPORTED},
	}.Build())
	if err != nil || len(exported) != 2 {
		t.Fatalf("%d exported events for two exports (%v)", len(exported), err)
	}
	for i, format := range []string{"jsonl", "csv"} {
		e := exported[i]
		if e.GetActor().GetLabel() != "owner@example.com" || e.GetActor().GetKind() != emailauthnv1.EventActorKind_EVENT_ACTOR_KIND_ACCOUNT ||
			e.GetDetail().GetFields()["format"].GetStringValue() != format || e.GetTarget().GetResource() != w.project {
			t.Fatalf("the %s export was recorded as %v", format, e)
		}
	}

	_, err = w.owner.securityEvents().ExportSecurityEvents(h.ctx, adminv1.ExportSecurityEventsRequest_builder{Parent: proto.String(w.project)}.Build())
	wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	outsider := h.signedIn("outsider@example.com")
	_, err = outsider.securityEvents().ExportSecurityEvents(h.ctx, adminv1.ExportSecurityEventsRequest_builder{
		Parent: proto.String(w.project), Format: adminv1.ExportFormat_EXPORT_FORMAT_CSV.Enum(),
	}.Build())
	wantReason(t, err, connect.CodeNotFound, emailauthnv1.ErrorReason_ERROR_REASON_NOT_FOUND)
}

func TestSecurityEventWebhook(t *testing.T) {
	const signingSecret = "a-signing-secret-of-at-least-32-characters"
	var mu sync.Mutex
	status := http.StatusOK
	var received []*http.Request
	var bodies [][]byte
	receiver := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		received, bodies = append(received, r), append(bodies, body)
		code := status
		mu.Unlock()
		rw.WriteHeader(code)
	}))
	defer receiver.Close()
	h := newHarness(t, func(cfg *config.Config) {
		cfg.SecurityEvents.WebhookURL = "https://siem.example.com/collect"
		cfg.SecurityEvents.WebhookSecret = signingSecret
	})
	h.app.Webhooks.Client = &http.Client{Transport: reroute{"siem.example.com": receiver.URL}}
	drain := func() int {
		t.Helper()
		total := 0
		for {
			sent, err := h.app.Webhooks.Drain(h.ctx)
			if err != nil {
				t.Fatal(err)
			}
			if total += sent; sent == 0 {
				return total
			}
		}
	}

	w := h.workspace()
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	h.flowSignIn(backend, "ada@example.com")
	if _, err := w.owner.projects.DeleteProject(h.ctx, adminv1.DeleteProjectRequest_builder{Name: proto.String(w.project)}.Build()); err != nil {
		t.Fatal(err)
	}
	stored := h.everyEvent()
	if sent := drain(); sent != len(stored) {
		t.Fatalf("delivered %d of %d events", sent, len(stored))
	}
	mu.Lock()
	var names []string
	for i, r := range received {
		var event emailauthnv1.Event
		if err := protojson.Unmarshal(bodies[i], &event); err != nil {
			t.Fatal(err)
		}
		if !webhook.Verify(signingSecret, r.Header.Get(webhook.SignatureHeader), bodies[i], h.clock.Now(), 5*time.Minute) ||
			r.Header.Get(webhook.EventIDHeader) == "" || r.Header.Get(webhook.EventHeader) == "" || r.URL.Path != "/collect" {
			t.Fatalf("delivery %d's headers or signature are wrong: %v", i, r.Header)
		}
		names = append(names, event.GetName())
	}
	mu.Unlock()
	if !slices.IsSorted(names) {
		t.Fatalf("events arrived out of order: %v", names)
	}
	want := make([]string, len(stored))
	for i, row := range stored {
		want[len(stored)-1-i] = "events/" + row.ID.String()
	}
	if !slices.Equal(names, want) {
		t.Fatalf("the receiver got\n%v\nwant\n%v", names, want)
	}
	last := stored[0]
	if last.Type != "project.deleted" {
		t.Fatalf("the newest event is %s, want project.deleted", last.Type)
	}

	mu.Lock()
	status, received, bodies = http.StatusServiceUnavailable, nil, nil
	mu.Unlock()
	w.owner.createProject("Second")
	if sent := drain(); sent != 1 {
		t.Fatalf("sent %d after a failure, want 1 and a wait for the retry", sent)
	}
	endpoints, err := h.db.ListSubscribedWebhookEndpoints(h.ctx, sqlc.ListSubscribedWebhookEndpointsParams{EventType: "project.created"})
	if err != nil || len(endpoints) != 1 || !endpoints[0].Instance {
		t.Fatalf("instance endpoints %v (%v)", endpoints, err)
	}
	deliveries, err := h.db.ListWebhookDeliveries(h.ctx, sqlc.ListWebhookDeliveriesParams{WebhookEndpointID: endpoints[0].ID, RowLimit: 1})
	if err != nil || len(deliveries) != 1 || deliveries[0].WebhookDelivery.State != "retrying" || deliveries[0].WebhookDelivery.AttemptCount != 1 {
		t.Fatalf("the failed delivery is %v (%v)", deliveries, err)
	}
	mu.Lock()
	status = http.StatusOK
	mu.Unlock()
	if err := h.db.RetryWebhookDelivery(h.ctx, deliveries[0].WebhookDelivery.ID); err != nil {
		t.Fatal(err)
	}
	if sent := drain(); sent != 1 {
		t.Fatalf("sent %d on the retry", sent)
	}
	mu.Lock()
	if len(received) != 2 || received[0].Header.Get(webhook.EventIDHeader) != received[1].Header.Get(webhook.EventIDHeader) || !bytes.Equal(bodies[0], bodies[1]) {
		t.Fatalf("the retry did not resend the same event: %d requests", len(received))
	}
	mu.Unlock()

	h.restart(nil)
	endpoints, err = h.db.ListSubscribedWebhookEndpoints(h.ctx, sqlc.ListSubscribedWebhookEndpointsParams{EventType: "project.created"})
	if err != nil || len(endpoints) != 0 {
		t.Fatalf("the instance endpoint outlived its variable: %v (%v)", endpoints, err)
	}
}

func TestSecurityEventRetention(t *testing.T) {
	h := newHarness(t, nil)
	h.workspace()
	count := len(h.everyEvent())
	if count == 0 {
		t.Fatal("no events to prune")
	}
	h.clock.Advance(31 * 24 * time.Hour)
	h.app.Janitor.Sweep(h.ctx)
	if got := len(h.everyEvent()); got != count {
		t.Fatalf("the default retention pruned %d of %d month-old events", count-got, count)
	}
	h.restart(func(cfg *config.Config) { cfg.SecurityEvents.RetentionDays = 32 })
	h.app.Janitor.Sweep(h.ctx)
	if got := len(h.everyEvent()); got != count {
		t.Fatalf("32 days' retention pruned %d of %d 31-day-old events", count-got, count)
	}
	h.restart(func(cfg *config.Config) { cfg.SecurityEvents.RetentionDays = 30 })
	h.app.Janitor.Sweep(h.ctx)
	if got := len(h.everyEvent()); got != 0 {
		t.Fatalf("30 days' retention kept %d of %d 31-day-old events", got, count)
	}
}

func TestDashboardWritesRecordOneEvent(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	c := w.console
	projectID := mustID(t, w.project)
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	created, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("someone@example.com")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	endUser := created.GetUser().GetName()
	target := h.signedIn("target@example.com")
	targetName := memberName(target, w.project)
	branding := w.project + "/branding"
	copyName := w.project + "/templateCopies/en.sign_in"
	newKey := func() string {
		resp, err := w.owner.apiKeys.CreateApiKey(h.ctx, adminv1.CreateApiKeyRequest_builder{
			Parent: proto.String(w.project),
			ApiKey: adminv1.ApiKey_builder{DisplayName: proto.String("events"), Kind: adminv1.ApiKeyKind_API_KEY_KIND_SECRET.Enum()}.Build(),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetApiKey().GetName()
	}
	newEndpoint := func() string {
		resp, err := c.webhooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
			Parent:          proto.String(w.project),
			WebhookEndpoint: adminv1.WebhookEndpoint_builder{Uri: proto.String("https://hooks.example.com/events?token=secret")}.Build(),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetWebhookEndpoint().GetName()
	}
	newClient := func() string {
		resp, err := c.oidcClients.CreateOidcClient(h.ctx, adminv1.CreateOidcClientRequest_builder{
			Parent: proto.String(w.project),
			OidcClient: adminv1.OidcClient_builder{
				DisplayName: proto.String("Web"), Kind: adminv1.OidcClientKind_OIDC_CLIENT_KIND_CONFIDENTIAL.Enum(), RedirectUris: []string{"https://app.example.com/callback"},
			}.Build(),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetOidcClient().GetName()
	}
	setProvider := func() string {
		name := w.project + "/emailProvider"
		if _, err := c.providers.UpdateEmailProvider(h.ctx, adminv1.UpdateEmailProviderRequest_builder{EmailProvider: postmarkProvider(name, "pm-server-token")}.Build()); err != nil {
			t.Fatal(err)
		}
		return name
	}
	uploadLogo := func() string {
		if _, err := c.branding.UploadLogo(h.ctx, adminv1.UploadLogoRequest_builder{
			Name: proto.String(branding), Variant: adminv1.LogoVariant_LOGO_VARIANT_LIGHT.Enum(), Content: logoPNG(t, 400, 96),
		}.Build()); err != nil {
			t.Fatal(err)
		}
		return branding
	}
	setCopy := func() string {
		if _, err := c.branding.UpdateTemplateCopy(h.ctx, adminv1.UpdateTemplateCopyRequest_builder{
			TemplateCopy: adminv1.TemplateCopy_builder{Name: proto.String(copyName), Heading: proto.String("Welcome back to {product}")}.Build(),
		}.Build()); err != nil {
			t.Fatal(err)
		}
		return copyName
	}
	newSuppression := func(email string) string {
		resp, err := c.emails.CreateSuppression(h.ctx, adminv1.CreateSuppressionRequest_builder{
			Parent: proto.String(w.project), Suppression: adminv1.Suppression_builder{Email: proto.String(email)}.Build(),
		}.Build())
		if err != nil {
			t.Fatal(err)
		}
		return resp.GetSuppression().GetName()
	}
	newDelivery := func() string {
		endpoint := newEndpoint()
		resp, err := c.webhooks.ListWebhookDeliveries(h.ctx, adminv1.ListWebhookDeliveriesRequest_builder{Parent: proto.String(endpoint)}.Build())
		if err != nil || len(resp.GetDeliveries()) == 0 {
			t.Fatalf("the new endpoint has no delivery of its own creation (%v)", err)
		}
		return resp.GetDeliveries()[0].GetName()
	}
	invitees := map[string]*browser{}
	inviteSignedIn := func(email string) string {
		invitees[email] = h.signedIn(email)
		return w.owner.invite(w.project, email, viewerRole).GetName()
	}

	tests := map[string]struct {
		setup     func() string
		write     func(name string) (string, error)
		eventType string
		target    string
		actor     string
		instance  bool
	}{
		"UpdateProject": {
			write: func(string) (string, error) {
				_, err := w.owner.projects.UpdateProject(h.ctx, adminv1.UpdateProjectRequest_builder{
					Project:    adminv1.Project_builder{Name: proto.String(w.project), DisplayName: proto.String("Storefront")}.Build(),
					UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
				}.Build())
				return w.project, err
			},
			eventType: "project.updated", target: "project",
		},
		"CreateProject": {
			write:     func(string) (string, error) { return w.owner.createProject("Created"), nil },
			eventType: "project.created", target: "project",
		},
		"DeleteProject": {
			setup: func() string { return w.owner.createProject("Doomed") },
			write: func(name string) (string, error) {
				_, err := w.owner.projects.DeleteProject(h.ctx, adminv1.DeleteProjectRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "project.deleted", target: "project",
		},
		"CreateApiKey": {
			write:     func(string) (string, error) { return newKey(), nil },
			eventType: "api_key.created", target: "api_key",
		},
		"RevokeApiKey": {
			setup: newKey,
			write: func(name string) (string, error) {
				_, err := w.owner.apiKeys.RevokeApiKey(h.ctx, adminv1.RevokeApiKeyRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "api_key.revoked", target: "api_key",
		},
		"CreateWebhookEndpoint": {
			write:     func(string) (string, error) { return newEndpoint(), nil },
			eventType: "webhook_endpoint.created", target: "webhook_endpoint",
		},
		"UpdateWebhookEndpoint": {
			setup: newEndpoint,
			write: func(name string) (string, error) {
				_, err := c.webhooks.UpdateWebhookEndpoint(h.ctx, adminv1.UpdateWebhookEndpointRequest_builder{
					WebhookEndpoint: adminv1.WebhookEndpoint_builder{Name: proto.String(name), Disabled: proto.Bool(true)}.Build(),
					UpdateMask:      &fieldmaskpb.FieldMask{Paths: []string{"disabled"}},
				}.Build())
				return name, err
			},
			eventType: "webhook_endpoint.updated", target: "webhook_endpoint",
		},
		"RotateWebhookEndpointSecret": {
			setup: newEndpoint,
			write: func(name string) (string, error) {
				_, err := c.webhooks.RotateWebhookEndpointSecret(h.ctx, adminv1.RotateWebhookEndpointSecretRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "webhook_endpoint.secret_rotated", target: "webhook_endpoint",
		},
		"DeleteWebhookEndpoint": {
			setup: newEndpoint,
			write: func(name string) (string, error) {
				_, err := c.webhooks.DeleteWebhookEndpoint(h.ctx, adminv1.DeleteWebhookEndpointRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "webhook_endpoint.deleted", target: "webhook_endpoint",
		},
		"CreateOidcClient": {
			write:     func(string) (string, error) { return newClient(), nil },
			eventType: "oidc_client.created", target: "oidc_client",
		},
		"UpdateOidcClient": {
			setup: newClient,
			write: func(name string) (string, error) {
				_, err := c.oidcClients.UpdateOidcClient(h.ctx, adminv1.UpdateOidcClientRequest_builder{
					OidcClient: adminv1.OidcClient_builder{Name: proto.String(name), DisplayName: proto.String("Renamed")}.Build(),
					UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
				}.Build())
				return name, err
			},
			eventType: "oidc_client.updated", target: "oidc_client",
		},
		"CreateOidcClientSecret": {
			setup: newClient,
			write: func(name string) (string, error) {
				_, err := c.oidcClients.CreateOidcClientSecret(h.ctx, adminv1.CreateOidcClientSecretRequest_builder{Parent: proto.String(name)}.Build())
				return name, err
			},
			eventType: "oidc_client.secret_created", target: "oidc_client",
		},
		"DeleteOidcClient": {
			setup: newClient,
			write: func(name string) (string, error) {
				_, err := c.oidcClients.DeleteOidcClient(h.ctx, adminv1.DeleteOidcClientRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "oidc_client.deleted", target: "oidc_client",
		},
		"UpdateEmailProvider": {
			write:     func(string) (string, error) { return setProvider(), nil },
			eventType: "email_provider.updated", target: "email_provider",
		},
		"RotateEmailProviderWebhookToken": {
			setup: setProvider,
			write: func(name string) (string, error) {
				_, err := c.providers.RotateEmailProviderWebhookToken(h.ctx, adminv1.RotateEmailProviderWebhookTokenRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "email_provider.updated", target: "email_provider",
		},
		"DeleteEmailProvider": {
			setup: setProvider,
			write: func(name string) (string, error) {
				_, err := c.providers.DeleteEmailProvider(h.ctx, adminv1.DeleteEmailProviderRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "email_provider.deleted", target: "email_provider",
		},
		"UpdateAbuseRules": {
			write: func(string) (string, error) {
				name := w.project + "/abuseRules"
				_, err := c.abuse.UpdateAbuseRules(h.ctx, adminv1.UpdateAbuseRulesRequest_builder{
					AbuseRules: adminv1.AbuseRules_builder{Name: proto.String(name), BlockedEmailDomains: []string{"blocked.test"}}.Build(),
					UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"blocked_email_domains"}},
				}.Build())
				return name, err
			},
			eventType: "abuse_rules.updated", target: "abuse_rules",
		},
		"UpdateBranding": {
			write: func(string) (string, error) {
				_, err := c.branding.UpdateBranding(h.ctx, adminv1.UpdateBrandingRequest_builder{
					Branding:   adminv1.Branding_builder{Name: proto.String(branding), ProductName: proto.String("Acme")}.Build(),
					UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"product_name"}},
				}.Build())
				return branding, err
			},
			eventType: "branding.updated", target: "branding",
		},
		"UploadLogo": {
			write:     func(string) (string, error) { return uploadLogo(), nil },
			eventType: "branding.updated", target: "logo",
		},
		"DeleteLogo": {
			setup: uploadLogo,
			write: func(name string) (string, error) {
				_, err := c.branding.DeleteLogo(h.ctx, adminv1.DeleteLogoRequest_builder{Name: proto.String(name), Variant: adminv1.LogoVariant_LOGO_VARIANT_LIGHT.Enum()}.Build())
				return name, err
			},
			eventType: "branding.updated", target: "logo",
		},
		"UpdateTemplateCopy": {
			write:     func(string) (string, error) { return setCopy(), nil },
			eventType: "branding.updated", target: "template_copy",
		},
		"DeleteTemplateCopy": {
			setup: setCopy,
			write: func(name string) (string, error) {
				_, err := c.branding.DeleteTemplateCopy(h.ctx, adminv1.DeleteTemplateCopyRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "branding.updated", target: "template_copy",
		},
		"UpdateMember": {
			setup: func() string { h.seat(target, w.project, developerRole); return targetName },
			write: func(name string) (string, error) {
				_, err := w.owner.members.UpdateMember(h.ctx, adminv1.UpdateMemberRequest_builder{
					Member:     adminv1.Member_builder{Name: proto.String(name), Role: viewerRole.Enum()}.Build(),
					UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"role"}},
				}.Build())
				return name, err
			},
			eventType: "member.updated", target: "member",
		},
		"DeleteMember": {
			setup: func() string { h.seat(target, w.project, developerRole); return targetName },
			write: func(name string) (string, error) {
				_, err := w.owner.members.DeleteMember(h.ctx, adminv1.DeleteMemberRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "member.removed", target: "member",
		},
		"CreateInvitation": {
			write: func(string) (string, error) {
				return w.owner.invite(w.project, "invitee@example.com", viewerRole).GetName(), nil
			},
			eventType: "invitation.created", target: "invitation",
		},
		"DeleteInvitation": {
			setup: func() string { return w.owner.invite(w.project, "revoked@example.com", viewerRole).GetName() },
			write: func(name string) (string, error) {
				_, err := w.owner.members.DeleteInvitation(h.ctx, adminv1.DeleteInvitationRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "invitation.deleted", target: "invitation",
		},
		"AcceptInvitation": {
			setup: func() string { return inviteSignedIn("joiner@example.com") },
			write: func(name string) (string, error) {
				_, err := invitees["joiner@example.com"].invites.AcceptInvitation(h.ctx, dashboardv1.AcceptInvitationRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "invitation.accepted", target: "invitation", actor: "joiner@example.com",
		},
		"DeleteInvitation by the invitee": {
			setup: func() string { return inviteSignedIn("decliner@example.com") },
			write: func(name string) (string, error) {
				_, err := invitees["decliner@example.com"].members.DeleteInvitation(h.ctx, adminv1.DeleteInvitationRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "invitation.deleted", target: "invitation", actor: "decliner@example.com",
		},
		"RotateSigningKey": {
			write: func(string) (string, error) {
				resp, err := w.owner.signingKeys.RotateSigningKey(h.ctx, adminv1.RotateSigningKeyRequest_builder{Parent: proto.String(w.project)}.Build())
				return resp.GetSigningKey().GetName(), err
			},
			eventType: "signing_key.rotated", target: "signing_key",
		},
		"CreateSuppression": {
			write:     func(string) (string, error) { return newSuppression("bounced@example.com"), nil },
			eventType: "suppression.created", target: "suppression",
		},
		"DeleteSuppression": {
			setup: func() string { return newSuppression("removed@example.com") },
			write: func(name string) (string, error) {
				_, err := c.emails.DeleteSuppression(h.ctx, adminv1.DeleteSuppressionRequest_builder{Name: proto.String(name)}.Build())
				return name, err
			},
			eventType: "suppression.deleted", target: "suppression",
		},
		"ExportProjectUsers": {
			write: func(string) (string, error) {
				_, err := c.users.ExportProjectUsers(h.ctx, adminv1.ExportProjectUsersRequest_builder{Parent: proto.String(w.project), Format: adminv1.ExportFormat_EXPORT_FORMAT_CSV.Enum()}.Build())
				return w.project, err
			},
			eventType: "users.exported", target: "project",
		},
		"RetryWebhookDelivery": {
			setup: newDelivery,
			write: func(name string) (string, error) {
				_, err := c.webhooks.RetryWebhookDelivery(h.ctx, adminv1.RetryWebhookDeliveryRequest_builder{Name: proto.String(name)}.Build())
				return strings.Join(strings.Split(name, "/")[:4], "/"), err
			},
			eventType: "webhook_endpoint.updated", target: "webhook_endpoint",
		},
		"RunDomainCheck": {
			setup: setProvider,
			write: func(name string) (string, error) {
				_, err := c.domains.RunDomainCheck(h.ctx, adminv1.RunDomainCheckRequest_builder{Name: proto.String(w.project + "/domainCheck")}.Build())
				return name, err
			},
			eventType: "email_provider.tested", target: "email_provider",
		},
		"UpdateAccount": {
			write: func(string) (string, error) {
				_, err := w.owner.accounts.UpdateAccount(h.ctx, dashboardv1.UpdateAccountRequest_builder{
					Account:    dashboardv1.Account_builder{DisplayName: proto.String("Owner")}.Build(),
					UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
				}.Build())
				return accountName(w.owner), err
			},
			eventType: "account.updated", target: "account", instance: true,
		},
		"UpdateProjectUser": {
			write: func(string) (string, error) {
				_, err := c.users.UpdateProjectUser(h.ctx, adminv1.UpdateProjectUserRequest_builder{
					User:       emailauthnv1.User_builder{Name: proto.String(endUser), Blocked: proto.Bool(true)}.Build(),
					UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"blocked"}},
				}.Build())
				return "", err
			},
			eventType: "user.blocked",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			arg := ""
			if tc.setup != nil {
				arg = tc.setup()
			}
			since := h.newestEvent()
			resource, err := tc.write(arg)
			if err != nil {
				t.Fatal(err)
			}
			events := h.eventsSince(since)
			if len(events) != 1 {
				types := make([]string, len(events))
				for i, e := range events {
					types[i] = e.Type
				}
				t.Fatalf("%d events: %v", len(events), types)
			}
			e := events[0]
			actor := tc.actor
			if actor == "" {
				actor = "owner@example.com"
			}
			scoped := e.ProjectID == nil
			if !tc.instance {
				project := projectID
				if parts := strings.Split(resource, "/"); len(parts) > 1 {
					project = uuid.MustParse(parts[1])
				}
				scoped = e.ProjectID != nil && *e.ProjectID == project
			}
			if e.Type != tc.eventType || e.ActorKind != "account" || e.ActorLabel != actor || e.ActorID == nil || e.Source != "dashboard" ||
				e.IpAddress == nil || !scoped {
				t.Fatalf("the event is %+v", e)
			}
			if tc.target != "" && (e.TargetType != tc.target || e.TargetResource != resource) {
				t.Fatalf("the event's target is %s %s, want %s %s", e.TargetType, e.TargetResource, tc.target, resource)
			}
			if strings.Contains(e.TargetLabel, "secret") {
				t.Fatalf("the target label %q carries a URI's query", e.TargetLabel)
			}
			if (strings.HasSuffix(e.Type, ".deleted") || e.Type == "member.removed") && e.TargetLabel == "" {
				t.Fatalf("the %s event has no target label: %+v", e.Type, e)
			}
		})
	}
}
