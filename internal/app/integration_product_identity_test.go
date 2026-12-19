//go:build integration

package app_test

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"uuid"

	"connectrpc.com/connect/v2"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1/adminv1connect"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/requestid"
	"github.com/MicahParks/emailauthn/internal/webhook"
)

const redactedLabel = "[redacted]"

func (h *harness) projectEvents(project uuid.UUID) []sqlc.SecurityEvent {
	h.t.Helper()
	rows, err := h.db.ListSecurityEvents(h.ctx, sqlc.ListSecurityEventsParams{ProjectIds: []uuid.UUID{project}, RowLimit: 10_000})
	if err != nil {
		h.t.Fatal(err)
	}
	return rows
}

func (h *harness) flowEvents(flow string) []sqlc.SecurityEvent {
	h.t.Helper()
	id := mustID(h.t, flow)
	var found []sqlc.SecurityEvent
	for _, e := range h.everyEvent() {
		if e.FlowID != nil && *e.FlowID == id {
			found = append(found, e)
		}
	}
	if len(found) == 0 {
		h.t.Fatalf("flow %s wrote no events", flow)
	}
	return found
}

func eventIP(e sqlc.SecurityEvent) string {
	if e.IpAddress == nil {
		return ""
	}
	return e.IpAddress.String()
}

func TestWebhookEventIDIsTheSecurityEventID(t *testing.T) {
	type received struct {
		path, eventID, eventType, name string
	}
	var mu sync.Mutex
	var deliveries []received
	receiver := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var event emailauthnv1.Event
		if err := protojson.Unmarshal(body, &event); err != nil {
			t.Errorf("the webhook body is not an Event: %v", err)
		}
		mu.Lock()
		deliveries = append(deliveries, received{path: r.URL.Path, eventID: r.Header.Get(webhook.EventIDHeader), eventType: r.Header.Get(webhook.EventHeader), name: event.GetName()})
		mu.Unlock()
	}))
	defer receiver.Close()
	h := newHarness(t, func(cfg *config.Config) {
		bootstrapped(cfg)
		cfg.SecurityEvents.WebhookURL = "https://siem.example.com/collect"
		cfg.SecurityEvents.WebhookSecret = "a-signing-secret-of-at-least-32-characters"
	})
	h.app.Webhooks.Client = &http.Client{Transport: reroute{"siem.example.com": receiver.URL, "hooks.example.com": receiver.URL}}
	w := h.workspace()
	hooks := adminv1connect.NewWebhookServiceClient(h.bearer(bootstrapToken))
	endpoint, err := hooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
		Parent: proto.String(w.project),
		WebhookEndpoint: adminv1.WebhookEndpoint_builder{
			Uri:        proto.String("https://hooks.example.com/project"),
			EventTypes: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_USER_CREATED},
		}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	created, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("hooked@example.com")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	userCreated, err := postgres.Strings(h.ctx, h.db, `SELECT id::TEXT FROM security_event WHERE type = 'user.created' AND target_id = $1`, mustID(t, created.GetUser().GetName()))
	if err != nil || len(userCreated) != 1 {
		t.Fatalf("user.created events %v (%v), want one", userCreated, err)
	}
	for {
		sent, err := h.app.Webhooks.Drain(h.ctx)
		if err != nil {
			t.Fatal(err)
		}
		if sent == 0 {
			break
		}
	}

	types := map[string]string{}
	for _, e := range h.everyEvent() {
		types[e.ID.String()] = e.Type
	}
	mu.Lock()
	got := slices.Clone(deliveries)
	mu.Unlock()
	if len(got) < 2 {
		t.Fatalf("%d deliveries, want the instance's and the project endpoint's", len(got))
	}
	var project []received
	for _, d := range got {
		eventType, ok := types[d.eventID]
		if !ok || eventType != d.eventType || d.name != "events/"+d.eventID {
			t.Fatalf("delivery %+v: %s names no security event of its type (%q)", d, webhook.EventIDHeader, eventType)
		}
		if d.path == "/project" {
			project = append(project, d)
		}
	}
	if len(project) != 1 || project[0].eventID != userCreated[0] {
		t.Fatalf("the project endpoint got %+v, want one delivery of event %s", project, userCreated[0])
	}

	mismatched, err := postgres.Strings(h.ctx, h.db, `SELECT id::TEXT FROM webhook_event WHERE id <> security_event_id`)
	if err != nil || len(mismatched) != 0 {
		t.Fatalf("webhook events whose ID is not their security event's: %v (%v)", mismatched, err)
	}
	stored, err := postgres.Strings(h.ctx, h.db, `SELECT id::TEXT FROM webhook_event`)
	if err != nil || len(stored) == 0 {
		t.Fatalf("webhook events %v (%v), want some", stored, err)
	}

	listed, err := hooks.ListWebhookDeliveries(h.ctx, adminv1.ListWebhookDeliveriesRequest_builder{Parent: proto.String(endpoint.GetWebhookEndpoint().GetName())}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.GetDeliveries()) != 1 || listed.GetDeliveries()[0].GetEvent() != "events/"+userCreated[0] {
		t.Fatalf("admin.v1 deliveries %v, want one naming events/%s", listed.GetDeliveries(), userCreated[0])
	}
}

