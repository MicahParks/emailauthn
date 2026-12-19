package requestid_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/requestid"
)

func errorInfos(t *testing.T, err *connect.Error) []*errdetails.ErrorInfo {
	t.Helper()
	var infos []*errdetails.ErrorInfo
	for _, d := range err.Details() {
		msg, unmarshalErr := connectproto.UnmarshalErrorDetail(d)
		if unmarshalErr != nil {
			t.Fatal(unmarshalErr)
		}
		if info, ok := msg.(*errdetails.ErrorInfo); ok {
			infos = append(infos, info)
		}
	}
	return infos
}

func retryDelays(t *testing.T, err *connect.Error) []time.Duration {
	t.Helper()
	var delays []time.Duration
	for _, d := range err.Details() {
		msg, unmarshalErr := connectproto.UnmarshalErrorDetail(d)
		if unmarshalErr != nil {
			t.Fatal(unmarshalErr)
		}
		if info, ok := msg.(*errdetails.RetryInfo); ok {
			delays = append(delays, info.GetRetryDelay().AsDuration())
		}
	}
	return delays
}

func TestMiddleware(t *testing.T) {
	var seen []string
	handler := requestid.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, requestid.From(r.Context()))
	}))
	var headers []string
	for range 2 {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(requestid.Header, "chosen-by-the-client")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		headers = append(headers, rec.Header().Get(requestid.Header))
	}
	for i, header := range headers {
		if header == "" || header == "chosen-by-the-client" {
			t.Fatalf("request %d answered %s %q", i, requestid.Header, header)
		}
		if seen[i] != header {
			t.Fatalf("request %d: the context holds %q, the header %q", i, seen[i], header)
		}
		if _, err := uuid.Parse(header); err != nil {
			t.Fatalf("request %d: %q is not a UUID: %v", i, header, err)
		}
	}
	if headers[0] == headers[1] {
		t.Fatalf("two requests shared the ID %q", headers[0])
	}
}

func TestFrom(t *testing.T) {
	if got := requestid.From(context.Background()); got != "" {
		t.Fatalf("an empty context holds %q", got)
	}
	if got := requestid.From(requestid.With(context.Background(), "req-1")); got != "req-1" {
		t.Fatalf("got %q", got)
	}
}

func TestInterceptor(t *testing.T) {
	plain := errors.New("not a connect error")
	tests := map[string]struct {
		ctxID     string
		returned  error
		wantErr   error
		wantCode  connect.Code
		wantTagID bool
	}{
		"assigns an ID":                 {returned: apierr.NotFound("no such user"), wantCode: connect.CodeNotFound, wantTagID: true},
		"keeps an existing ID":          {ctxID: "req-existing", returned: apierr.NotFound("no such user"), wantCode: connect.CodeNotFound, wantTagID: true},
		"a wrapped connect error":       {ctxID: "req-wrapped", returned: fmt.Errorf("load: %w", apierr.InvalidArgument("bad")), wantCode: connect.CodeInvalidArgument, wantTagID: true},
		"success":                       {ctxID: "req-ok"},
		"a plain error passes through":  {ctxID: "req-plain", returned: plain, wantErr: plain},
		"no ErrorInfo passes unchanged": {ctxID: "req-bare", returned: connect.NewError(connect.CodeInternal, "boom"), wantCode: connect.CodeInternal},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			if tc.ctxID != "" {
				ctx = requestid.With(ctx, tc.ctxID)
			}
			var inner string
			next := func(ctx context.Context, _ connect.Spec, _ connect.ServerStream) error {
				inner = requestid.From(ctx)
				return tc.returned
			}
			err := requestid.Interceptor()(next)(ctx, connect.Spec{}, nil)
			if inner == "" {
				t.Fatal("the handler's context has no request ID")
			}
			if tc.ctxID != "" && inner != tc.ctxID {
				t.Fatalf("the handler saw %q, want the existing %q", inner, tc.ctxID)
			}
			if tc.returned == nil {
				if err != nil {
					t.Fatalf("got %v", err)
				}
				return
			}
			if tc.wantErr != nil {
				if err != tc.wantErr {
					t.Fatalf("got %v, want %v unchanged", err, tc.wantErr)
				}
				return
			}
			var connectErr *connect.Error
			if !errors.As(err, &connectErr) {
				t.Fatalf("got %T %v", err, err)
			}
			if connectErr.Code() != tc.wantCode {
				t.Fatalf("code %v, want %v", connectErr.Code(), tc.wantCode)
			}
			infos := errorInfos(t, connectErr)
			if !tc.wantTagID {
				if len(infos) != 0 || len(connectErr.Details()) != 0 {
					t.Fatalf("details appeared: %v", connectErr.Details())
				}
				return
			}
			if len(infos) != 1 || infos[0].GetMetadata()[requestid.MetadataKey] != inner {
				t.Fatalf("ErrorInfo %v, want %s %q", infos, requestid.MetadataKey, inner)
			}
		})
	}
}

