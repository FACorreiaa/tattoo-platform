package social

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/requestid"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/secretbox"
	"tt-platform-api/internal/platform/vendorapi"
)

var (
	// ErrOwnerOnly means the caller is not the studio's owner.
	ErrOwnerOnly = errors.New("social: owner only")
	// ErrOff means the studio has no Instagram to connect to.
	ErrOff = errors.New("social: off")
	// ErrNotConnected means the studio has connected no account.
	ErrNotConnected = errors.New("social: not connected")
	// ErrNeedsReauth means the access is over and the owner must connect again.
	ErrNeedsReauth = errors.New("social: needs to connect again")
	// ErrPostNotFound means there is no such post in the studio.
	ErrPostNotFound = errors.New("social: post not found")
	// ErrPostNotPublished means the post is not on the studio's page, where Instagram would
	// fetch its photos.
	ErrPostNotPublished = errors.New("social: post not published")
	// ErrAlreadySent means the post was sent to this account, or is on its way.
	ErrAlreadySent = errors.New("social: already sent")
	// ErrInvalidCaption means a caption Instagram would not take.
	ErrInvalidCaption = errors.New("social: invalid caption")
)

const (
	platform = "instagram" // the one there is (social_connections.platform)

	statusOff          = "off"
	statusNone         = "none"
	statusPending      = "pending"
	statusActive       = "active"
	statusNeedsReauth  = "needs_reauth"
	statusDisconnected = "disconnected"

	// tokenPurpose is what a token is sealed for (secretbox.AAD).
	tokenPurpose = "social_token"
	// writeTimeout bounds a write of our own that does not hang on the request or the job.
	writeTimeout = 5 * time.Second
)

// Renditions makes the copies of photos that Instagram takes; portfolio has it.
type Renditions interface {
	// AskForRenditions queues the copy of each of ids that has none, in the caller's
	// transaction.
	AskForRenditions(ctx context.Context, q *sqlc.Queries, enq rls.Enqueuer, tenantID uuid.UUID, ids []uuid.UUID) error
}

// Config is what the accounts are connected with.
type Config struct {
	PublicBaseURL string // of the web app, where the platform sends the browser back to and fetches photos
	// Box seals the tokens. Without one no studio has Instagram.
	Box *secretbox.Box
	// Vendor is the real Instagram; nil when it is not configured.
	Vendor SocialPublisher
	// Fake serves every studio when FakeAll, in dev, and always those in FakeSlugs.
	Fake      SocialPublisher
	FakeAll   bool
	FakeSlugs []string
}

// provider is the Instagram the studio slug connects to; nil when it has none.
func (c Config) provider(slug string) SocialPublisher {
	switch {
	case c.Box == nil:
		return nil
	case c.FakeAll || slices.Contains(c.FakeSlugs, slug):
		return c.Fake
	default:
		return c.Vendor
	}
}

// Service connects a studio's Instagram account, one for each studio, and sends posts to it.
type Service struct {
	db         *rls.Runner
	mail       mailer.Mailer
	renditions Renditions
	now        func() time.Time
	cfg        Config
}

// NewService returns a Service on r, which must have a job inserter (rls.Runner.WithJobs).
// now is the clock; production passes time.Now. mail takes the mail that asks the owners to
// connect again.
func NewService(r *rls.Runner, now func() time.Time, mail mailer.Mailer, renditions Renditions, cfg Config) *Service {
	cfg.PublicBaseURL = strings.TrimSuffix(cfg.PublicBaseURL, "/")
	return &Service{db: r, mail: mail, renditions: renditions, now: now, cfg: cfg}
}

// Connection is a studio's account, as it is stored.
type Connection struct {
	Status   string  // off, none, active or needs_reauth
	Username *string // nil when it is not known
}

// Get returns the studio's connection. It never asks the platform.
func (s *Service) Get(ctx context.Context, p tenancy.Principal) (Connection, error) {
	if p.Role != "owner" {
		return Connection{}, ErrOwnerOnly
	}
	var out Connection
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		c, pub, err := s.stored(ctx, q, p.TenantID)
		out = toConnection(c, pub)
		return err
	})
	return out, wrap("get", err)
}

// Disconnect forgets the token. The row stays with whose account it was, and so do the
// crossposts: the same account connected again gets no post twice. The platform has no way to end
// the access from here; its owner removes the app in Instagram's settings.
func (s *Service) Disconnect(ctx context.Context, p tenancy.Principal) error {
	if p.Role != "owner" {
		return ErrOwnerOnly
	}
	return wrap("disconnect", s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		return q.DisconnectSocial(ctx, platform)
	}))
}

// stored is the studio's connection, nil if it has none, and the Instagram it connects to, nil
// if it has none.
func (s *Service) stored(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) (*sqlc.SocialConnection, SocialPublisher, error) {
	slug, err := q.GetTenantSlug(ctx, tenantID)
	if err != nil {
		return nil, nil, err
	}
	pub := s.cfg.provider(slug)
	c, err := q.GetSocialConnection(ctx, platform)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, pub, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return &c, pub, nil
}

