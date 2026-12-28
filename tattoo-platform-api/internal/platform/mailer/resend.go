package mailer

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tt-platform-api/internal/platform/requestid"
)

const resendBaseURL = "https://api.resend.com"

// Resend sends through the Resend API, POST {BaseURL}/emails.
type Resend struct {
	APIKey    string
	FromEmail string       // MAIL_FROM
	FromName  string       // MAIL_FROM_NAME, replaced by Message.FromName when set
	BaseURL   string       // default https://api.resend.com; tests point it at a stub server
	Client    *http.Client // default: 30 s timeout
}

type resendPayload struct {
	From    string            `json:"from"`
	To      []string          `json:"to"`
	Subject string            `json:"subject"`
	Text    string            `json:"text"`
	HTML    string            `json:"html,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// Send delivers m. A non-2xx answer is an error naming the status only: the response
// body may echo the recipient, so it is neither logged nor returned. A 429 is a rate
// limit (RateLimited, carrying Retry-After), logged at Warn, unless its body names a
// spent daily or monthly quota: that is an ordinary failure, as waiting seconds will not
// help. Refused tells the answers that say no from the failures that say nothing.
func (r Resend) Send(ctx context.Context, m Message) error {
	if err := validate(m); err != nil {
		return err
	}
	name := r.FromName
	if m.FromName != "" {
		name = m.FromName
	}
	body, err := json.Marshal(resendPayload{From: formatFrom(name, r.FromEmail), To: []string{m.To}, Subject: m.Subject, Text: m.Text, HTML: m.HTML, Headers: m.Headers})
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
		// Status 0: no answer. The error names the URL and the cause, never the message.
		slog.ErrorContext(ctx, "resend mail failed", "status", 0, "err", err, "request_id", requestid.From(ctx), "recipient", RedactEmail(m.To), "purpose", purpose(m))
		return fmt.Errorf("mailer: resend request: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode == http.StatusTooManyRequests && !quotaSpent(raw) {
		wait := retryAfter(resp.Header.Get("Retry-After"), time.Now())
		slog.WarnContext(ctx, "resend mail rate limited", "retry_after", wait, "request_id", requestid.From(ctx), "recipient", RedactEmail(m.To), "purpose", purpose(m))
		return RateLimited(wait)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		slog.ErrorContext(ctx, "resend mail failed", "status", resp.StatusCode, "request_id", requestid.From(ctx), "recipient", RedactEmail(m.To), "purpose", purpose(m))
		// A 408 or a server error may come after the message was taken.
		if resp.StatusCode >= 400 && resp.StatusCode <= 499 && resp.StatusCode != http.StatusRequestTimeout {
			return fmt.Errorf("%w: resend answered %d", ErrRefused, resp.StatusCode)
		}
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

// retryAfter reads a Retry-After value, delay-seconds or an HTTP date, as a wait from
// now. Anything else, or a time not in the future, is 0, which RateLimited turns into
// DefaultRetryAfter.
func retryAfter(v string, now time.Time) time.Duration {
	v = strings.TrimSpace(v)
	if secs, err := strconv.ParseInt(v, 10, 64); err == nil {
		if secs <= 0 {
			return 0
		}
		return time.Duration(min(secs, int64(MaxRetryAfter/time.Second))) * time.Second
	}
	if at, err := http.ParseTime(v); err == nil {
		return max(at.Sub(now), 0)
	}
	return 0
}

// quotaSpent reports whether a 429's body names a spent daily or monthly quota rather
// than the per-second rate. Only the name field is read.
func quotaSpent(body []byte) bool {
	var e struct {
		Name string `json:"name"`
	}
	return json.Unmarshal(body, &e) == nil && strings.HasSuffix(e.Name, "_quota_exceeded")
}
