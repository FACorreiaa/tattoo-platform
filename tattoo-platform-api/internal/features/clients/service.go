// Package clients is the studio's client CRM: create, edit, search, and assign clients
// to the studio's members.
//
// clients and client_artists are tenant tables, so every read and write goes through
// rls.WithTenant in the caller's scope, and Postgres decides what exists: staff see every
// client of the studio, a guest only those assigned to them. "Not found" therefore also
// means "not yours", and the service never tells the two apart. users and memberships
// are global, so every query on them alone names the principal's tenant.
package clients

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/guestwindow"
	"tt-platform-api/internal/platform/rls"
)

// emailConstraint is the (tenant_id, email) unique constraint of 00002_clients.sql.
const emailConstraint = "clients_tenant_id_email_key"

var (
	// ErrNotFound means the caller's scope sees no client with that id: it does not
	// exist, belongs to another studio, or is not assigned to the guest asking.
	ErrNotFound = errors.New("clients: client not found")
	// ErrEmailTaken means another client of the studio has the email.
	ErrEmailTaken = errors.New("clients: email taken")
	// ErrUnknownReferrer means referredBy is not a client the caller can see.
	ErrUnknownReferrer = errors.New("clients: unknown referrer")
	// ErrNotAMember means the user to assign is not a member of the studio.
	ErrNotAMember = errors.New("clients: not a member of the studio")
	// ErrStaffOnly means a guest called an operation for staff. The HTTP access guard
	// refuses these first; this is the same rule for any other caller, because the
	// member list reads global tables that no policy guards.
	ErrStaffOnly = errors.New("clients: staff only")
)

// ErrInvalid means a field of ClientInput is not valid. Field is its API name: name,
// email, phone, instagramHandle, locale, source or referredBy (a client named as its own
// referrer). The handler gives each field its own code.
type ErrInvalid struct {
	Field string
}

func (e ErrInvalid) Error() string { return "clients: invalid " + e.Field }

var (
	locales = map[string]bool{"pt-PT": true, "en": true, "es": true}
	sources = map[string]bool{"instagram": true, "referral": true, "walk_in": true, "website": true, "event": true, "other": true}
)

// Client is a client as the API shows it.
type Client struct {
	ID           uuid.UUID
	Name         string
	Email        *string // lowercase
	Phone        *string // E.164
	Instagram    *string // lowercase, no @
	Locale       *string
	Source       *string
	ReferredByID *uuid.UUID
	CreatedAt    time.Time
	// Tier is the client's VIP tier, nil with none. It is read under the caller's
	// policies, which show a guest no scores, so it is always nil for a guest.
	Tier *TierRef
}

// TierRef names a VIP tier by rank and name.
type TierRef struct {
	Rank int
	Name string
}

// ClientRef names another client.
type ClientRef struct {
	ID   uuid.UUID
	Name string
}

// ClientDetail is one client with its referrer and assigned artists.
type ClientDetail struct {
	Client
	// ReferredBy is nil when there is no referrer, and when the caller cannot see it.
	ReferredBy *ClientRef
	Artists    []Member // ordered by email
}

// Member is a member of the studio.
type Member struct {
	UserID uuid.UUID
	Email  string
	Role   string // owner, artist, assistant or guest
	// Spot is a guest's spot that grants access now, else their next one. Nil for staff
	// and for a guest with neither.
	Spot *SpotDates
}

// SpotDates are a spot's first and last day, inclusive, at 00:00 UTC.
type SpotDates struct {
	StartsOn time.Time
	EndsOn   time.Time
}

// ClientInput is a client as a member enters it. Every optional field that is nil or
// blank is stored as none.
type ClientInput struct {
	Name                                    string
	Email, Phone, Instagram, Locale, Source *string
	ReferredBy                              *uuid.UUID
}

// fields is a ClientInput after validation, in the form the database stores.
type fields struct {
	name                                    string
	email, phone, instagram, locale, source *string
}

// Service manages clients through an rls.Runner, never a pool.
type Service struct {
	db  *rls.Runner
	now func() time.Time
}

// NewService returns a Service on db. now is the clock for guests' spot dates;
// production passes time.Now.
func NewService(db *rls.Runner, now func() time.Time) *Service {
	return &Service{db: db, now: now}
}

func isStaff(p tenancy.Principal) bool {
	switch p.Role {
	case "owner", "artist", "assistant":
		return true
	}
	return false
}

