package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/MicahParks/emailauthn/internal/setup"
)

const database = "postgres://emailauthn:lint@db.example.net:5432/emailauthn"

func production(extra map[string]string) map[string]string {
	variables := map[string]string{
		"EMAILAUTHN_PUBLIC_URL":                  "https://auth.example.net",
		"EMAILAUTHN_ADMINS":                      "admin@example.net, second@example.net",
		"EMAILAUTHN_LICENSE_FREE":                "community",
		"EMAILAUTHN_SYSTEM_EMAIL_KIND":           "smtp",
		"EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS":   "auth@example.net",
		"EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST":      "smtp.example.net",
		"EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT":      "587",
		"EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME":  "mailer",
		"EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD":  "smtp 'secret' \"q\" $x #1",
		"EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL": "https://siem.example.net/in",
		"EMAILAUTHN_METRICS_TOKEN":               "metrics-token-0123456789",
		"EMAILAUTHN_MCP_ENABLED":                 "true",
		"EMAILAUTHN_LOG_FORMAT":                  "text",
	}
	for name, value := range extra {
		variables[name] = value
	}
	return variables
}

var drafts = map[string]setup.Draft{
	"local": {Mode: setup.ModeLocal, BootstrapToken: true, Variables: map[string]string{"EMAILAUTHN_LICENSE_FREE": "community"}},
	"manual-compose-caddy": {
		Mode: setup.ModeProduction, Path: setup.PathManual, Runtime: setup.RuntimeCompose, TLS: setup.TLSCaddy, Database: setup.DatabaseCompose,
		Variables: production(nil),
	},
	"manual-compose-external": {
		Mode: setup.ModeProduction, Path: setup.PathManual, Runtime: setup.RuntimeCompose, TLS: setup.TLSProxy, Database: setup.DatabaseExternal,
		Variables: production(map[string]string{"EMAILAUTHN_DATABASE_URL": database}),
	},
	"manual-systemd-caddy": {
		Mode: setup.ModeProduction, Path: setup.PathManual, Runtime: setup.RuntimeSystemd, TLS: setup.TLSCaddy,
		Variables: production(map[string]string{"EMAILAUTHN_DATABASE_URL": database}),
	},
	"iac-every-target": {
		Mode: setup.ModeProduction, Path: setup.PathIaC, BootstrapToken: true,
		Targets:   []setup.TargetKind{setup.TargetCompose, setup.TargetSystemd, setup.TargetHelm, setup.TargetKustomize, setup.TargetRender, setup.TargetFly, setup.TargetCloudRun},
		Variables: production(map[string]string{"EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD": "", "EMAILAUTHN_LOG_LEVEL": "debug"}),
	},
	"iac-compose-caddy": {
		Mode: setup.ModeProduction, Path: setup.PathIaC, TLS: setup.TLSCaddy, Database: setup.DatabaseCompose,
		Targets:   []setup.TargetKind{setup.TargetCompose},
		Variables: production(nil),
	},
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: setupfiles <directory>")
		os.Exit(2)
	}
	if err := write(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "setupfiles:", err)
		os.Exit(1)
	}
}

func write(root string) error {
	s := setup.New(setup.Options{})
	for name, draft := range drafts {
		build, err := s.Build(draft)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if len(build.Problems) > 0 {
			return fmt.Errorf("%s: %+v", name, build.Problems)
		}
		for _, file := range build.Files {
			path := filepath.Join(root, name, filepath.FromSlash(file.Path))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(0o644)
			if file.Secret {
				mode = 0o600
			}
			if err := os.WriteFile(path, []byte(file.Content), mode); err != nil {
				return err
			}
		}
	}
	return nil
}