type wireError struct {
	Code    string `json:"code"`
	Details []struct {
		Type  string `json:"type"`
		Value string `json:"value"`
	} `json:"details"`
}

func wireErrorInfo(t *testing.T, body []byte) *errdetails.ErrorInfo {
	t.Helper()
	var e wireError
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatalf("the error body %q is not Connect JSON: %v", body, err)
	}
	for _, d := range e.Details {
		if !strings.HasSuffix(d.Type, "google.rpc.ErrorInfo") {
			continue
		}
		raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(d.Value, "="))
		if err != nil {
			t.Fatal(err)
		}
		var info errdetails.ErrorInfo
		if err := proto.Unmarshal(raw, &info); err != nil {
			t.Fatal(err)
		}
		return &info
	}
	t.Fatalf("the error %s carries no ErrorInfo", body)
	return nil
}

func TestRequestIDs(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	secret := w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	publishable := w.key(adminv1.ApiKeyKind_API_KEY_KIND_PUBLISHABLE)
	createUser := func(t *testing.T, key, email string) (*http.Response, []byte) {
		t.Helper()
		req, err := http.NewRequestWithContext(h.ctx, http.MethodPost, h.api+"/emailauthn.v1.UserService/CreateUser", strings.NewReader(`{"user":{},"email":"`+email+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, body
	}

	resp, body := createUser(t, secret, "ada@example.com")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("CreateUser = %d %s", resp.StatusCode, body)
	}
	id := resp.Header.Get(requestid.Header)
	var created struct {
		User struct {
			Name string `json:"name"`
		} `json:"user"`
	}
	if err := json.Unmarshal(body, &created); err != nil {
		t.Fatal(err)
	}
	stored, err := postgres.Strings(h.ctx, h.db, `SELECT request_id FROM security_event WHERE type = 'user.created' AND target_id = $1`, mustID(t, created.User.Name))
	if err != nil || len(stored) != 1 || id == "" || stored[0] != id {
		t.Fatalf("user.created request_id %v (%v), want the response's %s %q", stored, err, requestid.Header, id)
	}
	second, _ := createUser(t, secret, "bob@example.com")
	if other := second.Header.Get(requestid.Header); other == "" || other == id {
		t.Fatalf("two calls got request IDs %q and %q", id, other)
	}
	health, err := http.Get(h.api + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	health.Body.Close()
	if health.Header.Get(requestid.Header) == "" {
		t.Fatalf("GET /api/healthz has no %s", requestid.Header)
	}

	refusals := map[string]struct {
		key    string
		email  string
		status int
		reason emailauthnv1.ErrorReason
	}{
		"the address is taken": {key: secret, email: "ada@example.com", status: http.StatusConflict, reason: emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_ALREADY_IN_USE},
		"no key":               {email: "carol@example.com", status: http.StatusUnauthorized, reason: emailauthnv1.ErrorReason_ERROR_REASON_API_KEY_INVALID},
		"a publishable key":    {key: publishable, email: "carol@example.com", status: http.StatusForbidden, reason: emailauthnv1.ErrorReason_ERROR_REASON_SECRET_KEY_REQUIRED},
		"not an address":       {key: secret, email: "not-an-address", status: http.StatusBadRequest, reason: emailauthnv1.ErrorReason_ERROR_REASON_EMAIL_INVALID},
	}
	for name, tc := range refusals {
		t.Run(name, func(t *testing.T) {
			resp, body := createUser(t, tc.key, tc.email)
			info := wireErrorInfo(t, body)
			id := resp.Header.Get(requestid.Header)
			if resp.StatusCode != tc.status || info.GetReason() != apierr.ReasonString(tc.reason) {
				t.Fatalf("got %d %s, want %d %v", resp.StatusCode, body, tc.status, tc.reason)
			}
			if id == "" || info.GetMetadata()[requestid.MetadataKey] != id {
				t.Fatalf("ErrorInfo metadata %v, want %s = the %s %q", info.GetMetadata(), requestid.MetadataKey, requestid.Header, id)
			}
		})
	}

	t.Run("an event and its refusal", func(t *testing.T) {
		backend := h.sdk(secret, "")
		started := h.returnedFlow(backend, "dana@example.com")
		wrong := "000000"
		if started.GetCode() == wrong {
			wrong = "111111"
		}
		_, err := backend.flows.AdvanceFlow(h.ctx, emailCodeRequest(started, wrong))
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_CODE_INCORRECT)
		id := metadataOf(t, err)[requestid.MetadataKey]
		var failures int
		for _, e := range h.flowEvents(started.GetFlow().GetName()) {
			if e.Outcome != "failure" {
				continue
			}
			failures++
			if id == "" || e.RequestID != id {
				t.Fatalf("%s request_id %q, want the refusal's %q", e.Type, e.RequestID, id)
			}
		}
		if failures == 0 {
			t.Fatal("the wrong code wrote no failure event")
		}
	})
}

func TestSecretKeyEndUserOrigin(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	project := mustID(t, w.project)
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	windows := func(t *testing.T) []string {
		t.Helper()
		keys, err := postgres.Strings(h.ctx, h.db, `SELECT key FROM rate_window WHERE project_id = $1 ORDER BY key`, project)
		if err != nil {
			t.Fatal(err)
		}
		return keys
	}
	start := func(email, ip, agent string) (*emailauthnv1.CreateFlowResponse, error) {
		req := returnedFlowRequest(email)
		req.SetEndUserIpAddress(ip)
		req.SetEndUserAgent(agent)
		return backend.flows.CreateFlow(h.ctx, req)
	}

	created, err := start("unforwarded@example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range h.flowEvents(created.GetFlow().GetName()) {
		if e.IpAddress != nil || e.UserAgent != "" {
			t.Fatalf("%s from a secret key with no end-user fields recorded %q %q", e.Type, eventIP(e), e.UserAgent)
		}
	}
	user, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("direct@example.com")}.Build())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range h.projectEvents(project) {
		if e.TargetID != nil && *e.TargetID == mustID(t, user.GetUser().GetName()) && (e.IpAddress != nil || e.UserAgent != "") {
			t.Fatalf("%s from a secret key recorded the backend's %q %q", e.Type, eventIP(e), e.UserAgent)
		}
	}
	for _, key := range windows(t) {
		if strings.Contains(key, "ip:") {
			t.Fatalf("a secret key with no end-user address counted rate window %q", key)
		}
	}

	tests := map[string]struct {
		ip         string
		agent      string
		wantIP     string
		wantWindow string
		refused    bool
	}{
		"an address":            {ip: "198.51.100.9", agent: "Mozilla/5.0 Test", wantIP: "198.51.100.9"},
		"an address and port":   {ip: "203.0.113.7:4411", wantIP: "203.0.113.7"},
		"a v6 address and port": {ip: "[2001:db8::1]:443", wantIP: "2001:db8::1", wantWindow: "2001:db8::/64"},
		"a v4-mapped address":   {ip: "::ffff:192.0.2.1", wantIP: "192.0.2.1"},
		"only an agent":         {agent: "Mozilla/5.0 Agent"},
		"not an address":        {ip: "not-an-ip", refused: true},
		"only a port":           {ip: ":443", refused: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			created, err := start(strings.ReplaceAll(name, " ", "-")+"@example.com", tc.ip, tc.agent)
			if tc.refused {
				wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range h.flowEvents(created.GetFlow().GetName()) {
				if eventIP(e) != tc.wantIP || e.UserAgent != tc.agent {
					t.Fatalf("%s recorded %q %q, want %q %q", e.Type, eventIP(e), e.UserAgent, tc.wantIP, tc.agent)
				}
			}
			window := tc.wantWindow
			if window == "" {
				window = tc.wantIP
			}
			if window != "" && !slices.Contains(windows(t), "ip:"+window) {
				t.Fatalf("rate windows %v, want ip:%s", windows(t), window)
			}
		})
	}

	t.Run("the per-IP challenge limit", func(t *testing.T) {
		if err := postgres.Exec(h.ctx, h.db, `UPDATE abuse_rules SET challenges_per_ip_per_hour = 1 WHERE project_id = $1`, project); err != nil {
			t.Fatal(err)
		}
		for _, email := range []string{"limit-a@example.com", "limit-b@example.com"} {
			if _, err := start(email, "", ""); err != nil {
				t.Fatalf("an unforwarded flow for %s: %v", email, err)
			}
		}
		if _, err := start("limit-c@example.com", "192.0.2.50", ""); err != nil {
			t.Fatal(err)
		}
		_, err := start("limit-d@example.com", "192.0.2.50:9000", "")
		wantReason(t, err, connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED)
	})
}

