package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/egress"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	SecretPurpose   = secret.PurposeWebhookSecret
	SecretPrefix    = "whsec_"
	SignatureHeader = "EmailAuthn-Signature"
	EventHeader     = "EmailAuthn-Event"
	EventIDHeader   = "EmailAuthn-Event-Id"
	DeliveryHeader  = "EmailAuthn-Delivery-Id"

	batchSize     = 20
	maxLanes      = 16
	laneBudget    = time.Minute
	laneLimit     = 1000
	pollInterval  = 2 * time.Second
	sendTimeout   = 10 * time.Second
	claimLease    = batchSize*sendTimeout + time.Minute
	excerptBytes  = 500
	secretEntropy = 32
)

var instanceLane = uuid.Nil()

var retryAfter = []time.Duration{
	time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour,
}

func NewSecret() string {
	return SecretPrefix + secret.Token(secretEntropy)
}

func Sign(signingSecret string, timestamp time.Time, body []byte) string {
	unix := strconv.FormatInt(timestamp.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(signingSecret))
	mac.Write([]byte(unix))
	mac.Write([]byte{'.'})
	mac.Write(body)
	return "t=" + unix + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

func Verify(signingSecret, header string, body []byte, now time.Time, tolerance time.Duration) bool {
	var unix, signature string
	for part := range strings.SplitSeq(header, ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch key {
		case "t":
			unix = value
		case "v1":
			signature = value
		}
	}
	seconds, err := strconv.ParseInt(unix, 10, 64)
	if err != nil {
		return false
	}
	sent := time.Unix(seconds, 0)
	if now.Sub(sent) > tolerance || sent.Sub(now) > tolerance {
		return false
	}
	return hmac.Equal([]byte(Sign(signingSecret, sent, body)), []byte("t="+unix+",v1="+signature))
}

func NewClient() *http.Client {
	return egress.NewClient(true, sendTimeout)
}

type Worker struct {
	Logger *slog.Logger
	DB     *postgres.DB
	Keys   *secret.Keyring
	Client *http.Client
	Now    func() time.Time
}

func laneOf(project *uuid.UUID) uuid.UUID {
	if project == nil {
		return instanceLane
	}
	return *project
}

type lanes struct {
	mu       sync.Mutex
	running  map[uuid.UUID]bool
	projects int
	started  map[uuid.UUID]time.Time
}

func newLanes() *lanes {
	return &lanes{running: map[uuid.UUID]bool{}, started: map[uuid.UUID]time.Time{}}
}

func (l *lanes) start(due []*uuid.UUID, now time.Time) []uuid.UUID {
	l.mu.Lock()
	defer l.mu.Unlock()
	candidates := make([]uuid.UUID, len(due))
	isDue := make(map[uuid.UUID]bool, len(due))
	for i, project := range due {
		candidates[i] = laneOf(project)
		isDue[candidates[i]] = true
	}
	maps.DeleteFunc(l.started, func(lane uuid.UUID, _ time.Time) bool { return !isDue[lane] && !l.running[lane] })
	slices.SortStableFunc(candidates, func(a, b uuid.UUID) int { return l.started[a].Compare(l.started[b]) })
	var start []uuid.UUID
	for _, lane := range candidates {
		if l.running[lane] || (lane != instanceLane && l.projects >= maxLanes) {
			continue
		}
		l.running[lane], l.started[lane] = true, now
		if lane != instanceLane {
			l.projects++
		}
		start = append(start, lane)
	}
	return start
}

func (l *lanes) stop(lane uuid.UUID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.running, lane)
	if lane != instanceLane {
		l.projects--
	}
}

func (w *Worker) Run(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	l := newLanes()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		due, err := w.DB.ListDueWebhookLanes(ctx, laneLimit)
		if err != nil {
			if ctx.Err() == nil {
				w.Logger.ErrorContext(ctx, "list due webhook deliveries failed",
					"error", err,
				)
			}
			continue
		}
		for _, lane := range l.start(due, time.Now()) {
			wg.Go(func() {
				defer l.stop(lane)
				w.runLane(ctx, lane)
			})
		}
	}
}

func (w *Worker) runLane(ctx context.Context, lane uuid.UUID) {
	start := time.Now()
	for {
		sent, err := w.drainLane(ctx, lane)
		if err != nil {
			if ctx.Err() == nil {
				w.Logger.ErrorContext(ctx, "webhook delivery pass failed",
					"error", err,
				)
			}
			return
		}
		if sent < batchSize || time.Since(start) >= laneBudget {
			return
		}
	}
}

