// Package intake is the public form a visitor with no account asks for a tattoo with, and
// what the studio will not take.
package intake

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/ratelimit"
	"tt-platform-api/internal/platform/rls"
)

var (
	// ErrOwnerOnly means a change of the rules by someone who is not the owner.
	ErrOwnerOnly = errors.New("intake: owner only")
	// ErrInvalidStyle means an excluded style that is not an active style of the studio.
	ErrInvalidStyle = errors.New("intake: invalid style")
	// ErrInvalidZone means an excluded zone that is not one of the body zones.
	ErrInvalidZone = errors.New("intake: invalid zone")
	// ErrInvalidMinimum means a minimum outside 0 to 1 000 000 cents.
	ErrInvalidMinimum = errors.New("intake: invalid minimum")
	// ErrInvalidReplyDays means a reply time outside 1 to 30 days.
	ErrInvalidReplyDays = errors.New("intake: invalid reply days")
	// ErrInvalidBudgetOptions means amounts that are not 2 to 4, not ascending, out of
	// range or under the minimum.
	ErrInvalidBudgetOptions = errors.New("intake: invalid budget options")
	// ErrInvalidPrivacyText means a text over 5000 characters or with a control character.
	ErrInvalidPrivacyText = errors.New("intake: invalid privacy text")
)

// Rules is what a studio will not take, and what its form says in its own way: the budgets
// to choose from, none for the form's own, and its privacy text, nil for none.
type Rules struct {
	ExcludedStyleIDs   []uuid.UUID
	ExcludedZones      []string
	AcceptsCoverUps    bool
	MinSessionCents    int32
	ReplyDays          *int16
	BudgetOptionsCents []int32
	PrivacyText        *string
}

// Style is a style the intake offers, with the name of its group, nil when it has none.
type Style struct {
	ID        uuid.UUID
	Name      string
	GroupName *string
}

// Config is the intake's settings.
type Config struct {
	PublicBaseURL string // origin of the web app; the new-lead mail links under it
}

// Service holds the intake.
type Service struct {
	db       *rls.Runner
	uploads  Uploads
	visitors Visitors
	mail     mailer.Mailer
	cfg      Config
	now      func() time.Time
	// starts counts the sessions an address starts, attempts its submits and submits the
	// leads stored of them.
	starts, attempts, submits *ratelimit.Limiter
}

// NewService returns the intake over r, with uploads for a visitor's files, visitors for
// personal links, m for the new-lead mail and the clock now. Its rate limits are in memory,
// for the one API pod.
func NewService(r *rls.Runner, uploads Uploads, visitors Visitors, m mailer.Mailer, cfg Config, now func() time.Time) *Service {
	return &Service{
		db: r, uploads: uploads, visitors: visitors, mail: m, cfg: cfg, now: now,
		starts:   ratelimit.New(sessionsPerHour, time.Hour, now),
		attempts: ratelimit.New(attemptsPerHour, time.Hour, now),
		submits:  ratelimit.New(submitsPerHour, time.Hour, now),
	}
}

// The limits of the rules, as the CHECKs of intake_rules.
const (
	maxMinSessionCents = 1_000_000
	maxReplyDays       = 30
	minBudgetOptions   = 2
	maxBudgetOptions   = 4
	maxBudgetCents     = 10_000_000
	maxPrivacyText     = 5000 // runes
)

// Rules is the studio's rules. Excluded styles that are no longer active are left out, so
// that what is read can always be saved again.
func (s *Service) Rules(ctx context.Context, p tenancy.Principal) (Rules, error) {
	var out Rules
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		out, _, err = read(ctx, q, p.TenantID)
		return err
	})
	return out, wrap("rules", err)
}

// UpdateRules replaces the studio's rules, as the owner. Repeated entries are saved once.
func (s *Service) UpdateRules(ctx context.Context, p tenancy.Principal, in Rules) (Rules, error) {
	if p.Role != "owner" {
		return Rules{}, ErrOwnerOnly
	}
	zones := unique(in.ExcludedZones)
	if slices.ContainsFunc(zones, func(z string) bool { return !api.Zone(z).Valid() }) {
		return Rules{}, ErrInvalidZone
	}
	if in.MinSessionCents < 0 || in.MinSessionCents > maxMinSessionCents {
		return Rules{}, ErrInvalidMinimum
	}
	if in.ReplyDays != nil && (*in.ReplyDays < 1 || *in.ReplyDays > maxReplyDays) {
		return Rules{}, ErrInvalidReplyDays
	}
	if !validBudgetOptions(in.BudgetOptionsCents, in.MinSessionCents) {
		return Rules{}, ErrInvalidBudgetOptions
	}
	privacy := privacyText(in.PrivacyText)
	if privacy != "" && !fitsLines(privacy, maxPrivacyText) {
		return Rules{}, ErrInvalidPrivacyText
	}
	excluded := unique(in.ExcludedStyleIDs)
	var out Rules
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		active, err := q.ListActivePostStyles(ctx)
		if err != nil {
			return err
		}
		for _, id := range excluded {
			if !isActive(active, id) {
				return ErrInvalidStyle
			}
		}
		row, err := q.UpsertIntakeRules(ctx, sqlc.UpsertIntakeRulesParams{
			TenantID: p.TenantID, ExcludedStyleIds: excluded, ExcludedZones: zones,
			AcceptsCoverUps: in.AcceptsCoverUps, MinSessionCents: in.MinSessionCents, ReplyDays: in.ReplyDays,
			BudgetOptionsCents: in.BudgetOptionsCents, PrivacyText: optional(privacy),
		})
		out = toRules(row)
		return err
	})
	if err != nil {
		return Rules{}, wrap("update rules", err)
	}
	return out, nil
}

