package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
)

const maxErrorBody = 2 << 10

func postJSON(ctx context.Context, client *http.Client, kind Kind, endpoint string, header http.Header, body, out any) (http.Header, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode %s request: %w", kind, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("build %s request: %w", kind, err)
	}
	req.Header = header
	req.Header.Set("Content-Type", "application/json")
	return do(client, kind, req, out)
}

type field struct {
	name, value string
}

func postMultipart(ctx context.Context, client *http.Client, kind Kind, endpoint string, header http.Header, fields []field, out any) (http.Header, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, f := range fields {
		if err := form.WriteField(f.name, f.value); err != nil {
			return nil, fmt.Errorf("encode %s request: %w", kind, err)
		}
	}
	if err := form.Close(); err != nil {
		return nil, fmt.Errorf("encode %s request: %w", kind, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return nil, fmt.Errorf("build %s request: %w", kind, err)
	}
	req.Header = header
	req.Header.Set("Content-Type", form.FormDataContentType())
	return do(client, kind, req, out)
}

func do(client *http.Client, kind Kind, req *http.Request, out any) (http.Header, error) {
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("reach %s: %w", kind, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		return nil, &SendError{Kind: kind, Status: resp.StatusCode, Fault: statusFault(kind, resp.StatusCode), Detail: refusalDetail(detail)}
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return nil, fmt.Errorf("decode %s response: %w", kind, err)
		}
	}
	return resp.Header, nil
}

func statusFault(kind Kind, status int) Fault {
	switch {
	case status == http.StatusTooManyRequests, kind == Mailgun && status == mailgunThrottled:
		return Throttled
	case status >= http.StatusInternalServerError:
		return Unavailable
	}
	return Refused
}

func refusalDetail(body []byte) string {
	var parsed struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil {
		if parsed.Message != "" {
			return parsed.Message
		}
		if len(parsed.Errors) > 0 && parsed.Errors[0].Message != "" {
			return parsed.Errors[0].Message
		}
	}
	return strings.TrimSpace(string(body))
}
