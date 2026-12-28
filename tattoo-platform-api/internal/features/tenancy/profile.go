package tenancy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
)

// Profile limits (Phase 2a, Global Constraints).
const (
	maxName        = 80
	maxBio         = 600
	maxLinks       = 5
	maxWebsiteLink = 200
)

// Link kinds.
const (
	LinkInstagram = "instagram"
	LinkTikTok    = "tiktok"
	LinkWebsite   = "website"
	LinkEmail     = "email"
)

// tiktokHandle is a TikTok handle as stored: lowercased, without the @.
var tiktokHandle = regexp.MustCompile(`^[a-z0-9._]{2,24}$`)

var (
	// ErrInvalidName is a studio name that is blank, over 80 characters or not one line of
	// text.
	ErrInvalidName = fmt.Errorf("tenancy: a studio name is 1 to %d characters on one line", maxName)
	// ErrInvalidBio is a bio over 600 characters or with a control character other than a
	// line break.
	ErrInvalidBio = errors.New("tenancy: invalid bio")
	// ErrInvalidLinks is more than five links.
	ErrInvalidLinks = errors.New("tenancy: too many links")
	// ErrMediaNotFound is a logo or cover that is not a ready media of that kind in the
	// studio.
	ErrMediaNotFound = errors.New("tenancy: media not found")
	// ErrNotOwner is a profile save by anyone but the owner.
	ErrNotOwner = errors.New("tenancy: only the owner changes the profile")
)

// ErrInvalidLink is one link that is not a value of its kind, or of no known kind.
type ErrInvalidLink struct {
	Index  int
	Reason string
}

func (e ErrInvalidLink) Error() string {
	return fmt.Sprintf("links[%d]: %s", e.Index, e.Reason)
}

// Link is one of the studio's links, in stored form.
type Link struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Image is the studio's logo or cover: a ready media and its variants, smallest first.
type Image struct {
	MediaID       uuid.UUID
	Width, Height int // the upright original's size
	Variants      []media.Variant
	Alt           string // empty for a logo or cover, which stand for the studio
}

// Profile is the studio's public profile. A studio that never saved one has the empty
// profile: no bio, no links (never nil), no logo or cover (ruling 2).
type Profile struct {
	Bio         string
	Links       []Link
	Logo, Cover *Image
}

// ProfileInput is a profile save. A nil logo or cover clears it; a nil name keeps the
// studio's.
type ProfileInput struct {
	Name        *string
	Bio         string
	Links       []Link
	Logo, Cover *uuid.UUID
}

// GuestSpot is an announced guest spot as the public page lists it: dates are calendar
// days in the studio's time zone, both inclusive.
type GuestSpot struct {
	ArtistID         uuid.UUID
	Name             string
	StartsOn, EndsOn time.Time
}

// PublicPage is everything the public studio page shows about the studio itself.
type PublicPage struct {
	Studio
	Profile Profile
	// Cover is what the page leads with: the profile's cover, else the newest published
	// photo, else nil.
	Cover      *Image
	GuestSpots []GuestSpot // never nil
}

// PublicPage finds a studio by slug, with its profile and announced guest spots. A studio
// without a profile row has the empty profile.
func (s *Service) PublicPage(ctx context.Context, slug string) (PublicPage, error) {
	st, err := s.PublicStudio(ctx, slug)
	if err != nil {
		return PublicPage{}, err
	}
	page := PublicPage{Studio: st, GuestSpots: []GuestSpot{}}
	err = s.db.WithTenant(ctx, rls.System(st.ID), func(q *sqlc.Queries) error {
		var err error
		if page.Profile, err = readProfile(ctx, q, st.ID); err != nil {
			return err
		}
		if page.Cover, err = pageCover(ctx, q, st.ID, page.Profile); err != nil {
			return err
		}
		spots, err := q.ListAnnouncedGuestSpots(ctx, s.now())
		if err != nil {
			return err
		}
		for _, sp := range spots {
			page.GuestSpots = append(page.GuestSpots, GuestSpot{ArtistID: sp.UserID, Name: sp.GuestName, StartsOn: sp.StartsOn, EndsOn: sp.EndsOn})
		}
		return nil
	})
	if err != nil {
		return PublicPage{}, fmt.Errorf("tenancy: public page: %w", err)
	}
	return page, nil
}

