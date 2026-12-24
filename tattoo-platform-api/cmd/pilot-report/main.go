// Command pilot-report says how much each studio uses the platform: counts per week of posts,
// requests and sessions, and when its people were last seen signed in. An operator runs it; no
// screen shows it. It connects as app_runtime (DATABASE_URL), so it runs wherever the server does.
//
//	pilot-report -weeks 8 -except-studio my-test-studio -except-user me@example.com
//
// It only reads, and prints counts, dates and roles: never a client's or a colleague's name,
// address or phone.
//
// How to read it: a request counts in the week it arrived, once, where it stands today: booked when
// it has a session, even if archived since. The rest of received is still waiting. A session counts
// as booked in the week it was confirmed, and as done, missed, cancelled or not closed in the
// week it was for. Asked online are the sessions visitors asked for on the booking page, which are
// not among the requests; old ones that came to nothing are deleted. A request sent as a test counts
// too, until somebody erases it.
//
// Visits and forms opened count a browser session once, whoever it is but people signed in to the
// console: they are not people. Days used are the days somebody of the studio used the console; days
// older than 180 are gone. Both start with migration 00024, and weeks before it show 0. Last seen says
// that somebody signed in opened a page, any page: it does not prove they used the console.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"
	_ "time/tzdata" // time zones in any image, as in cmd/server

	"github.com/caarlos0/env/v11"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/db"
	"tt-platform-api/internal/platform/rls"
)

const maxWeeks = 104

var (
	errBadWeeks      = fmt.Errorf("weeks must be 1 to %d", maxWeeks)
	errUnknownStudio = errors.New("no studio has this slug")
	errUnknownUser   = errors.New("an address in -except-user has no account")
)

type config struct {
	DatabaseURL string `env:"DATABASE_URL,required"`
}

// options are what the operator asks for. The exceptions are the platform team's own studio and
// accounts, whose use says nothing about the pilot.
type options struct {
	Weeks         int
	ExceptStudios []string
	ExceptUsers   []string
}

// studioReport is one studio's part of the report.
type studioReport struct {
	Slug, Name string
	Loc        *time.Location
	Totals     sqlc.PilotTotalsRow
	WithLink   int64
	Staff      []sqlc.StaffLastSeenRow
	Weeks      []sqlc.PilotWeeksRow
}

func main() {
	var studios, users string
	var opt options
	flag.IntVar(&opt.Weeks, "weeks", 8, "how many weeks to show, this one included")
	flag.StringVar(&studios, "except-studio", "", "slugs to leave out, separated by commas")
	flag.StringVar(&users, "except-user", "", "email addresses to leave out of who was last seen, separated by commas")
	flag.Parse()
	if flag.NArg() > 0 {
		slog.Error("pilot report", "err", "unexpected arguments; separate values with commas and no spaces", "arguments", flag.NArg())
		os.Exit(2)
	}
	opt.ExceptStudios, opt.ExceptUsers = list(studios), list(users)
	if err := run(context.Background(), opt); err != nil {
		slog.Error("pilot report", "err", err)
		os.Exit(1)
	}
}

// list splits a flag at its commas, in lower case, without the empty parts.
func list(s string) []string {
	out := []string{}
	for part := range strings.SplitSeq(s, ",") {
		if part = strings.ToLower(strings.TrimSpace(part)); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// run is main without the exit, so the pool is closed on every path.
func run(ctx context.Context, opt options) error {
	cfg, err := env.ParseAs[config]()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL, 0)
	if err != nil {
		return err
	}
	defer pool.Close()
	reports, err := collect(ctx, rls.New(pool), opt, time.Now())
	if err != nil {
		return err
	}
	return write(os.Stdout, reports)
}

// collect reads every studio but the excepted ones, each in its own tenant scope. A slug or an
// address that does not exist is an error: a typing mistake would count the team's own use.
func collect(ctx context.Context, r *rls.Runner, opt options, now time.Time) ([]studioReport, error) {
	if opt.Weeks < 1 || opt.Weeks > maxWeeks {
		return nil, errBadWeeks
	}
	users, err := knownUsers(ctx, r, opt.ExceptUsers)
	if err != nil {
		return nil, err
	}
	var studios []sqlc.ListStudiosRow
	if err := r.Global(ctx, func(q *sqlc.Queries) error {
		studios, err = q.ListStudios(ctx)
		return err
	}); err != nil {
		return nil, fmt.Errorf("list studios: %w", err)
	}
	for _, slug := range opt.ExceptStudios {
		if !slices.ContainsFunc(studios, func(s sqlc.ListStudiosRow) bool { return s.Slug == slug }) {
			return nil, fmt.Errorf("%w: %s", errUnknownStudio, slug)
		}
	}
	out := make([]studioReport, 0, len(studios))
	for _, s := range studios {
		if slices.Contains(opt.ExceptStudios, s.Slug) {
			continue
		}
		rep, err := read(ctx, r, s, users, opt.Weeks, now)
		if err != nil {
			return nil, fmt.Errorf("studio %s: %w", s.Slug, err)
		}
		out = append(out, rep)
	}
	return out, nil
}

// knownUsers normalises the addresses and fails unless each has an account.
func knownUsers(ctx context.Context, r *rls.Runner, raw []string) ([]string, error) {
	emails := make([]string, 0, len(raw))
	for _, e := range raw {
		email, ok := contact.NormalizeEmail(e)
		if !ok {
			return nil, errUnknownUser
		}
		if !slices.Contains(emails, email) {
			emails = append(emails, email)
		}
	}
	var n int64
	if err := r.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		n, err = q.CountUsersByEmail(ctx, emails)
		return err
	}); err != nil {
		return nil, fmt.Errorf("find users: %w", err)
	}
	if n != int64(len(emails)) {
		return nil, errUnknownUser
	}
	return emails, nil
}