func (w *Worker) Drain(ctx context.Context) (int, error) {
	due, err := w.DB.ListDueWebhookLanes(ctx, laneLimit)
	if err != nil {
		return 0, fmt.Errorf("list due webhook deliveries: %w", err)
	}
	sent, errs := make([]int, len(due)), make([]error, len(due))
	var wg sync.WaitGroup
	for i, project := range due {
		wg.Go(func() { sent[i], errs[i] = w.drainLane(ctx, laneOf(project)) })
	}
	wg.Wait()
	total := 0
	for _, n := range sent {
		total += n
	}
	return total, errors.Join(errs...)
}

func (w *Worker) drainLane(ctx context.Context, lane uuid.UUID) (int, error) {
	params := sqlc.ClaimDueWebhookDeliveriesParams{LeaseSeconds: claimLease.Seconds(), RowLimit: batchSize}
	if lane != instanceLane {
		params.ProjectID = &lane
	}
	due, err := w.DB.ClaimDueWebhookDeliveries(ctx, params)
	if err != nil {
		return 0, fmt.Errorf("claim webhook deliveries: %w", err)
	}
	var endpoints [][]sqlc.ClaimDueWebhookDeliveriesRow
	index := map[uuid.UUID]int{}
	for _, d := range due {
		i, ok := index[d.WebhookEndpointID]
		if !ok {
			i = len(endpoints)
			index[d.WebhookEndpointID] = i
			endpoints = append(endpoints, nil)
		}
		endpoints[i] = append(endpoints[i], d)
	}
	errs := make([]error, len(endpoints))
	var wg sync.WaitGroup
	for i, deliveries := range endpoints {
		wg.Go(func() {
			for _, d := range deliveries {
				errs[i] = errors.Join(errs[i], w.deliver(ctx, d))
				if ctx.Err() != nil {
					return
				}
			}
		})
	}
	wg.Wait()
	return len(due), errors.Join(errs...)
}

func (w *Worker) deliver(ctx context.Context, delivery sqlc.ClaimDueWebhookDeliveriesRow) error {
	target, err := w.DB.GetWebhookDeliveryTarget(ctx, delivery.ID)
	if postgres.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load webhook delivery target: %w", err)
	}
	finish := sqlc.FinishWebhookDeliveryParams{ID: delivery.ID, ClaimedUntil: delivery.NextAttemptAt, State: "failed"}
	if target.Disabled {
		finish.ResponseExcerpt = "the endpoint is disabled"
		return w.finish(ctx, finish)
	}
	signingSecret, err := w.Keys.Open(SecretPurpose, target.SecretEncrypted)
	if err != nil {
		finish.ResponseExcerpt = "the endpoint's secret cannot be opened with this instance's encryption keys; rotate it"
		return w.finish(ctx, finish)
	}
	code, response := w.post(ctx, target, delivery, string(signingSecret))
	finish.ResponseCode, finish.ResponseExcerpt = int32(code), response
	switch {
	case code >= 200 && code < 300:
		finish.State = "succeeded"
	case int(delivery.AttemptCount) < len(retryAfter):
		next := w.Now().Add(retryAfter[delivery.AttemptCount])
		finish.State, finish.NextAttemptAt = "retrying", &next
	}
	return w.finish(ctx, finish)
}

func (w *Worker) finish(ctx context.Context, params sqlc.FinishWebhookDeliveryParams) error {
	recorded, err := w.DB.FinishWebhookDelivery(ctx, params)
	if err != nil {
		return fmt.Errorf("record webhook delivery: %w", err)
	}
	if recorded == 0 {
		w.Logger.WarnContext(ctx, "webhook delivery outlived its claim; its attempt is not recorded",
			"delivery", params.ID,
			"state", params.State,
		)
	}
	return nil
}

func (w *Worker) post(ctx context.Context, target sqlc.GetWebhookDeliveryTargetRow, delivery sqlc.ClaimDueWebhookDeliveriesRow, signingSecret string) (int, string) {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.Uri, bytes.NewReader(target.Payload))
	if err != nil {
		return 0, "the endpoint URI is not usable"
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "emailauthn-webhooks/1")
	req.Header.Set(EventHeader, target.Type)
	req.Header.Set(EventIDHeader, target.EventID.String())
	req.Header.Set(DeliveryHeader, delivery.ID.String())
	req.Header.Set(SignatureHeader, Sign(signingSecret, w.Now(), target.Payload))
	resp, err := w.Client.Do(req)
	if err != nil {
		return 0, excerpt(egress.WithoutURL(err).Error())
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, excerptBytes))
	return resp.StatusCode, excerpt(string(body))
}

func excerpt(s string) string {
	return strings.TrimSpace(postgres.Text(s, excerptBytes))
}
