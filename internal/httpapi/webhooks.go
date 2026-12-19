package httpapi

import (
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/MicahParks/emailauthn/internal/delivery"
	"github.com/MicahParks/emailauthn/internal/identity"
	"github.com/MicahParks/emailauthn/internal/postgres"
)

type Webhooks struct {
	Logger     *slog.Logger
	DB         *postgres.DB
	Identities *identity.Service
	SNS        delivery.Verifier
	Client     *http.Client
}

func (h *Webhooks) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /webhooks/email/{token}", h.email)
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	if err != nil {
		http.Error(w, "the body is too large or unreadable", http.StatusRequestEntityTooLarge)
		return nil, false
	}
	return body, true
}

func (h *Webhooks) email(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	provider, err := h.DB.GetEmailProviderByWebhookToken(ctx, r.PathValue("token"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	body, ok := readBody(w, r)
	if !ok {
		return
	}
	cfg, err := h.Identities.OpenProvider(provider.ConfigEncrypted)
	if err != nil {
		h.Logger.ErrorContext(ctx, "open provider for delivery webhook failed",
			"project", provider.ProjectID,
			"error", err,
		)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	result, err := delivery.Parse(cfg, r.Header, body, h.Identities.Now(), h.SNS)
	switch {
	case errors.Is(err, delivery.ErrUnauthenticated):
		h.Logger.WarnContext(ctx, "delivery webhook refused",
			"project", provider.ProjectID,
			"kind", cfg.Kind,
			"error", err,
		)
		http.Error(w, "the delivery event is not authenticated", http.StatusForbidden)
		return
	case errors.Is(err, delivery.ErrUnsupported):
		http.NotFound(w, r)
		return
	case err != nil:
		http.Error(w, "the event could not be read", http.StatusBadRequest)
		return
	}
	if result.ConfirmURL != "" {
		if err := delivery.ConfirmSNS(ctx, h.Client, result.ConfirmURL); err != nil {
			h.Logger.WarnContext(ctx, "SNS subscription confirmation failed",
				"project", provider.ProjectID,
				"error", err,
			)
			http.Error(w, "the subscription could not be confirmed", http.StatusBadGateway)
			return
		}
	}
	if err := delivery.Apply(ctx, h.DB, provider.ProjectID, result.Updates); err != nil {
		h.Logger.ErrorContext(ctx, "apply delivery events failed",
			"project", provider.ProjectID,
			"error", err,
		)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
