package insights

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
)

// NoticeVersion is the version of the insights notice the visitor saw when they chose.
const NoticeVersion = "insights-v1"

const channelInsights = "insights"

// Consent states of a visitor, as the API names them.
const (
	consentUnasked   = "unasked"
	consentGranted   = "granted"
	consentWithdrawn = "withdrawn"
)

var (
	// ErrStudioNotFound means no studio has the slug.
	ErrStudioNotFound = errors.New("insights: studio not found")
	// ErrVisitorUnknown means the cookie names no live link of this studio.
	ErrVisitorUnknown = errors.New("insights: visitor unknown")
)

// studio is what the public routes need of a studio: its id and its calendar.
type studio struct {
	ID  uuid.UUID
	Loc *time.Location
}

// today is the studio's calendar day at t, as a date at midnight UTC (a Postgres date).
func (s studio) today(t time.Time) time.Time {
	y, m, d := t.In(s.Loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func loadZone(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		// time_zone has no CHECK (guests.Service.UpdateSettings validates it); a bad value
		// must not stop a beacon, and Lisbon is the column's default.
		loc, err = time.LoadLocation("Europe/Lisbon")
		if err != nil {
			return time.UTC
		}
	}
	return loc
}

// publicStudio resolves a slug on the server, case-insensitively.
func (s *Service) publicStudio(ctx context.Context, slug string) (studio, error) {
	var row sqlc.GetTenantPublicBySlugRow
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		row, err = q.GetTenantPublicBySlug(ctx, strings.TrimSpace(slug))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return studio{}, ErrStudioNotFound
	}
	if err != nil {
		return studio{}, wrap("studio by slug", err)
	}
	return studio{ID: row.ID, Loc: loadZone(row.TimeZone)}, nil
}

// signedIn says whether the caller has a console session, at any studio and in any role. Only
// people who run a studio, or test one, have an account.
func signedIn(ctx context.Context) bool {
	_, ok := tenancy.PrincipalFrom(ctx)
	return ok
}

// visitor resolves the cookie, and answers true only when its link belongs to st. Whoever is
// signed in to the console stands for no client, whatever link their browser holds: staff who
// try a client's link must not consent, vote or ask for a tattoo in that client's name.
func (s *Service) visitor(ctx context.Context, st studio, cookie string) (Visitor, bool, error) {
	if cookie == "" || signedIn(ctx) {
		return Visitor{}, false, nil
	}
	v, ok, err := s.Resolve(ctx, cookie)
	if err != nil || !ok || v.StudioID != st.ID {
		return Visitor{}, false, err
	}
	return v, true, nil
}

// State is what the public page knows about a visitor.
type State struct {
	Known     bool
	FirstName string
	Consent   string
}

// consentOf is the client's current insights consent: its latest row.
func consentOf(ctx context.Context, q *sqlc.Queries, clientID uuid.UUID) (string, error) {
	c, err := q.LatestInsightsConsent(ctx, clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return consentUnasked, nil
	}
	if err != nil {
		return "", err
	}
	if c.Status == consentGranted {
		return consentGranted, nil
	}
	return consentWithdrawn, nil
}

// firstName is the first word of a client's name, for greeting a visitor.
func firstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return ""
}

// stateOf reads the first name and the insights consent of a visitor of st.
func (s *Service) stateOf(ctx context.Context, st studio, v Visitor) (State, error) {
	out := State{Known: true}
	err := s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		name, err := q.GetClientName(ctx, v.ClientID)
		if err != nil {
			return err
		}
		out.FirstName = firstName(name)
		out.Consent, err = consentOf(ctx, q, v.ClientID)
		return err
	})
	return out, wrap("visitor state", err)
}

// StateFor says whom the cookie stands for at the studio named by slug.
func (s *Service) StateFor(ctx context.Context, slug, cookie string) (State, error) {
	st, err := s.publicStudio(ctx, slug)
	if err != nil {
		return State{}, err
	}
	v, ok, err := s.visitor(ctx, st, cookie)
	if err != nil || !ok {
		return State{Consent: consentUnasked}, err
	}
	return s.stateOf(ctx, st, v)
}

// Known says whom the cookie stands for at the studio with this id, for a caller that has
// already resolved the studio (the polls feature). It is StateFor with the same studio
// match and the same revoked-link rule: known is true only when the cookie resolves to a
// live personal link of this studio, and the other results are zero otherwise. consented is
// true when the client's latest insights consent is granted.
func (s *Service) Known(ctx context.Context, studioID uuid.UUID, cookie string) (clientID uuid.UUID, firstName string, known, consented bool, err error) {
	st := studio{ID: studioID}
	v, ok, err := s.visitor(ctx, st, cookie)
	if err != nil || !ok {
		return uuid.Nil, "", false, false, err
	}
	state, err := s.stateOf(ctx, st, v)
	if err != nil {
		return uuid.Nil, "", false, false, err
	}
	return v.ClientID, state.FirstName, true, state.Consent == consentGranted, nil
}

// ConsentIn is the client's current insights consent: granted, withdrawn or unasked. It is
// the same rule as the visitor state, for a caller that has matched a client some other way
// (the polls feature, by Instagram handle). It runs on the caller's transaction and never
// opens one, so a caller holding a pooled connection never waits for a second.
func (s *Service) ConsentIn(ctx context.Context, q *sqlc.Queries, clientID uuid.UUID) (string, error) {
	return consentOf(ctx, q, clientID)
}

// proof is the consent proof: the link's creation date in the studio's calendar, the
// notice and the time. No IP is stored.
func (s *Service) proof(st studio, v Visitor) string {
	return fmt.Sprintf("personal link of %s, notice %s, %s",
		v.LinkCreated.In(st.Loc).Format(time.DateOnly), NoticeVersion, s.now().UTC().Format(time.RFC3339))
}

// SetConsent records the visitor's choice. A grant writes a granted row every time and
// today's link_open in the same transaction; a withdrawal writes a withdrawn row, whatever
// came before. Signals already stored stay; new ones stop (RecordStyleView reads the
// latest row).
func (s *Service) SetConsent(ctx context.Context, slug, cookie string, granted bool) error {
	st, err := s.publicStudio(ctx, slug)
	if err != nil {
		return err
	}
	v, ok, err := s.visitor(ctx, st, cookie)
	if err != nil {
		return err
	}
	if !ok {
		return ErrVisitorUnknown
	}
	status := consentWithdrawn
	if granted {
		status = consentGranted
	}
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		if _, err := q.InsertConsent(ctx, sqlc.InsertConsentParams{
			TenantID: st.ID, ClientID: v.ClientID, Channel: channelInsights, Status: status,
			Proof: s.proof(st, v), WordingVersion: NoticeVersion,
		}); err != nil {
			return err
		}
		if granted {
			return recordLinkOpen(ctx, q, st, v.ClientID, s.now())
		}
		return nil
	})
	return wrap("set consent", err)
}
