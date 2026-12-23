package agenda

import (
	"context"
	"errors"
	"math"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
)

// The limits of a service, as the CHECKs of services.
const (
	maxServiceName = 80  // runes
	maxDescription = 500 // runes
	maxPriceCents  = 1_000_000
	minDuration    = 15
	maxDuration    = 720
	durationStep   = 15
)

// StudioService is something the studio sells. Money is EUR cents.
type StudioService struct {
	ID              uuid.UUID
	Name            string
	Description     string
	PriceCents      int
	PriceFrom       bool // PriceCents is a starting price.
	DurationMinutes int
	DepositCents    int
	BookableOnline  bool
	Archived        bool
}

// ListServices returns every service of the studio in position order, the archived ones
// last.
func (s *Service) ListServices(ctx context.Context, p tenancy.Principal) ([]StudioService, error) {
	var out []StudioService
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		rows, err := q.ListServices(ctx)
		for i := range rows {
			out = append(out, toStudioService(rows[i]))
		}
		return err
	})
	return out, wrap("list services", err)
}

// CreateService adds a service last, as the owner. in's ID and Archived are ignored.
func (s *Service) CreateService(ctx context.Context, p tenancy.Principal, in StudioService) (StudioService, error) {
	if p.Role != "owner" {
		return StudioService{}, ErrOwnerOnly
	}
	in, err := cleanService(in)
	if err != nil {
		return StudioService{}, err
	}
	var out StudioService
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		all, err := q.ListServices(ctx)
		if err != nil {
			return err
		}
		next := 0
		for i := range all {
			next = max(next, int(all[i].Position)+1)
		}
		row, err := q.CreateService(ctx, sqlc.CreateServiceParams{
			TenantID: p.TenantID, Name: in.Name, Description: in.Description, PriceFrom: in.PriceFrom,
			BookableOnline: in.BookableOnline, Position: int16(min(next, math.MaxInt16)),
			PriceCents: int32(in.PriceCents), DepositCents: int32(in.DepositCents), //nolint:gosec // bounded by cleanService
			DurationMinutes: int16(in.DurationMinutes), //nolint:gosec // bounded by cleanService
		})
		out = toStudioService(row)
		return err
	})
	return out, wrap("create service", err)
}

// UpdateService replaces a service that is not archived, as the owner; it keeps its
// position. in's ID and Archived are ignored.
func (s *Service) UpdateService(ctx context.Context, p tenancy.Principal, id uuid.UUID, in StudioService) (StudioService, error) {
	if p.Role != "owner" {
		return StudioService{}, ErrOwnerOnly
	}
	in, err := cleanService(in)
	if err != nil {
		return StudioService{}, err
	}
	var out StudioService
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		cur, err := q.GetService(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && cur.ArchivedAt != nil) {
			return ErrServiceNotFound
		}
		if err != nil {
			return err
		}
		row, err := q.UpdateService(ctx, sqlc.UpdateServiceParams{
			ID: id, Name: in.Name, Description: in.Description, PriceFrom: in.PriceFrom,
			BookableOnline: in.BookableOnline, Position: cur.Position,
			PriceCents: int32(in.PriceCents), DepositCents: int32(in.DepositCents), //nolint:gosec // bounded by cleanService
			DurationMinutes: int16(in.DurationMinutes), //nolint:gosec // bounded by cleanService
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrServiceNotFound // archived since we looked
		}
		out = toStudioService(row)
		return err
	})
	return out, wrap("update service", err)
}

// ArchiveService archives a service, as the owner. Archiving an archived one changes
// nothing.
func (s *Service) ArchiveService(ctx context.Context, p tenancy.Principal, id uuid.UUID) (StudioService, error) {
	if p.Role != "owner" {
		return StudioService{}, ErrOwnerOnly
	}
	var out StudioService
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := q.ArchiveService(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrServiceNotFound
		}
		out = toStudioService(row)
		return err
	})
	return out, wrap("archive service", err)
}

// cleanService trims in's texts and checks every limit.
func cleanService(in StudioService) (StudioService, error) {
	var ok bool
	if in.Name, ok = line(in.Name, maxServiceName); !ok {
		return in, ErrInvalidName
	}
	if in.Description, ok = lines(in.Description, maxDescription); !ok {
		return in, ErrInvalidDescription
	}
	if in.PriceCents < 0 || in.PriceCents > maxPriceCents {
		return in, ErrInvalidPrice
	}
	if !validDuration(in.DurationMinutes) {
		return in, ErrInvalidDuration
	}
	if in.DepositCents < 0 || in.DepositCents > in.PriceCents {
		return in, ErrInvalidDeposit
	}
	return in, nil
}

// validDuration says a service or a session may last minutes.
func validDuration(minutes int) bool {
	return minutes >= minDuration && minutes <= maxDuration && minutes%durationStep == 0
}

func toStudioService(r sqlc.Service) StudioService {
	return StudioService{
		ID: r.ID, Name: r.Name, Description: r.Description, PriceCents: int(r.PriceCents), PriceFrom: r.PriceFrom,
		DurationMinutes: int(r.DurationMinutes), DepositCents: int(r.DepositCents), BookableOnline: r.BookableOnline,
		Archived: r.ArchivedAt != nil,
	}
}
