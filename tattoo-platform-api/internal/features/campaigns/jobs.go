package campaigns

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	// Aliased: this package's placeholder pattern is already called token.
	tokens "tt-platform-api/internal/platform/token"
)

const (
	// sendCampaignEmailAttempts is how many times River tries a campaign email; the last
	// failed attempt marks the message failed.
	sendCampaignEmailAttempts = 5
	// settleTimeout bounds the write that records a send's outcome, on a context
	// detached from the job's.
	settleTimeout = 5 * time.Second
	// campaignEmailTemplate names the i18n template and labels the mail in logs.
	campaignEmailTemplate = "campaign_email"
)

// The statuses and reasons the job leaves on a message that it does not send.
const (
	messageFailed          = "failed"
	reasonConsentWithdrawn = "consent_withdrawn"
	reasonNoEmail          = "no_email"
	reasonSendFailed       = "send_failed"
)

// AddWorkers registers the campaign workers on w.
func (s *Service) AddWorkers(w *river.Workers) {
	river.AddWorker(w, &sendCampaignEmailWorker{svc: s})
}

type sendCampaignEmailWorker struct {
	river.WorkerDefaults[SendCampaignEmailArgs]
	svc *Service
}

func (w *sendCampaignEmailWorker) Work(ctx context.Context, job *river.Job[SendCampaignEmailArgs]) error {
	return w.svc.sendCampaignEmail(ctx, job.Args, job.Attempt >= job.MaxAttempts)
}

// sendCampaignEmail sends one queued campaign email, in two transactions around the send,
// after waiting for its turn (Config.EmailInterval). It waits before the first transaction,
// so a waiting job holds no connection or lock and consent is read right before the send.
// The first locks the message, skips it if the client's email consent is no longer granted,
// and otherwise stores an unsubscribe token and renders the email; the second marks it sent.
//
// A message that is gone or no longer queued sends nothing, so a repeated job is harmless.
// A send error goes back to River, which retries with a fresh token; the token of a failed
// attempt stays stored, held by no one, because app_runtime cannot delete tokens. On the
// final attempt the message is marked failed. A body or subject with {page} also gets a
// personal link (client_links), stored in the same transaction and kept the same way. A rate limit is not a failure: the job
// snoozes for the mailer's Retry-After, spending no attempt, and the message stays queued
// (its token stays behind too). Logs carry ids only: never the subject, the
// body, the token or the address.
func (s *Service) sendCampaignEmail(ctx context.Context, a SendCampaignEmailArgs, final bool) error {
	if err := s.pace.Wait(ctx); err != nil {
		// The job's context ended (its timeout, or a hard stop) with nothing done, so the job
		// goes back, spending no attempt. An ordinary shutdown does not come here: it waits.
		return river.JobSnooze(s.cfg.EmailInterval)
	}
	msg, ok, err := s.prepareEmail(ctx, a)
	if err != nil {
		return fmt.Errorf("campaigns: send campaign email: %w", err)
	}
	if !ok {
		return nil
	}
	if err := s.mail.Send(ctx, msg); err != nil {
		if wait, limited := mailer.RetryAfter(err); limited {
			// Nothing was sent and the message stays queued; a snooze spends no attempt.
			slog.WarnContext(ctx, "campaign email rate limited",
				"tenant_id", a.TenantID, "message_id", a.MessageID, "retry_after", wait)
			return river.JobSnooze(wait)
		}
		slog.ErrorContext(ctx, "campaign email send failed",
			"tenant_id", a.TenantID, "message_id", a.MessageID, "final", final, "err", err)
		if final {
			s.settle(ctx, a, messageFailed, reasonSendFailed)
		}
		return fmt.Errorf("campaigns: send campaign email: %w", err)
	}
	// The email is out: a failure to record it must not make River send it again.
	s.settle(ctx, a, MessageSent, "")
	return nil
}

