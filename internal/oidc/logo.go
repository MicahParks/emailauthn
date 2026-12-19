package oidc

import (
	"net/http"
	"uuid"

	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/resource"
)

func ClientLogoURI(issuer string, clientID, version uuid.UUID) string {
	return issuer + "/clients/" + clientID.String() + "/logo?v=" + version.String()
}

func (p *Provider) clientLogo(w http.ResponseWriter, r *http.Request) {
	project, ok := p.project(w, r)
	if !ok {
		return
	}
	id, err := resource.ParseID(r.PathValue("client"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	logo, err := p.DB.GetOidcClientLogo(r.Context(), sqlc.GetOidcClientLogoParams{ProjectID: project.ID, OidcClientID: id})
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", logo.ContentType)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(logo.Content)
}
