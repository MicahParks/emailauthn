package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/MicahParks/emailauthn/internal/apikey"
	"github.com/MicahParks/emailauthn/internal/app"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/requestid"
	"github.com/MicahParks/emailauthn/internal/reseal"
)

var (
	version = "dev"
	commit  = "unknown"
)

const usage = `usage: emailauthn [command]

With no command, emailauthn starts the server. Every setting is an environment variable.

  setup [--from <file|->] [--listen <address>] [--allow-host <host>]
                                 build a new instance's configuration and deployment files in
                                 the browser at /setup, or through the setup MCP server at /mcp;
                                 --from starts from an existing .env, - reads it from standard
                                 input; it writes nothing and keeps nothing
  check [--send-test <address>]  report every problem with the configuration, the database,
                                 the encryption keys, the license, and the system email;
                                 --send-test also sends one email with the system email settings
  healthcheck [-url <url>]       exit 0 when the server is ready
  forget-key <id>                drop what a lost encryption key sealed
  token generate                 print a new bootstrap token for the management API, and the
                                 SHA-256 to set as EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256
  version                        print the version and the commit it was built from
`

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		if !errors.Is(err, errProblems) {
			fmt.Fprintln(os.Stderr, "emailauthn:", err)
		}
		os.Exit(1)
	}
}

func dispatch(args []string) error {
	if len(args) == 0 {
		return run()
	}
	switch command, rest := args[0], args[1:]; {
	case command == "setup":
		return runSetup(rest, os.Stdin, os.Stdout)
	case command == "check":
		return check(rest)
	case command == "healthcheck":
		return healthcheck(rest)
	case command == "forget-key" && len(rest) == 1:
		return forgetKey(rest[0])
	case command == "token" && len(rest) == 1 && rest[0] == "generate":
		token, sum := apikey.GenerateBootstrapToken()
		fmt.Printf("token:  %s\nsha256: %s\n\nSet EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256=%s and send the token as `Authorization: Bearer` to the management API. Unset it once an instance admin has signed in.\n", token, sum, sum)
		return nil
	case command == "version", command == "--version":
		fmt.Printf("emailauthn %s (commit %s)\n", version, commit)
		return nil
	case command == "help", command == "-h", command == "--help":
		fmt.Print(usage)
		return nil
	}
	fmt.Fprint(os.Stderr, usage)
	os.Exit(2)
	return nil
}

var errProblems = errors.New("check found problems")

func check(args []string) error {
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	sendTest := flags.String("send-test", "", "an address to send one email to, with the system email settings")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("check takes no arguments, got %q", flags.Args())
	}
	options := app.CheckOptions{SendTest: *sendTest}
	var err error
	options.Config, err = config.Load()
	if err != nil && !errors.As(err, &options.ConfigError) {
		return err
	}
	report := app.Check(context.Background(), options)
	if err := report.Write(os.Stdout); err != nil {
		return err
	}
	if report.Problems() > 0 {
		return errProblems
	}
	return nil
}

func healthcheck(args []string) error {
	flags := flag.NewFlagSet("healthcheck", flag.ContinueOnError)
	target := flags.String("url", "", "the readiness URL to call, such as http://emailauthn:8080/api/readyz; unset, this instance's own at the address EMAILAUTHN_LISTEN names")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("healthcheck takes no arguments, got %q", flags.Args())
	}
	if *target == "" {
		address, err := localAddress(config.ListenAddress())
		if err != nil {
			return fmt.Errorf("EMAILAUTHN_LISTEN: %w", err)
		}
		*target = "http://" + address + "/api/readyz"
	}
	return probe(*target)
}

// localAddress is where this machine reaches a server that listens on listen.
func localAddress(listen string) (string, error) {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "", err
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port), nil
}

func probe(target string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("not ready: %s", resp.Status)
	}
	return nil
}

func forgetKey(keyID string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	l := newLogger(cfg.Log)
	keys, err := cfg.Keyring()
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := postgres.Open(ctx, cfg.Database.URL, cfg.Database.MaxConns)
	if err != nil {
		return err
	}
	defer db.Close()
	return reseal.Forget(ctx, l, db, keys, keyID)
}

func newLogger(cfg config.Log) *slog.Logger {
	options := &slog.HandlerOptions{Level: cfg.Level}
	if cfg.Format == "text" {
		return slog.New(requestid.Handler(slog.NewTextHandler(os.Stdout, options)))
	}
	return slog.New(requestid.Handler(slog.NewJSONHandler(os.Stdout, options)))
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	l := newLogger(cfg.Log)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	for _, name := range cfg.Unknown {
		l.WarnContext(ctx, "an environment variable is not a setting, and is ignored: check its spelling",
			"name", name,
		)
	}

	db, err := postgres.Open(ctx, cfg.Database.URL, cfg.Database.MaxConns)
	if err != nil {
		return err
	}
	defer db.Close()
	application, err := app.New(ctx, app.Options{Config: cfg, Logger: l, Version: version, Commit: commit, DB: db})
	if err != nil {
		return err
	}
	if err := application.Started(ctx); err != nil {
		return err
	}

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	server := &http.Server{
		Handler:           application.Handler,
		Protocols:         protocols,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
	}
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	background := make(chan struct{})
	go func() {
		application.Run(ctx)
		close(background)
	}()
	sinksCtx, stopSinks := context.WithCancel(context.WithoutCancel(ctx))
	defer stopSinks()
	sinks := make(chan struct{})
	go func() {
		application.RunSinks(sinksCtx)
		close(sinks)
	}()
	drainSinks := func() {
		stopSinks()
		<-sinks
	}
	l.InfoContext(ctx, "server listening",
		"url", cfg.PublicURL,
		"address", listener.Addr().String(),
		"version", version,
		"commit", commit,
	)
	if cfg.Local {
		l.WarnContext(ctx, "local mode: emails are logged, not sent; sign in to the dashboard as the instance admin, and the code is written here",
			"dashboard", cfg.PublicURL,
			"admin", cfg.Admins[0],
		)
	}
	failed := make(chan error, 1)
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			failed <- err
		}
	}()
	drainEmail := func(ctx context.Context) {
		if left := application.Identities.DrainEmail(ctx); left > 0 {
			l.WarnContext(context.Background(), "the shutdown grace ended before every queued email was sent; each stays pending, and its person can ask for another",
				"emails", left,
			)
		}
	}
	select {
	case err := <-failed:
		stop()
		graceCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
		defer cancel()
		drainEmail(graceCtx)
		<-background
		drainSinks()
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	l.InfoContext(context.Background(), "shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer cancel()
	shutdownErr := server.Shutdown(shutdownCtx)
	drainEmail(shutdownCtx)
	if shutdownErr != nil {
		drainSinks()
		return fmt.Errorf("shut down: %w", shutdownErr)
	}
	<-background
	drainSinks()
	return nil
}
