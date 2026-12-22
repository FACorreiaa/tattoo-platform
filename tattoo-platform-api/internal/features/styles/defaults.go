package styles

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/rls"
)

// defaultKeys are the message keys of the default styles, in the order they are inserted.
var defaultKeys = []string{
	"styles.default.fineline",
	"styles.default.blackwork",
	"styles.default.realism",
	"styles.default.old_school",
	"styles.default.neo_traditional",
	"styles.default.japanese",
	"styles.default.greek_mythology",
	"styles.default.roman",
	"styles.default.freestyle",
	"styles.default.lettering",
}

// DefaultNames are the style names a studio starts with, in locale, or pt-PT for a locale
// the app does not have. Every catalogue has every key (TestMessageKeyParity in i18n), so
// a name is never empty in practice; an empty one is skipped rather than stored.
func DefaultNames(locale string) []string {
	out := make([]string, 0, len(defaultKeys))
	for _, k := range defaultKeys {
		if s, err := i18n.Message(locale, k); err == nil && s != "" {
			out = append(out, s)
		}
	}
	return out
}

// photoKeys are the message keys of the Tipo values a studio starts with, in order.
var photoKeys = []string{
	"styles.photo.healed",
	"styles.photo.fresh",
	"styles.photo.flash",
	"styles.photo.sketch",
}

// EnsureDefaultGroups gives a studio the default tag groups it lacks, named in locale, in
// one transaction as the system scope. Archived groups count as groups. What it does depends
// on the groups the studio has:
//   - none: it creates Estilo (post), Assunto (post) and Tipo (photo), moves each ungrouped
//     value into Assunto when its name is, exactly, the locale name of the Greek mythology or
//     Roman default, and into Estilo otherwise, and adds the Animals default to Assunto and
//     the four photo values to Tipo;
//   - some, but no photo group: it adds only the photo group, after them, with its four
//     values. The studio's own groups and its ungrouped values stay as they are;
//   - a photo group: nothing, so a re-run changes nothing.
//
// Group names are unique per studio ignoring case. When Tipo is taken the photo group takes a
// second name, and when that is taken too the error names both and nothing is written. A
// default value whose name the studio already uses, in any group and any case, is not added:
// skipped lists those names. cmd/create-studio and cmd/seed call it.
func (s *Service) EnsureDefaultGroups(ctx context.Context, tenantID uuid.UUID, locale string) ([]string, error) {
	var skipped []string
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		skipped = nil
		groups, err := q.ListStyleGroups(ctx)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(groups, func(g sqlc.StyleGroup) bool { return g.Target == TargetPhoto }) {
			return nil
		}
		photoName, err := photoGroupName(locale, groups)
		if err != nil {
			return err
		}
		values, err := q.ListStyles(ctx)
		if err != nil {
			return err
		}
		position := 0 // the photo group's: after every other group
		for i := range groups {
			position = max(position, int(groups[i].Position)+1)
		}
		if len(groups) == 0 {
			taken, err := createPostGroups(ctx, q, tenantID, locale, values)
			if err != nil {
				return err
			}
			skipped = append(skipped, taken...)
			position = 2 // after the two just created
		}
		photo, err := q.CreateStyleGroup(ctx, sqlc.CreateStyleGroupParams{
			TenantID: tenantID, Name: photoName, Target: TargetPhoto, Position: int16(min(position, maxPosition)),
		})
		if err != nil {
			return err
		}
		taken, err := addValues(ctx, q, tenantID, locale, photo.ID, 0, photoKeys, values)
		skipped = append(skipped, taken...)
		return err
	})
	return skipped, wrap("ensure default groups", err)
}

// photoGroupName is the photo group's name in locale: the first of its two that none of
// groups has, ignoring case.
func photoGroupName(locale string, groups []sqlc.StyleGroup) (string, error) {
	var tried []string
	for _, key := range []string{"styles.group.photo", "styles.group.photo_alt"} {
		name, err := message(locale, key)
		if err != nil {
			return "", err
		}
		if !slices.ContainsFunc(groups, func(g sqlc.StyleGroup) bool { return strings.EqualFold(g.Name, name) }) {
			return name, nil
		}
		tried = append(tried, strconv.Quote(name))
	}
	return "", fmt.Errorf("the studio's own groups already use both names of the photo group, %s: rename one of them first", strings.Join(tried, " and "))
}

// createPostGroups creates Estilo and Assunto in a studio with no group, places its values in
// them and adds the Animals default. It returns the default names that were taken.
func createPostGroups(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, locale string, values []sqlc.Style) ([]string, error) {
	var ids [2]uuid.UUID // Estilo, Assunto
	for i, key := range []string{"styles.group.style", "styles.group.subject"} {
		name, err := message(locale, key)
		if err != nil {
			return nil, err
		}
		row, err := q.CreateStyleGroup(ctx, sqlc.CreateStyleGroupParams{TenantID: tenantID, Name: name, Target: TargetPost, Position: int16(i)})
		if err != nil {
			return nil, err
		}
		ids[i] = row.ID
	}
	subjects := map[string]bool{}
	for _, key := range []string{"styles.default.greek_mythology", "styles.default.roman"} {
		name, err := message(locale, key)
		if err != nil {
			return nil, err
		}
		subjects[name] = true
	}
	var next [2]int16
	for i := range values {
		in := 0
		if subjects[values[i].Name] {
			in = 1
		}
		if _, err := q.MoveStyle(ctx, sqlc.MoveStyleParams{ID: values[i].ID, GroupID: &ids[in], Position: next[in]}); err != nil {
			return nil, err
		}
		next[in]++
	}
	return addValues(ctx, q, tenantID, locale, ids[1], next[1], []string{"styles.default.animals"}, values)
}

// addValues adds the defaults of keys to group from position next on. One whose name is among
// values, ignoring case, is left out and returned: styles_name is per studio, across groups.
func addValues(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, locale string, group uuid.UUID, next int16, keys []string, values []sqlc.Style) ([]string, error) {
	var taken []string
	for _, key := range keys {
		name, err := message(locale, key)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(values, func(v sqlc.Style) bool { return strings.EqualFold(v.Name, name) }) {
			taken = append(taken, name)
			continue
		}
		if _, err := q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: tenantID, Name: name, Position: next, GroupID: &group}); err != nil {
			return nil, err
		}
		next++
	}
	return taken, nil
}

// message is the text of key in locale; an empty one is an error, since it becomes a name.
func message(locale, key string) (string, error) {
	v, err := i18n.Message(locale, key)
	if err == nil && v == "" {
		err = errors.New("empty")
	}
	if err != nil {
		return "", fmt.Errorf("message %s: %w", key, err)
	}
	return v, nil
}
