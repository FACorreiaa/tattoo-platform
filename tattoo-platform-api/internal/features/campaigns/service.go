// Package campaigns owns campaigns: a message a member composes once for an audience of
// VIP tiers, sent as one personal message per client (planning decision 9, spec "VIP +
// campaigns"). Email messages are sent by a job; WhatsApp messages wait in a queue until a
// member opens each wa.me link and marks it sent or skipped.
//
// A client is in a send only with current granted consent for the channel and an email or
// phone for it. Features do not import each other, so the audience, the current consent
// and the tiers are read through the shared queries (db/queries/campaigns.sql, vip.sql),
// never through the vip or consent packages.
//
// Campaigns are staff only: the access guard refuses guests, and both tables deny them in
// Postgres. Every read and write runs in the caller's scope: "not found" also means "not
// this studio's".
package campaigns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"golang.org/x/time/rate"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/jobs"
	"tt-platform-api/internal/platform/mailer"
	"tt-platform-api/internal/platform/rls"
	// Aliased: this package's placeholder pattern is already called token.
	tokens "tt-platform-api/internal/platform/token"
)

// Kind is what a campaign is for.
type Kind string

// The kinds, as the CHECK in 00013_campaigns.sql.
const (
	KindPromo         Kind = "promo"
	KindPromoReminder Kind = "promo_reminder"
	KindNewPost       Kind = "new_post"
	KindGuestSpot     Kind = "guest_spot"
)

var kinds = []Kind{KindPromo, KindPromoReminder, KindNewPost, KindGuestSpot}

// Channel is how a campaign reaches clients.
type Channel string

// The channels, as the CHECK in 00013_campaigns.sql.
const (
	ChannelEmail    Channel = "email"
	ChannelWhatsApp Channel = "whatsapp"
)

// Status is where a campaign is: a draft, or sent (once, for good).
type Status string

// The statuses, as the CHECK in 00013_campaigns.sql.
const (
	StatusDraft Status = "draft"
	StatusSent  Status = "sent"
)

// The message statuses a member may set on a queued WhatsApp message.
const (
	MessageSent    = "sent"
	MessageSkipped = "skipped"
)

// spotConfirmed is the guest spot status a guest_spot campaign needs.
const spotConfirmed = "confirmed"

// The limits of a campaign's fields, in characters after trimming, as the CHECKs in
// 00013_campaigns.sql.
const (
	maxName    = 80
	maxSubject = 200
	maxBody    = 2000
	maxLink    = 2000
)

var (
	// ErrNotFound means the caller's studio has no such campaign.
	ErrNotFound = errors.New("campaigns: campaign not found")
	// ErrMessageNotFound means the caller's studio has no such message.
	ErrMessageNotFound = errors.New("campaigns: message not found")
	// ErrAlreadySent means a send or an edit of a campaign that is sent already.
	ErrAlreadySent = errors.New("campaigns: campaign already sent")
	// ErrMessageNotQueued means marking a message that is not a queued WhatsApp message.
	ErrMessageNotQueued = errors.New("campaigns: message not queued")
	// ErrConsentWithdrawn means marking sent a queued WhatsApp message whose client no
	// longer has current granted WhatsApp consent.
	ErrConsentWithdrawn = errors.New("campaigns: consent withdrawn")
	// ErrBadKind means a kind that is not one of the four.
	ErrBadKind = errors.New("campaigns: bad kind")
	// ErrBadChannel means a channel that is not email or whatsapp.
	ErrBadChannel = errors.New("campaigns: bad channel")
	// ErrBadName means a name that is not 1 to 80 characters after trimming, or has
	// control characters.
	ErrBadName = errors.New("campaigns: bad name")
	// ErrBadSubject means an email campaign without a subject, or one over 200
	// characters or with control characters.
	ErrBadSubject = errors.New("campaigns: bad subject")
	// ErrBadBody means a body that is blank, over 2000 characters, or has control
	// characters other than line breaks and tabs.
	ErrBadBody = errors.New("campaigns: bad body")
	// ErrBadLink means a link that is not an https URL with a host.
	ErrBadLink = errors.New("campaigns: bad link")
	// ErrBadAudience means no tier and not untiered, or a tier the studio does not have.
	ErrBadAudience = errors.New("campaigns: bad audience")
	// ErrBadMessageStatus means marking a message other than sent or skipped.
	ErrBadMessageStatus = errors.New("campaigns: bad message status")
)

