package selfhost

import (
	"embed"
	"strings"
)

//go:embed compose.yaml .env.example proxy/Caddyfile proxy/compose.caddy.yaml systemd all:helm/emailauthn helm/production-values.yaml kubernetes/base kubernetes/overlays/production render/render.yaml fly/fly.toml cloudrun/service.yaml
var Files embed.FS

const (
	Image         = "micahparks/emailauthn"
	chartPath     = "helm/emailauthn/Chart.yaml"
	versionPrefix = "appVersion:"
)

func Version() string {
	chart, err := Files.ReadFile(chartPath)
	if err != nil {
		return ""
	}
	for line := range strings.Lines(string(chart)) {
		if value, ok := strings.CutPrefix(line, versionPrefix); ok {
			return strings.Trim(strings.TrimSpace(value), `"`)
		}
	}
	return ""
}
