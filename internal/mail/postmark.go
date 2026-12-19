package mail

import (
	"context"
	"net/http"
)

type postmark struct {
	cfg     Config
	client  *http.Client
	baseURL string
}

type postmarkHeader struct {
	Name  string
	Value string
}

type postmarkEmail struct {
	From          string
	To            string
	Subject       string
	HtmlBody      string
	TextBody      string
	ReplyTo       string `json:",omitempty"`
	MessageStream string
	TrackOpens    bool
	TrackLinks    string
	Metadata      map[string]string
	Headers       []postmarkHeader
}

func (s *postmark) Send(ctx context.Context, m Message) (string, error) {
	var out struct {
		MessageID string
	}
	header := http.Header{"X-Postmark-Server-Token": {s.cfg.Postmark.ServerToken}}
	_, err := postJSON(ctx, s.client, Postmark, s.baseURL+"/email", header, postmarkEmail{
		From:          s.cfg.from(),
		To:            m.To,
		Subject:       m.Subject,
		HtmlBody:      m.HTML,
		TextBody:      m.Text,
		ReplyTo:       s.cfg.ReplyTo,
		MessageStream: s.cfg.Postmark.MessageStream,
		TrackLinks:    "None",
		Metadata:      map[string]string{RefKey: m.ID},
		Headers:       []postmarkHeader{{Name: RefHeader, Value: m.ID}},
	}, &out)
	return out.MessageID, err
}
