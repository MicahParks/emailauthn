package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/httpapi"
	setuprpc "github.com/MicahParks/emailauthn/internal/rpc/setup"
	"github.com/MicahParks/emailauthn/internal/secret"
	"github.com/MicahParks/emailauthn/internal/setup"
	"github.com/MicahParks/emailauthn/internal/web"
)

const (
	setupPort       = "8080"
	setupTokenBytes = 16
	fromStdin       = "-"
	stdinSource     = "standard input"
)

type hostList []string

func (h *hostList) String() string {
	return strings.Join(*h, ",")
}

func (h *hostList) Set(value string) error {
	for host := range strings.SplitSeq(value, ",") {
		if host = strings.TrimSpace(host); host != "" {
			*h = append(*h, host)
		}
	}
	return nil
}

func defaultSetupListen() string {
	if os.Getenv(config.ImageVariable) != "" {
		return ":" + setupPort
	}
	return "127.0.0.1:" + setupPort
}

func runSetup(args []string, stdin io.Reader, stdout io.Writer) error {
	flags := flag.NewFlagSet("setup", flag.ContinueOnError)
	from := flags.String("from", "", "an existing .env to start from, or - to read it from standard input")
	listen := flags.String("listen", defaultSetupListen(), "the address to listen on")
	var hosts hostList
	flags.Var(&hosts, "allow-host", "a host name to answer for besides localhost and loopback addresses; repeat or separate with commas")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("setup takes no arguments, got %q", flags.Args())
	}
	var loaded *setup.Loaded
	if *from != "" {
		var err error
		if loaded, err = loadFrom(*from, stdin); err != nil {
			return err
		}
	}
	l := slog.New(slog.NewTextHandler(os.Stderr, nil))
	service := setup.New(setup.Options{Loaded: loaded})
	webFS := web.FS()
	token := secret.Token(setupTokenBytes)
	handler, err := setuprpc.Handler(l, service, setuprpc.Options{Version: version, Commit: commit, Web: webFS, Hosts: hosts, Token: token})
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	server := setupServer(handler)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			failed <- err
		}
	}()
	_, _ = io.WriteString(stdout, banner(service.Describe().Version, listener.Addr().String(), token, loaded, webFS != nil))
	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}

func loadFrom(from string, stdin io.Reader) (*setup.Loaded, error) {
	var (
		text []byte
		err  error
	)
	source := from
	if from == fromStdin {
		source = stdinSource
		text, err = io.ReadAll(stdin)
	} else {
		text, err = os.ReadFile(from)
	}
	if err != nil {
		return nil, fmt.Errorf("--from: %w", err)
	}
	return setup.Load(source, string(text)), nil
}

func setupBase(address string) (base, port string) {
	local, err := localAddress(address)
	if err != nil {
		local = net.JoinHostPort("127.0.0.1", setupPort)
	}
	return "http://" + local, local[strings.LastIndex(local, ":")+1:]
}

func setupServer(handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
}

func banner(version, address, token string, loaded *setup.Loaded, hasWeb bool) string {
	base, port := setupBase(address)
	var b strings.Builder
	fmt.Fprintf(&b, "emailauthn setup %s\n\n", version)
	if loaded != nil {
		settings := "settings"
		if len(loaded.Draft.Variables) == 1 {
			settings = "setting"
		}
		fmt.Fprintf(&b, "Loaded %d %s from %s.\n", len(loaded.Draft.Variables), settings, loaded.From)
		if len(loaded.Ignored) > 0 {
			fmt.Fprintf(&b, "Not settings of this version, and left out: %s.\n", strings.Join(loaded.Ignored, ", "))
		}
		b.WriteString("\n")
	}
	carriers := "The command carries"
	if hasWeb {
		carriers = "The link and the command carry"
		fmt.Fprintf(&b, "Open this link to build your configuration:\n  %s%s?%s=%s\n\nTo build it with a coding agent instead, add the setup MCP server to it:\n", base, httpapi.SetupPath, httpapi.SetupTokenParam, token)
	} else {
		b.WriteString("This binary was built without the web interface: build your configuration with a coding agent. Add the setup MCP server to it:\n")
	}
	fmt.Fprintf(&b, "  claude mcp add --transport http emailauthn-setup %s%s --header \"Authorization: Bearer %s\"\n\n", base, httpapi.MCPPath, token)
	fmt.Fprintf(&b, "%s this run's token, which setup asks of every request. Keep it to yourself: until setup stops, whoever holds it can read what setup is given, secrets included.\n\n", carriers)
	fmt.Fprintf(&b, "Setting up a server? Run setup on your own machine, or reach it on the server through SSH:\n  ssh -L %s:127.0.0.1:%s <server>\n\n", port, port)
	b.WriteString("Setup writes nothing and keeps nothing: each download is the only copy of the secrets it generates. Press Ctrl+C to stop.\n")
	return b.String()
}
