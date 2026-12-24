package insights

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

// What became of the studio's tattoo requests: the ones sent with the public form.

// waitingAfter is how long a request may be new before Requests counts it as waiting.
const waitingAfter = 48 * time.Hour

// RequestCounts counts requests where they stand now. Answered includes Booked.
type RequestCounts struct {
	Received, Answered, Booked int
}

func (c *RequestCounts) add(answered, booked bool) {
	c.Received++
	if answered {
		c.Answered++
	}
	if booked {
		c.Booked++
	}
}

// RequestMonth is the requests that arrived in one month of the studio's calendar.
type RequestMonth struct {
	Month string // YYYY-MM
	RequestCounts
}

// RequestGroup is the requests that share a source or a zone. Key is "" for no source.
type RequestGroup struct {
	Key string
	RequestCounts
}

// RequestStyle is the requests for one style. StyleID is nil and Name "" for no style.
type RequestStyle struct {
	StyleID *uuid.UUID
	Name    string
	RequestCounts
}

// Requests is what became of the requests of the last 12 months. MedianReply is over the Replies
// requests whose first answer has a time on record, and means nothing when there are none. Waiting
// counts the ones new for more than waitingAfter, whenever they arrived.
type Requests struct {
	Months         []RequestMonth
	Sources, Zones []RequestGroup
	Styles         []RequestStyle
	MedianReply    time.Duration
	Replies        int
	Waiting        int
}

// Requests counts the studio's requests of the last 12 calendar months, in its time zone, by the
// month they arrived and by source, style and zone. An erased one counts nowhere.
func (s *Service) Requests(ctx context.Context, scope rls.Scope) (Requests, error) {
	loc, err := s.studioZone(ctx, scope.TenantID)
	if err != nil {
		return Requests{}, wrap("requests", err)
	}
	now := s.now()
	year, month, _ := now.In(loc).Date()
	first := func(i int) time.Time {
		return time.Date(year, month-overviewMonths+1+time.Month(i), 1, 0, 0, 0, 0, loc)
	}

	var rows []sqlc.ListRequestOutcomesRow
	var waiting int64
	err = s.db.WithTenant(ctx, scope, func(q *sqlc.Queries) error {
		var err error
		if rows, err = q.ListRequestOutcomes(ctx, first(0)); err != nil {
			return err
		}
		waiting, err = q.CountWaitingRequests(ctx, now.Add(-waitingAfter))
		return err
	})
	if err != nil {
		return Requests{}, wrap("requests", err)
	}

	out := Requests{Months: make([]RequestMonth, overviewMonths), Waiting: int(waiting)}
	byMonth := make(map[string]*RequestMonth, overviewMonths)
	for i := range out.Months {
		out.Months[i].Month = first(i).Format("2006-01")
		byMonth[out.Months[i].Month] = &out.Months[i]
	}
	sources, zones := map[string]*RequestCounts{}, map[string]*RequestCounts{}
	styles := map[uuid.UUID]*RequestStyle{}
	var replies []time.Duration
	for i := range rows {
		r := &rows[i]
		// A reply from before replied_at was kept shows only in the status.
		answered := r.Booked || r.RepliedAt != nil || r.Status == "replied"
		if m := byMonth[r.CreatedAt.In(loc).Format("2006-01")]; m != nil {
			m.add(answered, r.Booked)
		}
		counted(sources, deref(r.Source)).add(answered, r.Booked)
		counted(zones, r.Zone).add(answered, r.Booked)
		var id uuid.UUID
		if r.StyleID != nil {
			id = *r.StyleID
		}
		if styles[id] == nil {
			styles[id] = &RequestStyle{StyleID: r.StyleID, Name: deref(r.StyleName)}
		}
		styles[id].add(answered, r.Booked)
		if r.RepliedAt != nil {
			replies = append(replies, r.RepliedAt.Sub(r.CreatedAt))
		}
	}
	out.Sources, out.Zones = groups(sources), groups(zones)
	for _, st := range styles {
		out.Styles = append(out.Styles, *st)
	}
	slices.SortFunc(out.Styles, func(a, b RequestStyle) int {
		return cmp.Or(cmp.Compare(b.Received, a.Received), cmp.Compare(a.Name, b.Name))
	})
	out.Replies, out.MedianReply = len(replies), median(replies)
	return out, nil
}

// counted is the counts of key in m, made on first use.
func counted(m map[string]*RequestCounts, key string) *RequestCounts {
	if m[key] == nil {
		m[key] = &RequestCounts{}
	}
	return m[key]
}

// groups lists m, most received first.
func groups(m map[string]*RequestCounts) []RequestGroup {
	out := make([]RequestGroup, 0, len(m))
	for key, c := range m {
		out = append(out, RequestGroup{Key: key, RequestCounts: *c})
	}
	slices.SortFunc(out, func(a, b RequestGroup) int {
		return cmp.Or(cmp.Compare(b.Received, a.Received), cmp.Compare(a.Key, b.Key))
	})
	return out
}

// median is the middle of ds, or halfway between the two in the middle; 0 when there are none.
func median(ds []time.Duration) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	slices.Sort(ds)
	mid := len(ds) / 2
	if len(ds)%2 == 1 {
		return ds[mid]
	}
	return ds[mid-1] + (ds[mid]-ds[mid-1])/2
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
