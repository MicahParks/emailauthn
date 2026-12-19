func webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "unreadable body", http.StatusBadRequest)
		return
	}
	event, err := emailauthn.VerifyWebhook(
		os.Getenv("EMAILAUTHN_WEBHOOK_SECRET"),
		r.Header.Get(emailauthn.WebhookSignatureHeader),
		body,
		emailauthn.DefaultWebhookTolerance,
	)
	if err != nil {
		http.Error(w, "invalid signature", http.StatusBadRequest)
		return
	}
	switch event.GetType() {
	case emailauthnv1.EventType_EVENT_TYPE_USER_CREATED:
		welcome(event.GetUser())
	}
	w.WriteHeader(http.StatusNoContent)
}
