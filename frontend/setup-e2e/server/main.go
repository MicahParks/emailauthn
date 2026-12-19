package main

import (
	"bytes"
	"crypto/ed25519"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	licensev1 "github.com/MicahParks/emailauthn/gen/emailauthn/license/v1"
	"github.com/MicahParks/emailauthn/internal/httpapi"
	"github.com/MicahParks/emailauthn/internal/license"
	setuprpc "github.com/MicahParks/emailauthn/internal/rpc/setup"
	"github.com/MicahParks/emailauthn/internal/setup"
)

const (
	keysPath   = "/e2e/keys"
	token      = "e2e-setup-token"
	loadedHost = "loaded.localhost"
	loadedFrom = "production.env"
	trialHost  = "trial.localhost"
	trialFrom  = "trial.env"
	revokedID  = "019b1a2c-0000-7000-8000-000000000003"
)

//go:embed production.env
var productionEnv string

type keys struct {
	Valid        string `json:"valid"`
	UpdatesEnded string `json:"updatesEnded"`
	Revoked      string `json:"revoked"`
	Licensee     string `json:"licensee"`
	UpdateEnd    string `json:"updateEnd"`
}

func main() {
	listen := flag.String("listen", "127.0.0.1:3650", "the address to listen on")
	web := flag.String("web", "build/client", "the directory of the built SPA")
	flag.Parse()
	if err := run(*listen, *web); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(listen, web string) error {
	l := slog.New(slog.NewTextHandler(os.Stderr, nil))
	seed := bytes.Repeat([]byte{3}, ed25519.SeedSize)
	signer, err := license.NewSigner(base64.StdEncoding.EncodeToString(seed))
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	released := now.AddDate(0, -1, 0)
	options := setup.Options{
		LicensePublicKey: ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey),
		Released:         released,
		Revoked:          []string{revokedID},
	}
	var webFS fs.FS
	if _, err := os.Stat(filepath.Join(web, "index.html")); err == nil {
		webFS = os.DirFS(web)
	} else {
		fmt.Printf("no SPA at %s, so /setup answers 404: run `npm run build` in frontend/\n", web)
	}
	fresh, err := handler(l, options, webFS)
	if err != nil {
		return err
	}
	options.Loaded = setup.Load(loadedFrom, productionEnv)
	loaded, err := handler(l, options, webFS)
	if err != nil {
		return err
	}
	ended := "EMAILAUTHN_LICENSE_FREE=free-trial\nEMAILAUTHN_LICENSE_TRIAL_START=" + now.AddDate(0, 0, -40).Format(time.DateOnly)
	options.Loaded = setup.Load(trialFrom, strings.Replace(productionEnv, "EMAILAUTHN_LICENSE_FREE=community", ended, 1))
	trial, err := handler(l, options, webFS)
	if err != nil {
		return err
	}
	updateEnd := now.AddDate(1, 0, 0)
	sign := func(id string, end time.Time) (string, error) {
		return signer.Sign(licensev1.License_builder{
			Id:            proto.String(id),
			Licensee:      proto.String("Acme, Inc."),
			IssueTime:     timestamppb.New(now.AddDate(-1, 0, 0)),
			UpdateEndTime: timestamppb.New(end),
		}.Build())
	}
	issued := keys{Licensee: "Acme, Inc.", UpdateEnd: updateEnd.Format(time.DateOnly)}
	if issued.Valid, err = sign("019b1a2c-0000-7000-8000-000000000001", updateEnd); err != nil {
		return err
	}
	if issued.UpdatesEnded, err = sign("019b1a2c-0000-7000-8000-000000000002", released.AddDate(0, -1, 0)); err != nil {
		return err
	}
	if issued.Revoked, err = sign(revokedID, updateEnd); err != nil {
		return err
	}
	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		switch {
		case r.URL.Path == keysPath:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(issued)
		case strings.EqualFold(host, loadedHost):
			loaded.ServeHTTP(w, r)
		case strings.EqualFold(host, trialHost):
			trial.ServeHTTP(w, r)
		default:
			fresh.ServeHTTP(w, r)
		}
	})
	server := &http.Server{Addr: listen, Handler: root, ReadHeaderTimeout: 10 * time.Second}
	link := func(host string) string {
		return "http://" + strings.Replace(listen, "127.0.0.1", host, 1) + httpapi.SetupPath + "?" + httpapi.SetupTokenParam + "=" + token
	}
	fmt.Printf("setup e2e server on %s, %s started from %s, and %s started from a Free Trial that has ended\n", link("127.0.0.1"), link(loadedHost), loadedFrom, link(trialHost))
	return server.ListenAndServe()
}

func handler(l *slog.Logger, options setup.Options, web fs.FS) (http.Handler, error) {
	return setuprpc.Handler(l, setup.New(options), setuprpc.Options{Version: "e2e", Commit: "e2e", Web: web, Token: token})
}