func toConnection(c *sqlc.SocialConnection, pub SocialPublisher) Connection {
	switch {
	case pub == nil:
		return Connection{Status: statusOff}
	case c == nil:
		return Connection{Status: statusNone}
	case c.Status == statusPending || c.Status == statusDisconnected:
		return Connection{Status: statusNone, Username: c.Username}
	}
	return Connection{Status: c.Status, Username: c.Username}
}

// usable says whether a stored connection works, as far as the row says.
func usable(c *sqlc.SocialConnection, pub SocialPublisher) error {
	switch {
	case pub == nil:
		return ErrOff
	case c == nil || c.Status == statusPending || c.Status == statusDisconnected:
		return ErrNotConnected
	case c.Status == statusNeedsReauth:
		return ErrNeedsReauth
	}
	return nil
}

// access is an active connection with its token opened. No two seals of a token are alike, so
// sealed says which token this is.
type access struct {
	pub      SocialPublisher
	account  Account
	tenantID uuid.UUID
	id       uuid.UUID
	sealed   []byte
}

// errChanged means another token was stored while the platform was asked. What it answered may be
// about another account, so it counts for nothing and everything is asked again.
var errChanged = &vendorapi.RetryAfterError{After: time.Second}

// open opens the token of a connection, outside any transaction. When it does not open, or its
// time is over, the connection becomes needs_reauth and the answer is ErrNeedsReauth.
func (s *Service) open(ctx context.Context, c *sqlc.SocialConnection, pub SocialPublisher) (access, error) {
	if err := usable(c, pub); err != nil {
		return access{}, err
	}
	a := access{pub: pub, tenantID: c.TenantID, id: c.ID, sealed: c.TokenSealed, account: Account{UserID: *c.ExternalID}}
	if c.Username != nil {
		a.account.Username = *c.Username
	}
	tok, err := s.openToken(c)
	if err != nil {
		// A lost or changed key does not come back by trying again.
		slog.WarnContext(ctx, "instagram token does not open", "tenant_id", c.TenantID, "connection_id", c.ID)
		return access{}, s.over(ctx, a)
	}
	a.account.Token = tok
	if !s.now().Before(tok.ExpiresAt) {
		return access{}, s.over(ctx, a)
	}
	return a, nil
}

// over marks a's connection as needing to be connected again, with a mail to the owners, and
// answers ErrNeedsReauth. When a's token is no longer the one stored it changes nothing and
// answers errChanged: the newer one gets its turn.
func (s *Service) over(ctx context.Context, a access) error {
	broken := false
	err := s.db.WithTenantJobs(ctx, rls.System(a.tenantID), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		n, err := q.BreakSocialConnection(ctx, sqlc.BreakSocialConnectionParams{ID: a.id, Used: a.sealed})
		if err != nil || n == 0 {
			return err
		}
		broken = true
		return enq.Enqueue(ctx, ReconnectMailArgs{TenantID: a.tenantID, ConnectionID: a.id}, nil)
	})
	switch {
	case err != nil:
		return err
	case broken:
		return ErrNeedsReauth
	}
	return errChanged
}

// storedToken is a Token as it is sealed; its times are columns. Its names stay as they are:
// tokens are stored with them.
type storedToken struct {
	Access string   `json:"access"`
	Scopes []string `json:"scopes"`
}

func (s *Service) sealToken(t Token, tenantID, connectionID uuid.UUID) ([]byte, error) {
	raw, err := json.Marshal(storedToken{Access: t.Access, Scopes: t.Scopes})
	if err != nil {
		return nil, fmt.Errorf("seal token: %w", err)
	}
	return s.cfg.Box.Seal(raw, secretbox.AAD(tokenPurpose, tenantID, connectionID)), nil
}

func (s *Service) openToken(c *sqlc.SocialConnection) (Token, error) {
	raw, err := s.cfg.Box.Open(c.TokenSealed, secretbox.AAD(tokenPurpose, c.TenantID, c.ID))
	if err != nil {
		return Token{}, err
	}
	var t storedToken
	if json.Unmarshal(raw, &t) != nil {
		return Token{}, secretbox.ErrOpen // the JSON error could quote the token
	}
	return Token{Access: t.Access, Scopes: t.Scopes, IssuedAt: *c.IssuedAt, ExpiresAt: *c.ExpiresAt}, nil
}

// vendorCode names a failure of the platform for the log, in our words; "" for any other error.
func vendorCode(err error) string {
	var (
		permanent *vendorapi.PermanentError
		later     *vendorapi.RetryAfterError
	)
	switch {
	case errors.As(err, &permanent):
		return permanent.Code
	case errors.As(err, &later):
		return "retry_after"
	case errors.Is(err, vendorapi.ErrReconnect):
		return "access_over"
	default:
		return ""
	}
}

// logVendor logs that the platform failed, and never what an unknown error says: the adapters
// promise that theirs hold no secret, and this keeps it so whatever they do.
func logVendor(ctx context.Context, msg string, tenantID uuid.UUID, err error, more ...any) {
	slog.WarnContext(ctx, msg, append([]any{"request_id", requestid.From(ctx), "tenant_id", tenantID, "code", cmp.Or(vendorCode(err), "unknown")}, more...)...)
}

// wrap adds the operation to an error; errors.Is still finds the refusals.
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("social: %s: %w", op, err)
}
