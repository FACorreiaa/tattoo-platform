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
	// MaxActive is the most active values a group can have; the ungrouped values count as
	// one group.
	MaxActive = 40
	// MaxGroups is the most active post groups a studio can have.
	MaxGroups = 10
	// TargetPost is the target of a group whose values tag a post.
	TargetPost = "post"
	// TargetPhoto is the target of the photo group, whose values (the Tipo) tag one photo.
	TargetPhoto = "photo"
	// maxPosition keeps a position inside the smallint column.
	maxPosition = 32767
)

var (
	// ErrBadName means the name is empty, over 40 runes or not valid UTF-8.
	ErrBadName = errors.New("styles: bad name")
	// ErrNameTaken means the studio has a style with this name, in any case.
	ErrNameTaken = errors.New("styles: name taken")
	// ErrTooMany means the group has 40 active values already.
	ErrTooMany = errors.New("styles: too many styles")
	// ErrGroupNotFound means the studio has no group with this id.
	ErrGroupNotFound = errors.New("styles: group not found")
	// ErrBadGroupName means the group name is empty, over 40 runes or not valid UTF-8.
	ErrBadGroupName = errors.New("styles: bad group name")
	// ErrGroupNameTaken means the studio has a group with this name, in any case.
	ErrGroupNameTaken = errors.New("styles: group name taken")
	// ErrTooManyGroups means the studio has 10 active post groups already.
	ErrTooManyGroups = errors.New("styles: too many groups")
	// ErrPhotoGroupLocked means archiving the photo group, or moving a value into or out of it.
	ErrPhotoGroupLocked = errors.New("styles: photo group locked")
	// ErrBadGroup means a group id that is unknown or archived, as the home of a value.
	ErrBadGroup = errors.New("styles: bad group")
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
	// GroupID is the value's group; nil for a value that belongs to none.
	GroupID *uuid.UUID
}

// Group is a group of tag values: of a post ('post') or of one photo ('photo', the Tipo).
type Group struct {
	ID       uuid.UUID
	Name     string
	Target   string
	Position int
	Archived bool
	Values   []Style
}

// Catalogue is every group with its values, and the values that belong to none.
type Catalogue struct {
	Groups    []Group
	Ungrouped []Style
}

func toGroup(g sqlc.StyleGroup) Group {
	return Group{ID: g.ID, Name: g.Name, Target: g.Target, Position: int(g.Position), Archived: g.ArchivedAt != nil, Values: []Style{}}
}

// Service reads and writes a studio's styles.
type Service struct {
	db *rls.Runner
}

// NewService returns a Service on r.
func NewService(r *rls.Runner) *Service { return &Service{db: r} }

func toStyle(s sqlc.Style) Style {
	return Style{ID: s.ID, Name: s.Name, Position: int(s.Position), Archived: s.ArchivedAt != nil, GroupID: s.GroupID}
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

// List returns the studio's active post-group values, with the ungrouped ones, in group then
// position order; with archived, the archived values follow. The photo group's values are
// not listed: Catalogue has them.
func (s *Service) List(ctx context.Context, p tenancy.Principal, archived bool) ([]Style, error) {
	var out []Style
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var rows []sqlc.Style
		var err error
		if archived {
			rows, err = q.ListPostGroupStyles(ctx)
		} else {
			rows, err = q.ListActivePostStyles(ctx)
		}
		for _, r := range rows {
			out = append(out, toStyle(r))
		}
		return err
	})
	return out, wrap("list", err)
}

// ListActive returns a studio's active post-group values for a public page: the studio is
// known from its slug, so the read runs as the system scope.
func (s *Service) ListActive(ctx context.Context, tenantID uuid.UUID) ([]Style, error) {
	var out []Style
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		rows, err := q.ListActivePostStyles(ctx)
		for _, r := range rows {
			out = append(out, toStyle(r))
		}
		return err
	})
	return out, wrap("list active", err)
}

