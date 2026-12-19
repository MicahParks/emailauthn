//go:build integration

package setup

import (
	"context"
	"io/fs"
	"log/slog"
	"strings"
	"testing"

	"github.com/MicahParks/emailauthn/internal/app"
	"github.com/MicahParks/emailauthn/internal/config"
	"github.com/MicahParks/emailauthn/internal/postgres/postgrestest"
)

func TestCheckBuiltFiles(t *testing.T) {
	s, sign := testService(t)
	_, emptyURL := postgrestest.EmptyAt(t)
	migrated, migratedURL := postgrestest.EmptyAt(t)
	if err := migrated.Migrate(context.Background(), slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	smtp := providers()["smtp"]
	tests := map[string]struct {
		draft    Draft
		database string
		read     func(b *built) ([]string, func(string) ([]byte, error))
		want     []string
	}{
		"local": {
			draft:    Draft{Mode: ModeLocal, BootstrapToken: true},
			database: emptyURL,
			read:     composeFiles,
			want:     []string{"ok       configuration: local mode at http://localhost:8080, with admin@example.com as instance admin", "ok       database: reachable and empty"},
		},
		"manual, Compose and its PostgreSQL, Caddy": {
			draft:    Draft{Mode: ModeProduction, TLS: TLSCaddy, Variables: production(map[string]string{webhookURL: "https://siem.acme.test/in"})},
			database: migratedURL,
			read:     composeFiles,
			want:     []string{"ok       configuration: every setting reads, for " + testURL, "ok       database: reachable, at schema version", "ok       license: the Hypoxia Community License", "ok       system email: the resend settings are complete; nothing was sent"},
		},
		"manual, Compose and a PostgreSQL of one's own, a key": {
			draft:    Draft{Mode: ModeProduction, Database: DatabaseExternal, Variables: production(map[string]string{licenseFree: "", licenseKey: sign(testNow.AddDate(1, 0, 0))})},
			database: emptyURL,
			read:     composeFiles,
			want:     []string{"ok       license: a key for Acme, Inc., with updates until "},
		},
		"manual, systemd, SMTP": {
			draft:    Draft{Mode: ModeProduction, Runtime: RuntimeSystemd, TLS: TLSCaddy, Variables: production(merge(smtp, map[string]string{"EMAILAUTHN_SYSTEM_EMAIL_RESEND_API_KEY": "", "EMAILAUTHN_METRICS_TOKEN": "metrics-secret-9a31"}))},
			database: migratedURL,
			read:     systemdFiles(""),
			want:     []string{"ok       system email: the smtp settings are complete; nothing was sent"},
		},
		"IaC, the variables alone, Free Trial": {
			draft:    Draft{Mode: ModeProduction, Path: PathIaC, BootstrapToken: true, Variables: production(map[string]string{licenseFree: "free-trial"})},
			database: emptyURL,
			read: func(b *built) ([]string, func(string) ([]byte, error)) {
				return append(dotenv(b.content(variablesPath)), dotenv(b.content(secretsPath))...), nil
			},
			want: []string{"ok       license: Free Trial, until "},
		},
		"IaC, Kustomize": {
			draft:    Draft{Mode: ModeProduction, Path: PathIaC, Targets: []TargetKind{TargetKustomize}, Variables: production(nil)},
			database: migratedURL,
			read: func(b *built) ([]string, func(string) ([]byte, error)) {
				var environ []string
				for line := range strings.Lines(b.content(overlayDir + "/emailauthn.env")) {
					if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
						environ = append(environ, line)
					}
				}
				_, byFile := b.secrets()
				return append(environ, pairs(yamlPair, b.content("kubernetes/base/deployment.yaml"))...), b.reader(kubernetesMount+"/", "", byFile)
			},
		},
		"IaC, systemd": {
			draft:    Draft{Mode: ModeProduction, Path: PathIaC, Targets: []TargetKind{TargetSystemd}, Variables: production(nil)},
			database: emptyURL,
			read:     systemdFiles("systemd/"),
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			draft := tc.draft
			if draft.Mode == ModeProduction && (draft.Database == DatabaseExternal || draft.Path == PathIaC || draft.Runtime == RuntimeSystemd) {
				draft.Variables[databaseURL] = tc.database
			}
			build, err := s.Build(draft)
			if err != nil || len(build.Problems) > 0 {
				t.Fatalf("%v: %+v", err, build.Problems)
			}
			b := &built{t: t, build: build, files: map[string]File{}}
			for _, file := range build.Files {
				b.files[file.Path] = file
			}
			environ, readFile := tc.read(b)
			if value, _ := named(environ, databaseURL); strings.Contains(value, "@postgres:5432/") {
				environ = append(environ, databaseURL+"="+tc.database)
			}
			cfg, failed := config.Read(environ, readFile)
			if failed != nil {
				t.Fatalf("the server refuses the files: %v", failed.Problems)
			}
			if cfg.Database.URL != tc.database {
				t.Fatalf("the database is %q", cfg.Database.URL)
			}
			report := app.Check(context.Background(), app.CheckOptions{
				Config:           cfg,
				LicensePublicKey: s.publicKey,
				Released:         s.released,
				Now:              s.now,
			})
			var out strings.Builder
			if err := report.Write(&out); err != nil {
				t.Fatal(err)
			}
			if report.Problems() > 0 || strings.Contains(out.String(), "warning") || !strings.Contains(out.String(), "no problems") {
				t.Fatalf("emailauthn check on the built files:\n%s", out.String())
			}
			for _, want := range tc.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("the report lacks %q:\n%s", want, out.String())
				}
			}
		})
	}
}

func merge(sets ...map[string]string) map[string]string {
	all := map[string]string{}
	for _, set := range sets {
		for name, value := range set {
			all[name] = value
		}
	}
	return all
}

func composeFiles(b *built) ([]string, func(string) ([]byte, error)) {
	return composeEnviron(b.content(composePath), dotenv(b.content(dotenvPath))), nil
}

func systemdFiles(dir string) func(b *built) ([]string, func(string) ([]byte, error)) {
	return func(b *built) ([]string, func(string) ([]byte, error)) {
		environ := dotenv(b.content(dir + "emailauthn.env"))
		units := b.content(dir + "emailauthn.service")
		if drop, ok := b.files[dir+"credentials.conf"]; ok {
			units += drop.Content
		}
		for _, match := range unitEnvironment.FindAllStringSubmatch(units, -1) {
			environ = append(environ, match[1]+"="+match[2])
		}
		_, byFile := b.secrets()
		read := b.reader("%d/", "", byFile)
		return environ, func(path string) ([]byte, error) {
			content, err := read(path)
			if err != nil {
				return nil, fs.ErrNotExist
			}
			return content, nil
		}
	}
}