// Audience is who a campaign is for: clients holding one of TierIDs, and with
// IncludeUntiered the clients with no tier.
type Audience struct {
	TierIDs         []uuid.UUID
	IncludeUntiered bool
}

// audienceJSON is how campaigns.audience stores an Audience.
type audienceJSON struct {
	TierIDs         []uuid.UUID `json:"tierIds"`
	IncludeUntiered bool        `json:"includeUntiered"`
}

// Spot is the guest spot a guest_spot campaign announces.
type Spot struct {
	ID        uuid.UUID
	GuestName string
	StartsOn  time.Time
	EndsOn    time.Time
	Status    string
	Announce  bool
}

// Campaign is a campaign as stored. Subject is empty for WhatsApp and LinkURL when there is
// none. Spot is the spot GuestSpotID names, loaded when the service validates or renders
// the campaign; nil otherwise, and when the studio has no such spot.
type Campaign struct {
	ID          uuid.UUID
	Kind        Kind
	Channel     Channel
	Name        string
	Audience    Audience
	Subject     string
	Body        string
	GuestSpotID *uuid.UUID
	LinkURL     string
	Status      Status
	CreatedAt   time.Time
	SentAt      *time.Time
	Spot        *Spot
	// zeroDiscount is whether a tier of the audience, as stored when prepare read the
	// tiers, gives 0%. Set by prepare; a tier that no longer exists does not count.
	zeroDiscount bool
}

// Counts is how many of a campaign's messages are in each status.
type Counts struct {
	Queued, Sent, Skipped, Failed int
}

// CampaignWithCounts is a campaign and its message counts.
type CampaignWithCounts struct {
	Campaign
	Counts Counts
}

// Input is a campaign as a member composes it. Name, Subject, Body and LinkURL are
// trimmed. Subject is ignored for WhatsApp and GuestSpotID for every kind but guest_spot.
type Input struct {
	Kind        string
	Channel     string
	Name        string
	Audience    Audience
	Subject     string
	Body        string
	GuestSpotID *uuid.UUID
	LinkURL     string
}

// Template is a campaign's starting text. Subject is empty for WhatsApp.
type Template struct {
	Subject, Body string
}

// RenderedMessage is a campaign's message as one client gets it. Subject is empty for
// WhatsApp, WaLink for email.
type RenderedMessage struct {
	ClientID   uuid.UUID
	ClientName string
	Subject    string
	Body       string
	WaLink     string
}

// Excluded counts the clients in the audience a send would not reach: NoConsent without
// current granted consent for the channel (whatever their contact), NoContact with consent
// but no email or phone for it.
type Excluded struct {
	NoConsent, NoContact int
}

// Preview is who a send would reach now. Sample is the first eligible client's message by
// name, nil when nobody is eligible. MissingTierIDs are tiers the audience names that the
// studio no longer has (never nil).
type Preview struct {
	Eligible       int
	Excluded       Excluded
	Sample         *RenderedMessage
	MissingTierIDs []uuid.UUID
}

// Message is a queued WhatsApp message.
type Message struct {
	ID         uuid.UUID
	ClientID   uuid.UUID
	ClientName string
	Status     string
	Body       string
	WaLink     string
	Phone      string // the client's phone, E.164; empty when they have none
}

// SendCampaignEmailArgs sends one campaign email message. Send enqueues one per email
// message, in the transaction that writes it; the worker is in jobs.go.
type SendCampaignEmailArgs struct {
	TenantID  uuid.UUID
	MessageID uuid.UUID
}

// Kind implements river.JobArgs.
func (SendCampaignEmailArgs) Kind() string { return "send_campaign_email" }

