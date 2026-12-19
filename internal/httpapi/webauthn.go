package httpapi

import (
	"encoding/json"
	"net/http"
)

func relatedOrigins(o Options) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		origins, err := o.Policies.InstanceRelatedOrigins(ctx, o.Identities.PasskeyRPID(true))
		if err != nil {
			o.Logger.ErrorContext(ctx, "build the related origins document",
				"error", err,
			)
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		if len(origins) == 0 {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "public, max-age=300")
		_ = json.NewEncoder(w).Encode(map[string][]string{"origins": origins})
	})
}
