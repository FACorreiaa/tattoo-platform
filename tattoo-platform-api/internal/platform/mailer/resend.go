package mailer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"tt-platform-api/internal/platform/requestid"
)

const resendBaseURL = "https://api.resend.com"

// Resend sends through the Resend API, POST {BaseURL}/emails.
type Resend struct {
	APIKey  string
	From    string       // "Name <address>"
	BaseURL string       // default https://api.resend.com; tests point it at a stub server
	Client  *http.Client // default: 30 s timeout
}

type resendPayload struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
	HTML    string   `json:"html,omitempty"`
}

// Send delivers m. A non-2xx answer is an error naming the status only: the response
// body may echo the recipient, so it is neither logged nor returned.
func (r Resend) Send(ctx context.Context, m Message) error {
	body, err := json.Marshal(resendPayload{From: r.From, To: []string{m.To}, Subject: m.Subject, Text: m.Text, HTML: m.HTML})
	if err != nil {
		return fmt.Errorf("mailer: encode: %w", err)
	}
	base := strings.TrimSuffix(r.BaseURL, "/")
	if base == "" {
		base = resendBaseURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/emails", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("mailer: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+r.APIKey)

	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("mailer: resend request: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		slog.ErrorContext(ctx, "resend mail failed", "status", resp.StatusCode, "request_id", requestid.From(ctx), "recipient", RedactEmail(m.To), "purpose", purpose(m))
		return fmt.Errorf("mailer: resend answered %d", resp.StatusCode)
	}
	id := "unknown"
	var decoded struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(raw, &decoded) == nil && decoded.ID != "" {
		id = decoded.ID
	}
	slog.InfoContext(ctx, "resend mail sent", "id", id, "request_id", requestid.From(ctx), "recipient", RedactEmail(m.To), "purpose", purpose(m))
	return nil
}