// InsertOpts puts campaign emails on the studio mail queue. The last of the five attempts
// marks the message failed.
func (SendCampaignEmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueEmail, MaxAttempts: sendCampaignEmailAttempts}
}

// Config is what the campaign email job needs from the environment.
type Config struct {
	// PublicBaseURL is the web app's origin (PUBLIC_BASE_URL), for the unsubscribe links.
	PublicBaseURL string
	// EmailInterval is the least time between two campaign emails of this Service; 0 does
	// not pace them.
	EmailInterval time.Duration
}

// Service manages campaigns through an rls.Runner, never a pool. The runner must have a
// job inserter (rls.Runner.WithJobs). mail sends the campaign emails, from the workers of
// AddWorkers.
type Service struct {
	db   *rls.Runner
	mail mailer.Mailer
	cfg  Config
	pace *rate.Limiter // one campaign email per cfg.EmailInterval
}

// NewService returns a Service on db that sends campaign emails through mail.
func NewService(db *rls.Runner, mail mailer.Mailer, cfg Config) *Service {
	cfg.PublicBaseURL = strings.TrimRight(cfg.PublicBaseURL, "/")
	// rate.Every(0) is no limit.
	return &Service{db: db, mail: mail, cfg: cfg, pace: rate.NewLimiter(rate.Every(cfg.EmailInterval), 1)}
}

// Defaults returns the starting text of a kind and channel in the studio's default locale.
func (s *Service) Defaults(ctx context.Context, p tenancy.Principal, kind, channel string) (Template, error) {
	k, ch, err := parseKindChannel(kind, channel)
	if err != nil {
		return Template{}, err
	}
	var locale string
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		st, err := q.GetCampaignStudio(ctx, p.TenantID)
		locale = st.DefaultLocale
		return err
	})
	if err != nil {
		return Template{}, wrap("defaults", err)
	}
	t, err := defaultTemplate(locale, k, ch)
	return t, wrap("defaults", err)
}

// Create saves a draft.
func (s *Service) Create(ctx context.Context, p tenancy.Principal, in Input) (Campaign, error) {
	c, err := in.campaign()
	if err != nil {
		return Campaign{}, err
	}
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if _, err := prepare(ctx, q, &c, true); err != nil {
			return err
		}
		params, err := insertParams(p, &c)
		if err != nil {
			return err
		}
		row, err := q.InsertCampaign(ctx, params)
		if err != nil {
			return err
		}
		spot := c.Spot
		if c, err = fromRow(&row); err != nil {
			return err
		}
		c.Spot = spot
		return nil
	})
	if err != nil {
		return Campaign{}, wrap("create", err)
	}
	return c, nil
}

// Update replaces a draft's fields. A sent campaign is ErrAlreadySent.
func (s *Service) Update(ctx context.Context, p tenancy.Principal, id uuid.UUID, in Input) (Campaign, error) {
	c, err := in.campaign()
	if err != nil {
		return Campaign{}, err
	}
	err = s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		cur, err := q.GetCampaign(ctx, id)
		if err != nil {
			return notFound(err, ErrNotFound)
		}
		if Status(cur.Status) == StatusSent {
			return ErrAlreadySent
		}
		if _, err := prepare(ctx, q, &c, true); err != nil {
			return err
		}
		params, err := insertParams(p, &c)
		if err != nil {
			return err
		}
		row, err := q.UpdateCampaignDraft(ctx, sqlc.UpdateCampaignDraftParams{
			ID: id, Kind: params.Kind, Channel: params.Channel, Name: params.Name, Audience: params.Audience,
			Subject: params.Subject, Body: params.Body, GuestSpotID: params.GuestSpotID, LinkUrl: params.LinkUrl,
		})
		if err != nil {
			// Sent between the read and the update.
			return notFound(err, ErrAlreadySent)
		}
		spot := c.Spot
		if c, err = fromRow(&row); err != nil {
			return err
		}
		c.Spot = spot
		return nil
	})
	if err != nil {
		return Campaign{}, wrap("update", err)
	}
	return c, nil
}

