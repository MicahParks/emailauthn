package emailauthn

import "embed"

//go:embed schema.sql
var Schema string

//go:embed LICENSES/LicenseRef-*.md
var Licenses embed.FS