func eventRows(t *testing.T, h *harness, where string, args ...any) []string {
	t.Helper()
	rows, err := postgres.Strings(h.ctx, h.db, `
SELECT concat_ws('|', id::TEXT, type, email, actor_label, target_label, COALESCE(host(ip_address), ''), user_agent, detail::TEXT)
FROM security_event WHERE `+where+` ORDER BY id`, args...)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func staffActor(kind string) bool {
	return kind == "account" || kind == "personal_token" || kind == "bootstrap_token"
}

func TestDeleteUserRedactsEvents(t *testing.T) {
	const (
		primary   = "erase@example.com"
		secondary = "erase.work@example.com"
		kept      = "keep@example.com"
		endUserIP = "203.0.113.9"
		agent     = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"
	)
	h := newHarness(t, bootstrapped)
	w := h.workspace()
	w.allowSeveralEmails()
	project := mustID(t, w.project)
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	elsewhere := w.owner.createProject("Elsewhere")
	if _, err := h.sdk(w.owner.key(elsewhere, adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "").users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{
		User: &emailauthnv1.User{}, Email: proto.String(primary),
	}.Build()); err != nil {
		t.Fatal(err)
	}
	signIn := func(email string) *emailauthnv1.SignInResult {
		t.Helper()
		req := returnedFlowRequest(email)
		req.SetEndUserIpAddress(endUserIP)
		req.SetEndUserAgent(agent)
		created, err := backend.flows.CreateFlow(h.ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		advance := emailCodeRequest(created, created.GetCode())
		advance.SetEndUserIpAddress(endUserIP)
		advance.SetEndUserAgent(agent)
		advanced, err := backend.flows.AdvanceFlow(h.ctx, advance)
		if err != nil || !advanced.HasResult() {
			t.Fatalf("sign-in for %s = %v (%v)", email, advanced, err)
		}
		return advanced.GetResult()
	}
	signedIn := signIn(primary)
	erased := signedIn.GetUser()
	erasedID := mustID(t, erased.GetName())
	if _, err := h.sdk(signedIn.GetAccessToken(), "").users.UpdateUser(h.ctx, emailauthnv1.UpdateUserRequest_builder{
		User:       emailauthnv1.User_builder{Name: proto.String(erased.GetName()), DisplayName: proto.String("Erase Me")}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"display_name"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	added, err := backend.userEmails.CreateUserEmail(h.ctx, emailauthnv1.CreateUserEmailRequest_builder{
		Parent: proto.String(erased.GetName()), Address: proto.String(secondary),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backend.userEmails.SetPrimaryUserEmail(h.ctx, emailauthnv1.SetPrimaryUserEmailRequest_builder{Name: proto.String(added.GetUserEmail().GetName())}.Build()); err != nil {
		t.Fatal(err)
	}
	if _, err := projectUsers(h.bearer(bootstrapToken)).UpdateProjectUser(h.ctx, adminv1.UpdateProjectUserRequest_builder{
		User:       emailauthnv1.User_builder{Name: proto.String(erased.GetName()), Blocked: proto.Bool(true)}.Build(),
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"blocked"}},
	}.Build()); err != nil {
		t.Fatal(err)
	}
	keep := signIn(kept).GetUser()
	keepID := mustID(t, keep.GetName())

	addresses := []string{primary, secondary}
	if len(eventRows(t, h, `project_id = $1 AND user_id IS NULL AND email = $2 AND ip_address IS NOT NULL`, project, primary)) == 0 {
		t.Fatal("no event names the address without the user, so the address match goes unproven")
	}
	if len(eventRows(t, h, `project_id = $1 AND actor_kind = 'user' AND actor_id = $2 AND ip_address IS NOT NULL AND user_agent <> ''`, project, erasedID)) == 0 {
		t.Fatal("no event by the user's own token carries an address and agent")
	}
	if len(eventRows(t, h, `project_id = $1 AND type = 'user.primary_email_changed' AND detail::TEXT LIKE '%'||$2||'%'`, project, primary)) != 1 {
		t.Fatal("the primary change's detail does not hold the old address")
	}
	matching := eventRows(t, h, `project_id = $1 AND (user_id = $2 OR actor_id = $2 OR target_id = $2 OR email = ANY($3) OR actor_label = ANY($3) OR target_label = ANY($3))`, project, erasedID, addresses)
	keptBefore := eventRows(t, h, `project_id = $1 AND (user_id = $2 OR target_id = $2 OR email = $3)`, project, keepID, kept)
	elsewhereBefore := eventRows(t, h, `project_id = $1`, mustID(t, elsewhere))

	if _, err := backend.users.DeleteUser(h.ctx, emailauthnv1.DeleteUserRequest_builder{Name: proto.String(erased.GetName()), RedactEvents: proto.Bool(true)}.Build()); err != nil {
		t.Fatal(err)
	}

	if left := eventRows(t, h, `project_id = $1 AND (email = ANY($2) OR actor_label = ANY($2) OR target_label = ANY($2))`, project, addresses); len(left) != 0 {
		t.Fatalf("events still naming the user's addresses:\n%s", strings.Join(left, "\n"))
	}
	var redacted, staff, summaries int
	for _, e := range h.projectEvents(project) {
		names := (e.UserID != nil && *e.UserID == erasedID) || (e.ActorID != nil && *e.ActorID == erasedID) || (e.TargetID != nil && *e.TargetID == erasedID) ||
			e.Email == redactedLabel || e.ActorLabel == redactedLabel || e.TargetLabel == redactedLabel
		if !names {
			continue
		}
		if e.Type == "user.events_redacted" {
			summaries++
			var detail map[string]any
			if err := json.Unmarshal(e.Detail, &detail); err != nil {
				t.Fatal(err)
			}
			if detail["events"] != float64(len(matching)+1) || e.TargetLabel != redactedLabel || e.TargetID == nil || *e.TargetID != erasedID || e.ActorKind != "api_key" {
				t.Fatalf("user.events_redacted = %+v %v, want %d events (the %d before and user.deleted)", e, detail, len(matching)+1, len(matching))
			}
			continue
		}
		redacted++
		if string(e.Detail) != "{}" {
			t.Fatalf("%s kept detail %s", e.Type, e.Detail)
		}
		if e.Type == "user.deleted" && e.TargetLabel != redactedLabel {
			t.Fatalf("user.deleted kept target label %q", e.TargetLabel)
		}
		if staffActor(e.ActorKind) {
			staff++
			if e.IpAddress == nil || e.UserAgent == "" {
				t.Fatalf("%s by %s lost the staff member's own address or agent", e.Type, e.ActorKind)
			}
			continue
		}
		if e.IpAddress != nil || e.UserAgent != "" {
			t.Fatalf("%s by %s kept %q %q", e.Type, e.ActorKind, eventIP(e), e.UserAgent)
		}
	}
	if summaries != 1 || redacted != len(matching)+1 || staff == 0 {
		t.Fatalf("%d user.events_redacted, %d redacted events (%d by staff), want 1 and %d with some by staff", summaries, redacted, staff, len(matching)+1)
	}
	if after := eventRows(t, h, `project_id = $1 AND (user_id = $2 OR target_id = $2 OR email = $3)`, project, keepID, kept); !slices.Equal(after, keptBefore) {
		t.Fatalf("another user's events changed:\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(keptBefore, "\n"))
	}
	if after := eventRows(t, h, `project_id = $1`, mustID(t, elsewhere)); !slices.Equal(after, elsewhereBefore) || !strings.Contains(strings.Join(after, "\n"), primary) {
		t.Fatalf("another project's events changed:\n%s", strings.Join(after, "\n"))
	}

	t.Run("without redact_events", func(t *testing.T) {
		if _, err := backend.users.DeleteUser(h.ctx, emailauthnv1.DeleteUserRequest_builder{Name: proto.String(keep.GetName())}.Build()); err != nil {
			t.Fatal(err)
		}
		after := eventRows(t, h, `project_id = $1 AND (user_id = $2 OR target_id = $2 OR email = $3)`, project, keepID, kept)
		if len(after) != len(keptBefore)+1 || !slices.Equal(after[:len(keptBefore)], keptBefore) {
			t.Fatalf("a delete without redaction rewrote events:\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(keptBefore, "\n"))
		}
		deleted := eventRows(t, h, `type = 'user.deleted' AND target_id = $1 AND target_label = $2`, keepID, kept)
		summaries := eventRows(t, h, `project_id = $1 AND type = 'user.events_redacted'`, project)
		if len(deleted) != 1 || len(summaries) != 1 {
			t.Fatalf("user.deleted naming %s: %v; user.events_redacted: %v", kept, deleted, summaries)
		}
		withIP := eventRows(t, h, `project_id = $1 AND user_id = $2 AND ip_address IS NOT NULL AND detail <> '{}'`, project, keepID)
		if len(withIP) == 0 {
			t.Fatal("the kept user's sign-in events lost their address or detail")
		}
	})
}

func TestProductCreateRequestID(t *testing.T) {
	const requestID = "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	h := newHarness(t, nil)
	w := h.workspace()
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	sameProject := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	elsewhere := w.owner.createProject("Elsewhere")
	otherKey := w.owner.key(elsewhere, adminv1.ApiKeyKind_API_KEY_KIND_SECRET)
	userRequest := func(email, id string) *emailauthnv1.CreateUserRequest {
		return emailauthnv1.CreateUserRequest_builder{
			User:      emailauthnv1.User_builder{DisplayName: proto.String("Ada")}.Build(),
			Email:     proto.String(email),
			RequestId: proto.String(id),
		}.Build()
	}
	groupRequest := func(name, id string) *emailauthnv1.CreateGroupRequest {
		return emailauthnv1.CreateGroupRequest_builder{Group: emailauthnv1.Group_builder{DisplayName: proto.String(name)}.Build(), RequestId: proto.String(id)}.Build()
	}

	t.Run("CreateUser", func(t *testing.T) {
		first, err := backend.users.CreateUser(h.ctx, userRequest("ada@example.com", requestID))
		if err != nil {
			t.Fatal(err)
		}
		again, err := backend.users.CreateUser(h.ctx, userRequest("ada@example.com", requestID))
		if err != nil || !proto.Equal(first, again) {
			t.Fatalf("the retry got %v (%v), want %v", again, err, first)
		}
		another, err := sameProject.users.CreateUser(h.ctx, userRequest("ada@example.com", requestID))
		if err != nil || another.GetUser().GetName() != first.GetUser().GetName() {
			t.Fatalf("another key of the project got %v (%v), want the first user", another, err)
		}
		listed, err := backend.users.ListUsers(h.ctx, emailauthnv1.ListUsersRequest_builder{EmailContains: proto.String("ada@")}.Build())
		if err != nil || len(listed.GetUsers()) != 1 {
			t.Fatalf("users %v (%v), want one", listed.GetUsers(), err)
		}
		if n := len(eventRows(t, h, `type = 'user.created' AND target_label = 'ada@example.com'`)); n != 1 {
			t.Fatalf("%d user.created events, want 1", n)
		}
		_, err = backend.users.CreateUser(h.ctx, userRequest("bob@example.com", requestID))
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		other, err := h.sdk(otherKey, "").users.CreateUser(h.ctx, userRequest("ada@example.com", requestID))
		if err != nil || other.GetUser().GetName() == first.GetUser().GetName() || !strings.HasPrefix(other.GetUser().GetName(), elsewhere+"/") {
			t.Fatalf("another project's create = %v (%v), want its own user", other, err)
		}
		_, err = backend.users.CreateUser(h.ctx, userRequest("long@example.com", strings.Repeat("r", 129)))
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
	})

	t.Run("CreateGroup", func(t *testing.T) {
		groups := h.groups(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET))
		first, err := groups.CreateGroup(h.ctx, groupRequest("Staff", requestID))
		if err != nil {
			t.Fatal(err)
		}
		again, err := groups.CreateGroup(h.ctx, groupRequest("Staff", requestID))
		if err != nil || !proto.Equal(first, again) {
			t.Fatalf("the retry got %v (%v), want %v", again, err, first)
		}
		_, err = groups.CreateGroup(h.ctx, groupRequest("Admins", requestID))
		wantReason(t, err, connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_INVALID_ARGUMENT)
		listed, err := groups.ListGroups(h.ctx, &emailauthnv1.ListGroupsRequest{})
		if err != nil || len(listed.GetGroups()) != 1 || listed.GetGroups()[0].GetName() != first.GetGroup().GetName() {
			t.Fatalf("groups %v (%v), want only Staff", listed.GetGroups(), err)
		}
		other, err := h.groups(otherKey).CreateGroup(h.ctx, groupRequest("Staff", requestID))
		if err != nil || !strings.HasPrefix(other.GetGroup().GetName(), elsewhere+"/") {
			t.Fatalf("another project's create = %v (%v), want its own group", other, err)
		}
	})
}

func TestDeleteUserRedactionReachesReplacedAddresses(t *testing.T) {
	h := newHarness(t, nil)
	w := h.workspace()
	project := mustID(t, w.project)
	backend := h.sdk(w.key(adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	const released = "released@example.com"
	erased := h.flowSignIn(backend, released).GetUser()
	if _, err := backend.userEmails.ChangeUserEmail(h.ctx, emailauthnv1.ChangeUserEmailRequest_builder{
		User: proto.String(erased.GetName()), Address: proto.String("current@example.com"),
	}.Build()); err != nil {
		t.Fatal(err)
	}
	keep := mustID(t, h.flowSignIn(backend, released).GetUser().GetName())
	before := eventRows(t, h, `project_id = $1 AND user_id = $2`, project, keep)
	if _, err := backend.users.DeleteUser(h.ctx, emailauthnv1.DeleteUserRequest_builder{Name: proto.String(erased.GetName()), RedactEvents: proto.Bool(true)}.Build()); err != nil {
		t.Fatal(err)
	}
	if left := eventRows(t, h, `project_id = $1 AND user_id = $2 AND (email = $3 OR actor_label = $3 OR target_label = $3 OR detail::TEXT LIKE '%'||$3||'%')`, project, mustID(t, erased.GetName()), released); len(left) != 0 {
		t.Fatalf("events of the deleted user still name an address they replaced:\n%s", strings.Join(left, "\n"))
	}
	if after := eventRows(t, h, `project_id = $1 AND user_id = $2`, project, keep); !slices.Equal(after, before) {
		t.Fatalf("the redaction rewrote the events of the user who now has the address:\n%s\nwant\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
	}
}
