package insights

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

// The read side: what the console shows of the engagement the nightly job derived.

// Orders of ListEngagement.
const (
	OrderMost   = "most"
	OrderLeast  = "least"
	OrderFading = "fading"
)

const (
	// DefaultEngagementLimit and MaxEngagementLimit bound ListEngagement.
	DefaultEngagementLimit = 20
	MaxEngagementLimit     = 100
	overviewMonths         = 12
	topStylesCount         = 10
	topPostsCount          = 10
	recentSignals          = 30
)

// ErrBadOrder and ErrBadLimit are the 422 answers of ListEngagement.
var (
	ErrBadOrder = errors.New("insights: invalid order")
	ErrBadLimit = errors.New("insights: invalid limit")
)

// MonthCounts is how many clients stood in each status at the end of a month.
type MonthCounts struct {
	Month                     string // YYYY-MM
	New, Active, Fading, Lost int
}

// StyleViews is a style's views over the last 90 days.
type StyleViews struct {
	StyleID                                  uuid.UUID
	Name                                     string
	Clients, AttributedViews, AnonymousViews int
}

// Overview is the studio's insights home.
type Overview struct {
	ComputedAt *time.Time
	Months     []MonthCounts
	TopStyles  []StyleViews
	TopPosts   []PostViews
}

// PostViews is one post of Overview.TopPosts: its views over the last 90 days, counted as
// a style's in StyleViews. Title is nil when the post has none.
type PostViews struct {
	PostID          uuid.UUID
	Title           *string
	Clients         int
	AttributedViews int
	AnonymousViews  int
}

// loadSpans is each client's activities as far as StatusesOn can tell them apart: the first and the last of each
// month that begins on starts, and of the time before, up to today. A studio with years of work has hundreds of
// thousands of activities, and a status needs no others. The clients who did nothing are left out.
func (s *Service) loadSpans(ctx context.Context, scope rls.Scope, loc *time.Location, starts []time.Time, today time.Time) (map[uuid.UUID][]Activity, error) {
	midnight := func(day time.Time) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, loc)
	}
	instants := make([]time.Time, len(starts))
	for i, start := range starts {
		instants[i] = midnight(start)
	}
	acts := map[uuid.UUID][]Activity{}
	err := s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		signals, err := q.ListSignalSpans(ctx, sqlc.ListSignalSpansParams{Today: today, Starts: starts})
		if err != nil {
			return err
		}
		for _, r := range signals {
			acts[r.ClientID] = append(acts[r.ClientID], Activity{Day: dateOnly(r.FirstDay)}, Activity{Day: dateOnly(r.LastDay)})
		}
		ledger, err := q.ListLedgerSpans(ctx, sqlc.ListLedgerSpansParams{Before: midnight(today.AddDate(0, 0, 1)), Starts: instants})
		if err != nil {
			return err
		}
		for _, r := range ledger {
			acts[r.ClientID] = append(acts[r.ClientID], Activity{Day: dateIn(loc, r.FirstAt)}, Activity{Day: dateIn(loc, r.LastAt)})
		}
		return nil
	})
	return acts, err
}

func (c *MonthCounts) count(status Status) {
	switch status {
	case StatusNew:
		c.New++
	case StatusActive:
		c.Active++
	case StatusFading:
		c.Fading++
	case StatusLost:
		c.Lost++
	case StatusNever:
	}
}

// Overview counts the studio's clients by status for each of the last 12 months, and lists
// its most viewed styles. A month's statuses are Engagement as of its last day (today for the
// current month) over the activities up to that day, signals and non-voided ledger events
// alike; clients with none by then are never, and are left out.
func (s *Service) Overview(ctx context.Context, scope rls.Scope) (Overview, error) {
	loc, err := s.studioZone(ctx, scope.TenantID)
	if err != nil {
		return Overview{}, wrap("overview", err)
	}
	today := studio{Loc: loc}.today(s.now())
	out := Overview{Months: make([]MonthCounts, overviewMonths)}
	starts := make([]time.Time, overviewMonths) // each month's first day
	days := make([]time.Time, overviewMonths)   // each month's last day, today for the current one
	for i := range days {
		starts[i] = time.Date(today.Year(), today.Month()+time.Month(i+1-overviewMonths), 1, 0, 0, 0, 0, time.UTC)
		out.Months[i].Month = starts[i].Format("2006-01")
		if days[i] = starts[i].AddDate(0, 1, -1); days[i].After(today) {
			days[i] = today
		}
	}
	acts, err := s.loadSpans(ctx, scope, loc, starts, today)
	if err != nil {
		return Overview{}, wrap("overview", err)
	}
	for _, spans := range acts {
		for i, status := range StatusesOn(spans, days) {
			out.Months[i].count(status)
		}
	}
	err = s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		at, err := q.LatestEngagementComputedAt(ctx)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		default:
			out.ComputedAt = &at
		}
		rows, err := q.TopStyles(ctx, today)
		if err != nil {
			return err
		}
		for _, r := range rows[:min(len(rows), topStylesCount)] {
			out.TopStyles = append(out.TopStyles, StyleViews{
				StyleID: r.StyleID, Name: r.Name, Clients: int(r.Clients),
				AttributedViews: int(r.Attributed), AnonymousViews: int(r.Anonymous),
			})
		}
		posts, err := q.TopPosts(ctx, sqlc.TopPostsParams{Today: today, RowLimit: topPostsCount})
		if err != nil {
			return err
		}
		for _, r := range posts {
			out.TopPosts = append(out.TopPosts, PostViews{
				PostID: r.PostID, Title: r.Title, Clients: int(r.Clients),
				AttributedViews: int(r.Attributed), AnonymousViews: int(r.Anonymous),
			})
		}
		return nil
	})
	if err != nil {
		return Overview{}, wrap("overview", err)
	}
	return out, nil
}