// List returns the clients p may see in p's studio that match q, ordered by name, and
// their count. q is matched case-insensitively against the name (accents ignored on
// both sides, in SQL), email, phone number (spaces, dashes, dots and brackets ignored) and
// Instagram handle (a leading @ ignored); a blank q matches every client. Control
// characters and bytes that are not UTF-8 are dropped from q first: no name can hold them,
// and Postgres refuses a NUL. No pagination yet.
func (s *Service) List(ctx context.Context, p tenancy.Principal, q string) ([]Client, int, error) {
	q = strings.ToLower(strings.TrimSpace(searchable(q)))
	params := sqlc.SearchClientsParams{
		Q:       q,
		PhoneQ:  strings.NewReplacer(" ", "", "-", "", ".", "", "(", "", ")", "").Replace(q),
		HandleQ: strings.TrimPrefix(q, "@"),
	}
	var out []Client
	err := s.db.WithTenant(ctx, p.Scope(), func(qs *sqlc.Queries) error {
		rows, err := qs.SearchClients(ctx, params)
		if err != nil {
			return err
		}
		out = make([]Client, 0, len(rows))
		for i := range rows {
			c := toClient(&rows[i].Client)
			c.Tier = tierRef(rows[i].TierRank, rows[i].TierName)
			out = append(out, c)
		}
		return nil
	})
	if err != nil {
		return nil, 0, fmt.Errorf("clients: list: %w", err)
	}
	return out, len(out), nil
}

// Create creates a client in p's studio. In one transaction it checks the referrer is
// one p can see, assigns p to the new client unless p is an assistant (planning ruling
// 6), and inserts the client. The assignment comes first, through the deferred foreign
// key: it is the only order in which a guest's INSERT ... RETURNING passes the guest
// policy, since a guest sees a client only through their assignment.
func (s *Service) Create(ctx context.Context, p tenancy.Principal, in ClientInput) (Client, error) {
	f, err := validate(in)
	if err != nil {
		return Client{}, err
	}
	id := uuid.New()
	var out Client
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if in.ReferredBy != nil {
			if err := referrerVisible(ctx, q, *in.ReferredBy); err != nil {
				return err
			}
		}
		if p.Role != "assistant" {
			if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: p.TenantID, ClientID: id, UserID: p.UserID}); err != nil {
				return err
			}
		}
		row, err := q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{
			TenantID: p.TenantID, ID: id, Name: f.name, Email: f.email, PhoneE164: f.phone, InstagramHandle: f.instagram,
			Locale: f.locale, Source: f.source, ReferredByClientID: in.ReferredBy,
		})
		if err != nil {
			return mapWriteError(err)
		}
		out = toClient(&row)
		return nil
	})
	if err != nil {
		return Client{}, wrap("create", err)
	}
	return out, nil
}

// Get returns one client p can see, with its referrer (if p can see that too) and the
// members assigned to it.
func (s *Service) Get(ctx context.Context, p tenancy.Principal, id uuid.UUID) (ClientDetail, error) {
	var out ClientDetail
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := q.GetClient(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		out.Client = Client{
			ID: row.ID, Name: row.Name, Email: row.Email, Phone: row.PhoneE164, Instagram: row.InstagramHandle,
			Locale: row.Locale, Source: row.Source, ReferredByID: row.ReferredByClientID, CreatedAt: row.CreatedAt,
			Tier: tierRef(row.TierRank, row.TierName),
		}
		if row.ReferredByClientID != nil && row.ReferrerName != nil {
			out.ReferredBy = &ClientRef{ID: *row.ReferredByClientID, Name: *row.ReferrerName}
		}
		artists, err := q.ListClientArtists(ctx, id)
		if err != nil {
			return err
		}
		spots, err := s.spotDates(ctx, q, p.TenantID)
		if err != nil {
			return err
		}
		out.Artists = make([]Member, 0, len(artists))
		for _, a := range artists {
			out.Artists = append(out.Artists, member(a.UserID, a.Email, a.Role, spots))
		}
		return nil
	})
	if err != nil {
		return ClientDetail{}, wrap("get", err)
	}
	return out, nil
}

