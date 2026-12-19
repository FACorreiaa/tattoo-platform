// Package styles is the studio's own list of tattoo styles: the choices of the intake
// form and the vocabulary of the insights. A style is archived, never deleted.
package styles

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
)

const (
	// maxName is the longest style name, in runes.
	maxName = 40
	// MaxActive is the most active styles a studio can have.
	MaxActive = 40
	// maxPosition keeps a position inside the smallint column.
	maxPosition = 32767
)

var (
	// ErrBadName means the name is empty, over 40 runes or not valid UTF-8.
	ErrBadName = errors.New("styles: bad name")
	// ErrNameTaken means the studio has a style with this name, in any case.
	ErrNameTaken = errors.New("styles: name taken")
	// ErrTooMany means the studio has 40 active styles already.
	ErrTooMany = errors.New("styles: too many styles")
	// ErrBadPosition means a position outside 0 to 32767.
	ErrBadPosition = errors.New("styles: bad position")
	// ErrNotFound means the studio has no style with this id.
	ErrNotFound = errors.New("styles: not found")
	// ErrOwnerOnly means a write by someone who is not the owner.
	ErrOwnerOnly = errors.New("styles: owner only")
)

// Style is a style as the console sees it.
type Style struct {
	ID       uuid.UUID
	Name     string
	Position int
	Archived bool
}

// Service reads and writes a studio's styles.
type Service struct {
	db *rls.Runner
}

// NewService returns a Service on r.
func NewService(r *rls.Runner) *Service { return &Service{db: r} }

func toStyle(s sqlc.Style) Style {
	return Style{ID: s.ID, Name: s.Name, Position: int(s.Position), Archived: s.ArchivedAt != nil}
}

// EnsureDefaultStyles gives a studio the default styles, named in locale, if it has no
// styles at all, archived ones included. It runs as the system scope. cmd/create-studio
// and cmd/seed call it; the API creates no studios.
func (s *Service) EnsureDefaultStyles(ctx context.Context, tenantID uuid.UUID, locale string) error {
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		existing, err := q.ListStyles(ctx)
		if err != nil || len(existing) > 0 {
			return err
		}
		for i, name := range DefaultNames(locale) {
			if _, err := q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: tenantID, Name: name, Position: int16(i)}); err != nil {
				return err
			}
		}
		return nil
	})
	return wrap("ensure default styles", err)
}

// List returns the studio's active styles in position order; with archived, the archived
// ones follow.
func (s *Service) List(ctx context.Context, p tenancy.Principal, archived bool) ([]Style, error) {
	var out []Style
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var rows []sqlc.Style
		var err error
		if archived {
			rows, err = q.ListStyles(ctx)
		} else {
			rows, err = q.ListActiveStyles(ctx)
		}
		for _, r := range rows {
			out = append(out, toStyle(r))
		}
		return err
	})
	return out, wrap("list", err)
}

// ListActive returns a studio's active styles for a public page: the studio is known
// from its slug, so the read runs as the system scope.
func (s *Service) ListActive(ctx context.Context, tenantID uuid.UUID) ([]Style, error) {
	var out []Style
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		rows, err := q.ListActiveStyles(ctx)
		for _, r := range rows {
			out = append(out, toStyle(r))
		}
		return err
	})
	return out, wrap("list active", err)
}

// Create adds a style last, as the owner. The cap and the insert share a transaction,
// and the unique index has the last word on a duplicate name.
func (s *Service) Create(ctx context.Context, p tenancy.Principal, name string) (Style, error) {
	if p.Role != "owner" {
		return Style{}, ErrOwnerOnly
	}
	name, err := cleanName(name)
	if err != nil {
		return Style{}, err
	}
	var out Style
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		// Two creates at once could both pass the count; the cap is a product limit, not
		// a security one, and the owner is one person, so no lock.
		n, err := q.CountActiveStyles(ctx)
		if err != nil {
			return err
		}
		if n >= MaxActive {
			return ErrTooMany
		}
		all, err := q.ListStyles(ctx)
		if err != nil {
			return err
		}
		next := 0
		for _, st := range all {
			next = max(next, int(st.Position)+1)
		}
		row, err := q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: p.TenantID, Name: name, Position: int16(min(next, maxPosition))})
		if err != nil {
			return err
		}
		out = toStyle(row)
		return nil
	})
	return out, mapErr("create", err)
}

// Update renames and moves a style, as the owner; a nil field stays as it is. Nothing
// else moves: positions only order, so ties break by name.
func (s *Service) Update(ctx context.Context, p tenancy.Principal, id uuid.UUID, name *string, position *int) (Style, error) {
	if p.Role != "owner" {
		return Style{}, ErrOwnerOnly
	}
	var clean string
	if name != nil {
		var err error
		if clean, err = cleanName(*name); err != nil {
			return Style{}, err
		}
	}
	if position != nil && (*position < 0 || *position > maxPosition) {
		return Style{}, ErrBadPosition
	}
	var out Style
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		cur, err := q.GetStyle(ctx, id)
		if err != nil {
			return err
		}
		newName, newPos := cur.Name, cur.Position
		if name != nil {
			newName = clean
		}
		if position != nil {
			newPos = int16(*position) //nolint:gosec // G115: checked above
		}
		row, err := q.UpdateStyle(ctx, sqlc.UpdateStyleParams{ID: id, Name: newName, Position: newPos})
		if err != nil {
			return err
		}
		out = toStyle(row)
		return nil
	})
	return out, mapErr("update", err)
}

// Archive archives a style, as the owner. Archiving an archived style changes nothing.
func (s *Service) Archive(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Style, error) {
	if p.Role != "owner" {
		return Style{}, ErrOwnerOnly
	}
	var out Style
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := q.ArchiveStyle(ctx, sqlc.ArchiveStyleParams{ID: id, Archived: true})
		if err != nil {
			return err
		}
		out = toStyle(row)
		return nil
	})
	return out, mapErr("archive", err)
}

// Restore brings an archived style back, as the owner, at the position it had. As Create,
// the cap is checked in the same transaction, with no lock. Restoring a style that is not
// archived changes nothing, at the cap too.
func (s *Service) Restore(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Style, error) {
	if p.Role != "owner" {
		return Style{}, ErrOwnerOnly
	}
	var out Style
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := q.GetStyle(ctx, id)
		if err != nil {
			return err
		}
		if row.ArchivedAt != nil {
			n, err := q.CountActiveStyles(ctx)
			if err != nil {
				return err
			}
			if n >= MaxActive {
				return ErrTooMany
			}
			if row, err = q.ArchiveStyle(ctx, sqlc.ArchiveStyleParams{ID: id, Archived: false}); err != nil {
				return err
			}
		}
		out = toStyle(row)
		return nil
	})
	return out, mapErr("restore", err)
}

// cleanName trims name and checks its length in runes.
func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n == 0 || n > maxName || !utf8.ValidString(name) {
		return "", ErrBadName
	}
	return name, nil
}

// mapErr turns the database's refusals into this package's errors, then wraps the rest.
func mapErr(op string, err error) error {
	var pg *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrTooMany):
		return err
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case errors.As(err, &pg) && pg.Code == "23505":
		return ErrNameTaken
	}
	return wrap(op, err)
}

func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("styles: %s: %w", op, err)
}
