package tenancy

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

// ErrStudioNotFound means no studio has the slug.
var ErrStudioNotFound = errors.New("tenancy: studio not found")

// Studio is a tenant as the public lookup sees it.
type Studio struct {
	ID            uuid.UUID
	Slug          string
	Name          string
	DefaultLocale string
}

// Service resolves studios and keeps their profile. tenants is a global table, so the
// lookup reads through rls.Global; the profile and the guest spots are tenant tables.
type Service struct {
	db  *rls.Runner
	now func() time.Time
}

// NewService returns a Service on db, on the wall clock.
func NewService(db *rls.Runner) *Service {
	return &Service{db: db, now: time.Now}
}

// WithClock sets the clock that decides which guest spots are over, and returns s. Call it
// before s serves anything.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// PublicStudio finds a studio by slug, case-insensitively. A slug no studio could have is
// not found before any query, so one Postgres cannot hold as text (a NUL byte, invalid
// UTF-8) is a 404 on the public routes, not a 500.
func (s *Service) PublicStudio(ctx context.Context, slug string) (Studio, error) {
	slug, err := NormalizeSlug(slug)
	if err != nil {
		return Studio{}, ErrStudioNotFound
	}
	var st Studio
	err = s.db.Global(ctx, func(q *sqlc.Queries) error {
		row, err := q.GetTenantBySlug(ctx, slug)
		if err != nil {
			return err
		}
		st = Studio{ID: row.ID, Slug: row.Slug, Name: row.Name, DefaultLocale: row.DefaultLocale}
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Studio{}, ErrStudioNotFound
	}
	return st, err
}

// CountUsers is how many people have an account, in every studio or in none.
func (s *Service) CountUsers(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		n, err = q.CountUsers(ctx)
		return err
	})
	return n, err
}