// Update replaces the editable fields of a client p can see.
//
// A referrer p cannot see (a guest's client referred by a client not assigned to them)
// is kept when in.ReferredBy is nil: p was never shown it, so a full replace from p's
// form must not clear it. Any referrer in.ReferredBy names must be one p can see, the
// stored one included, so p cannot probe which hidden client it is.
func (s *Service) Update(ctx context.Context, p tenancy.Principal, id uuid.UUID, in ClientInput) (Client, error) {
	f, err := validate(in)
	if err != nil {
		return Client{}, err
	}
	if in.ReferredBy != nil && *in.ReferredBy == id {
		return Client{}, ErrInvalid{Field: "referredBy"}
	}
	var out Client
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		cur, err := q.GetClient(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		ref := in.ReferredBy
		switch {
		case ref != nil:
			if err := referrerVisible(ctx, q, *ref); err != nil {
				return err
			}
		case cur.ReferredByClientID != nil && cur.ReferrerName == nil: // hidden from p
			ref = cur.ReferredByClientID
		}
		row, err := q.UpdateClient(ctx, sqlc.UpdateClientParams{
			ID: id, Name: f.name, Email: f.email, PhoneE164: f.phone, InstagramHandle: f.instagram,
			Locale: f.locale, Source: f.source, ReferredByClientID: ref,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return mapWriteError(err)
		}
		out = toClient(&row)
		tier, err := q.GetClientTier(ctx, id)
		switch {
		case errors.Is(err, pgx.ErrNoRows): // no tier, or a guest
		case err != nil:
			return err
		default:
			out.Tier = &TierRef{Rank: int(tier.Rank), Name: tier.Name}
		}
		return nil
	})
	if err != nil {
		return Client{}, wrap("update", err)
	}
	return out, nil
}

// Assign assigns userID, a member of p's studio, to a client p can see. Assigning
// someone already assigned changes nothing. Staff only.
func (s *Service) Assign(ctx context.Context, p tenancy.Principal, id, userID uuid.UUID) error {
	if !isStaff(p) {
		return ErrStaffOnly
	}
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		// The client first: the foreign key is deferred, so an unknown client would
		// otherwise fail only at commit.
		if err := clientVisible(ctx, q, id); err != nil {
			return err
		}
		_, err := q.GetMembershipRole(ctx, sqlc.GetMembershipRoleParams{UserID: userID, TenantID: p.TenantID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotAMember
		}
		if err != nil {
			return err
		}
		return q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: p.TenantID, ClientID: id, UserID: userID})
	})
	return wrap("assign", err)
}

// Unassign removes userID from a client p can see. Removing someone not assigned
// changes nothing. Staff only.
func (s *Service) Unassign(ctx context.Context, p tenancy.Principal, id, userID uuid.UUID) error {
	if !isStaff(p) {
		return ErrStaffOnly
	}
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if err := clientVisible(ctx, q, id); err != nil {
			return err
		}
		return q.RemoveClientArtist(ctx, sqlc.RemoveClientArtistParams{ClientID: id, UserID: userID})
	})
	return wrap("unassign", err)
}

// Members lists every member of p's studio, guests included, ordered by email. A guest
// carries the dates of the spot that grants access now, else of their next one. Staff only.
func (s *Service) Members(ctx context.Context, p tenancy.Principal) ([]Member, error) {
	if !isStaff(p) {
		return nil, ErrStaffOnly
	}
	var out []Member
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		rows, err := q.ListStudioMembers(ctx, p.TenantID)
		if err != nil {
			return err
		}
		spots, err := s.spotDates(ctx, q, p.TenantID)
		if err != nil {
			return err
		}
		out = make([]Member, 0, len(rows))
		for _, r := range rows {
			out = append(out, member(r.UserID, r.Email, r.Role, spots))
		}
		return nil
	})
	if err != nil {
		return nil, wrap("members", err)
	}
	return out, nil
}

