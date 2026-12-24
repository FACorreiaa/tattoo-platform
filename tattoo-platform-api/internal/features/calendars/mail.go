package calendars

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
)

// reconnectTemplate names the i18n template of the mail about a connection that broke.
const reconnectTemplate = "calendar_reconnect"

// sendReconnect mails the artist whose connection broke, at the address they sign in with. By
// the time it runs they may have connected again, or disconnected, and then there is no mail.
func (s *Service) sendReconnect(ctx context.Context, a ReconnectMailArgs) error {
	var (
		user   sqlc.GetUserByIDRow
		studio sqlc.GetTenantGuestSettingsRow
		needed bool
	)
	err := s.db.WithTenant(ctx, rls.System(a.TenantID), func(q *sqlc.Queries) error {
		cal, err := s.calendarOf(ctx, q, a.TenantID)
		if err != nil || cal == nil {
			return err
		}
		c, err := q.GetCalendarConnection(ctx, a.ConnectionID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil || c.Status != statusNeedsReauth {
			return err
		}
		needed = true
		if user, err = q.GetUserByID(ctx, c.UserID); err != nil {
			return err
		}
		studio, err = q.GetTenantGuestSettings(ctx, a.TenantID)
		return err
	})
	if err != nil || !needed {
		return wrap("prepare reconnect mail", err)
	}
	var locale string
	if user.Locale != nil {
		locale = *user.Locale
	}
	m := mailer.Message{To: user.Email, Purpose: reconnectTemplate}
	m.Subject, m.Text, m.HTML, err = i18n.Render(i18n.Negotiate("", locale, "", studio.DefaultLocale), reconnectTemplate,
		i18n.CalendarReconnectData{StudioName: studio.Name, URL: s.cfg.PublicBaseURL + "/app/agenda/settings#agenda-calendar"})
	if err != nil {
		return wrap("write reconnect mail", err)
	}
	log := slog.With("tenant_id", a.TenantID, "connection_id", a.ConnectionID)
	if err := s.mail.Send(ctx, m); err != nil {
		if wait, limited := mailer.RetryAfter(err); limited {
			log.WarnContext(ctx, "calendar reconnect email rate limited", "retry_after", wait)
			return river.JobSnooze(wait)
		}
		log.ErrorContext(ctx, "calendar reconnect email send failed", "err", err)
		return wrap("send reconnect mail", err)
	}
	return nil
}