// EngagementRow is one client of a ListEngagement answer.
type EngagementRow struct {
	ClientID uuid.UUID
	Name     string
	Score    int
	Status   string
	LastAt   *time.Time
	Tier     *string
}

// ListEngagement lists clients by engagement. order is most (highest score first), least
// (lowest first, clients with no activity left out) or fading (status fading, latest
// activity first). limit is 1 to MaxEngagementLimit; 0 means DefaultEngagementLimit.
func (s *Service) ListEngagement(ctx context.Context, scope rls.Scope, order string, limit int) ([]EngagementRow, error) {
	p := sqlc.ListEngagementParams{}
	switch order {
	case OrderMost:
		p.Sort = "score_desc"
	case OrderLeast:
		p.Sort, p.ExcludeNever = "score_asc", true
	case OrderFading:
		p.Sort, p.Status = "last_desc", string(StatusFading)
	default:
		return nil, ErrBadOrder
	}
	if limit == 0 {
		limit = DefaultEngagementLimit
	}
	if limit < 1 || limit > MaxEngagementLimit {
		return nil, ErrBadLimit
	}
	p.RowLimit = int32(limit)
	var out []EngagementRow
	err := s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		rows, err := q.ListEngagement(ctx, p)
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, EngagementRow{
				ClientID: r.ClientID, Name: r.Name, Score: int(r.Score), Status: r.Status,
				LastAt: r.LastAt, Tier: r.TierName,
			})
		}
		return nil
	})
	if err != nil {
		return nil, wrap("list engagement", err)
	}
	return out, nil
}

// StyleCount is a style a client viewed, and on how many days.
type StyleCount struct {
	StyleID uuid.UUID
	Name    string
	Views   int
}

// RecentSignal is one thing a client did. Day is the studio's calendar date.
type RecentSignal struct {
	Kind      string
	StyleName *string
	Day       time.Time
}

// ClientInsights is what one client has done.
type ClientInsights struct {
	Score   int
	Status  string
	LastAt  *time.Time
	Consent string
	Styles  []StyleCount
	Recent  []RecentSignal
}

// ClientInsights reads one client's engagement, insights consent, viewed styles and latest
// signals. A client with no engagement row yet reads as score 0, never. ErrClientNotFound
// when scope sees no such client.
func (s *Service) ClientInsights(ctx context.Context, scope rls.Scope, clientID uuid.UUID) (ClientInsights, error) {
	out := ClientInsights{Status: string(StatusNever), Consent: consentUnasked}
	err := s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		visible, err := q.ClientVisible(ctx, clientID)
		if err != nil {
			return err
		}
		if !visible {
			return ErrClientNotFound
		}
		switch e, err := q.GetEngagement(ctx, clientID); {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		default:
			out.Score, out.Status, out.LastAt = int(e.Score), e.Status, e.LastAt
		}
		if out.Consent, err = consentOf(ctx, q, clientID); err != nil {
			return err
		}
		views, err := q.ListClientStyleViews(ctx, clientID)
		if err != nil {
			return err
		}
		for _, v := range views {
			out.Styles = append(out.Styles, StyleCount{StyleID: v.StyleID, Name: v.Name, Views: int(v.Views)})
		}
		styles, err := q.ListStyles(ctx)
		if err != nil {
			return err
		}
		names := make(map[uuid.UUID]string, len(styles))
		for i := range styles {
			names[styles[i].ID] = styles[i].Name
		}
		recent, err := q.ListRecentSignals(ctx, sqlc.ListRecentSignalsParams{ClientID: clientID, RowLimit: recentSignals})
		if err != nil {
			return err
		}
		for i := range recent {
			r := &recent[i]
			rs := RecentSignal{Kind: r.Kind, Day: dateOnly(r.Day)}
			if r.StyleID != nil {
				if n, ok := names[*r.StyleID]; ok {
					rs.StyleName = &n
				}
			}
			out.Recent = append(out.Recent, rs)
		}
		return nil
	})
	if errors.Is(err, ErrClientNotFound) {
		return ClientInsights{}, err
	}
	if err != nil {
		return ClientInsights{}, wrap("client insights", err)
	}
	return out, nil
}
