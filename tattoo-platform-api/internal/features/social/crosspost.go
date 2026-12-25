package social

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/imaging"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
)

const (
	// Instagram's limits on a caption.
	maxCaption  = 2200
	maxHashtags = 30
	maxMentions = 20
)

// The states of a cross-post (crossposts.state), and what the console sees of the first two.
const (
	stateQueued    = "queued"
	stateContainer = "container"
	statePublished = "published"
	stateFailed    = "failed"
	stateSending   = "sending"
)

// Codes of a Problem.
const (
	ProblemAspect = "aspect_unsupported" // too tall, too wide or too small
	ProblemMixed  = "aspect_mixed"       // loses too much in the shape of the first photo
)

// Problem is why Instagram would not take a post. It is an error too.
type Problem struct {
	Code    string
	MediaID uuid.UUID // the first photo it is about
}

func (p *Problem) Error() string { return "social: " + p.Code }

// Crosspost is what became of a post at an account.
type Crosspost struct {
	State       string // sending, published or failed
	Permalink   *string
	ErrorCode   *string
	RequestedAt time.Time
}

// Shape is a width to a height.
type Shape struct{ Width, Height int }

// View is a post as the console offers it to Instagram.
type View struct {
	Connection Connection
	Shape      *Shape     // how every photo is shown there; nil with a Problem
	Problem    *Problem   // nil when Instagram takes the photos
	Crosspost  *Crosspost // nil when it was not sent to the account connected now, or last
}

// GetCrosspost says whether a post can be sent, and what became of it. It never asks the
// platform.
func (s *Service) GetCrosspost(ctx context.Context, p tenancy.Principal, postID uuid.UUID) (View, error) {
	if p.Role != "owner" {
		return View{}, ErrOwnerOnly
	}
	var out View
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if _, err := getPost(ctx, q, postID); err != nil {
			return err
		}
		var err error
		out, _, err = s.view(ctx, q, p.TenantID, postID)
		return err
	})
	return out, wrap("get crosspost", err)
}

// CreateCrosspost sends a published post to the studio's account, once. One that failed may be
// sent again; when nobody knows whether it was published, that only asks what became of it.
func (s *Service) CreateCrosspost(ctx context.Context, p tenancy.Principal, postID uuid.UUID, caption string) (View, error) {
	if p.Role != "owner" {
		return View{}, ErrOwnerOnly
	}
	caption, ok := cleanCaption(caption)
	if !ok {
		return View{}, ErrInvalidCaption
	}
	var out View
	err := s.db.WithTenantJobs(ctx, p.Scope(), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		post, err := getPost(ctx, q, postID)
		if err != nil {
			return err
		}
		c, pub, err := s.stored(ctx, q, p.TenantID)
		if err != nil {
			return err
		}
		if err := usable(c, pub); err != nil {
			return err
		}
		view, ids, err := s.view(ctx, q, p.TenantID, postID)
		if err != nil {
			return err
		}
		if view.Crosspost != nil && view.Crosspost.State != stateFailed {
			return ErrAlreadySent
		}
		// Asking what became of it sends nothing new, so how the post is now does not matter.
		if view.Crosspost == nil || view.Crosspost.ErrorCode == nil || *view.Crosspost.ErrorCode != failCheck {
			if post.State != statePublished || len(ids) == 0 {
				return ErrPostNotPublished
			}
			if view.Problem != nil {
				return view.Problem
			}
		}
		id, err := q.CreateCrosspost(ctx, sqlc.CreateCrosspostParams{
			TenantID: p.TenantID, PostID: postID, ExternalID: *c.ExternalID, Caption: caption, MediaIds: orNone(ids), RequestedAt: s.now(),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrAlreadySent // by another request, just now
		}
		if err != nil {
			return err
		}
		if err := s.renditions.AskForRenditions(ctx, q, enq, p.TenantID, ids); err != nil {
			return err
		}
		if err := enq.Enqueue(ctx, PublishArgs{TenantID: p.TenantID, CrosspostID: id}, nil); err != nil {
			return err
		}
		out, _, err = s.view(ctx, q, p.TenantID, postID)
		return err
	})
	return out, wrap("create crosspost", err)
}

