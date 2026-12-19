package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"path"
	"strings"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"github.com/MicahParks/emailauthn/internal/apierr"
)

const (
	SetupPath       = "/setup"
	MCPPath         = "/mcp"
	SetupTokenParam = "token"
)

var shellFiles = map[string]bool{".svg": true, ".png": true, ".ico": true, ".webp": true}

type SetupOptions struct {
	Logger   *slog.Logger
	Version  string
	Commit   string
	Web      fs.FS
	Hosts    []string
	Token    string
	Register func(server *connect.Server)
	MCP      http.Handler
}

func Setup(o SetupOptions) (http.Handler, error) {
	if o.Token == "" {
		return nil, errors.New("setup needs a token to ask of every request")
	}
	api := http.NewServeMux()
	server := connect.NewServer(errorInterceptor(o.Logger), setupToken(o.Token))
	o.Register(server)
	connecthttp.Mount(api, server, connecthttp.WithReadMaxBytes(maxRequestBytes))
	api.HandleFunc("GET /healthz", healthz(o.Version, o.Commit))
	api.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ready\n"))
	})

	root := http.NewServeMux()
	root.Handle("/api/", http.StripPrefix("/api", api))
	root.Handle(MCPPath, tokenOnly(o.MCP, o.Token))
	root.Handle("GET /{$}", http.RedirectHandler(SetupPath, http.StatusFound))
	if o.Web == nil {
		root.HandleFunc("GET "+SetupPath+"/", noWeb)
		root.HandleFunc("GET "+SetupPath, noWeb)
	} else {
		web := spa(o.Web)
		root.Handle("GET "+SetupPath, web)
		root.Handle("GET "+SetupPath+"/", web)
		root.Handle("GET /assets/", web)
		entries, err := fs.ReadDir(o.Web, ".")
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if !entry.IsDir() && shellFiles[path.Ext(entry.Name())] {
				root.Handle("GET /"+entry.Name(), web)
			}
		}
	}
	return local(http.NewCrossOriginProtection().Handler(root), o.Hosts), nil
}

func noWeb(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "this EmailAuthn binary was built without its web interface: connect an agent to the setup MCP server at "+MCPPath+", or run the image, which has it", http.StatusNotFound)
}

func holdsToken(authorization, token string) bool {
	sent, bearer := strings.CutPrefix(authorization, "Bearer ")
	return bearer && subtle.ConstantTimeCompare([]byte(strings.TrimSpace(sent)), []byte(token)) == 1
}

func setupToken(token string) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			info, ok := connect.CallInfoForServerContext(ctx)
			if !ok {
				return errors.New("no call info on the context")
			}
			if !holdsToken(info.RequestHeader().Get("Authorization"), token) {
				return apierr.Unauthenticated("setup answers only requests that carry this run's token: open the link it printed when it started")
			}
			return next(ctx, spec, stream)
		}
	}
}

func tokenOnly(next http.Handler, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !holdsToken(r.Header.Get("Authorization"), token) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="emailauthn setup"`)
			http.Error(w, "emailauthn setup answers only requests that carry this run's token: send the Authorization header of the `claude mcp add` line it printed when it started", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func local(next http.Handler, hosts []string) http.Handler {
	allowed := map[string]bool{}
	for _, host := range hosts {
		allowed[strings.ToLower(hostOnly(host))] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(hostOnly(r.Host))
		if !loopback(host) && !allowed[host] {
			http.Error(w, fmt.Sprintf("emailauthn setup answers only for localhost, since its answers can hold secrets: open it at 127.0.0.1 or localhost, or start it with --allow-host %s", host), http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func hostOnly(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.TrimSuffix(strings.Trim(host, "[]"), ".")
}

func loopback(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Unmap().IsLoopback()
}