func read(ctx context.Context, r *rls.Runner, s sqlc.ListStudiosRow, exceptUsers []string, weeks int, now time.Time) (studioReport, error) {
	loc, err := time.LoadLocation(s.TimeZone)
	if err != nil {
		return studioReport{}, err
	}
	rep := studioReport{Slug: s.Slug, Name: s.Name, Loc: loc}
	local := now.In(loc)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	if err := r.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		if rep.WithLink, err = q.CountClientsWithLink(ctx, s.ID); err != nil {
			return err
		}
		rep.Staff, err = q.StaffLastSeen(ctx, sqlc.StaffLastSeenParams{TenantID: s.ID, ExceptEmails: exceptUsers})
		return err
	}); err != nil {
		return studioReport{}, err
	}
	err = r.WithTenant(ctx, rls.System(s.ID), func(q *sqlc.Queries) error {
		var err error
		if rep.Totals, err = q.PilotTotals(ctx); err != nil {
			return err
		}
		rep.Weeks, err = q.PilotWeeks(ctx, sqlc.PilotWeeksParams{Zone: s.TimeZone, Today: today, Now: now, ExceptEmails: exceptUsers, Weeks: int32(weeks)}) //nolint:gosec // at most maxWeeks
		return err
	})
	return rep, err
}

// write prints the reports, one table per studio.
func write(w io.Writer, reports []studioReport) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	for _, r := range reports {
		fmt.Fprintf(w, "%s (%s)\n", r.Slug, r.Name)
		fmt.Fprintf(w, "  Today: %d posts published, %d clients, %d with a personal link, %d who share what they see.\n",
			r.Totals.Posts, r.Totals.Clients, r.WithLink, r.Totals.InsightsGranted)
		fmt.Fprintf(w, "  Last seen signed in: %s.\n", staff(r))
		fmt.Fprintf(w, "  Pilot goal: %s.\n", goal(r.Weeks))
		fmt.Fprintln(tw, "week of\tdays used\tposts\tpage visits\tforms opened\trequests\t(now) replied\tbooked\tarchived\tbooking opened\tasked online\tsessions made\tdone\tmissed\tcancelled\tnot closed\t")
		for i := range r.Weeks {
			k := &r.Weeks[i]
			fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t\n", k.Monday.Format(time.DateOnly),
				k.DaysUsed, k.PostsPublished, k.PageVisits, k.FormsOpened, k.Received, k.Replied, k.Booked, k.Archived,
				k.BookingOpened, k.AskedOnline, k.SessionsBooked, k.Done, k.Missed, k.Cancelled, k.NotClosed)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(w); err != nil {
			return err
		}
	}
	return nil
}

// The pilot goal (MVP.md, Pilot numbers): for goalWeeks weeks, a studio gets goalRequests requests a
// week and uses the console every week. That the link is in their bio is checked by eye.
const (
	goalWeeks    = 4
	goalRequests = 2
)

// goal says how the studio stands against the pilot goal. weeks are oldest first, and the last one
// is still running.
func goal(weeks []sqlc.PilotWeeksRow) string {
	met := func(k *sqlc.PilotWeeksRow) bool { return k.Received+k.AskedOnline >= goalRequests && k.DaysUsed > 0 }
	whole, current := weeks[:len(weeks)-1], &weeks[len(weeks)-1]
	now := "not yet this week"
	if met(current) {
		now = "already this week"
	}
	if len(whole) == 0 {
		return now
	}
	whole = whole[max(0, len(whole)-goalWeeks):]
	n := 0
	for i := range whole {
		if met(&whole[i]) {
			n++
		}
	}
	if met(current) {
		now = "and " + now
	}
	return fmt.Sprintf("met in %d of the last %d whole weeks, %s", n, len(whole), now)
}

// staff is when each person was last seen signed in, by role.
func staff(r studioReport) string {
	if len(r.Staff) == 0 {
		return "nobody has an account but the ones left out"
	}
	parts := make([]string, len(r.Staff))
	for i, s := range r.Staff {
		seen := "no live sign-in"
		if s.Seen {
			seen = s.LastSeenAt.In(r.Loc).Format(time.DateOnly)
		}
		parts[i] = s.Role + " " + seen
	}
	return strings.Join(parts, ", ")
}