// Catalogue returns every group in position order with its values, and the ungrouped
// values, for any member. Archived groups and archived values are left out unless archived;
// the archived ones come after the active ones.
func (s *Service) Catalogue(ctx context.Context, p tenancy.Principal, archived bool) (Catalogue, error) {
	out := Catalogue{Groups: []Group{}, Ungrouped: []Style{}}
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		groups, err := q.ListStyleGroups(ctx)
		if err != nil {
			return err
		}
		values, err := q.ListStyles(ctx)
		if err != nil {
			return err
		}
		at := map[uuid.UUID]int{}
		for i := range groups {
			g := &groups[i]
			if g.ArchivedAt != nil && !archived {
				continue
			}
			at[g.ID] = len(out.Groups)
			out.Groups = append(out.Groups, toGroup(*g))
		}
		for _, v := range values {
			if v.ArchivedAt != nil && !archived {
				continue
			}
			if v.GroupID == nil {
				out.Ungrouped = append(out.Ungrouped, toStyle(v))
			} else if i, ok := at[*v.GroupID]; ok {
				out.Groups[i].Values = append(out.Groups[i].Values, toStyle(v))
			}
		}
		return nil
	})
	return out, wrap("catalogue", err)
}

// nextPosition is the position after the last value of a group, archived ones included;
// a nil group is the ungrouped values.
func nextPosition(all []sqlc.Style, group *uuid.UUID) int16 {
	next := 0
	for _, st := range all {
		if sameGroup(st.GroupID, group) {
			next = max(next, int(st.Position)+1)
		}
	}
	return int16(min(next, maxPosition))
}

func sameGroup(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// activeGroup reads a group a value may be put in: it exists and is not archived.
func activeGroup(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (sqlc.StyleGroup, error) {
	g, err := q.GetStyleGroup(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return g, ErrBadGroup
	}
	if err == nil && g.ArchivedAt != nil {
		return g, ErrBadGroup
	}
	return g, err
}

// Create adds a value last in its group (none when groupID is nil), as the owner. The cap
// and the insert share a transaction, and the unique index has the last word on a
// duplicate name.
func (s *Service) Create(ctx context.Context, p tenancy.Principal, name string, groupID *uuid.UUID) (Style, error) {
	if p.Role != "owner" {
		return Style{}, ErrOwnerOnly
	}
	name, err := cleanName(name)
	if err != nil {
		return Style{}, err
	}
	var out Style
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if groupID != nil {
			if _, err := activeGroup(ctx, q, *groupID); err != nil {
				return err
			}
		}
		// Two creates at once could both pass the count; the cap is a product limit, not
		// a security one, and the owner is one person, so no lock.
		n, err := q.CountActiveStylesInGroup(ctx, groupID)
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
		row, err := q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: p.TenantID, Name: name, Position: nextPosition(all, groupID), GroupID: groupID})
		if err != nil {
			return err
		}
		out = toStyle(row)
		return nil
	})
	return out, mapErr("create", err)
}

// Update renames and moves a value, as the owner; a nil field stays as it is. A new groupID
// moves it there, last unless position is given; the photo group takes no values from
// outside and gives none away. Nothing else moves: positions only order, so ties break by
// name.
func (s *Service) Update(ctx context.Context, p tenancy.Principal, id uuid.UUID, name *string, position *int, groupID *uuid.UUID) (Style, error) {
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
		moving := groupID != nil && !sameGroup(cur.GroupID, groupID)
		if moving {
			if cur.GroupID != nil {
				from, err := q.GetStyleGroup(ctx, *cur.GroupID)
				if err != nil {
					return err
				}
				if from.Target == TargetPhoto {
					return ErrPhotoGroupLocked
				}
			}
			to, err := q.GetStyleGroup(ctx, *groupID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrBadGroup
			}
			if err != nil {
				return err
			}
			if to.Target == TargetPhoto {
				return ErrPhotoGroupLocked
			}
			if to.ArchivedAt != nil {
				return ErrBadGroup
			}
			if cur.ArchivedAt == nil {
				n, err := q.CountActiveStylesInGroup(ctx, groupID)
				if err != nil {
					return err
				}
				if n >= MaxActive {
					return ErrTooMany
				}
			}
			if position == nil {
				all, err := q.ListStyles(ctx)
				if err != nil {
					return err
				}
				newPos = nextPosition(all, groupID)
			}
		}
		row, err := q.UpdateStyle(ctx, sqlc.UpdateStyleParams{ID: id, Name: newName, Position: newPos})
		if err != nil {
			return err
		}
		if moving {
			if row, err = q.MoveStyle(ctx, sqlc.MoveStyleParams{ID: id, GroupID: groupID, Position: newPos}); err != nil {
				return err
			}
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
// the cap of its group is checked in the same transaction, with no lock. Restoring a style
// that is not archived changes nothing, at the cap too.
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
			n, err := q.CountActiveStylesInGroup(ctx, row.GroupID)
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
	case errors.Is(err, ErrTooMany), errors.Is(err, ErrBadGroup), errors.Is(err, ErrPhotoGroupLocked):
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
