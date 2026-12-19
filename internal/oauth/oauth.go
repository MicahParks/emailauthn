package oauth

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	ScopeRead  = "read"
	ScopeWrite = "write"

	SeedPurpose  = secret.PurposeOauthSeed
	ResourcePath = "/mcp"

	authorizePath        = "/oauth/authorize"
	tokenPath            = "/oauth/token"
	revokePath           = "/oauth/revoke"
	consentPath          = "/dashboard/connect"
	serverMetadataPath   = "/.well-known/oauth-authorization-server"
	resourceMetadataPath = "/.well-known/oauth-protected-resource"

	authorizationLifetime = 10 * time.Minute
	codeLifetime          = time.Minute
	accessLifetime        = time.Hour
	connectionLifetime    = 30 * 24 * time.Hour
	refreshGrace          = 10 * time.Second
	touchInterval         = time.Hour
	maxParamLength        = 2000
	maxStateLength        = 512
	maxFormBytes          = 64 << 10
	codeBytes             = 32
	seedBytes             = 32
	challengeLength       = 43
)

var Scopes = []string{ScopeRead, ScopeWrite}

type Server struct {
	Logger    *slog.Logger
	DB        *postgres.DB
	Keys      *secret.Keyring
	Clients   *Clients
	PublicURL string
	Enabled   bool
	Now       func() time.Time
}

func (s *Server) Gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.Enabled {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) Issuer() string {
	return s.PublicURL
}

func (s *Server) Resource() string {
	return s.PublicURL + ResourcePath
}

func (s *Server) ResourceMetadataURL() string {
	return s.PublicURL + resourceMetadataPath + ResourcePath
}

func (s *Server) Register(mux *http.ServeMux) {
	for pattern, handler := range map[string]http.HandlerFunc{
		"GET " + authorizePath:  s.authorize,
		"POST " + tokenPath:     s.token,
		"OPTIONS " + tokenPath:  preflight,
		"POST " + revokePath:    s.revoke,
		"OPTIONS " + revokePath: preflight,
	} {
		mux.Handle(pattern, s.Gate(handler))
	}
}

func (s *Server) RegisterRoot(mux *http.ServeMux) {
	for path, handler := range map[string]http.HandlerFunc{
		serverMetadataPath:                  s.serverMetadata,
		resourceMetadataPath:                s.resourceMetadata,
		resourceMetadataPath + ResourcePath: s.resourceMetadata,
	} {
		mux.Handle("GET "+path, s.Gate(handler))
		mux.Handle("OPTIONS "+path, s.Gate(http.HandlerFunc(preflight)))
	}
}

func GrantedScopes(scope string) []string {
	requested := strings.Fields(scope)
	granted := []string{ScopeRead}
	if slices.Contains(requested, ScopeWrite) {
		granted = append(granted, ScopeWrite)
	}
	return granted
}

func preflight(w http.ResponseWriter, _ *http.Request) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", "GET, POST")
	h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, MCP-Protocol-Version")
	h.Set("Access-Control-Max-Age", "7200")
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, cache string, body any) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", cache)
	h.Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (s *Server) serverMetadata(w http.ResponseWriter, _ *http.Request) {
	api := s.PublicURL + "/api"
	writeJSON(w, http.StatusOK, "public, max-age=300", map[string]any{
		"issuer":                                                s.Issuer(),
		"authorization_endpoint":                                api + authorizePath,
		"token_endpoint":                                        s.TokenEndpoint(),
		"revocation_endpoint":                                   api + revokePath,
		"response_types_supported":                              []string{"code"},
		"response_modes_supported":                              []string{"query"},
		"grant_types_supported":                                 []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported":                 []string{AuthNone, AuthPrivateKeyJWT},
		"token_endpoint_auth_signing_alg_values_supported":      assertionAlgorithms,
		"revocation_endpoint_auth_methods_supported":            []string{AuthNone, AuthPrivateKeyJWT},
		"revocation_endpoint_auth_signing_alg_values_supported": assertionAlgorithms,
		"code_challenge_methods_supported":                      []string{"S256"},
		"scopes_supported":                                      Scopes,
		"client_id_metadata_document_supported":                 true,
		"authorization_response_iss_parameter_supported":        true,
	})
}

func (s *Server) resourceMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, "public, max-age=300", map[string]any{
		"resource":                 s.Resource(),
		"resource_name":            "EmailAuthn",
		"authorization_servers":    []string{s.Issuer()},
		"scopes_supported":         Scopes,
		"bearer_methods_supported": []string{"header"},
	})
}