// spotDates returns, per guest, the dates of the spot the scope can see that grants
// access now, else of their next one (upcoming: invited, or confirmed before its window
// opens). Staff see every guest's spots; a guest only their own.
func (s *Service) spotDates(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) (map[uuid.UUID]SpotDates, error) {
	st, err := q.GetTenantGuestSettings(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	w, err := guestwindow.New(int(st.GuestAccessDaysBefore), int(st.GuestAccessDaysAfter), st.TimeZone)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListGuestSpots(ctx) // ordered by starts_on, so the first upcoming is the next
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := map[uuid.UUID]SpotDates{}
	active := map[uuid.UUID]bool{}
	for i := range rows {
		r := &rows[i]
		if active[r.UserID] {
			continue
		}
		d := SpotDates{StartsOn: date(r.StartsOn), EndsOn: date(r.EndsOn)}
		switch w.AccessAt(r.Status, r.StartsOn, r.EndsOn, now) {
		case guestwindow.Active:
			out[r.UserID], active[r.UserID] = d, true
		case guestwindow.Upcoming:
			if _, seen := out[r.UserID]; !seen {
				out[r.UserID] = d
			}
		}
	}
	return out, nil
}

func member(userID uuid.UUID, email, role string, spots map[uuid.UUID]SpotDates) Member {
	m := Member{UserID: userID, Email: email, Role: role}
	if d, ok := spots[userID]; ok && role == "guest" {
		m.Spot = &d
	}
	return m
}

// validate checks in and returns it in stored form, or ErrInvalid naming the first bad field.
// A name is not blank and holds no control character (a NUL, a tab, a newline): Postgres
// refuses a NUL in text, and the others have no place in a name.
func validate(in ClientInput) (fields, error) {
	f := fields{name: strings.TrimSpace(in.Name)}
	if f.name == "" || strings.ContainsFunc(f.name, unicode.IsControl) {
		return fields{}, ErrInvalid{Field: "name"}
	}
	for _, c := range []struct {
		field string
		in    *string
		out   **string
		norm  func(string) (string, bool)
	}{
		{"email", in.Email, &f.email, contact.NormalizeEmail},
		{"phone", in.Phone, &f.phone, contact.NormalizePhone},
		{"instagramHandle", in.Instagram, &f.instagram, contact.NormalizeInstagram},
		{"locale", in.Locale, &f.locale, oneOf(locales)},
		{"source", in.Source, &f.source, oneOf(sources)},
	} {
		if c.in == nil || strings.TrimSpace(*c.in) == "" {
			continue
		}
		v, ok := c.norm(*c.in)
		if !ok {
			return fields{}, ErrInvalid{Field: c.field}
		}
		*c.out = &v
	}
	return f, nil
}

// searchable is s with control characters and invalid UTF-8 removed.
func searchable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
}

// oneOf accepts exactly the values in set, untrimmed.
func oneOf(set map[string]bool) func(string) (string, bool) {
	return func(s string) (string, bool) { return s, set[s] }
}

// clientVisible returns ErrNotFound unless the scope sees client id.
func clientVisible(ctx context.Context, q *sqlc.Queries, id uuid.UUID) error {
	ok, err := q.ClientVisible(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// referrerVisible returns ErrUnknownReferrer unless the scope sees client id. The
// referred_by foreign key alone would accept any client of the studio, since RLS does
// not cover RI checks.
func referrerVisible(ctx context.Context, q *sqlc.Queries, id uuid.UUID) error {
	if err := clientVisible(ctx, q, id); errors.Is(err, ErrNotFound) {
		return ErrUnknownReferrer
	} else if err != nil {
		return err
	}
	return nil
}

// mapWriteError turns the email unique violation into ErrEmailTaken. Any other error
// is returned as it is; the transaction is aborted either way and rolls back.
func mapWriteError(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == emailConstraint {
		return ErrEmailTaken
	}
	return err
}

// wrap returns the service's own errors as they are and adds context to the rest.
func wrap(op string, err error) error {
	var inv ErrInvalid
	switch {
	case err == nil, errors.Is(err, ErrNotFound), errors.Is(err, ErrEmailTaken), errors.Is(err, ErrUnknownReferrer),
		errors.Is(err, ErrNotAMember), errors.Is(err, ErrStaffOnly), errors.As(err, &inv):
		return err
	}
	return fmt.Errorf("clients: %s: %w", op, err)
}

func toClient(r *sqlc.Client) Client {
	return Client{
		ID: r.ID, Name: r.Name, Email: r.Email, Phone: r.PhoneE164, Instagram: r.InstagramHandle,
		Locale: r.Locale, Source: r.Source, ReferredByID: r.ReferredByClientID, CreatedAt: r.CreatedAt,
	}
}

func tierRef(rank *int16, name *string) *TierRef {
	if rank == nil || name == nil {
		return nil
	}
	return &TierRef{Rank: int(*rank), Name: *name}
}

// date is d's calendar date at 00:00 UTC, the form the API writes a date in.
func date(d time.Time) time.Time {
	y, m, dd := d.Date()
	return time.Date(y, m, dd, 0, 0, 0, 0, time.UTC)
}
