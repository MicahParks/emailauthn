package httpapi

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/metrics"
	"github.com/MicahParks/emailauthn/internal/policy"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/requestid"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/rpc/product"
	"github.com/MicahParks/emailauthn/internal/securitylog"
)

const maxRequestBytes = 1 << 20

type Options struct {
	Logger       *slog.Logger
	DB           *postgres.DB
	Identities   *identity.Service
	Policies     *policy.Service
	Product      *product.Authenticator
	Version      string
	Commit       string
	Web          fs.FS
	Metrics      *metrics.Metrics
	MetricsToken string
	Groups       []Group
	Routes       []func(mux *http.ServeMux)
	Root         []func(mux *http.ServeMux)
}

type Group struct {
	Interceptors []connect.ServerInterceptor
	Middleware   func(http.Handler) http.Handler
	Register     func(server *connect.Server)
}

type wrapped struct {
	mux      *http.ServeMux
	wrap     func(http.Handler) http.Handler
	patterns map[string]bool
}

func (w wrapped) Handle(pattern string, handler http.Handler) {
	if w.wrap != nil {
		handler = w.wrap(handler)
	}
	w.patterns[pattern] = true
	w.mux.Handle(pattern, handler)
}

func New(o Options) http.Handler {
	api := http.NewServeMux()
	rpcPatterns := map[string]bool{}
	groups := append([]Group{{
		Interceptors: []connect.ServerInterceptor{o.Product.Interceptor()},
		Register: func(server *connect.Server) {
			product.Register(server, o.Identities)
		},
	}}, o.Groups...)
	for _, group := range groups {
		interceptors := append([]connect.ServerInterceptor{requestid.Interceptor(), o.Metrics.Interceptor(), errorInterceptor(o.Logger)}, group.Interceptors...)
		server := connect.NewServer(interceptors...)
		group.Register(server)
		connecthttp.Mount(wrapped{mux: api, wrap: group.Middleware, patterns: rpcPatterns}, server, connecthttp.WithReadMaxBytes(maxRequestBytes))
	}
	for _, route := range o.Routes {
		route(api)
	}
	api.Handle("GET /metrics", o.Metrics.Handler(o.MetricsToken))

	api.HandleFunc("GET /healthz", healthz(o.Version, o.Commit))
	api.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if err := o.DB.Ping(r.Context()); err != nil {
			http.Error(w, "database unreachable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ready\n"))
	})
	api.HandleFunc("GET /projects/{project}/.well-known/jwks.json", func(w http.ResponseWriter, r *http.Request) {
		id, err := resource.ParseID(r.PathValue("project"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		jwks, err := o.Identities.JWKS(r.Context(), id)
		if postgres.IsNotFound(err) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			o.Logger.ErrorContext(r.Context(), "serve JWKS failed",
				"error", err,
			)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write(jwks)
	})
	api.HandleFunc("GET /assets/logo/{project}/{variant}", func(w http.ResponseWriter, r *http.Request) {
		id, err := resource.ParseID(r.PathValue("project"))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		logo, err := o.DB.GetLogo(r.Context(), sqlc.GetLogoParams{ProjectID: id, Variant: r.PathValue("variant")})
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", logo.ContentType)
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = w.Write(logo.Content)
	})

	outside := http.NewServeMux()
	outside.Handle("GET /.well-known/webauthn", relatedOrigins(o))
	for _, route := range o.Root {
		route(outside)
	}
	root := http.NewServeMux()
	isRPC := func(pattern string) bool { return rpcPatterns[pattern] }
	root.Handle("/api/", http.StripPrefix("/api", productCORS(o.Metrics.HTTP(api, isRPC))))
	countedOutside := o.Metrics.HTTP(outside, nil)
	for _, pattern := range outsidePatterns {
		root.Handle(pattern, countedOutside)
	}
	if o.Web != nil {
		web := spa(o.Web)
		root.Handle("/", web)
		root.Handle("GET /.well-known/agent-skills/", web)
	}
	return requestid.Middleware(boundUserAgent(root))
}

func boundUserAgent(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := r.UserAgent()
		if bounded := securitylog.UserAgent(raw); bounded != raw || len(r.Header.Values("User-Agent")) > 1 {
			r.Header.Set("User-Agent", bounded)
		}
		next.ServeHTTP(w, r)
	})
}

var outsidePatterns = []string{"/mcp", "/.well-known/"}

func errorInterceptor(l *slog.Logger) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			err := next(ctx, spec, stream)
			if err == nil {
				return nil
			}
			var connectErr *connect.Error
			if errors.As(err, &connectErr) {
				if connectErr.Code() == connect.CodeResourceExhausted && apierr.ReasonOf(err) == emailauthnv1.ErrorReason_ERROR_REASON_UNSPECIFIED {
					return apierr.InvalidArgument("a request is at most %d MiB", maxRequestBytes>>20)
				}
				return err
			}
			if errors.Is(err, context.Canceled) {
				return connect.NewError(connect.CodeCanceled, "canceled")
			}
			l.ErrorContext(ctx, "RPC failed",
				"procedure", spec.Procedure,
				"error", err,
			)
			return connect.NewError(connect.CodeInternal, "internal error; request "+requestid.From(ctx))
		}
	}
}

func healthz(version, commit string) http.HandlerFunc {
	body := []byte("ok " + version + " " + commit + "\n")
	return func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(body)
	}
}