// Profile is the caller's studio's profile, read in the caller's scope.
func (s *Service) Profile(ctx context.Context, p Principal) (Profile, error) {
	var out Profile
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		out, err = readProfile(ctx, q, p.TenantID)
		return err
	})
	if err != nil {
		return Profile{}, fmt.Errorf("tenancy: profile: %w", err)
	}
	return out, nil
}

// UpdateProfile replaces the owner's studio's profile; the first save creates it. The bio
// is trimmed and keeps its line breaks; links are stored in normal form. The logo and
// cover must be ready media of kind logo and cover in the studio. A name renames the
// studio in the same transaction; its slug stays.
func (s *Service) UpdateProfile(ctx context.Context, p Principal, in ProfileInput) (Profile, error) {
	if p.Role != string(rls.RoleOwner) {
		return Profile{}, ErrNotOwner
	}
	var name string
	if in.Name != nil {
		var err error
		if name, err = NormalizeName(*in.Name); err != nil {
			return Profile{}, err
		}
	}
	bio, err := normalizeBio(in.Bio)
	if err != nil {
		return Profile{}, err
	}
	links, err := normalizeLinks(in.Links)
	if err != nil {
		return Profile{}, err
	}
	raw, err := json.Marshal(links)
	if err != nil {
		return Profile{}, fmt.Errorf("tenancy: encode links: %w", err)
	}
	var out Profile
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		for _, m := range []struct {
			id   *uuid.UUID
			kind string
		}{{in.Logo, mediaKindLogo}, {in.Cover, mediaKindCover}} {
			if m.id == nil {
				continue
			}
			row, err := q.GetMedia(ctx, *m.id)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrMediaNotFound
			}
			if err != nil {
				return err
			}
			if row.Kind != m.kind || row.State != mediaStateReady {
				return ErrMediaNotFound
			}
		}
		if _, err := q.UpsertStudioProfile(ctx, sqlc.UpsertStudioProfileParams{
			TenantID: p.TenantID, Bio: bio, Links: raw, LogoMediaID: in.Logo, CoverMediaID: in.Cover,
		}); err != nil {
			return err
		}
		if in.Name != nil {
			if err := q.RenameTenant(ctx, sqlc.RenameTenantParams{Name: name, ID: p.TenantID}); err != nil {
				return err
			}
		}
		out, err = readProfile(ctx, q, p.TenantID)
		return err
	})
	if errors.Is(err, ErrMediaNotFound) {
		return Profile{}, err
	}
	if err != nil {
		return Profile{}, fmt.Errorf("tenancy: update profile: %w", err)
	}
	return out, nil
}

// Media kinds and the ready state, as the media table spells them.
const (
	mediaKindLogo   = "logo"
	mediaKindCover  = "cover"
	mediaStateReady = "ready"
)

// readProfile reads tenantID's profile inside q's transaction: the empty one when the
// studio has no row.
func readProfile(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) (Profile, error) {
	row, err := q.GetStudioProfile(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{Links: []Link{}}, nil
	}
	if err != nil {
		return Profile{}, err
	}
	out := Profile{Bio: row.Bio, Links: []Link{}}
	if err := json.Unmarshal(row.Links, &out.Links); err != nil {
		return Profile{}, fmt.Errorf("decode links: %w", err)
	}
	if out.Logo, err = readImage(ctx, q, row.LogoMediaID); err != nil {
		return Profile{}, err
	}
	if out.Cover, err = readImage(ctx, q, row.CoverMediaID); err != nil {
		return Profile{}, err
	}
	return out, nil
}

// pageCover is the photo tenantID's public page leads with. A studio that never chose a
// cover shows its newest work instead of an empty band.
func pageCover(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, pr Profile) (*Image, error) {
	if pr.Cover != nil {
		return pr.Cover, nil
	}
	photo, err := q.NewestPublishedPhoto(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // nothing published
	}
	if err != nil {
		return nil, err
	}
	img, err := readImage(ctx, q, &photo.MediaID)
	if img != nil {
		img.Alt = photo.Alt
	}
	return img, err
}