// Get returns a campaign with its message counts.
func (s *Service) Get(ctx context.Context, p tenancy.Principal, id uuid.UUID) (CampaignWithCounts, error) {
	var out CampaignWithCounts
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		var err error
		out, err = getWithCounts(ctx, q, id)
		return err
	})
	if err != nil {
		return CampaignWithCounts{}, wrap("get", err)
	}
	return out, nil
}

// List returns the studio's campaigns, newest first, with their message counts.
func (s *Service) List(ctx context.Context, p tenancy.Principal) ([]CampaignWithCounts, error) {
	var out []CampaignWithCounts
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		rows, err := q.ListCampaignsWithCounts(ctx)
		if err != nil {
			return err
		}
		out = make([]CampaignWithCounts, 0, len(rows))
		for i := range rows {
			c, err := fromRow(&rows[i].Campaign)
			if err != nil {
				return err
			}
			out = append(out, CampaignWithCounts{Campaign: c, Counts: Counts{
				Queued: int(rows[i].Queued), Sent: int(rows[i].Sent), Skipped: int(rows[i].Skipped), Failed: int(rows[i].Failed),
			}})
		}
		return nil
	})
	if err != nil {
		return nil, wrap("list", err)
	}
	return out, nil
}

// Preview counts who a send would reach now, as Send would decide it, and renders the
// first eligible client's message. Tiers the audience names that no longer exist are
// ignored and listed. A guest_spot campaign whose spot can no longer be announced is
// ErrSpotNotAnnounceable, as Send would be.
func (s *Service) Preview(ctx context.Context, p tenancy.Principal, id uuid.UUID) (Preview, error) {
	var out Preview
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		row, err := q.GetCampaign(ctx, id)
		if err != nil {
			return notFound(err, ErrNotFound)
		}
		c, err := fromRow(&row)
		if err != nil {
			return err
		}
		if out.MissingTierIDs, err = prepare(ctx, q, &c, false); err != nil {
			return err
		}
		r, err := newRenderer(ctx, q, p.TenantID, &c)
		if err != nil {
			return err
		}
		clients, err := audienceOf(ctx, q, &c)
		if err != nil {
			return err
		}
		for i := range clients {
			switch reach(c.Channel, &clients[i]) {
			case noConsent:
				out.Excluded.NoConsent++
			case noContact:
				out.Excluded.NoContact++
			default:
				out.Eligible++
				if out.Sample == nil {
					m, err := r.render(&clients[i])
					if err != nil {
						return err
					}
					if usesPage(m.Body) {
						m.WaLink = ""
					}
					out.Sample = &m
				}
			}
		}
		return nil
	})
	if err != nil {
		return Preview{}, wrap("preview", err)
	}
	return out, nil
}

// Send sends a draft, in one transaction: it becomes sent, every eligible client gets a
// rendered message, and each email message gets a send_campaign_email job. WhatsApp
// messages wait, queued, with their wa.me link. A second send, concurrent or not, is
// ErrAlreadySent and writes nothing. Sending to nobody is allowed.
func (s *Service) Send(ctx context.Context, p tenancy.Principal, id uuid.UUID) (CampaignWithCounts, error) {
	var out CampaignWithCounts
	err := s.db.WithTenantJobs(ctx, p.Scope(), func(q *sqlc.Queries, enq rls.Enqueuer) error {
		// First, so that its row lock makes a concurrent send wait and then find no draft.
		row, err := q.MarkCampaignSent(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			if _, err := q.GetCampaign(ctx, id); err != nil {
				return notFound(err, ErrNotFound)
			}
			return ErrAlreadySent
		}
		if err != nil {
			return err
		}
		c, err := fromRow(&row)
		if err != nil {
			return err
		}
		// The spot may have been cancelled since the draft was saved.
		if _, err := prepare(ctx, q, &c, false); err != nil {
			return err
		}
		r, err := newRenderer(ctx, q, p.TenantID, &c)
		if err != nil {
			return err
		}
		clients, err := audienceOf(ctx, q, &c)
		if err != nil {
			return err
		}
		for i := range clients {
			if reach(c.Channel, &clients[i]) != eligible {
				continue
			}
			m, err := r.render(&clients[i])
			if err != nil {
				return err
			}
			msgID, err := q.InsertCampaignMessage(ctx, sqlc.InsertCampaignMessageParams{
				TenantID: p.TenantID, CampaignID: c.ID, ClientID: m.ClientID, Channel: string(c.Channel),
				Subject: optional(m.Subject), Body: m.Body, WaLink: optional(m.WaLink),
			})
			if err != nil {
				return err
			}
			if c.Channel == ChannelEmail {
				if err := enq.Enqueue(ctx, SendCampaignEmailArgs{TenantID: p.TenantID, MessageID: msgID}, nil); err != nil {
					return err
				}
			}
		}
		out, err = getWithCounts(ctx, q, id)
		return err
	})
	if err != nil {
		return CampaignWithCounts{}, wrap("send", err)
	}
	return out, nil
}

