package dashboard

import "github.com/MicahParks/emailauthn/internal/rpc/field"

func requireMask(paths []string, allowed ...string) error {
	return field.RequireMask(paths, allowed...)
}
