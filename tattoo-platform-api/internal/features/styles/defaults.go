package styles

import (
	"context"
	"errors"
	"fmt"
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

// EnsureDefaultGroups gives a studio that has no group at all, archived ones included, the
// groups Estilo (post), Assunto (post) and Tipo (photo), named in locale, in one
// transaction as the system scope. It then:
//   - moves each ungrouped value into Assunto when its name is, exactly, the locale name of
//     the Greek mythology or Roman default, and into Estilo otherwise;
//   - adds the Animals default to Assunto and the four photo values to Tipo, each unless
//     the name is taken ignoring case (styles_name is per studio, across groups).
//
// skipped lists the default names that were taken. A studio with any group is left alone,
// so a re-run changes nothing and a value the old image writes later stays ungrouped.
// cmd/create-studio and cmd/seed call it.
func (s *Service) EnsureDefaultGroups(ctx context.Context, tenantID uuid.UUID, locale string) ([]string, error) {
	var skipped []string
	err := s.db.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		skipped = nil
		have, err := q.ListStyleGroups(ctx)
		if err != nil || len(have) > 0 {
			return err
		}
		msg := func(key string) (string, error) {
			v, err := i18n.Message(locale, key)
			if err != nil || v == "" {
				if err == nil {
					err = errors.New("empty")
				}
				return "", fmt.Errorf("message %s: %w", key, err)
			}
			return v, nil
		}
		type spec struct {
			key, target string
		}
		ids := map[string]uuid.UUID{}
		for i, g := range []spec{
			{"styles.group.style", TargetPost},
			{"styles.group.subject", TargetPost},
			{"styles.group.photo", TargetPhoto},
		} {
			name, err := msg(g.key)
			if err != nil {
				return err
			}
			row, err := q.CreateStyleGroup(ctx, sqlc.CreateStyleGroupParams{TenantID: tenantID, Name: name, Target: g.target, Position: int16(i)})
			if err != nil {
				return err
			}
			ids[g.key] = row.ID
		}
		subject := map[string]bool{}
		for _, k := range []string{"styles.default.greek_mythology", "styles.default.roman"} {
			if name, err := msg(k); err == nil {
				subject[name] = true
			}
		}
		all, err := q.ListStyles(ctx)
		if err != nil {
			return err
		}
		taken := map[string]bool{}
		next := map[string]int16{}
		for _, st := range all {
			taken[strings.ToLower(st.Name)] = true
		}
		for _, st := range all {
			if st.GroupID != nil {
				continue
			}
			key := "styles.group.style"
			if subject[st.Name] {
				key = "styles.group.subject"
			}
			gid := ids[key]
			if _, err := q.MoveStyle(ctx, sqlc.MoveStyleParams{ID: st.ID, GroupID: &gid, Position: next[key]}); err != nil {
				return err
			}
			next[key]++
		}
		add := func(groupKey, nameKey string) error {
			name, err := msg(nameKey)
			if err != nil {
				return err
			}
			if taken[strings.ToLower(name)] {
				skipped = append(skipped, name)
				return nil
			}
			gid := ids[groupKey]
			if _, err := q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: tenantID, Name: name, Position: next[groupKey], GroupID: &gid}); err != nil {
				return err
			}
			taken[strings.ToLower(name)] = true
			next[groupKey]++
			return nil
		}
		if err := add("styles.group.subject", "styles.default.animals"); err != nil {
			return err
		}
		for _, k := range photoKeys {
			if err := add("styles.group.photo", k); err != nil {
				return err
			}
		}
		return nil
	})
	return skipped, wrap("ensure default groups", err)
}
