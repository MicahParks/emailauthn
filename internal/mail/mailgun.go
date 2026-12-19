package mail

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
)

const mailgunThrottled = 420

type mailgun struct {
	cfg     Config
	client  *http.Client
	baseURL string
}

func (s *mailgun) Send(ctx context.Context, m Message) (string, error) {
	fields := []field{
		{"from", s.cfg.from()},
		{"to", m.To},
		{"subject", m.Subject},
		{"text", m.Text},
		{"html", m.HTML},
		{"o:tracking", "no"},
		{"o:tracking-clicks", "no"},
		{"o:tracking-opens", "no"},
		{"v:" + RefKey, m.ID},
		{"h:" + RefHeader, m.ID},
	}
	if s.cfg.ReplyTo != "" {
		fields = append(fields, field{"h:Reply-To", s.cfg.ReplyTo})
	}
	credentials := base64.StdEncoding.EncodeToString([]byte("api:" + s.cfg.Mailgun.APIKey))
	header := http.Header{"Authorization": {"Basic " + credentials}}
	var out struct {
		ID string `json:"id"`
	}
	_, err := postMultipart(ctx, s.client, Mailgun, s.baseURL+"/v3/"+url.PathEscape(s.cfg.Mailgun.Domain)+"/messages", header, fields, &out)
	return strings.Trim(out.ID, "<>"), err
}
