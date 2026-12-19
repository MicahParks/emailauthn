//go:build integration

package app_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

func TestSlowEndpointDelaysOnlyItself(t *testing.T) {
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	var mu sync.Mutex
	var arrived []string
	receiver := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		mu.Lock()
		arrived = append(arrived, r.URL.Path)
		mu.Unlock()
		rw.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()
	defer unblock()
	h := newHarness(t, func(cfg *config.Config) {
		cfg.SecurityEvents.WebhookURL = "https://siem.example.com/collect"
		cfg.SecurityEvents.WebhookSecret = "a-signing-secret-of-at-least-32-characters"
	})
	h.app.Webhooks.Client = &http.Client{Transport: reroute{"siem.example.com": receiver.URL, "hooks.example.com": receiver.URL}}
	w := h.workspace()
	other := w.owner.createProject("Other")
	for project, paths := range map[string][]string{w.project: {"/slow", "/beside"}, other: {"/other"}} {
		for _, path := range paths {
			if _, err := w.console.webhooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
				Parent: proto.String(project),
				WebhookEndpoint: adminv1.WebhookEndpoint_builder{
					Uri: proto.String("https://hooks.example.com" + path), EventTypes: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_USER_CREATED},
				}.Build(),
			}.Build()); err != nil {
				t.Fatal(err)
			}
		}
		backend := h.sdk(w.owner.key(project, adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
		if _, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String("user@example.com")}.Build()); err != nil {
			t.Fatal(err)
		}
	}

	drained := make(chan error, 1)
	go func() { _, err := h.app.Webhooks.Drain(h.ctx); drained <- err }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		got := slices.Clone(arrived)
		mu.Unlock()
		if slices.Contains(got, "/beside") && slices.Contains(got, "/other") && slices.Contains(got, "/collect") {
			if slices.Contains(got, "/slow") {
				t.Fatal("the slow endpoint answered before it was released")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("while one endpoint stalled, the others got only %v", got)
		}
		time.Sleep(20 * time.Millisecond)
	}
	unblock()
	if err := <-drained; err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(arrived, "/slow") {
		t.Fatalf("the slow endpoint never got its delivery: %v", arrived)
	}
}

type webhookBatch struct {
	h        *harness
	w        workspace
	endpoint string
}

func newWebhookBatch(t *testing.T, receiver http.HandlerFunc) webhookBatch {
	t.Helper()
	server := httptest.NewServer(receiver)
	t.Cleanup(server.Close)
	h := newHarness(t, nil)
	h.app.Webhooks.Client = &http.Client{Transport: reroute{"hooks.example.com": server.URL}}
	w := h.workspace()
	created, err := w.console.webhooks.CreateWebhookEndpoint(h.ctx, adminv1.CreateWebhookEndpointRequest_builder{
		Parent: proto.String(w.project),
		WebhookEndpoint: adminv1.WebhookEndpoint_builder{
			Uri: proto.String("https://hooks.example.com/"), EventTypes: []emailauthnv1.EventType{emailauthnv1.EventType_EVENT_TYPE_USER_CREATED},
		}.Build(),
	}.Build())
	if err != nil {
		t.Fatal(err)
	}
	backend := h.sdk(w.owner.key(w.project, adminv1.ApiKeyKind_API_KEY_KIND_SECRET), "")
	for _, email := range []string{"first@example.com", "second@example.com"} {
		if _, err := backend.users.CreateUser(h.ctx, emailauthnv1.CreateUserRequest_builder{User: &emailauthnv1.User{}, Email: proto.String(email)}.Build()); err != nil {
			t.Fatal(err)
		}
	}
	return webhookBatch{h: h, w: w, endpoint: created.GetWebhookEndpoint().GetName()}
}

func TestResponsesOfOneBatch(t *testing.T) {
	tests := map[string]struct {
		first       string
		unrecorded  bool
		wantExcerpt string
	}{
		"a NUL in the response":            {first: "o\x00k\x00", wantExcerpt: "ok"},
		"a response cut inside a rune":     {first: strings.Repeat("a", 499) + "é", wantExcerpt: strings.Repeat("a", 499)},
		"a response that is not UTF-8":     {first: "\xff\xfe", wantExcerpt: "\uFFFD"},
		"an attempt that was not recorded": {first: "unrecorded", unrecorded: true},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			b := newWebhookBatch(t, func(rw http.ResponseWriter, _ *http.Request) {
				if requests.Add(1) == 1 {
					_, _ = rw.Write([]byte(tc.first))
				}
			})
			h := b.h
			if tc.unrecorded {
				if err := postgres.Exec(h.ctx, h.db, "ALTER TABLE webhook_delivery ADD CHECK (response_excerpt <> 'unrecorded')"); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := h.app.Webhooks.Drain(h.ctx); (err != nil) != tc.unrecorded {
				t.Fatalf("Drain = %v", err)
			}
			if got := requests.Load(); got != 2 {
				t.Fatalf("the endpoint got %d requests, want both deliveries of the batch", got)
			}
			listed, err := b.w.console.webhooks.ListWebhookDeliveries(h.ctx, adminv1.ListWebhookDeliveriesRequest_builder{Parent: proto.String(b.endpoint)}.Build())
			if err != nil || len(listed.GetDeliveries()) != 2 {
				t.Fatalf("deliveries %v (%v), want two", listed.GetDeliveries(), err)
			}
			second, first := listed.GetDeliveries()[0], listed.GetDeliveries()[1]
			if second.GetState() != adminv1.WebhookDeliveryState_WEBHOOK_DELIVERY_STATE_SUCCEEDED {
				t.Fatalf("the second delivery is %v", second)
			}
			want := adminv1.WebhookDeliveryState_WEBHOOK_DELIVERY_STATE_SUCCEEDED
			if tc.unrecorded {
				want = adminv1.WebhookDeliveryState_WEBHOOK_DELIVERY_STATE_PENDING
			}
			if first.GetState() != want || first.GetResponseExcerpt() != tc.wantExcerpt {
				t.Fatalf("the first delivery is %v, want %v with %q", first, want, tc.wantExcerpt)
			}
		})
	}
}

func TestEndpointDeletedDuringItsBatch(t *testing.T) {
	var requests atomic.Int32
	var b webhookBatch
	deleted := make(chan error, 1)
	b = newWebhookBatch(t, func(http.ResponseWriter, *http.Request) {
		if requests.Add(1) == 1 {
			_, err := b.w.console.webhooks.DeleteWebhookEndpoint(b.h.ctx, adminv1.DeleteWebhookEndpointRequest_builder{Name: proto.String(b.endpoint)}.Build())
			deleted <- err
		}
	})
	if _, err := b.h.app.Webhooks.Drain(b.h.ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("the endpoint got %d requests, want none after it was deleted", got)
	}
}