// Queue returns a campaign's queued WhatsApp messages by client name, then id, leaving out
// clients who no longer have current granted WhatsApp consent: the queue is worked by
// hand, maybe days after the send. Their messages stay queued and come back if consent is
// granted again. An email campaign's queue is empty.
func (s *Service) Queue(ctx context.Context, p tenancy.Principal, id uuid.UUID) ([]Message, error) {
	var out []Message
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if _, err := q.GetCampaign(ctx, id); err != nil {
			return notFound(err, ErrNotFound)
		}
		rows, err := q.ListQueuedWhatsAppMessages(ctx, id)
		if err != nil {
			return err
		}
		out = make([]Message, 0, len(rows))
		for _, r := range rows {
			ok, err := consented(ctx, q, r.ClientID, ChannelWhatsApp)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			m := Message{ID: r.ID, ClientID: r.ClientID, ClientName: r.ClientName, Status: r.Status, Body: r.Body}
			if r.WaLink != nil && !usesPage(r.Body) {
				m.WaLink = *r.WaLink
			}
			if r.PhoneE164 != nil {
				m.Phone = *r.PhoneE164
			}
			out = append(out, m)
		}
		return nil
	})
	if err != nil {
		return nil, wrap("queue", err)
	}
	return out, nil
}

// MarkMessage marks a queued WhatsApp message sent or skipped. Any other status is
// ErrBadMessageStatus; a message the studio does not have is ErrMessageNotFound, and one
// that is not a queued WhatsApp message ErrMessageNotQueued. Marking sent a message whose
// client no longer has current granted WhatsApp consent is ErrConsentWithdrawn, and
// writes nothing; skipping it is allowed.
func (s *Service) MarkMessage(ctx context.Context, p tenancy.Principal, messageID uuid.UUID, status string) error {
	if status != MessageSent && status != MessageSkipped {
		return ErrBadMessageStatus
	}
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		m, err := q.LockCampaignMessage(ctx, messageID)
		if err != nil {
			return notFound(err, ErrMessageNotFound)
		}
		if Channel(m.Channel) != ChannelWhatsApp || m.Status != "queued" {
			return ErrMessageNotQueued
		}
		if status == MessageSent {
			ok, err := consented(ctx, q, m.ClientID, ChannelWhatsApp)
			if err != nil {
				return err
			}
			if !ok {
				return ErrConsentWithdrawn
			}
		}
		_, err = q.MarkWhatsAppMessage(ctx, sqlc.MarkWhatsAppMessageParams{ID: messageID, Status: status})
		return notFound(err, ErrMessageNotQueued)
	})
	return wrap("mark message", err)
}

