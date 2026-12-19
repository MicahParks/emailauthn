package mail

import (
	"context"
	"net/http"
)

type sendgrid struct {
	cfg     Config
	client  *http.Client
	baseURL string
}

type sendgridAddress struct {
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

type sendgridContent struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type sendgridPersonalization struct {
	To         []sendgridAddress `json:"to"`
	CustomArgs map[string]string `json:"custom_args"`
}

type sendgridToggle struct {
	Enable bool `json:"enable"`
}

type sendgridTracking struct {
	ClickTracking        sendgridToggle `json:"click_tracking"`
	OpenTracking         sendgridToggle `json:"open_tracking"`
	SubscriptionTracking sendgridToggle `json:"subscription_tracking"`
	Ganalytics           sendgridToggle `json:"ganalytics"`
}

type sendgridEmail struct {
	Personalizations []sendgridPersonalization `json:"personalizations"`
	From             sendgridAddress           `json:"from"`
	ReplyTo          *sendgridAddress          `json:"reply_to,omitempty"`
	Subject          string                    `json:"subject"`
	Content          []sendgridContent         `json:"content"`
	Headers          map[string]string         `json:"headers"`
	TrackingSettings sendgridTracking          `json:"tracking_settings"`
}

func (s *sendgrid) Send(ctx context.Context, m Message) (string, error) {
	email := sendgridEmail{
		Personalizations: []sendgridPersonalization{{
			To:         []sendgridAddress{{Email: m.To}},
			CustomArgs: map[string]string{RefKey: m.ID},
		}},
		From:    sendgridAddress{Email: s.cfg.FromAddress, Name: s.cfg.FromName},
		Subject: m.Subject,
		Content: []sendgridContent{{Type: "text/plain", Value: m.Text}, {Type: "text/html", Value: m.HTML}},
		Headers: map[string]string{RefHeader: m.ID},
	}
	if s.cfg.ReplyTo != "" {
		email.ReplyTo = &sendgridAddress{Email: s.cfg.ReplyTo}
	}
	header := http.Header{"Authorization": {"Bearer " + s.cfg.SendGrid.APIKey}}
	respHeader, err := postJSON(ctx, s.client, SendGrid, s.baseURL+"/v3/mail/send", header, email, nil)
	if err != nil {
		return "", err
	}
	return respHeader.Get("X-Message-Id"), nil
}