// orNone is ids, or one that is nobody's: a row holds at least one, and one that is only asked
// about keeps its own.
func orNone(ids []uuid.UUID) []uuid.UUID {
	if len(ids) == 0 {
		return []uuid.UUID{uuid.Nil}
	}
	return ids
}

func getPost(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (sqlc.Post, error) {
	post, err := q.GetPost(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.Post{}, ErrPostNotFound
	}
	return post, err
}

// view is a post as it is now, and its photos in order.
func (s *Service) view(ctx context.Context, q *sqlc.Queries, tenantID, postID uuid.UUID) (View, []uuid.UUID, error) {
	c, pub, err := s.stored(ctx, q, tenantID)
	if err != nil {
		return View{}, nil, err
	}
	out := View{Connection: toConnection(c, pub)}
	photos, err := q.ListPostMedia(ctx, []uuid.UUID{postID})
	if err != nil {
		return View{}, nil, err
	}
	ids := make([]uuid.UUID, 0, len(photos))
	for i := range photos {
		ids = append(ids, photos[i].MediaID)
	}
	out.Shape, out.Problem = fits(photos)
	if c == nil || c.ExternalID == nil {
		return out, ids, nil
	}
	row, err := q.GetPostCrosspost(ctx, sqlc.GetPostCrosspostParams{PostID: postID, ExternalID: *c.ExternalID})
	if errors.Is(err, pgx.ErrNoRows) {
		return out, ids, nil
	}
	if err != nil {
		return View{}, nil, err
	}
	out.Crosspost = &Crosspost{State: row.State, Permalink: row.Permalink, ErrorCode: row.ErrorCode, RequestedAt: row.RequestedAt}
	if row.State == stateQueued || row.State == stateContainer {
		out.Crosspost.State = stateSending
	}
	return out, ids, nil
}

// fits says at once whether Instagram takes the photos, and in what shape it shows them. It goes
// by the size of the largest variant, which the Instagram copy is made from.
func fits(photos []sqlc.ListPostMediaRow) (*Shape, *Problem) {
	var firstW, firstH int
	for i := range photos {
		w, h := largest(&photos[i])
		if !imaging.InstagramFits(w, h) {
			return nil, &Problem{Code: ProblemAspect, MediaID: photos[i].MediaID}
		}
		if i == 0 {
			firstW, firstH = w, h
		}
	}
	for i := range photos {
		if w, h := largest(&photos[i]); !imaging.InstagramFitsWith(firstW, firstH, w, h) {
			return nil, &Problem{Code: ProblemMixed, MediaID: photos[i].MediaID}
		}
	}
	if len(photos) == 0 {
		return nil, nil
	}
	w, h := imaging.InstagramShape(firstW, firstH)
	return &Shape{Width: w, Height: h}, nil
}

func largest(m *sqlc.ListPostMediaRow) (w, h int) {
	variants := media.Variants(m.Widths, m.VariantWidths, m.VariantHeights, "")
	if len(variants) == 0 {
		return 0, 0
	}
	v := variants[len(variants)-1]
	return v.Width, v.Height
}

var (
	hashtag = regexp.MustCompile(`#[\p{L}\p{N}_]`)
	mention = regexp.MustCompile(`(?:^|[^\p{L}\p{N}_.])@[\p{L}\p{N}_]`)
)

// cleanCaption is a caption in stored form: trimmed, its line breaks as "\n". ok is false for one
// over Instagram's limits, or with another control character.
func cleanCaption(caption string) (clean string, ok bool) {
	clean = strings.TrimSpace(strings.ReplaceAll(caption, "\r\n", "\n"))
	ok = utf8.ValidString(clean) && utf8.RuneCountInString(clean) <= maxCaption &&
		!strings.ContainsFunc(clean, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) &&
		len(hashtag.FindAllString(clean, -1)) <= maxHashtags && len(mention.FindAllString(clean, -1)) <= maxMentions
	return clean, ok
}
