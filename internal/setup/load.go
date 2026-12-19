package setup

import (
	"strings"

	"github.com/MicahParks/emailauthn/internal/config"
)

func Load(from, text string) *Loaded {
	values, order := parseDotenv(text)
	settings := settingsByName()
	draft := Draft{Mode: ModeProduction, Variables: map[string]string{}}
	var ignored []string
	for _, name := range order {
		base, twin := strings.CutSuffix(name, config.FileSuffix)
		switch {
		case name == modeName:
			if values[name] == config.LocalMode {
				draft.Mode = ModeLocal
			}
		case name == postgresPassword:
			draft.PostgresPassword = values[name]
		case settings[name].Name != "" || (twin && settings[base].Secret):
			if values[name] != "" {
				draft.Variables[name] = values[name]
			}
		default:
			ignored = append(ignored, name)
		}
	}
	if draft.Mode == ModeProduction {
		draft.Path = PathManual
		draft.Runtime = RuntimeCompose
		draft.TLS = TLSProxy
		draft.Database = DatabaseCompose
		if draft.Variables[databaseURL] != "" || draft.Variables[databaseURL+config.FileSuffix] != "" {
			draft.Database = DatabaseExternal
		}
	}
	return &Loaded{From: from, Draft: draft, Ignored: ignored}
}