// OpenMessage mints a fresh personal link for the client of a queued WhatsApp message and
// returns the wa.me link with the body typed in, {page} replaced by it. It does so on
// every call; the stored message keeps {page}, so no token is stored. A campaign the studio
// does not have is ErrNotFound; a message the studio does not have, or that belongs to
// another campaign, ErrMessageNotFound; one that is not a queued WhatsApp message
// ErrMessageNotQueued, and one whose client no longer has current granted WhatsApp
// consent ErrConsentWithdrawn. The last three mint nothing.
func (s *Service) OpenMessage(ctx context.Context, p tenancy.Principal, campaignID, messageID uuid.UUID) (string, error) {
	var link string
	err := s.db.WithTenant(ctx, p.Scope(), func(q *sqlc.Queries) error {
		if _, err := q.GetCampaign(ctx, campaignID); err != nil {
			return notFound(err, ErrNotFound)
		}
		m, err := q.GetCampaignMessageToOpen(ctx, sqlc.GetCampaignMessageToOpenParams{ID: messageID, CampaignID: campaignID})
		if err != nil {
			return notFound(err, ErrMessageNotFound)
		}
		if Channel(m.Channel) != ChannelWhatsApp || m.Status != "queued" || m.PhoneE164 == nil || *m.PhoneE164 == "" {
			return ErrMessageNotQueued
		}
		ok, err := consented(ctx, q, m.ClientID, ChannelWhatsApp)
		if err != nil {
			return err
		}
		if !ok {
			return ErrConsentWithdrawn
		}
		body := m.Body
		if usesPage(body) {
			// The message was read in this studio's scope, so the client is its own; the
			// client_links foreign key would refuse any other.
			raw, hash := tokens.New()
			if err := q.InsertClientLink(ctx, sqlc.InsertClientLinkParams{TokenHash: hash, StudioID: p.TenantID, ClientID: m.ClientID}); err != nil {
				return err
			}
			body = renderPage(body, s.cfg.PublicBaseURL+"/c/"+raw)
		}
		link = contact.WhatsAppLink(*m.PhoneE164, body)
		return nil
	})
	if err != nil {
		return "", wrap("open message", err)
	}
	return link, nil
}

// consented reports whether a client's current consent for ch is granted, by the shared
// CurrentClientConsent read (consent.sql). No record is no consent.
func consented(ctx context.Context, q *sqlc.Queries, clientID uuid.UUID, ch Channel) (bool, error) {
	c, err := q.CurrentClientConsent(ctx, sqlc.CurrentClientConsentParams{ClientID: clientID, Channel: string(ch)})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return false, nil
	case err != nil:
		return false, err
	}
	return c.Status == "granted", nil
}

// campaign checks the fields of in that need no database and returns the campaign they
// make, trimmed.
func (in Input) campaign() (Campaign, error) {
	kind, ch, err := parseKindChannel(in.Kind, in.Channel)
	if err != nil {
		return Campaign{}, err
	}
	c := Campaign{Kind: kind, Channel: ch, Status: StatusDraft}
	if c.Name = strings.TrimSpace(in.Name); !textBetween(c.Name, 1, maxName) || strings.ContainsFunc(c.Name, unicode.IsControl) {
		return Campaign{}, ErrBadName
	}
	if ch == ChannelEmail {
		c.Subject = strings.TrimSpace(in.Subject)
		if !textBetween(c.Subject, 1, maxSubject) || strings.ContainsFunc(c.Subject, unicode.IsControl) {
			return Campaign{}, ErrBadSubject
		}
	}
	if c.Body = strings.TrimSpace(in.Body); !textBetween(c.Body, 1, maxBody) || strings.ContainsFunc(c.Body, badBodyRune) {
		return Campaign{}, ErrBadBody
	}
	if c.LinkURL = strings.TrimSpace(in.LinkURL); c.LinkURL != "" && !validLink(c.LinkURL) {
		return Campaign{}, ErrBadLink
	}
	c.Audience = Audience{IncludeUntiered: in.Audience.IncludeUntiered, TierIDs: make([]uuid.UUID, 0, len(in.Audience.TierIDs))}
	for _, id := range in.Audience.TierIDs {
		if !slices.Contains(c.Audience.TierIDs, id) {
			c.Audience.TierIDs = append(c.Audience.TierIDs, id)
		}
	}
	if len(c.Audience.TierIDs) == 0 && !c.Audience.IncludeUntiered {
		return Campaign{}, ErrBadAudience
	}
	if kind == KindGuestSpot {
		c.GuestSpotID = in.GuestSpotID
	}
	return c, nil
}

