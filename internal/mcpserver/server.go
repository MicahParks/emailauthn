package mcpserver

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/MicahParks/emailauthn/internal/clientip"
	"github.com/MicahParks/emailauthn/internal/metrics"
	"github.com/MicahParks/emailauthn/internal/oauth"
	"github.com/MicahParks/emailauthn/internal/rpc/admin"
	"github.com/MicahParks/emailauthn/internal/rpc/dashboard"
)

const (
	callerKey    = "caller"
	methodHeader = "Mcp-Method"
	nameHeader   = "Mcp-Name"
	listTTLMs    = 300_000
)

var (
	//go:embed instructions.md
	instructions string

	corsAllowHeaders = strings.Join([]string{
		"Authorization", "Content-Type", "Accept", "MCP-Protocol-Version", methodHeader, nameHeader, "Mcp-Session-Id", "Last-Event-ID",
	}, ", ")
)

type Options struct {
	Logger         *slog.Logger
	Metrics        *metrics.Metrics
	Admin          *admin.Servers
	OAuth          *oauth.Server
	Version        string
	ClientIPHeader string
	Local          bool
}

type caller struct {
	principal dashboard.Principal
	write     bool
}

type Server struct {
	l              *slog.Logger
	metrics        *metrics.Metrics
	oauth          *oauth.Server
	mcp            *mcp.Server
	clientIPHeader string
	local          bool
	writes         []string
}

func New(o Options) (*Server, error) {
	s := &Server{
		l:              o.Logger,
		metrics:        o.Metrics,
		oauth:          o.OAuth,
		clientIPHeader: o.ClientIPHeader,
		local:          o.Local,
		mcp: mcp.NewServer(&mcp.Implementation{Name: "emailauthn", Title: "EmailAuthn", Version: o.Version}, &mcp.ServerOptions{
			Instructions: instructions,
			Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}, Resources: &mcp.ResourceCapabilities{}},
			SetCacheable: func(_ context.Context, _ mcp.Request, c *mcp.Cacheable) {
				c.TTLMs, c.CacheScope = listTTLMs, "public"
			},
		}),
	}
	s.addTools(o.Admin)
	if err := s.addDocs(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Server) Register(mux *http.ServeMux) {
	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s.mcp }, &mcp.StreamableHTTPOptions{
		Stateless:                  true,
		JSONResponse:               true,
		DisableLocalhostProtection: true,
	})
	bearer := auth.RequireBearerToken(s.verify, &auth.RequireBearerTokenOptions{ResourceMetadataURL: s.oauth.ResourceMetadataURL()})
	mux.Handle(oauth.ResourcePath, s.oauth.Gate(cors(bearer(s.stepUp(streamable)))))
}

func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Expose-Headers", "WWW-Authenticate")
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", "POST")
				h.Set("Access-Control-Allow-Headers", corsAllowHeaders)
				h.Set("Access-Control-Max-Age", "7200")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) verify(ctx context.Context, token string, r *http.Request) (*auth.TokenInfo, error) {
	identity, err := s.oauth.Authenticate(ctx, token)
	if errors.Is(err, oauth.ErrInvalidToken) {
		return nil, fmt.Errorf("%w: %w", auth.ErrInvalidToken, err)
	}
	if err != nil {
		s.l.ErrorContext(ctx, "authenticate MCP request failed",
			"error", err,
		)
		return nil, errors.New("internal error")
	}
	return &auth.TokenInfo{
		Scopes:     identity.Scopes(),
		Expiration: identity.Expires,
		UserID:     identity.Account.ID.String(),
		Extra: map[string]any{callerKey: caller{
			principal: dashboard.Principal{
				Account: identity.Account,
				Email:   identity.Email,
				Agent:   identity.Connection.ClientName,
				IP:      clientip.From(r.Header, r.RemoteAddr, s.clientIPHeader),
			},
			write: identity.Has(oauth.ScopeWrite),
		}},
	}, nil
}

func (s *Server) stepUp(next http.Handler) http.Handler {
	challenge := fmt.Sprintf(`Bearer error="insufficient_scope", scope=%q, resource_metadata=%q, error_description=%q`,
		strings.Join(oauth.Scopes, " "), s.oauth.ResourceMetadataURL(), "this tool makes changes and the connection may only read")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := auth.TokenInfoFromContext(r.Context())
		if r.Header.Get(methodHeader) == "tools/call" && slices.Contains(s.writes, r.Header.Get(nameHeader)) && info != nil && !slices.Contains(info.Scopes, oauth.ScopeWrite) {
			w.Header().Set("WWW-Authenticate", challenge)
			http.Error(w, "insufficient scope", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