// readImage is media id as a profile image, or nil when id is nil or the media is not
// ready with variants (a save only takes ready media, and ready is final, so this is a
// guard).
func readImage(ctx context.Context, q *sqlc.Queries, id *uuid.UUID) (*Image, error) {
	if id == nil {
		return nil, nil //nolint:nilnil // no image
	}
	m, err := q.GetMedia(ctx, *id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // gone: the foreign key clears the column
	}
	if err != nil {
		return nil, err
	}
	if m.State != mediaStateReady || m.Width == nil || m.Height == nil || m.VariantFormat == nil || len(m.Widths) == 0 {
		return nil, nil //nolint:nilnil // nothing to show
	}
	return &Image{
		MediaID: m.ID, Width: int(*m.Width), Height: int(*m.Height),
		Variants: media.Variants(m.Widths, m.VariantWidths, m.VariantHeights, *m.VariantFormat),
	}, nil
}

// NormalizeName trims a studio's name. It is 1 to 80 characters of valid UTF-8 on one line,
// at least one of them visible. Mail puts it in the sender's name, so no control character.
func NormalizeName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) > maxName ||
		strings.ContainsFunc(name, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) }) ||
		!strings.ContainsFunc(name, func(r rune) bool { return unicode.IsGraphic(r) && !unicode.IsSpace(r) }) {
		return "", ErrInvalidName
	}
	return name, nil
}

// normalizeBio trims bio and turns CRLF into LF. It is at most 600 characters of valid
// UTF-8 with no control character but the line break.
func normalizeBio(bio string) (string, error) {
	bio = strings.TrimSpace(strings.ReplaceAll(bio, "\r\n", "\n"))
	if !utf8.ValidString(bio) || utf8.RuneCountInString(bio) > maxBio ||
		strings.ContainsFunc(bio, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) {
		return "", ErrInvalidBio
	}
	return bio, nil
}

// normalizeLinks returns links in stored form, or the first one that is not valid.
func normalizeLinks(links []Link) ([]Link, error) {
	if len(links) > maxLinks {
		return nil, ErrInvalidLinks
	}
	out := make([]Link, 0, len(links))
	for i, l := range links {
		v, reason := normalizeLink(l)
		if reason != "" {
			return nil, ErrInvalidLink{Index: i, Reason: reason}
		}
		out = append(out, Link{Kind: l.Kind, Value: v})
	}
	return out, nil
}

// normalizeLink is l's value in stored form, or why it is not valid.
func normalizeLink(l Link) (value, reason string) {
	switch l.Kind {
	case LinkInstagram:
		if v, ok := contact.NormalizeInstagram(l.Value); ok {
			return v, ""
		}
		return "", "not an Instagram handle"
	case LinkTikTok:
		v := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(l.Value), "@"))
		if tiktokHandle.MatchString(v) {
			return v, ""
		}
		return "", "not a TikTok handle"
	case LinkWebsite:
		v := strings.TrimSpace(l.Value)
		if validWebsite(v) {
			return v, ""
		}
		return "", "not an https:// address of at most 200 characters"
	case LinkEmail:
		if v, ok := contact.NormalizeEmail(l.Value); ok {
			return v, ""
		}
		return "", "not an email address"
	}
	return "", "unknown kind; use instagram, tiktok, website or email"
}

// validWebsite reports whether v is an https:// address with a host name, at most 200
// characters, with no space, control character or user info.
func validWebsite(v string) bool {
	if !utf8.ValidString(v) || utf8.RuneCountInString(v) > maxWebsiteLink || !strings.HasPrefix(strings.ToLower(v), "https://") ||
		strings.ContainsFunc(v, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return false
	}
	u, err := url.Parse(v)
	if err != nil || u.User != nil {
		return false
	}
	host := u.Hostname()
	return strings.Contains(host, ".") && !strings.HasPrefix(host, ".") && !strings.HasSuffix(host, ".")
}