func parseKindChannel(kind, channel string) (Kind, Channel, error) {
	k := Kind(kind)
	if !slices.Contains(kinds, k) {
		return "", "", ErrBadKind
	}
	ch := Channel(channel)
	if ch != ChannelEmail && ch != ChannelWhatsApp {
		return "", "", ErrBadChannel
	}
	return k, ch, nil
}

// textBetween reports whether s is UTF-8 of min to max characters, as Postgres length()
// counts them.
func textBetween(s string, minLen, maxLen int) bool {
	n := utf8.RuneCountInString(s)
	return utf8.ValidString(s) && n >= minLen && n <= maxLen
}

// badBodyRune is a control character other than a line break or a tab: a body has lines,
// but a NUL is refused by Postgres and the rest have no place in a message.
func badBodyRune(r rune) bool {
	return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
}

// validLink reports whether s is an https URL with a host and no spaces or control
// characters.
func validLink(s string) bool {
	if len(s) > maxLink || !strings.HasPrefix(s, "https://") || strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && u.Host != ""
}

// prepare reads what Validate needs and runs it: it loads c.Spot and checks the tiers. With
// strict (create, update) a tier the studio does not have is ErrBadAudience; otherwise
// (preview, send) it is returned among the missing tiers, which the audience ignores. A
// tier that gives 0% sets c.zeroDiscount, so {discount} is refused while one is in the
// audience; a missing tier reaches no one and does not count.
func prepare(ctx context.Context, q *sqlc.Queries, c *Campaign, strict bool) ([]uuid.UUID, error) {
	tiers, err := q.ListVipTiers(ctx)
	if err != nil {
		return nil, err
	}
	missing := []uuid.UUID{}
	c.zeroDiscount = false
	for _, id := range c.Audience.TierIDs {
		i := slices.IndexFunc(tiers, func(t sqlc.VipTier) bool { return t.ID == id })
		switch {
		case i < 0:
			missing = append(missing, id)
		case tiers[i].DiscountPct == 0:
			c.zeroDiscount = true
		}
	}
	if strict && len(missing) > 0 {
		return nil, ErrBadAudience
	}
	c.Spot = nil
	if c.Kind == KindGuestSpot && c.GuestSpotID != nil {
		sp, err := q.GetGuestSpot(ctx, *c.GuestSpotID)
		switch {
		case err == nil:
			c.Spot = &Spot{ID: sp.ID, GuestName: sp.GuestName, StartsOn: sp.StartsOn, EndsOn: sp.EndsOn, Status: sp.Status, Announce: sp.Announce}
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
	}
	return missing, Validate(*c)
}

// audienceOf returns every client in c's audience, by name.
func audienceOf(ctx context.Context, q *sqlc.Queries, c *Campaign) ([]sqlc.CampaignAudienceRow, error) {
	return q.CampaignAudience(ctx, sqlc.CampaignAudienceParams{
		Channel: string(c.Channel), TierIds: c.Audience.TierIDs, IncludeUntiered: c.Audience.IncludeUntiered,
	})
}

// reachability is whether a message reaches a client in the audience.
type reachability int

const (
	eligible reachability = iota
	noConsent
	noContact
)

// reach decides one client: no consent first, whatever the contact, then no contact.
func reach(ch Channel, r *sqlc.CampaignAudienceRow) reachability {
	if !r.Consented {
		return noConsent
	}
	contact := r.Email
	if ch == ChannelWhatsApp {
		contact = r.PhoneE164
	}
	if contact == nil || *contact == "" {
		return noContact
	}
	return eligible
}

// renderer renders a campaign for each client, with the values every client shares.
type renderer struct {
	c    *Campaign
	base Vars
}

func newRenderer(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID, c *Campaign) (renderer, error) {
	st, err := q.GetCampaignStudio(ctx, tenantID)
	if err != nil {
		return renderer{}, err
	}
	r := renderer{c: c, base: Vars{Studio: st.Name, Link: c.LinkURL, Page: pageKeep}}
	if c.Spot != nil {
		r.base.Guest = c.Spot.GuestName
		if r.base.Dates, err = formatDates(st.DefaultLocale, c.Spot.StartsOn, c.Spot.EndsOn); err != nil {
			return renderer{}, err
		}
	}
	return r, nil
}

// render renders the message of an eligible client.
func (r renderer) render(cl *sqlc.CampaignAudienceRow) (RenderedMessage, error) {
	v := r.base
	v.Name = cl.Name
	if cl.TierName != nil {
		v.Tier = *cl.TierName
	}
	if cl.DiscountPct != nil {
		v.Discount = int(*cl.DiscountPct)
	}
	m := RenderedMessage{ClientID: cl.ID, ClientName: cl.Name}
	var err error
	if r.c.Channel == ChannelEmail {
		if m.Subject, err = Render(r.c.Subject, v); err != nil {
			return RenderedMessage{}, err
		}
	}
	if m.Body, err = Render(r.c.Body, v); err != nil {
		return RenderedMessage{}, err
	}
	// The column requires a link for WhatsApp. For a body with {page} it is a placeholder:
	// Queue and Preview leave it out, and openCampaignMessage builds the real one.
	if r.c.Channel == ChannelWhatsApp {
		m.WaLink = contact.WhatsAppLink(*cl.PhoneE164, m.Body)
	}
	return m, nil
}

func getWithCounts(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (CampaignWithCounts, error) {
	row, err := q.GetCampaignWithCounts(ctx, id)
	if err != nil {
		return CampaignWithCounts{}, notFound(err, ErrNotFound)
	}
	c, err := fromRow(&row.Campaign)
	if err != nil {
		return CampaignWithCounts{}, err
	}
	return CampaignWithCounts{Campaign: c, Counts: Counts{
		Queued: int(row.Queued), Sent: int(row.Sent), Skipped: int(row.Skipped), Failed: int(row.Failed),
	}}, nil
}

func insertParams(p tenancy.Principal, c *Campaign) (sqlc.InsertCampaignParams, error) {
	aud, err := json.Marshal(audienceJSON(c.Audience))
	if err != nil {
		return sqlc.InsertCampaignParams{}, err
	}
	var createdBy *uuid.UUID
	if p.UserID != uuid.Nil {
		createdBy = &p.UserID
	}
	return sqlc.InsertCampaignParams{
		TenantID: p.TenantID, Kind: string(c.Kind), Channel: string(c.Channel), Name: c.Name, Audience: aud,
		Subject: optional(c.Subject), Body: c.Body, GuestSpotID: c.GuestSpotID, LinkUrl: optional(c.LinkURL), CreatedBy: createdBy,
	}, nil
}

func fromRow(r *sqlc.Campaign) (Campaign, error) {
	var aud audienceJSON
	if err := json.Unmarshal(r.Audience, &aud); err != nil {
		return Campaign{}, fmt.Errorf("audience of campaign %s: %w", r.ID, err)
	}
	if aud.TierIDs == nil {
		aud.TierIDs = []uuid.UUID{}
	}
	c := Campaign{
		ID: r.ID, Kind: Kind(r.Kind), Channel: Channel(r.Channel), Name: r.Name, Audience: Audience(aud), Body: r.Body,
		GuestSpotID: r.GuestSpotID, Status: Status(r.Status), CreatedAt: r.CreatedAt, SentAt: r.SentAt,
	}
	if r.Subject != nil {
		c.Subject = *r.Subject
	}
	if r.LinkUrl != nil {
		c.LinkURL = *r.LinkUrl
	}
	return c, nil
}

// optional is nil for "", else a pointer to s.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// notFound turns pgx.ErrNoRows into sentinel and leaves any other error alone.
func notFound(err, sentinel error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return sentinel
	}
	return err
}

// wrap prefixes err with the operation; errors.Is and errors.As still find the sentinels
// and ErrUnknownPlaceholder. nil stays nil.
func wrap(op string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("campaigns: %s: %w", op, err)
}
