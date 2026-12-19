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
	clientIDs, acts, err := s.loadActivities(ctx, scope, loc)
	if err != nil {
		return Overview{}, wrap("overview", err)
	}
	out := Overview{Months: make([]MonthCounts, 0, overviewMonths)}
	firstOfMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	for i := overviewMonths - 1; i >= 0; i-- {
		start := firstOfMonth.AddDate(0, -i, 0)
		asOf := start.AddDate(0, 1, -1)
		if asOf.After(today) {
			asOf = today
		}
		mc := MonthCounts{Month: start.Format("2006-01")}
		for _, id := range clientIDs {
			var upTo []Activity
			for _, a := range acts[id] {
				if !a.Day.After(asOf) {
					upTo = append(upTo, a)
				}
			}
			_, status, _, _ := Engagement(upTo, asOf)
			switch status {
			case StatusNew:
				mc.New++
			case StatusActive:
				mc.Active++
			case StatusFading:
				mc.Fading++
			case StatusLost:
				mc.Lost++
			case StatusNever:
			}
		}
		out.Months = append(out.Months, mc)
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