// Guest is a guest artist whose visit the studio announces: a request can be for them.
type Guest struct {
	ID   uuid.UUID
	Name string
}

// Public is what the public form of a studio needs: its rules, the styles it offers, in
// catalogue order, and the guests it announces. The studio is known from its slug, so it runs as the system scope.
func (s *Service) Public(ctx context.Context, tenantID uuid.UUID) (Rules, []Style, []Guest, error) {
	var rules Rules
	var offered []Style
	var guests []Guest
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		r, active, err := read(ctx, q, tenantID)
		if err != nil {
			return err
		}
		rules = r
		groups, err := groupNames(ctx, q)
		if err != nil {
			return err
		}
		for _, st := range active {
			if !slices.Contains(r.ExcludedStyleIDs, st.ID) {
				offered = append(offered, Style{ID: st.ID, Name: st.Name, GroupName: groups.of(st)})
			}
		}
		days, err := q.ListPublicGuestDays(ctx, s.now())
		for i, d := range days {
			if i == 0 || d.UserID != days[i-1].UserID { // sorted by guest: one for all their visits
				guests = append(guests, Guest{ID: d.UserID, Name: d.GuestName})
			}
		}
		return err
	})
	return rules, offered, guests, wrap("public", err)
}

// names is what the studio calls its groups of styles.
type names map[uuid.UUID]string

func groupNames(ctx context.Context, q *sqlc.Queries) (names, error) {
	groups, err := q.ListStyleGroups(ctx)
	if err != nil {
		return nil, err
	}
	out := make(names, len(groups))
	for i := range groups {
		out[groups[i].ID] = groups[i].Name
	}
	return out, nil
}

// of is the name of st's group, nil for an ungrouped style.
func (n names) of(st sqlc.Style) *string {
	if st.GroupID == nil {
		return nil
	}
	name := n[*st.GroupID] // always there: a foreign key holds it
	return &name
}

// country is the studio's, by its time zone; the zero Country when that names none we know.
func (s *Service) country(ctx context.Context, studioID uuid.UUID) (contact.Country, error) {
	var zone string
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		zone, err = q.GetTenantTimeZone(ctx, studioID)
		return err
	})
	return contact.CountryIn(zone), wrap("country", err)
}

// read returns a studio's rules, the defaults when it never saved any, and its active
// styles. The rules name only excluded styles that are among them.
func read(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) (Rules, []sqlc.Style, error) {
	active, err := q.ListActivePostStyles(ctx)
	if err != nil {
		return Rules{}, nil, err
	}
	row, err := q.GetIntakeRules(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Rules{AcceptsCoverUps: true}, active, nil // the column defaults
	}
	if err != nil {
		return Rules{}, nil, err
	}
	r := toRules(row)
	r.ExcludedStyleIDs = slices.DeleteFunc(r.ExcludedStyleIDs, func(id uuid.UUID) bool { return !isActive(active, id) })
	return r, active, nil
}

func toRules(row sqlc.IntakeRule) Rules {
	return Rules{
		ExcludedStyleIDs: row.ExcludedStyleIds, ExcludedZones: row.ExcludedZones,
		AcceptsCoverUps: row.AcceptsCoverUps, MinSessionCents: row.MinSessionCents, ReplyDays: row.ReplyDays,
		BudgetOptionsCents: row.BudgetOptionsCents, PrivacyText: row.PrivacyText,
	}
}

// pasted turns what a word processor puts in a text into what is stored: a tab is a space,
// and every line break "\n".
var pasted = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", " ")

// privacyText is the studio's text as it is stored, "" for none: a text in which nothing
// shows, only space and zero-width characters, is none.
func privacyText(p *string) string {
	text := pasted.Replace(trimmed(p))
	shows := func(r rune) bool { return !unicode.IsSpace(r) && !unicode.In(r, unicode.Cf, unicode.M) }
	if !strings.ContainsFunc(text, shows) {
		return ""
	}
	return text
}

// validBudgetOptions says options are none, or 2 to 4 amounts, each larger than the one
// before and none under the studio's minimum.
func validBudgetOptions(options []int32, minimum int32) bool {
	if len(options) == 0 {
		return true
	}
	if len(options) < minBudgetOptions || len(options) > maxBudgetOptions {
		return false
	}
	least := max(minimum, 1)
	for _, cents := range options {
		if cents < least || cents > maxBudgetCents {
			return false
		}
		least = cents + 1
	}
	return true
}

func isActive(active []sqlc.Style, id uuid.UUID) bool {
	return slices.ContainsFunc(active, func(s sqlc.Style) bool { return s.ID == id })
}

// unique is in without its repeats, in the order given.
func unique[T comparable](in []T) []T {
	out := make([]T, 0, len(in))
	for _, v := range in {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// wrap adds the operation to an unexpected error; the sentinel errors stay as they are.
func wrap(op string, err error) error {
	if err == nil || errors.Is(err, ErrInvalidStyle) {
		return err
	}
	return fmt.Errorf("intake: %s: %w", op, err)
}