func TestTag(t *testing.T) {
	cause := errors.New("the database is down")
	weak := apierr.NewWithMetadata(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_TOO_WEAK, map[string]string{"rule": "min_length"}, "too short")
	limited := apierr.WithRetryDelay(apierr.New(connect.CodeResourceExhausted, emailauthnv1.ErrorReason_ERROR_REASON_RATE_LIMITED, "slow down"), 30*time.Second).WithCause(cause)
	second, err := connectproto.NewErrorDetail(&errdetails.ErrorInfo{Reason: "OTHER", Domain: "example.com"})
	if err != nil {
		t.Fatal(err)
	}
	two := apierr.NotFound("gone").WithDetail(second)
	tests := map[string]struct {
		in         *connect.Error
		wantMeta   []map[string]string
		wantDelays []time.Duration
		wantCause  error
	}{
		"keeps other metadata": {
			in:       weak,
			wantMeta: []map[string]string{{"rule": "min_length", requestid.MetadataKey: "req-1"}},
		},
		"keeps RetryInfo and the cause": {
			in:         limited,
			wantMeta:   []map[string]string{{requestid.MetadataKey: "req-1"}},
			wantDelays: []time.Duration{30 * time.Second},
			wantCause:  cause,
		},
		"tags every ErrorInfo": {
			in:       two,
			wantMeta: []map[string]string{{requestid.MetadataKey: "req-1"}, {requestid.MetadataKey: "req-1"}},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			beforeInfos := errorInfos(t, tc.in)
			before := make([]string, len(beforeInfos))
			for i, info := range beforeInfos {
				before[i] = info.GetReason() + "/" + info.GetDomain()
			}
			out := requestid.Tag(tc.in, "req-1")
			if out.Code() != tc.in.Code() || out.Message() != tc.in.Message() {
				t.Fatalf("got %v, want %v", out, tc.in)
			}
			if len(out.Details()) != len(tc.in.Details()) {
				t.Fatalf("%d details, want %d", len(out.Details()), len(tc.in.Details()))
			}
			infos := errorInfos(t, out)
			if len(infos) != len(tc.wantMeta) {
				t.Fatalf("%d ErrorInfo details, want %d", len(infos), len(tc.wantMeta))
			}
			for i, info := range infos {
				if info.GetReason()+"/"+info.GetDomain() != before[i] {
					t.Fatalf("ErrorInfo %d is %s/%s, want %s", i, info.GetReason(), info.GetDomain(), before[i])
				}
				if fmt.Sprint(info.GetMetadata()) != fmt.Sprint(tc.wantMeta[i]) {
					t.Fatalf("ErrorInfo %d metadata %v, want %v", i, info.GetMetadata(), tc.wantMeta[i])
				}
			}
			if fmt.Sprint(retryDelays(t, out)) != fmt.Sprint(tc.wantDelays) {
				t.Fatalf("RetryInfo %v, want %v", retryDelays(t, out), tc.wantDelays)
			}
			if errors.Unwrap(out) != tc.wantCause {
				t.Fatalf("cause %v, want %v", errors.Unwrap(out), tc.wantCause)
			}
			if tc.wantCause != nil && !errors.Is(out, tc.wantCause) {
				t.Fatal("errors.Is lost the cause")
			}
			if apierr.ReasonOf(out) != apierr.ReasonOf(tc.in) {
				t.Fatalf("reason %v, want %v", apierr.ReasonOf(out), apierr.ReasonOf(tc.in))
			}
			for _, info := range errorInfos(t, tc.in) {
				if _, tagged := info.GetMetadata()[requestid.MetadataKey]; tagged {
					t.Fatal("Tag changed the error it was given")
				}
			}
		})
	}

	t.Run("no ErrorInfo returns the error unchanged", func(t *testing.T) {
		for name, in := range map[string]*connect.Error{
			"no details":     connect.NewError(connect.CodeInternal, "boom").WithCause(cause),
			"only RetryInfo": apierr.WithRetryDelay(connect.NewError(connect.CodeUnavailable, "later"), time.Second),
		} {
			if out := requestid.Tag(in, "req-1"); out != in {
				t.Fatalf("%s: got a new error %v", name, out)
			}
		}
	})
}

func TestHandler(t *testing.T) {
	tests := map[string]struct {
		ctx   context.Context
		wrap  func(slog.Handler) slog.Handler
		check func(record map[string]any) bool
	}{
		"with an ID": {
			ctx:   requestid.With(context.Background(), "req-1"),
			wrap:  func(h slog.Handler) slog.Handler { return h },
			check: func(r map[string]any) bool { return r["request_id"] == "req-1" },
		},
		"without an ID": {
			ctx:   context.Background(),
			wrap:  func(h slog.Handler) slog.Handler { return h },
			check: func(r map[string]any) bool { _, ok := r["request_id"]; return !ok },
		},
		"after WithAttrs": {
			ctx:   requestid.With(context.Background(), "req-2"),
			wrap:  func(h slog.Handler) slog.Handler { return h.WithAttrs([]slog.Attr{slog.String("service", "api")}) },
			check: func(r map[string]any) bool { return r["request_id"] == "req-2" && r["service"] == "api" },
		},
		"after WithGroup": {
			ctx:  requestid.With(context.Background(), "req-3"),
			wrap: func(h slog.Handler) slog.Handler { return h.WithGroup("rpc") },
			check: func(r map[string]any) bool {
				group, _ := r["rpc"].(map[string]any)
				return group["request_id"] == "req-3" && group["key"] == "value"
			},
		},
		"after WithGroup without an ID": {
			ctx:  context.Background(),
			wrap: func(h slog.Handler) slog.Handler { return h.WithGroup("rpc") },
			check: func(r map[string]any) bool {
				group, _ := r["rpc"].(map[string]any)
				_, ok := group["request_id"]
				return !ok && group["key"] == "value"
			},
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			h := tc.wrap(requestid.Handler(slog.NewJSONHandler(&buf, nil)))
			slog.New(h).InfoContext(tc.ctx, "hello", "key", "value")
			var record map[string]any
			if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
				t.Fatalf("%q: %v", buf.String(), err)
			}
			if !tc.check(record) {
				t.Fatalf("record %v", record)
			}
		})
	}
}
