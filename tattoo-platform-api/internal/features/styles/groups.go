package styles

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
)

// CreateGroup adds a post group last, as the owner. A studio has at most MaxGroups active
// post groups; as the cap of the values, it is counted in the same transaction, with no
// lock. The photo group is made by create-studio, never here.
func (s *Service) CreateGroup(ctx context.Context, p tenancy.Principal, name string) (Group, error) {
	if p.Role != "owner" {
		return Group{}, ErrOwnerOnly
	}
	name, err := cleanGroupName(name)
	if err != nil {
		return Group{}, err
	}
	var out Group
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		n, err := q.CountActivePostGroups(ctx)
		if err != nil {
			return err
		}
		if n >= MaxGroups {
			return ErrTooManyGroups
		}
		all, err := q.ListStyleGroups(ctx)
		if err != nil {
			return err
		}
		next := 0
		for i := range all {
			next = max(next, int(all[i].Position)+1)
		}
		row, err := q.CreateStyleGroup(ctx, sqlc.CreateStyleGroupParams{
			TenantID: p.TenantID, Name: name, Target: TargetPost, Position: int16(min(next, maxPosition)),
		})
		if err != nil {
			return err
		}
		out = toGroup(row)
		return nil
	})
	return out, mapGroupErr("create group", err)
}

// UpdateGroup renames and moves a group, as the owner; a nil field stays as it is. The photo
// group can be renamed.
func (s *Service) UpdateGroup(ctx context.Context, p tenancy.Principal, id uuid.UUID, name *string, position *int) (Group, error) {
	if p.Role != "owner" {
		return Group{}, ErrOwnerOnly
	}
	var clean string
	if name != nil {
		var err error
		if clean, err = cleanGroupName(*name); err != nil {
			return Group{}, err
		}
	}
	if position != nil && (*position < 0 || *position > maxPosition) {
		return Group{}, ErrBadPosition
	}
	var out Group
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		cur, err := q.GetStyleGroup(ctx, id)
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
		row, err := q.UpdateStyleGroup(ctx, sqlc.UpdateStyleGroupParams{ID: id, Name: newName, Position: newPos})
		if err != nil {
			return err
		}
		out = toGroup(row)
		return nil
	})
	return out, mapGroupErr("update group", err)
}

// ArchiveGroup archives a group, as the owner; its values stay in it and leave every picker
// with it. The photo group cannot be archived. Archiving an archived group changes nothing.
func (s *Service) ArchiveGroup(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Group, error) {
	if p.Role != "owner" {
		return Group{}, ErrOwnerOnly
	}
	var out Group
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		cur, err := q.GetStyleGroup(ctx, id)
		if err != nil {
			return err
		}
		if cur.Target == TargetPhoto {
			return ErrPhotoGroupLocked
		}
		row, err := q.ArchiveStyleGroup(ctx, sqlc.ArchiveStyleGroupParams{ID: id, Archived: true})
		if err != nil {
			return err
		}
		out = toGroup(row)
		return nil
	})
	return out, mapGroupErr("archive group", err)
}

// RestoreGroup brings an archived group back, as the owner, unless the studio has MaxGroups
// active post groups already. Restoring a group that is not archived changes nothing.
func (s *Service) RestoreGroup(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Group, error) {
	if p.Role != "owner" {
		return Group{}, ErrOwnerOnly
	}
	var out Group
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := q.GetStyleGroup(ctx, id)
		if err != nil {
			return err
		}
		if row.ArchivedAt != nil {
			n, err := q.CountActivePostGroups(ctx)
			if err != nil {
				return err
			}
			if n >= MaxGroups {
				return ErrTooManyGroups
			}
			if row, err = q.ArchiveStyleGroup(ctx, sqlc.ArchiveStyleGroupParams{ID: id, Archived: false}); err != nil {
				return err
			}
		}
		out = toGroup(row)
		return nil
	})
	return out, mapGroupErr("restore group", err)
}

// cleanGroupName is cleanName with the group's error.
func cleanGroupName(name string) (string, error) {
	name, err := cleanName(name)
	if err != nil {
		return "", ErrBadGroupName
	}
	return name, nil
}

// mapGroupErr is mapErr for the group operations.
func mapGroupErr(op string, err error) error {
	var pg *pgconn.PgError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrTooManyGroups), errors.Is(err, ErrPhotoGroupLocked):
		return err
	case errors.Is(err, pgx.ErrNoRows):
		return ErrGroupNotFound
	case errors.As(err, &pg) && pg.Code == "23505":
		return ErrGroupNameTaken
	}
	return wrap(op, err)
}
