package requestid

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
)

const (
	Header      = "X-Request-Id"
	MetadataKey = "request_id"
	logKey      = "request_id"
)

type key struct{}

func New() string {
	return uuid.NewV7().String()
}

func With(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, key{}, id)
}

func From(ctx context.Context) string {
	id, _ := ctx.Value(key{}).(string)
	return id
}

func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := New()
		w.Header().Set(Header, id)
		next.ServeHTTP(w, r.WithContext(With(r.Context(), id)))
	})
}

func Interceptor() connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			id := From(ctx)
			if id == "" {
				id = New()
				ctx = With(ctx, id)
			}
			err := next(ctx, spec, stream)
			if err == nil {
				return nil
			}
			var connectErr *connect.Error
			if !errors.As(err, &connectErr) {
				return err
			}
			return Tag(connectErr, id)
		}
	}
}

func Tag(err *connect.Error, id string) *connect.Error {
	details := err.Details()
	tagged := false
	for i, d := range details {
		msg, unmarshalErr := connectproto.UnmarshalErrorDetail(d)
		if unmarshalErr != nil {
			continue
		}
		info, ok := msg.(*errdetails.ErrorInfo)
		if !ok {
			continue
		}
		if info.Metadata == nil {
			info.Metadata = map[string]string{}
		}
		info.Metadata[MetadataKey] = id
		replaced, detailErr := connectproto.NewErrorDetail(info)
		if detailErr != nil {
			return err
		}
		details[i] = replaced
		tagged = true
	}
	if !tagged {
		return err
	}
	out := connect.NewError(err.Code(), err.Message()).WithCause(errors.Unwrap(err))
	if err.IsRemote() {
		out = out.WithRemote()
	}
	for _, d := range details {
		out = out.WithDetail(d)
	}
	return out
}

type handler struct {
	slog.Handler
}

func Handler(h slog.Handler) slog.Handler {
	return handler{Handler: h}
}

func (h handler) Handle(ctx context.Context, r slog.Record) error {
	if id := From(ctx); id != "" {
		r.AddAttrs(slog.String(logKey, id))
	}
	return h.Handler.Handle(ctx, r)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h handler) WithGroup(name string) slog.Handler {
	return handler{Handler: h.Handler.WithGroup(name)}
}
