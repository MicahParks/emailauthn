package mail

import (
	"context"
	"net/http"
)

type resend struct {
	cfg     Config
	client  *http.Client
	baseURL string
}

type resendTag struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type resendEmail struct {
	From    string            `json:"from"`
	To      []string          `json:"to"`
	Subject string            `json:"subject"`
	HTML    string            `json:"html"`
	Text    string            `json:"text"`
	ReplyTo string            `json:"reply_to,omitempty"`
	Headers map[string]string `json:"headers"`
	Tags    []resendTag       `json:"tags"`
}

func (s *resend) Send(ctx context.Context, m Message) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	header := http.Header{"Authorization": {"Bearer " + s.cfg.Resend.APIKey}}
	_, err := postJSON(ctx, s.client, Resend, s.baseURL+"/emails", header, resendEmail{
		From:    s.cfg.from(),
		To:      []string{m.To},
		Subject: m.Subject,
		HTML:    m.HTML,
		Text:    m.Text,
		ReplyTo: s.cfg.ReplyTo,
		Headers: map[string]string{RefHeader: m.ID},
		Tags:    []resendTag{{Name: RefKey, Value: m.ID}},
	}, &out)
	return out.ID, err
}