// prepareEmail is the first transaction of sendCampaignEmail. ok is false when there is
// nothing to send: the message is gone, not queued, or has just been skipped.
func (s *Service) prepareEmail(ctx context.Context, a SendCampaignEmailArgs) (msg mailer.Message, ok bool, err error) {
	err = s.db.WithTenant(ctx, rls.System(a.TenantID), func(q *sqlc.Queries) error {
		m, err := q.GetCampaignEmail(ctx, a.MessageID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // deleted with its client or campaign
		}
		if err != nil {
			return err
		}
		if m.Status != "queued" {
			return nil
		}
		granted, err := consented(ctx, q, m.ClientID, ChannelEmail)
		if err != nil {
			return err
		}
		if !granted {
			return s.skip(ctx, q, a, reasonConsentWithdrawn)
		}
		if m.Email == nil || *m.Email == "" {
			return s.skip(ctx, q, a, reasonNoEmail)
		}
		st, err := q.GetCampaignStudio(ctx, a.TenantID)
		if err != nil {
			return err
		}
		// Stored before the send, so the link in the email works the moment it arrives.
		raw, hash := tokens.New()
		if err := q.InsertUnsubscribeToken(ctx, sqlc.InsertUnsubscribeTokenParams{
			TokenHash: hash, StudioID: a.TenantID, ClientID: m.ClientID, Channel: string(ChannelEmail),
		}); err != nil {
			return err
		}
		locale := st.DefaultLocale
		if m.Locale != nil && *m.Locale != "" {
			locale = *m.Locale
		}
		var subject string
		if m.Subject != nil {
			subject = *m.Subject
		}
		body := m.Body
		if usesPage(body, subject) {
			// The client's personal link, stored before the send like the unsubscribe token
			// and kept if the send fails: app_runtime cannot delete it. The message keeps
			// {page}; only this email carries the raw token.
			pageRaw, pageHash := tokens.New()
			if err := q.InsertClientLink(ctx, sqlc.InsertClientLinkParams{TokenHash: pageHash, StudioID: a.TenantID, ClientID: m.ClientID}); err != nil {
				return err
			}
			page := s.cfg.PublicBaseURL + "/c/" + pageRaw
			body, subject = renderPage(body, page), renderPage(subject, page)
		}
		text, html, err := i18n.RenderBody(locale, campaignEmailTemplate, i18n.CampaignEmailData{
			Body: body, Paragraphs: paragraphs(body), StudioName: st.Name,
			UnsubscribeURL: s.cfg.PublicBaseURL + "/u/" + raw,
		})
		if err != nil {
			return err
		}
		msg = mailer.Message{
			To: *m.Email, Subject: headerText(subject), Text: text, HTML: html,
			Purpose: campaignEmailTemplate, FromName: senderName(st.Name),
			Headers: map[string]string{
				"List-Unsubscribe":      "<" + s.cfg.PublicBaseURL + "/api/public/unsubscribe/" + raw + ">",
				"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
			},
		}
		ok = true
		return nil
	})
	if err != nil {
		return mailer.Message{}, false, err
	}
	return msg, ok, nil
}

// skip marks a queued message skipped for reason, in the job's first transaction.
func (*Service) skip(ctx context.Context, q *sqlc.Queries, a SendCampaignEmailArgs, reason string) error {
	if _, err := q.FinishCampaignEmail(ctx, sqlc.FinishCampaignEmailParams{
		ID: a.MessageID, Status: MessageSkipped, Reason: &reason,
	}); err != nil {
		return err
	}
	slog.InfoContext(ctx, "campaign email skipped", "tenant_id", a.TenantID, "message_id", a.MessageID, "reason", reason)
	return nil
}

// settle records a send's outcome on a queued message, on a context detached from the
// job's, so a send that used up the job's time still records it. A failure is logged.
func (s *Service) settle(ctx context.Context, a SendCampaignEmailArgs, status, reason string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), settleTimeout)
	defer cancel()
	err := s.db.WithTenant(ctx, rls.System(a.TenantID), func(q *sqlc.Queries) error {
		_, err := q.FinishCampaignEmail(ctx, sqlc.FinishCampaignEmailParams{
			ID: a.MessageID, Status: status, Reason: optional(reason),
		})
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "campaign email outcome not recorded",
			"tenant_id", a.TenantID, "message_id", a.MessageID, "status", status, "err", err)
	}
}

// paragraphs splits a body at blank lines into paragraphs, each the list of its lines, for
// the HTML part. Line breaks may be CRLF, CR or LF; a line of only white space is blank.
func paragraphs(body string) [][]string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	var out [][]string
	var cur []string
	for line := range strings.SplitSeq(body, "\n") {
		if strings.TrimSpace(line) == "" {
			if len(cur) > 0 {
				out = append(out, cur)
				cur = nil
			}
			continue
		}
		cur = append(cur, line)
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// senderName makes a studio name, which is user input, fit for the From header: control
// characters become spaces, and white space is collapsed and trimmed. "" leaves the
// mailer's default sender name (MAIL_FROM_NAME) in place.
func senderName(name string) string {
	return strings.Join(strings.Fields(headerText(name)), " ")
}

// headerText replaces every control character in s, CR and LF among them, with a space,
// so text that came from user input cannot break a mail header.
func headerText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
