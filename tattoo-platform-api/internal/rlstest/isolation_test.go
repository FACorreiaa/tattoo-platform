// Package rlstest is the permanent proof that Postgres row-level security isolates
// every studio. It runs as app_runtime, the role the API and worker use.
//
// Every tenant table joins the suite by adding one entry to fixtures, in the same change
// that adds the table, and the entry declares the table's guest stance.
// TestEveryTenantTableHasForcedRLS fails if a table with a tenant_id column has no entry
// or no stance, so a table cannot quietly skip the isolation or guest tests.
package rlstest

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// stance is what a guest may see of a tenant table, as its <table>_guest policy says.
type stance string

const (
	// denied: guests see and write nothing. The policy is exactly guestDeniedExpr.
	denied stance = "denied"
	// scoped: an active guest sees and writes only the rows assigned to them.
	scoped stance = "scoped"
	// read: an active guest sees every row of the studio and writes none. The policy's USING
	// is guestReadUsing and its WITH CHECK guestReadCheck. USING alone governs DELETE, so a
	// read table also has DELETE revoked from app_runtime (noDelete).
	read stance = "read"
)

// fixture inserts one row into a tenant table for tenantID and returns its id. insert
// runs inside WithTenant and must write tenantID into tenant_id exactly as given: the
// suite calls it with another tenant's id to prove the policy rejects the write.
//
// assignee is the user the row is assigned to, or uuid.Nil for an unassigned row. A
// scoped table must make the row visible to an active guest who is the assignee, and to
// no other guest; a denied table ignores assignee.
//
// idColumn names the uuid column the returned id is read back from: "id" when empty.
// client_artists and client_scores have no id of their own, so they return and name
// client_id.
//
// appendOnly marks a ledger app_runtime may only read and insert (UPDATE and DELETE are
// revoked). TestTenantCannotModifyOtherTenant then expects permission denied for both,
// and proves the cross-tenant refusal with an INSERT instead of an UPDATE.
//
// onePerTenant marks a table whose primary key is tenant_id alone (studio_profiles): a
// second insert for the same studio updates its one row, so TestGuestStance expects one
// row where it would otherwise expect two. Only a denied table may set it.
//
// noDelete marks a table app_runtime may read, insert and update but never delete from
// (rows are archived instead). TestTenantCannotModifyOtherTenant then expects permission
// denied for DELETE, and still 0 rows for another studio's UPDATE.
//
// noUpdate marks a table app_runtime may read, insert and delete from but never update.
// TestTenantCannotModifyOtherTenant then expects permission denied for UPDATE, proves the
// cross-tenant refusal with an INSERT, and still expects 0 rows for another studio's DELETE.
type fixture struct {
	table        string
	stance       stance
	idColumn     string
	appendOnly   bool
	onePerTenant bool
	noDelete     bool
	noUpdate     bool
	insert       func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error)
}

// idCol is the column f's ids are read from.
func (f fixture) idCol() string {
	if f.idColumn == "" {
		return "id"
	}
	return f.idColumn
}

// fixtures holds one entry per tenant table. Add yours here when you add a tenant table.
//
// A scoped table's "unassigned" row belongs to someone else: the inserts that need a
// user create a second one in the same transaction (users is global), so a guest's
// failed write is a row-level security error rather than a foreign key error.
var fixtures = []fixture{
	{
		table:  "clients",
		stance: scoped, // a guest sees the clients client_artists assigns to them
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			// Planning ruling 6: the assignment first, then the client, through the
			// deferred foreign key, the order clients.Service.Create uses (Task 5).
			id := uuid.New()
			if assignee != uuid.Nil {
				if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: tenantID, ClientID: id, UserID: assignee}); err != nil {
					return uuid.Nil, err
				}
			}
			c, err := q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{TenantID: tenantID, ID: id, Name: "Fixture"})
			return c.ID, err
		},
	},
	{
		table:    "client_artists",
		stance:   scoped, // a guest sees their own assignments
		idColumn: "client_id",
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			user, err := userOrStranger(ctx, q, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			// The assignment is written first, so a refused write is refused by
			// client_artists' own policy, not by the clients insert after it.
			id := uuid.New()
			if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: tenantID, ClientID: id, UserID: user}); err != nil {
				return uuid.Nil, err
			}
			_, err = q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{TenantID: tenantID, ID: id, Name: "Fixture"})
			return id, err
		},
	},
	{
		table:  "guest_spots",
		stance: scoped, // a guest sees their own spots, also while inactive
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			user, err := userOrStranger(ctx, q, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			s, err := q.CreateGuestSpot(ctx, sqlc.CreateGuestSpotParams{
				TenantID:  tenantID,
				UserID:    user,
				GuestName: "Fixture",
				StartsOn:  time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC),
				EndsOn:    time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC),
			})
			return s.ID, err
		},
	},
	{
		table:      "client_events",
		stance:     scoped, // a guest sees the events of the clients assigned to them
		appendOnly: true,
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			// The client comes first (the event's foreign key is not deferred), so a
			// refused write of this fixture is refused by clients' policy. The
			// client_events policy itself is proved by TestClientEventsGuestWrites and
			// by the cross-tenant INSERT in assertAppendOnly.
			client, err := fixtureClient(ctx, q, tenantID, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			e, err := q.InsertClientEvent(ctx, sqlc.InsertClientEventParams{
				TenantID: tenantID, ClientID: client, Kind: "reply", OccurredAt: time.Now(),
			})
			return e.ID, err
		},
	},
	{
		table:      "consents",
		stance:     scoped, // a guest sees the consents of the clients assigned to them
		appendOnly: true,
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			// As client_events: the client comes first, so a refused write of this fixture
			// is refused by clients' policy. The consents policy itself is proved by
			// TestConsentsGuestWrites and by the cross-tenant INSERT in assertAppendOnly.
			client, err := fixtureClient(ctx, q, tenantID, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			c, err := q.InsertConsent(ctx, sqlc.InsertConsentParams{
				TenantID: tenantID, ClientID: client, Channel: "email", Status: "granted",
				Proof: "Fixture form", WordingVersion: "consent-v1",
			})
			return c.ID, err
		},
	},
	{
		table:  "vip_tiers",
		stance: denied, // tiers are the studio's pricing; guests see none
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			// rank and min_score are unique per studio and TestGuestStance inserts two
			// tiers, so each insert takes the next rank after the tiers the scope sees.
			tiers, err := q.ListVipTiers(ctx)
			if err != nil {
				return uuid.Nil, err
			}
			n := len(tiers)%6 + 1
			tr, err := q.CreateVipTier(ctx, sqlc.CreateVipTierParams{
				TenantID: tenantID, Rank: int16(n), Name: fmt.Sprintf("Tier %d", n), MinScore: int32(n * 100),
			})
			return tr.ID, err
		},
	},
	{
		table:    "client_scores",
		stance:   denied, // scores rank the studio's clients; guests see none
		idColumn: "client_id",
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			c, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tenantID, Name: "Fixture"})
			if err != nil {
				return uuid.Nil, err
			}
			err = q.UpsertClientScore(ctx, sqlc.UpsertClientScoreParams{
				TenantID: tenantID, ClientID: c.ID, Score: 1, Components: []byte(`{}`), ComputedAt: time.Now(),
			})
			return c.ID, err
		},
	},
	{
		table:  "campaigns",
		stance: denied, // campaigns reach the studio's whole client list; guests see none
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			return fixtureCampaign(ctx, q, tenantID)
		},
	},
	{
		table:  "campaign_messages",
		stance: denied, // one per client of a campaign; guests see none
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			// A fresh campaign and client per row: (campaign, client) is unique.
			campaign, err := fixtureCampaign(ctx, q, tenantID)
			if err != nil {
				return uuid.Nil, err
			}
			c, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tenantID, Name: "Fixture"})
			if err != nil {
				return uuid.Nil, err
			}
			return q.InsertCampaignMessage(ctx, sqlc.InsertCampaignMessageParams{
				TenantID: tenantID, CampaignID: campaign, ClientID: c.ID, Channel: "email", Subject: ptr("Fixture"), Body: "Fixture",
			})
		},
	},
	{
		table:    "styles",
		stance:   read, // the studio's tag values; guests read them to tag their own posts
		noDelete: true, // archived, never deleted: signals and tags point at them
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			return fixtureStyle(ctx, q, tenantID)
		},
	},
	{
		table:    "style_groups",
		stance:   read, // the groups of the studio's tag values; guests read them too
		noDelete: true, // archived, never deleted: values point at them
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			return fixtureStyleGroup(ctx, q, tenantID)
		},
	},
	{
		table:      "client_signals",
		stance:     denied, // what a client did with their link; guests see none
		appendOnly: true,
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			// The client comes first, so a refused write of this fixture is refused by
			// clients' policy; the signals policy itself is proved by the cross-tenant
			// INSERT in assertAppendOnly.
			client, err := fixtureClient(ctx, q, tenantID, uuid.Nil)
			if err != nil {
				return uuid.Nil, err
			}
			_, err = q.InsertSignal(ctx, sqlc.InsertSignalParams{
				TenantID: tenantID, ClientID: client, Kind: "link_open", Day: time.Now(),
			})
			return client, err
		},
		idColumn: "client_id",
	},
	{
		table:    "client_engagement",
		stance:   denied, // engagement ranks the studio's clients; guests see none
		idColumn: "client_id",
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			client, err := fixtureClient(ctx, q, tenantID, uuid.Nil)
			if err != nil {
				return uuid.Nil, err
			}
			err = q.UpsertEngagement(ctx, sqlc.UpsertEngagementParams{
				TenantID: tenantID, ClientID: client, Score: 1, Status: "never", ComputedAt: time.Now(),
			})
			return client, err
		},
	},
	{
		table:    "style_view_daily",
		stance:   denied, // anonymous view counts per style; guests see none
		idColumn: "style_id",
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			style, err := fixtureStyle(ctx, q, tenantID)
			if err != nil {
				return uuid.Nil, err
			}
			err = q.IncrementStyleView(ctx, sqlc.IncrementStyleViewParams{TenantID: tenantID, StyleID: style, Day: time.Now()})
			return style, err
		},
	},
	{
		table:        "studio_visit_daily",
		stance:       denied, // how often the public pages were opened; guests see none
		idColumn:     "tenant_id",
		onePerTenant: true, // one page and day, and the only uuid is the studio's
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			return tenantID, q.IncrementStudioVisit(ctx, sqlc.IncrementStudioVisitParams{TenantID: tenantID, Kind: "studio_page", Day: time.Now()})
		},
	},
	{
		table:    "console_days",
		stance:   denied, // when the studio's people worked; guests see none
		idColumn: "user_id",
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			u, err := q.CreateUser(ctx, sqlc.CreateUserParams{Email: "worker-" + uuid.NewString() + "@example.test"})
			if err != nil {
				return uuid.Nil, err
			}
			return u.ID, q.InsertConsoleDay(ctx, sqlc.InsertConsoleDayParams{TenantID: tenantID, UserID: u.ID, Day: time.Now()})
		},
	},
	{
		table:  "polls",
		stance: denied, // a poll and its results name the studio's clients; guests see none
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			poll, _, err := fixturePoll(ctx, q, tenantID)
			return poll, err
		},
	},
	{
		table:  "poll_options",
		stance: denied, // the options of a poll; guests see none
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			_, option, err := fixturePoll(ctx, q, tenantID)
			return option, err
		},
	},
	{
		table:  "poll_votes",
		stance: denied, // who voted for what, by name or handle; guests see none
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			poll, option, err := fixturePoll(ctx, q, tenantID)
			if err != nil {
				return uuid.Nil, err
			}
			handle := "voter." + uuid.NewString()[:8]
			// idColumn is poll_id: one vote per fixture poll, so it names the row.
			return poll, q.InsertPollVote(ctx, sqlc.InsertPollVoteParams{
				TenantID: tenantID, PollID: poll, OptionID: option, VoterHandle: &handle, CastVia: "handle",
			})
		},
		idColumn: "poll_id",
	},
	{
		table:  "media",
		stance: scoped, // a guest sees the media they uploaded
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			user, err := userOrStranger(ctx, q, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			return fixtureMedia(ctx, q, tenantID, user)
		},
	},
	{
		table:  "posts",
		stance: scoped, // a guest sees the posts credited to them (artist_user_id)
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			user, err := userOrStranger(ctx, q, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			return fixturePost(ctx, q, tenantID, user)
		},
	},
	{
		table:    "post_media",
		stance:   scoped, // a guest sees the media rows of their own posts; writes only their own media into them
		idColumn: "post_id",
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			// The media and the post come first (both are foreign keys), and both belong to
			// the assignee, so a refused write of this fixture is refused by media's policy.
			// The post_media policy itself, the post and the media checks of its WITH CHECK,
			// is proved by TestPortfolioGuestWrites.
			user, err := userOrStranger(ctx, q, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			m, err := fixtureMedia(ctx, q, tenantID, user)
			if err != nil {
				return uuid.Nil, err
			}
			p, err := fixturePost(ctx, q, tenantID, user)
			if err != nil {
				return uuid.Nil, err
			}
			err = q.InsertPostLinks(ctx, sqlc.InsertPostLinksParams{
				TenantID: tenantID, PostID: p, MediaIds: []uuid.UUID{m}, Positions: []int16{0}, Alts: []string{"Fixture"},
			})
			return p, err
		},
	},
	{
		table:    "post_styles",
		stance:   scoped, // a guest sees and writes the style tags of their own posts
		idColumn: "post_id",
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			// The post comes first and belongs to the assignee. A guest reads styles but
			// cannot create one (styles is read), so a guest's refused write of this
			// fixture is refused by posts' or styles' policy; post_styles' own is proved
			// by TestPostStylesGuestWrites.
			user, err := userOrStranger(ctx, q, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			p, err := fixturePost(ctx, q, tenantID, user)
			if err != nil {
				return uuid.Nil, err
			}
			style, err := fixtureStyle(ctx, q, tenantID)
			if err != nil {
				return uuid.Nil, err
			}
			return p, q.InsertPostStyles(ctx, sqlc.InsertPostStylesParams{TenantID: tenantID, PostID: p, StyleIds: []uuid.UUID{style}})
		},
	},
	{
		table:    "post_view_daily",
		stance:   denied, // anonymous view counts per post; guests see none
		idColumn: "post_id",
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			user, err := userOrStranger(ctx, q, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			p, err := fixturePost(ctx, q, tenantID, user)
			if err != nil {
				return uuid.Nil, err
			}
			return p, q.IncrementPostView(ctx, sqlc.IncrementPostViewParams{TenantID: tenantID, PostID: p, Day: time.Now()})
		},
	},
	{
		table:        "studio_profiles",
		stance:       denied, // the profile is edited by the owner; guests see none
		idColumn:     "tenant_id",
		onePerTenant: true,
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			p, err := q.UpsertStudioProfile(ctx, sqlc.UpsertStudioProfileParams{
				TenantID: tenantID, Bio: "Fixture", Links: []byte(`[]`),
			})
			return p.TenantID, err
		},
	},
	{
		table:        "intake_rules",
		stance:       denied, // what the studio will not take; guests see none
		idColumn:     "tenant_id",
		onePerTenant: true,
		noDelete:     true,
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			r, err := q.UpsertIntakeRules(ctx, sqlc.UpsertIntakeRulesParams{
				TenantID: tenantID, ExcludedStyleIds: []uuid.UUID{}, ExcludedZones: []string{}, AcceptsCoverUps: true,
			})
			return r.TenantID, err
		},
	},
	{
		table:  "intake_sessions",
		stance: denied, // visitors' drafts; guests see none
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			hash := uuid.New() // any unique bytes: (tenant, token_hash) is unique
			s, err := q.CreateIntakeSession(ctx, sqlc.CreateIntakeSessionParams{
				TenantID: tenantID, TokenHash: hash[:], ExpiresAt: time.Now().Add(time.Hour),
			})
			return s.ID, err
		},
	},
	{
		table:  "intakes",
		stance: scoped, // a guest sees the leads routed to them (artist_user_id)
		insert: fixtureIntake,
	},
	{
		table:      "intake_assets",
		stance:     scoped, // a guest sees the images of the leads routed to them
		idColumn:   "intake_id",
		appendOnly: true,
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			// The lead and the media come first (both are foreign keys), so a guest's
			// refused write of this fixture is refused by intakes' policy; the
			// intake_assets policy itself is proved by the cross-tenant INSERT in
			// assertAppendOnly.
			intake, err := fixtureIntake(ctx, q, tenantID, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			m, err := q.CreateIntakeMedia(ctx, sqlc.CreateIntakeMediaParams{
				TenantID: tenantID, Kind: "reference", ContentType: "image/jpeg", Bytes: 1, IntakeSessionID: uuid.New(),
			})
			if err != nil {
				return uuid.Nil, err
			}
			return intake, q.AddIntakeAsset(ctx, sqlc.AddIntakeAssetParams{
				TenantID: tenantID, IntakeID: intake, MediaID: m.ID, Kind: "reference",
			})
		},
	},
	{
		table:    "services",
		stance:   denied, // what the studio sells, set by the owner; guests see none
		noDelete: true,   // archived, never deleted: sessions point at them
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			s, err := q.CreateService(ctx, sqlc.CreateServiceParams{
				TenantID: tenantID, Name: "Fixture", PriceCents: 12000, DurationMinutes: 60, Position: 1,
			})
			return s.ID, err
		},
	},
	{
		table:    "agenda_artists",
		stance:   denied, // who takes bookings, kept by staff; guests see none, their own row included
		idColumn: "user_id",
		insert:   fixtureAgendaArtist,
	},
	{
		table:  "availability_rules",
		stance: scoped, // a guest sees their own hours (artist_user_id)
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			// The artist's row comes first (it is a foreign key) and is denied to guests, so
			// a refused write of this fixture is refused by agenda_artists' policy; the
			// availability_rules policy itself is proved by TestGuestScheduleWrites, in
			// internal/features/agenda.
			artist, err := fixtureAgendaArtist(ctx, q, tenantID, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			r, err := q.CreateAvailabilityRule(ctx, sqlc.CreateAvailabilityRuleParams{
				TenantID: tenantID, ArtistUserID: artist, Weekday: 1, StartsMin: 540, EndsMin: 1080,
			})
			return r.ID, err
		},
	},
	{
		table:  "busy_blocks",
		stance: scoped, // a guest sees their own (artist_user_id)
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			user, err := userOrStranger(ctx, q, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			now := time.Now()
			b, err := q.CreateBusyBlock(ctx, sqlc.CreateBusyBlockParams{
				TenantID: tenantID, ArtistUserID: user, StartsAt: now, EndsAt: now.Add(time.Hour), Source: "manual",
			})
			return b.ID, err
		},
	},
	{
		table:        "agenda_settings",
		stance:       denied, // the studio's booking switches; guests see none
		idColumn:     "tenant_id",
		onePerTenant: true,
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, _ uuid.UUID) (uuid.UUID, error) {
			s, err := q.UpsertAgendaSettings(ctx, sqlc.UpsertAgendaSettingsParams{
				TenantID: tenantID, MinNoticeHours: 24, HorizonDays: 60,
			})
			return s.TenantID, err
		},
	},
	{
		// A guest sees their own sessions (artist_user_id). Only the system role deletes one:
		// appointmentsDelete, proved by TestOnlySystemDeletesAppointments.
		table:  appointmentsTable,
		stance: scoped,
		insert: fixtureAppointment,
	},
	{
		table:      "studio_policies",
		stance:     denied, // the studio's texts, kept by its owner; guests see none
		idColumn:   "created_by",
		appendOnly: true, // a save is a new version: a form names the text a client accepted
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			user, err := userOrStranger(ctx, q, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			p, err := q.CreateStudioPolicies(ctx, sqlc.CreateStudioPoliciesParams{TenantID: tenantID, Deposit: "Fixture", CreatedBy: user})
			return p.CreatedBy, err
		},
	},
	{
		table:    "appointment_links",
		stance:   denied, // clients' private links; guests see none
		idColumn: "appointment_id",
		noUpdate: true, // a link is minted and deleted, never changed
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			// The session comes first (it is a foreign key), so a guest's refused write of
			// this fixture is refused by appointments' policy; the appointment_links policy
			// itself is proved by TestGuestCannotMintLink.
			appointment, err := fixtureAppointment(ctx, q, tenantID, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			hash := uuid.New() // any unique bytes: (tenant, token_hash) is unique
			return appointment, q.CreateAppointmentLink(ctx, sqlc.CreateAppointmentLinkParams{
				TenantID: tenantID, TokenHash: hash[:], AppointmentID: appointment,
			})
		},
	},
	{
		table:  "calendar_connections",
		stance: denied, // an artist's account at a vendor; guests connect none and see none
		insert: fixtureCalendarConnection,
	},
	{
		table:    "calendar_events",
		stance:   denied, // which sessions are in whose calendar; guests see none
		idColumn: "appointment_id",
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			// Its two foreign keys come first, so a guest's refused write of this fixture is
			// refused by one of theirs; the calendar_events policy itself is proved by
			// TestGuestCannotTouchCalendarEvents.
			appointment, err := fixtureAppointment(ctx, q, tenantID, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			connection, err := fixtureCalendarConnection(ctx, q, tenantID, uuid.Nil)
			if err != nil {
				return uuid.Nil, err
			}
			return appointment, q.ClaimCalendarEvent(ctx, sqlc.ClaimCalendarEventParams{
				TenantID: tenantID, AppointmentID: appointment, ConnectionID: connection,
			})
		},
	},
	{
		table:        "social_connections",
		stance:       denied, // the studio's account at Instagram; guests neither use nor see it
		onePerTenant: true,
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			user, err := userOrStranger(ctx, q, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			expires := time.Now().Add(time.Minute)
			return q.StartSocialConnection(ctx, sqlc.StartSocialConnectionParams{
				TenantID: tenantID, Platform: "instagram", StateHash: user[:], StateUserID: user, StateExpiresAt: expires,
			})
		},
	},
	{
		table:  "crossposts",
		stance: denied, // what the studio sent to Instagram; guests send nothing and see nothing
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			// The post is the assignee's own, which a guest may create, so a guest's refused
			// write of this fixture is refused by the crossposts policy.
			user, err := userOrStranger(ctx, q, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			post, err := fixturePost(ctx, q, tenantID, user)
			if err != nil {
				return uuid.Nil, err
			}
			return q.CreateCrosspost(ctx, sqlc.CreateCrosspostParams{
				TenantID: tenantID, PostID: post, ExternalID: "17840000000000000", Caption: "Fixture",
				MediaIds: []uuid.UUID{uuid.New()}, RequestedAt: time.Now(),
			})
		},
	},
	{
		table:    "appointment_reminders",
		stance:   denied, // what the studio's clients were told; guests see none
		noDelete: true,   // it says that a client was told, and goes only with its session
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			// The session comes first, so a guest's refused write of this fixture is refused by
			// appointments' policy; the appointment_reminders policy itself is proved by
			// TestGuestCannotTouchReminders.
			appointment, err := fixtureAppointment(ctx, q, tenantID, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			start := time.Now().Truncate(time.Microsecond)
			if _, err := q.CreateReminder(ctx, sqlc.CreateReminderParams{
				TenantID: tenantID, AppointmentID: appointment, Kind: "h24", StartsAt: start, State: "to_send",
			}); err != nil {
				return uuid.Nil, err
			}
			r, err := q.GetSessionReminder(ctx, sqlc.GetSessionReminderParams{AppointmentID: appointment, Kind: "h24", StartsAt: start})
			return r.ID, err
		},
	},
	{
		table:    "appointment_forms",
		stance:   scoped, // a guest sees the forms of their own sessions
		idColumn: "appointment_id",
		noDelete: true, // it goes only with its session
		insert: func(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
			// The session comes first, so a guest's refused write of this fixture is refused by
			// appointments' policy; the appointment_forms policy itself is proved by
			// TestGuestAndForms.
			appointment, err := fixtureAppointment(ctx, q, tenantID, assignee)
			if err != nil {
				return uuid.Nil, err
			}
			_, err = q.PutAppointmentForm(ctx, sqlc.PutAppointmentFormParams{
				TenantID: tenantID, AppointmentID: appointment, Idea: ptr("Fixture"), SubmittedAt: time.Now(),
			})
			return appointment, err
		},
	},
}

// fixtureCalendarConnection starts connecting a calendar as assignee, or for uuid.Nil as a new
// user, and returns the connection's id.
func fixtureCalendarConnection(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
	user, err := userOrStranger(ctx, q, assignee)
	if err != nil {
		return uuid.Nil, err
	}
	expires := time.Now().Add(time.Minute)
	if err := q.StartCalendarConnection(ctx, sqlc.StartCalendarConnectionParams{
		TenantID: tenantID, UserID: user, StateHash: user[:], StateExpiresAt: &expires,
	}); err != nil {
		return uuid.Nil, err
	}
	c, err := q.GetUserCalendarConnection(ctx, user)
	return c.ID, err
}

// fixtureAppointment creates a request, which needs no client, of assignee, or for uuid.Nil
// of a new user, and returns its id. What a guest may put in client_id is proved by
// TestGuestAppointmentGuard, in internal/features/agenda.
func fixtureAppointment(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
	user, err := userOrStranger(ctx, q, assignee)
	if err != nil {
		return uuid.Nil, err
	}
	start := time.Now().Add(72 * time.Hour)
	expires := start.Add(-2 * time.Hour)
	a, err := q.CreateAppointment(ctx, sqlc.CreateAppointmentParams{
		TenantID: tenantID, ArtistUserID: user, ServiceName: "Fixture", Status: "requested", ExpiresAt: &expires,
		StartsAt: start, EndsAt: start.Add(time.Hour), TimeSetAt: time.Now(),
		Name: ptr("Fixture"), PhoneE164: ptr("+351912345678"),
	})
	return a.ID, err
}

// fixtureAgendaArtist gives assignee, or for uuid.Nil a new user, a public name in
// tenantID's agenda and returns the user's id.
func fixtureAgendaArtist(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
	user, err := userOrStranger(ctx, q, assignee)
	if err != nil {
		return uuid.Nil, err
	}
	a, err := q.UpsertAgendaArtist(ctx, sqlc.UpsertAgendaArtistParams{TenantID: tenantID, UserID: user, DisplayName: "Fixture"})
	return a.UserID, err
}

// fixtureIntake creates a lead of no known client for tenantID, routed to the guest assignee or,
// for uuid.Nil, to nobody, and returns its id.
func fixtureIntake(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
	var artist *uuid.UUID
	if assignee != uuid.Nil {
		artist = &assignee
	}
	i, err := q.CreateIntake(ctx, sqlc.CreateIntakeParams{
		TenantID: tenantID, Name: ptr("Fixture"), InstagramHandle: ptr("fixture"), Locale: "pt-PT",
		Idea: "Fixture", View: "front", Zone: "forearm", Side: "left",
		WidthCm:       pgtype.Numeric{Int: big.NewInt(100), Exp: -1, Valid: true},
		PreferredDays: []string{}, Mode: "form", ArtistUserID: artist,
	})
	return i.ID, err
}

// fixturePoll creates a draft poll with one option for tenantID, as a user nobody is signed
// in as, and returns the poll's and the option's ids.
func fixturePoll(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) (poll, option uuid.UUID, err error) {
	user, err := userOrStranger(ctx, q, uuid.Nil)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	p, err := q.InsertPoll(ctx, sqlc.InsertPollParams{TenantID: tenantID, Question: "Fixture?", CreatedBy: user})
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	if err := q.InsertPollOption(ctx, sqlc.InsertPollOptionParams{TenantID: tenantID, PollID: p.ID, Label: "Fixture", Position: 1}); err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	opts, err := q.ListPollOptions(ctx, p.ID)
	if err != nil || len(opts) == 0 {
		return uuid.Nil, uuid.Nil, err
	}
	return p.ID, opts[0].ID, nil
}

// fixtureStyle creates a style named uniquely, as (tenant, lower(name)) is unique.
func fixtureStyle(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) (uuid.UUID, error) {
	s, err := q.CreateStyle(ctx, sqlc.CreateStyleParams{TenantID: tenantID, Name: "Style " + uuid.NewString()[:8], Position: 1})
	return s.ID, err
}

// fixtureStyleGroup creates a post group named uniquely, as (tenant, lower(name)) is unique.
func fixtureStyleGroup(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) (uuid.UUID, error) {
	g, err := q.CreateStyleGroup(ctx, sqlc.CreateStyleGroupParams{
		TenantID: tenantID, Name: "Group " + uuid.NewString()[:8], Target: "post", Position: 1,
	})
	return g.ID, err
}

// fixtureMedia creates a pending post upload for tenantID by user and returns its id.
func fixtureMedia(ctx context.Context, q *sqlc.Queries, tenantID, user uuid.UUID) (uuid.UUID, error) {
	m, err := q.CreateMedia(ctx, sqlc.CreateMediaParams{
		TenantID: tenantID, Kind: "post", ContentType: "image/jpeg", Bytes: 1, CreatedBy: &user,
	})
	return m.ID, err
}

// fixturePost creates a draft post for tenantID credited to artist and returns its id.
func fixturePost(ctx context.Context, q *sqlc.Queries, tenantID, artist uuid.UUID) (uuid.UUID, error) {
	p, err := q.CreatePost(ctx, sqlc.CreatePostParams{TenantID: tenantID, ArtistUserID: artist, Caption: "Fixture"})
	return p.ID, err
}

// fixtureCampaign creates a draft email campaign for tenantID with an untiered audience.
func fixtureCampaign(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) (uuid.UUID, error) {
	c, err := q.InsertCampaign(ctx, sqlc.InsertCampaignParams{
		TenantID: tenantID, Kind: "promo", Channel: "email", Name: "Fixture",
		Audience: []byte(`{"tierIds":[],"includeUntiered":true}`), Subject: ptr("Fixture"), Body: "Fixture",
	})
	return c.ID, err
}

func ptr(s string) *string { return &s }

// fixtureClient creates a client for tenantID, assigned to assignee unless it is uuid.Nil,
// in the order clients.Service.Create uses, and returns its id.
func fixtureClient(ctx context.Context, q *sqlc.Queries, tenantID, assignee uuid.UUID) (uuid.UUID, error) {
	id := uuid.New()
	if assignee != uuid.Nil {
		if err := q.AddClientArtist(ctx, sqlc.AddClientArtistParams{TenantID: tenantID, ClientID: id, UserID: assignee}); err != nil {
			return uuid.Nil, err
		}
	}
	c, err := q.CreateClientWithID(ctx, sqlc.CreateClientWithIDParams{TenantID: tenantID, ID: id, Name: "Fixture"})
	return c.ID, err
}

// userOrStranger returns assignee, or for uuid.Nil a new user nobody is signed in as.
func userOrStranger(ctx context.Context, q *sqlc.Queries, assignee uuid.UUID) (uuid.UUID, error) {
	if assignee != uuid.Nil {
		return assignee, nil
	}
	u, err := q.CreateUser(ctx, sqlc.CreateUserParams{Email: "stranger-" + uuid.NewString() + "@example.test"})
	return u.ID, err
}

// globalTables lists the tables that have a tenant_id column but are global by design,
// so they have no RLS policy and no fixture. memberships links users to studios and is
// read before a tenant is known.
//
// Other global tables that name a studio call the column something else, so this list
// never grows: sessions.active_tenant_id, unsubscribe_tokens.studio_id (an id-only
// table read before the tenant is known; TestUnsubscribeTokensPrivileges pins what
// app_runtime may do to it) and client_links.studio_id (the same, for a client's personal
// link; TestClientLinksPrivileges).
//
// Adding a tenant-owned table to this list is forbidden. It is not a way to make the
// meta-test pass: it would switch off the only check that the table is isolated. A new
// table with a tenant_id column gets FORCE ROW LEVEL SECURITY, a policy and a fixture.
var globalTables = []string{"memberships"}

// tenantPolicyExpr is the policy expression every tenant table must use for both USING
// and WITH CHECK, in the normalised form Postgres stores in pg_policies.qual and
// pg_policies.with_check. It was read back from the clients policy in
// db/migrations/00002_clients.sql, not typed by hand. The source form in a migration is
//
//	tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
//
// Pinning the text means a lax expression (USING (true), or a WITH CHECK that passes
// with no tenant set) fails the meta-test even before any behavioural test runs.
const tenantPolicyExpr = `(tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)`

// guestDeniedExpr is the USING and WITH CHECK expression of the <table>_guest policy of
// a denied table, as pg_policies stores it. It was read back from clients_guest in
// db/migrations/00005_guest_roles.sql, not typed by hand.
const guestDeniedExpr = `app_is_staff()`

// guestReadUsing and guestReadCheck are the USING and WITH CHECK expressions of the
// <table>_guest policy of a read table, as pg_policies stores them: staff or an active guest
// read, staff alone write. They were read back from styles_guest in
// db/migrations/00019_gallery_tags.sql, not typed by hand. The source form is
//
//	USING (app_is_staff() OR app_current_role() = 'guest')
//	WITH CHECK (app_is_staff())
const (
	guestReadUsing = `(app_is_staff() OR (app_current_role() = 'guest'::text))`
	guestReadCheck = guestDeniedExpr
)

// guestScopedPrefix is how the <table>_guest expression of every scoped table begins, as
// pg_policies stores it: staff, or a guest (never guest_inactive) and then the table's
// own predicate. It was read back from client_artists_guest and clients_guest in
// db/migrations/00006_guests.sql. The source form is
//
//	app_is_staff() OR (app_current_role() = 'guest' AND <predicate>)
//
// Postgres wraps the OR and the AND in parentheses and casts the literal to text. The
// predicate itself differs per table; TestGuestStance proves it behaves.
const guestScopedPrefix = `(app_is_staff() OR ((app_current_role() = 'guest'::text) AND `

// guestSpotsTable is the one scoped table whose policy also admits guest_inactive, so a
// guest outside every window still sees their own spots (and can accept an invitation).
// Its whole expression is pinned in guestSpotsExpr, read back from guest_spots_guest in
// db/migrations/00006_guests.sql; Postgres stores the IN list as = ANY (ARRAY[...]).
const guestSpotsTable = "guest_spots"

const guestSpotsExpr = `(app_is_staff() OR ((app_current_role() = ANY (ARRAY['guest'::text, 'guest_inactive'::text])) AND (user_id = app_current_user_id())))`

// postMediaTable is the one table whose guest policy has a WITH CHECK narrower than its
// USING (Phase 2a ruling T8). A guest sees every row of their own posts, a staff image the
// owner put there included, but writes only rows that link media they uploaded: otherwise
// a guest could put a staff member's image in their post and so on the public page. Its
// WITH CHECK is its USING with postMediaOwnMediaExpr ANDed into the guest arm, read back
// from post_media_guest in db/migrations/00017_portfolio.sql and compared with runs of
// white space made one space, as pg_policies indents the subqueries.
const postMediaTable = "post_media"

const postMediaOwnMediaExpr = `(EXISTS ( SELECT 1 FROM media m WHERE ((m.tenant_id = post_media.tenant_id) AND (m.id = post_media.media_id) AND (m.created_by = app_current_user_id()))))`

// appointmentsTable is the one table with a third policy (Phase 2c ruling R31): app_runtime
// holds DELETE on it for the purge of old requests alone, so appointmentsDelete, RESTRICTIVE
// and for DELETE only, leaves that to the system role. A restrictive policy can only narrow
// the two every table has, which are checked here as everywhere else. The whole policy is
// pinned, its expression read back from pg_policies after db/migrations/00023_booking.sql.
const appointmentsTable = "appointments"

var appointmentsDelete = policy{
	name: "appointments_delete", cmd: "DELETE", roles: "{public}", permissive: "RESTRICTIVE",
	using: ptr(`(app_current_role() = 'system'::text)`),
}

// oneSpaced is s with every run of white space made one space.
func oneSpaced(s string) string { return strings.Join(strings.Fields(s), " ") }

// TestEveryTenantTableHasForcedRLS is the meta-test. For every table in public with a
// tenant_id column, other than globalTables, it checks that RLS is enabled and forced,
// that app_owner owns the table, that it has exactly two policies (the permissive
// tenant policy and the restrictive guest policy, both for all commands and all roles;
// appointments also has appointmentsDelete)
// and that it has a fixture with a stance. It also fails on a fixture that names no
// such table.
func TestEveryTenantTableHasForcedRLS(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()

	tables := tenantTables(t, d.Runtime)
	if len(tables) == 0 {
		t.Fatal("found no tenant tables in public; the discovery query is broken (clients must be one)")
	}

	for _, table := range tables {
		t.Run(table, func(t *testing.T) {
			var enabled, forced bool
			var owner string
			err := d.Runtime.QueryRow(ctx, `
				SELECT c.relrowsecurity, c.relforcerowsecurity, pg_get_userbyid(c.relowner)
				FROM pg_catalog.pg_class c
				JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
				WHERE n.nspname = 'public' AND c.relname = $1`, table).Scan(&enabled, &forced, &owner)
			if err != nil {
				t.Fatalf("read pg_class: %v", err)
			}
			if !enabled {
				t.Errorf("table %s: ROW LEVEL SECURITY is not enabled", table)
			}
			if !forced {
				t.Errorf("table %s: ROW LEVEL SECURITY is not forced; the owner bypasses the policy", table)
			}
			if owner != "app_owner" {
				t.Errorf("table %s: owner = %q, want app_owner", table, owner)
			}

			// Exactly one of each kind and nothing else. Permissive policies are ORed, so
			// one extra permissive policy that is narrower in command, scoped to one role,
			// or looser in its expression undoes the tenant policy. A policy TO app_owner
			// USING (true), for example, gives the owner every row despite FORCE, and the
			// behavioural tests, which run as app_runtime, would never see it. Restrictive
			// policies are ANDed, so the guest policy only ever narrows the tenant one.
			var tenantPolicies, guestPolicies []policy
			policies := tablePolicies(t, d.Runtime, table)
			if table == appointmentsTable {
				if !slices.ContainsFunc(policies, appointmentsDelete.equal) {
					t.Errorf("table %s: no policy is exactly %s %s FOR %s TO %s USING %s", table, appointmentsDelete.name,
						appointmentsDelete.permissive, appointmentsDelete.cmd, appointmentsDelete.roles, show(appointmentsDelete.using))
				}
				policies = slices.DeleteFunc(policies, appointmentsDelete.equal)
			}
			for _, p := range policies {
				if p.cmd != "ALL" {
					t.Errorf("table %s: policy %s applies to %s, want ALL", table, p.name, p.cmd)
				}
				if p.roles != "{public}" {
					t.Errorf("table %s: policy %s applies to roles %s, want {public}", table, p.name, p.roles)
				}
				switch p.permissive {
				case "PERMISSIVE":
					tenantPolicies = append(tenantPolicies, p)
				case "RESTRICTIVE":
					guestPolicies = append(guestPolicies, p)
				default:
					t.Errorf("table %s: policy %s is %s", table, p.name, p.permissive)
				}
			}

			if len(tenantPolicies) != 1 {
				t.Errorf("table %s: has %d permissive policies, want exactly one (%s_tenant)", table, len(tenantPolicies), table)
			}
			for _, p := range tenantPolicies {
				if p.name != table+"_tenant" {
					t.Errorf("table %s: permissive policy is named %s, want %s_tenant", table, p.name, table)
				}
				if p.using == nil || *p.using != tenantPolicyExpr {
					t.Errorf("table %s: policy %s USING = %s, want %s", table, p.name, show(p.using), tenantPolicyExpr)
				}
				if p.check == nil || *p.check != tenantPolicyExpr {
					t.Errorf("table %s: policy %s WITH CHECK = %s, want %s", table, p.name, show(p.check), tenantPolicyExpr)
				}
			}

			if len(guestPolicies) != 1 {
				t.Errorf("table %s: has %d restrictive policies, want exactly one (%s_guest)", table, len(guestPolicies), table)
			}
			i := slices.IndexFunc(fixtures, func(f fixture) bool { return f.table == table })
			isRead := i >= 0 && fixtures[i].stance == read
			for _, p := range guestPolicies {
				if p.name != table+"_guest" {
					t.Errorf("table %s: restrictive policy is named %s, want %s_guest", table, p.name, table)
				}
				switch {
				case p.using == nil || p.check == nil:
					t.Errorf("table %s: policy %s USING = %s and WITH CHECK = %s, want both",
						table, p.name, show(p.using), show(p.check))
				case isRead:
					// The one stance whose USING and WITH CHECK differ by design: guests
					// read, only staff write.
					if *p.using != guestReadUsing {
						t.Errorf("table %s: fixture says read but policy %s USING = %s, want %s",
							table, p.name, *p.using, guestReadUsing)
					}
					if *p.check != guestReadCheck {
						t.Errorf("table %s: fixture says read but policy %s WITH CHECK = %s, want %s",
							table, p.name, *p.check, guestReadCheck)
					}
				case table == postMediaTable:
					// USING with the own-media EXISTS ANDed into the guest arm: the guest arm
					// is USING's last two closing parentheses' contents.
					want := strings.TrimSuffix(*p.using, "))") + " AND " + postMediaOwnMediaExpr + "))"
					if oneSpaced(*p.check) != oneSpaced(want) {
						t.Errorf("table %s: policy %s WITH CHECK = %s, want %s",
							table, p.name, *p.check, want)
					}
				case *p.using != *p.check:
					t.Errorf("table %s: policy %s USING = %s and WITH CHECK = %s, want the same expression in both",
						table, p.name, show(p.using), show(p.check))
				}
				if i < 0 || p.using == nil {
					continue
				}
				switch {
				case fixtures[i].stance == denied && *p.using != guestDeniedExpr:
					t.Errorf("table %s: fixture says denied but policy %s USING = %s, want %s",
						table, p.name, *p.using, guestDeniedExpr)
				case fixtures[i].stance == scoped && table == guestSpotsTable && *p.using != guestSpotsExpr:
					t.Errorf("table %s: policy %s USING = %s, want %s", table, p.name, *p.using, guestSpotsExpr)
				case fixtures[i].stance == scoped && table != guestSpotsTable && !strings.HasPrefix(*p.using, guestScopedPrefix):
					t.Errorf("table %s: fixture says scoped but policy %s USING = %s, want it to begin %s",
						table, p.name, *p.using, guestScopedPrefix)
				}
			}

			if i < 0 {
				t.Errorf("table %s has a tenant_id column but no fixture in internal/rlstest/isolation_test.go; "+
					"add one to fixtures (do not add it to globalTables)", table)
			}
		})
	}

	seen := map[string]bool{}
	for _, f := range fixtures {
		t.Run("fixture/"+f.table, func(t *testing.T) {
			if seen[f.table] {
				t.Errorf("fixture for %s is listed twice", f.table)
			}
			seen[f.table] = true
			if f.insert == nil {
				t.Errorf("fixture for %s has no insert function", f.table)
			}
			if f.stance != denied && f.stance != scoped && f.stance != read {
				t.Errorf("fixture for %s has stance %q, want %q, %q or %q", f.table, f.stance, denied, scoped, read)
			}
			if f.stance == read && !f.noDelete {
				// USING governs DELETE, and a read table's USING lets an active guest see
				// every row: without the REVOKE a guest could delete them all.
				t.Errorf("fixture for %s is read but not noDelete; revoke DELETE from app_runtime", f.table)
			}
			if f.onePerTenant && f.stance != denied {
				// A scoped table needs a row a guest owns beside one they do not.
				t.Errorf("fixture for %s is onePerTenant but %s; only a denied table may be", f.table, f.stance)
			}
			if slices.Contains(tables, f.table) {
				return
			}
			switch {
			case slices.Contains(globalTables, f.table):
				t.Errorf("fixture names %s, which is on the globalTables allowlist", f.table)
			case !tableExists(t, d.Runtime, f.table):
				t.Errorf("fixture names table %s, which does not exist in public", f.table)
			default:
				t.Errorf("fixture names table %s, which has no tenant_id column", f.table)
			}
		})
	}
}

// TestTenantCannotReadOtherTenant: a row written by A is invisible to B, as app_runtime
// and as app_owner (FORCE ROW LEVEL SECURITY gives the owner no bypass).
func TestTenantCannotReadOtherTenant(t *testing.T) {
	d := testdb.New(t)
	r := rls.New(d.Runtime)
	for _, f := range fixtures {
		t.Run(f.table, func(t *testing.T) {
			a, b := seedTenantPair(t, d)
			insertAs(t, r, f, a)

			for _, p := range rolePools(d) {
				if n := countAs(t, p.pool, a, f.table); n != 1 {
					t.Fatalf("%s: tenant A sees %d rows of %s after inserting one, want 1", p.role, n, f.table)
				}
				if n := countAs(t, p.pool, b, f.table); n != 0 {
					t.Fatalf("%s: tenant B sees %d rows of %s belonging to tenant A, want 0", p.role, n, f.table)
				}
			}
		})
	}
}

// TestUnsetTenantReadsNothing: a plain query with no tenant set sees no rows at all, on
// the runtime pool and on the owner pool. The policy fails closed.
func TestUnsetTenantReadsNothing(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	for _, f := range fixtures {
		t.Run(f.table, func(t *testing.T) {
			a, _ := seedTenantPair(t, d)
			insertAs(t, r, f, a)

			for _, p := range rolePools(d) {
				if n := countAs(t, p.pool, a, f.table); n != 1 {
					t.Fatalf("%s: tenant A sees %d rows of %s after inserting one, want 1", p.role, n, f.table)
				}
				var n int64
				if err := p.pool.QueryRow(ctx, "SELECT count(*) FROM "+ident(f.table)).Scan(&n); err != nil {
					t.Fatalf("%s: plain count of %s: %v", p.role, f.table, err)
				}
				if n != 0 {
					t.Fatalf("%s: a query with no tenant set sees %d rows of %s, want 0", p.role, n, f.table)
				}
			}
		})
	}
}

type rolePool struct {
	role string
	pool *pgxpool.Pool
}

// rolePools returns both pools. app_runtime is what the API uses; app_owner is checked
// too because FORCE ROW LEVEL SECURITY must give the table owner no way round the policy.
func rolePools(d testdb.DB) []rolePool {
	return []rolePool{{"app_runtime", d.Runtime}, {"app_owner", d.Owner}}
}

// TestTenantCannotWriteOtherTenant: inside WithTenant(B), inserting a row that carries
// A's id fails the policy's WITH CHECK.
func TestTenantCannotWriteOtherTenant(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	r := rls.New(d.Runtime)
	for _, f := range fixtures {
		t.Run(f.table, func(t *testing.T) {
			a, b := seedTenantPair(t, d)

			err := r.WithTenant(ctx, rls.System(b), func(q *sqlc.Queries) error {
				_, err := f.insert(ctx, q, a, uuid.Nil)
				return err
			})
			if !isRLSViolation(err) {
				t.Fatalf("tenant B inserting into %s with tenant A's id: err = %v, want a row-level security violation", f.table, err)
			}
			if n := countAs(t, d.Runtime, a, f.table); n != 0 {
				t.Fatalf("tenant A has %d rows of %s after B's rejected write, want 0", n, f.table)
			}
		})
	}
}

// TestTenantCannotModifyOtherTenant: B's UPDATE and DELETE reach none of A's rows, and A
// cannot move its own row to B. On an append-only table UPDATE and DELETE are refused
// outright, and A cannot copy its row into B either. On a noDelete table DELETE is refused
// outright, for A and B alike, and so is UPDATE on a noUpdate one.
func TestTenantCannotModifyOtherTenant(t *testing.T) {
	d := testdb.New(t)
	r := rls.New(d.Runtime)
	for _, f := range fixtures {
		t.Run(f.table, func(t *testing.T) {
			a, b := seedTenantPair(t, d)
			insertAs(t, r, f, a)

			if f.appendOnly {
				assertAppendOnly(t, d, f, a, b)
				return
			}

			if f.noUpdate {
				assertDenied(t, d, "UPDATE "+ident(f.table)+" SET tenant_id = tenant_id", a, b)
			} else if n := execAs(t, d.Runtime, b, "UPDATE "+ident(f.table)+" SET tenant_id = tenant_id"); n != 0 {
				t.Errorf("tenant B updated %d rows of %s belonging to tenant A, want 0", n, f.table)
			}
			if f.noDelete {
				assertDenied(t, d, "DELETE FROM "+ident(f.table), a, b)
			} else if n := execAs(t, d.Runtime, b, "DELETE FROM "+ident(f.table)); n != 0 {
				t.Errorf("tenant B deleted %d rows of %s belonging to tenant A, want 0", n, f.table)
			}

			if f.noUpdate {
				assertNoCopy(t, d, f, a, b)
			} else {
				err := inTenantTx(t, d.Runtime, a, func(tx pgx.Tx) error {
					_, err := tx.Exec(context.Background(), "UPDATE "+ident(f.table)+" SET tenant_id = $1", b)
					return err
				})
				if !isRLSViolation(err) {
					t.Errorf("tenant A moving its %s row to tenant B: err = %v, want a row-level security violation", f.table, err)
				}
			}

			if n := countAs(t, d.Runtime, a, f.table); n != 1 {
				t.Fatalf("tenant A has %d rows of %s afterwards, want its 1 row untouched", n, f.table)
			}
		})
	}
}

// assertDenied is that sql is permission denied, for every one of tenants.
func assertDenied(t *testing.T, d testdb.DB, sql string, tenants ...uuid.UUID) {
	t.Helper()
	for _, tenant := range tenants {
		err := inTenantTx(t, d.Runtime, tenant, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), sql)
			return err
		})
		if !isPermissionDenied(err) {
			t.Errorf("%s: err = %v, want permission denied", sql, err)
		}
	}
}

// assertNoCopy is that A inserting a copy of its row that carries B's tenant_id fails the
// table's own WITH CHECK. The copy is built from A's own row, so only tenant_id differs and
// the policy is what refuses it: RLS WITH CHECK runs before foreign keys and unique indexes.
func assertNoCopy(t *testing.T, d testdb.DB, f fixture, a, b uuid.UUID) {
	t.Helper()
	err := inTenantTx(t, d.Runtime, a, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), "INSERT INTO "+ident(f.table)+
			" SELECT (jsonb_populate_record(NULL::"+ident(f.table)+", to_jsonb(r) || jsonb_build_object('tenant_id', $1::uuid))).* FROM "+
			ident(f.table)+" r", b)
		return err
	})
	if !isRLSViolation(err) {
		t.Errorf("tenant A copying its %s row to tenant B: err = %v, want a row-level security violation", f.table, err)
	}
}

// assertAppendOnly is TestTenantCannotModifyOtherTenant for an append-only table: as B and
// as A, UPDATE and DELETE are permission denied, and A cannot copy its row into B
// (assertNoCopy). A's row is left as it was.
func assertAppendOnly(t *testing.T, d testdb.DB, f fixture, a, b uuid.UUID) {
	t.Helper()
	assertDenied(t, d, "UPDATE "+ident(f.table)+" SET tenant_id = tenant_id", a, b)
	assertDenied(t, d, "DELETE FROM "+ident(f.table), a, b)
	assertNoCopy(t, d, f, a, b)

	if n := countAs(t, d.Runtime, a, f.table); n != 1 {
		t.Fatalf("tenant A has %d rows of %s afterwards, want its 1 row untouched", n, f.table)
	}
	if n := countAs(t, d.Runtime, b, f.table); n != 0 {
		t.Fatalf("tenant B has %d rows of %s afterwards, want 0", n, f.table)
	}
}

// TestNoTenantSettingSurvivesAnyExitPath: however fn leaves WithTenant (an error, a
// panic, or a cancelled context), the next query on the same pool runs with no tenant.
// The pool has one connection, so the next query reuses the connection WithTenant used,
// unless the cancel tore it down; then a new connection is fine as long as it is clean.
func TestNoTenantSettingSurvivesAnyExitPath(t *testing.T) {
	d := testdb.New(t)
	a := seedTenant(t, d, "studio-a")
	boom := errors.New("boom")
	type sentinel struct{ msg string }
	kaboom := &sentinel{"kaboom"}

	cases := []struct {
		name string
		// run calls WithTenant on r and fails the test unless the exit path happened.
		run func(t *testing.T, r *rls.Runner, pool *pgxpool.Pool)
		// samePID is false where the cancel may legitimately close the connection.
		samePID bool
	}{
		{
			name:    "error",
			samePID: true,
			run: func(t *testing.T, r *rls.Runner, _ *pgxpool.Pool) {
				ctx := context.Background()
				err := r.WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
					if err := insertClient(ctx, q, a); err != nil {
						return err
					}
					return boom
				})
				if !errors.Is(err, boom) {
					t.Fatalf("err = %v, want %v", err, boom)
				}
			},
		},
		{
			name:    "panic",
			samePID: true,
			run: func(t *testing.T, r *rls.Runner, _ *pgxpool.Pool) {
				ctx := context.Background()
				got := func() (p any) {
					defer func() { p = recover() }()
					_ = r.WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
						if err := insertClient(ctx, q, a); err != nil {
							t.Errorf("insert: %v", err)
							return err
						}
						panic(kaboom)
					})
					return nil
				}()
				if got != kaboom {
					t.Fatalf("recovered %v, want %v", got, kaboom)
				}
			},
		},
		{
			// The context is cancelled between two statements of the open transaction.
			// pgx refuses the second statement without touching the connection, so the
			// connection is reused and the check below has something to catch.
			name:    "cancel between statements",
			samePID: true,
			run: func(t *testing.T, r *rls.Runner, _ *pgxpool.Pool) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				err := r.WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
					if err := insertClient(ctx, q, a); err != nil {
						return err
					}
					cancel()
					return insertClient(ctx, q, a)
				})
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("err = %v, want context.Canceled", err)
				}
			},
		},
		{
			// The context is cancelled while a statement is running: the insert waits
			// on a unique-key lock held by another transaction, and is cancelled there.
			name:    "cancel during statement",
			samePID: false,
			run: func(t *testing.T, r *rls.Runner, pool *pgxpool.Pool) {
				bg := context.Background()
				email := "held@example.com"

				blocker, err := d.Runtime.Begin(bg)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = blocker.Rollback(bg) }()
				setScope(t, blocker, rls.System(a))
				if _, err := sqlc.New(blocker).CreateClient(bg, sqlc.CreateClientParams{
					TenantID: a, Name: "Blocker", Email: &email,
				}); err != nil {
					t.Fatal(err)
				}

				var pid int32
				if err := pool.QueryRow(bg, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
					t.Fatal(err)
				}

				ctx, cancel := context.WithCancel(bg)
				defer cancel()
				waited := make(chan error, 1)
				go func() { waited <- cancelOnceWaiting(d.Runtime, pid, cancel) }()

				err = r.WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error {
					if err := insertClient(ctx, q, a); err != nil {
						return err
					}
					_, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: a, Name: "Waiter", Email: &email})
					return err
				})
				if werr := <-waited; werr != nil {
					t.Fatalf("the insert was never seen waiting on the lock: %v", werr)
				}
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("err = %v, want context.Canceled", err)
				}
				if err := blocker.Rollback(bg); err != nil {
					t.Fatalf("roll back blocker: %v", err)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := singleConnPool(t, d)
			pidBefore := backendPID(t, pool)

			tc.run(t, rls.New(pool), pool)

			pidAfter, leaked := backendPIDAndSettings(t, pool)
			t.Logf("backend pid %d -> %d", pidBefore, pidAfter)
			if tc.samePID && pidAfter != pidBefore {
				t.Fatalf("backend pid changed %d -> %d; the test did not reuse the connection", pidBefore, pidAfter)
			}
			if len(leaked) > 0 {
				t.Fatalf("settings survived on the connection (pid %d -> %d): %v", pidBefore, pidAfter, leaked)
			}
			if n := countAs(t, d.Runtime, a, "clients"); n != 0 {
				t.Fatalf("tenant A has %d clients after a failed WithTenant, want 0", n)
			}
		})
	}
}

// TestGlobalAfterWithTenantSeesNoTenant: Global on the connection WithTenant just used
// sees no tenant rows. A pool of one connection, with the same backend pid before and
// after, proves both ran on the same physical connection.
func TestGlobalAfterWithTenantSeesNoTenant(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	a := seedTenant(t, d, "studio-a")
	pool := singleConnPool(t, d)
	r := rls.New(pool)
	pidBefore := backendPID(t, pool)

	if err := r.WithTenant(ctx, rls.System(a), func(q *sqlc.Queries) error { return insertClient(ctx, q, a) }); err != nil {
		t.Fatalf("WithTenant: %v", err)
	}
	var clients []sqlc.Client
	if err := r.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		clients, err = q.ListClients(ctx)
		return err
	}); err != nil {
		t.Fatalf("Global: %v", err)
	}

	if pidAfter := backendPID(t, pool); pidAfter != pidBefore {
		t.Fatalf("backend pid changed %d -> %d; the test did not reuse the connection", pidBefore, pidAfter)
	}
	if n := countAs(t, d.Runtime, a, "clients"); n != 1 {
		t.Fatalf("tenant A has %d clients, want the 1 committed by WithTenant", n)
	}
	if len(clients) != 0 {
		t.Fatalf("Global after WithTenant sees %d clients, want 0: %+v", len(clients), clients)
	}
}

// tenantTables lists the tables in public with a tenant_id column, minus globalTables.
//
// It reads pg_catalog rather than information_schema.columns: information_schema only
// shows a role the columns it has privileges on, so a tenant table app_runtime has no
// grant on would be invisible here and silently skip the meta-test.
func tenantTables(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT c.relname
		FROM pg_catalog.pg_class c
		JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		JOIN pg_catalog.pg_attribute a ON a.attrelid = c.oid
		WHERE n.nspname = 'public'
		  AND c.relkind IN ('r', 'p')
		  AND a.attname = 'tenant_id'
		  AND a.attnum > 0
		  AND NOT a.attisdropped
		ORDER BY c.relname`)
	if err != nil {
		t.Fatalf("list tenant tables: %v", err)
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("list tenant tables: %v", err)
	}
	return slices.DeleteFunc(all, func(name string) bool { return slices.Contains(globalTables, name) })
}

type policy struct {
	name, cmd, roles, permissive string
	using, check                 *string // nil when the policy has no such expression
}

func (p policy) equal(o policy) bool {
	return p.name == o.name && p.cmd == o.cmd && p.roles == o.roles && p.permissive == o.permissive &&
		show(p.using) == show(o.using) && show(p.check) == show(o.check)
}

func show(expr *string) string {
	if expr == nil {
		return "<none>"
	}
	return *expr
}

func tablePolicies(t *testing.T, pool *pgxpool.Pool, table string) []policy {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
		SELECT policyname, cmd, roles::text, permissive, qual, with_check
		FROM pg_catalog.pg_policies
		WHERE schemaname = 'public' AND tablename = $1
		ORDER BY policyname`, table)
	if err != nil {
		t.Fatalf("list policies of %s: %v", table, err)
	}
	ps, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (policy, error) {
		var p policy
		err := row.Scan(&p.name, &p.cmd, &p.roles, &p.permissive, &p.using, &p.check)
		return p, err
	})
	if err != nil {
		t.Fatalf("list policies of %s: %v", table, err)
	}
	return ps
}

func tableExists(t *testing.T, pool *pgxpool.Pool, table string) bool {
	t.Helper()
	var ok bool
	err := pool.QueryRow(context.Background(), `
		SELECT EXISTS (
			SELECT 1 FROM pg_catalog.pg_class c
			JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'public' AND c.relname = $1)`, table).Scan(&ok)
	if err != nil {
		t.Fatalf("look up table %s: %v", table, err)
	}
	return ok
}

// seedTenant creates a tenant through the owner pool. tenants is a global table.
func seedTenant(t *testing.T, d testdb.DB, slug string) uuid.UUID {
	t.Helper()
	tn, err := sqlc.New(d.Owner).CreateTenant(context.Background(), sqlc.CreateTenantParams{
		Slug: slug, Name: slug, DefaultLocale: "pt-PT",
	})
	if err != nil {
		t.Fatalf("create tenant %s: %v", slug, err)
	}
	return tn.ID
}

// seedTenantPair creates two fresh tenants, so each fixture subtest starts from zero rows.
func seedTenantPair(t *testing.T, d testdb.DB) (a, b uuid.UUID) {
	t.Helper()
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]
	return seedTenant(t, d, "a-"+suffix), seedTenant(t, d, "b-"+suffix)
}

// insertAs runs the fixture's insert of an unassigned row for tenantID through the real
// Runner, as the system scope.
func insertAs(t *testing.T, r *rls.Runner, f fixture, tenantID uuid.UUID) {
	t.Helper()
	insertIn(t, r, rls.System(tenantID), f, uuid.Nil)
}

// insertIn runs the fixture's insert for s.TenantID and assignee through the real Runner
// in scope s, and returns the new row's id.
func insertIn(t *testing.T, r *rls.Runner, s rls.Scope, f fixture, assignee uuid.UUID) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var id uuid.UUID
	if err := r.WithTenant(ctx, s, func(q *sqlc.Queries) error {
		var err error
		id, err = f.insert(ctx, q, s.TenantID, assignee)
		return err
	}); err != nil {
		t.Fatalf("insert into %s as %s: %v", f.table, s.Role, err)
	}
	return id
}

func insertClient(ctx context.Context, q *sqlc.Queries, tenantID uuid.UUID) error {
	_, err := q.CreateClient(ctx, sqlc.CreateClientParams{TenantID: tenantID, Name: "Ana"})
	return err
}

// setScopeSQL is the statement rls.WithTenant runs: all three settings, transaction-local.
const setScopeSQL = `SELECT set_config('app.tenant_id', $1, true), set_config('app.user_id', $2, true), set_config('app.role', $3, true)`

// setScope sets s on tx with setScopeSQL. A uuid.Nil user is the empty string, as in
// rls.WithTenant.
func setScope(t *testing.T, tx pgx.Tx, s rls.Scope) {
	t.Helper()
	user := ""
	if s.UserID != uuid.Nil {
		user = s.UserID.String()
	}
	if _, err := tx.Exec(context.Background(), setScopeSQL, s.TenantID.String(), user, string(s.Role)); err != nil {
		t.Fatalf("set scope: %v", err)
	}
}

// inScopeTx runs fn in a transaction in scope s and always rolls back.
//
// The suite needs raw SQL over any table name, which *sqlc.Queries cannot run, so this
// sets the scope with the very statement rls.WithTenant uses. Inserts still go through
// the real Runner; this helper only reads, or attempts writes it then discards.
func inScopeTx(t *testing.T, pool *pgxpool.Pool, s rls.Scope, fn func(tx pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	setScope(t, tx, s)
	return fn(tx)
}

// inTenantTx is inScopeTx as the system scope of tenantID: it sees every row of the
// tenant, so tenant isolation is all that filters.
func inTenantTx(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, fn func(tx pgx.Tx) error) error {
	t.Helper()
	return inScopeTx(t, pool, rls.System(tenantID), fn)
}

// countIn counts the rows of table that scope s can see.
func countIn(t *testing.T, pool *pgxpool.Pool, s rls.Scope, table string) int64 {
	t.Helper()
	var n int64
	if err := inScopeTx(t, pool, s, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), "SELECT count(*) FROM "+ident(table)).Scan(&n)
	}); err != nil {
		t.Fatalf("count %s as %s: %v", table, s.Role, err)
	}
	return n
}

// countAs counts the rows of table that tenantID can see, as the system scope.
func countAs(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, table string) int64 {
	t.Helper()
	return countIn(t, pool, rls.System(tenantID), table)
}

// execAs runs sql as tenantID, discards the result and returns the rows it affected.
func execAs(t *testing.T, pool *pgxpool.Pool, tenantID uuid.UUID, sql string) int64 {
	t.Helper()
	var n int64
	if err := inTenantTx(t, pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(context.Background(), sql)
		n = tag.RowsAffected()
		return err
	}); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func ident(table string) string { return pgx.Identifier{"public", table}.Sanitize() }

func isRLSViolation(err error) bool {
	var pgErr *pgconn.PgError
	// 42501 is also a missing GRANT ("permission denied for table"), so check the message.
	return errors.As(err, &pgErr) && pgErr.Code == "42501" &&
		strings.Contains(pgErr.Message, "row-level security")
}

// isPermissionDenied reports a missing privilege: 42501 with Postgres's "permission
// denied" message, not a row-level security refusal.
func isPermissionDenied(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42501" &&
		strings.Contains(pgErr.Message, "permission denied")
}

// singleConnPool opens a runtime pool of one connection, so consecutive uses share it.
func singleConnPool(t *testing.T, d testdb.DB) *pgxpool.Pool {
	t.Helper()
	cfg := d.Runtime.Config().Copy()
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func backendPID(t *testing.T, pool *pgxpool.Pool) int32 {
	t.Helper()
	pid, _ := backendPIDAndSettings(t, pool)
	return pid
}

// backendPIDAndSettings reads the connection's pid and the settings WithTenant sets, as
// "name=value" for each one that is set, on a fresh context. A transaction-local custom
// setting reads back as the empty string once its transaction has ended on a connection
// that has seen it, and NULL on one that never has. Both mean unset.
func backendPIDAndSettings(t *testing.T, pool *pgxpool.Pool) (int32, []string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var pid int32
	var tenant, user, role *string
	if err := pool.QueryRow(ctx, `SELECT pg_backend_pid(), current_setting('app.tenant_id', true),
		current_setting('app.user_id', true), current_setting('app.role', true)`).Scan(&pid, &tenant, &user, &role); err != nil {
		t.Fatalf("read backend pid and settings: %v", err)
	}
	var set []string
	for name, v := range map[string]*string{"app.tenant_id": tenant, "app.user_id": user, "app.role": role} {
		if v != nil && *v != "" {
			set = append(set, name+"="+*v)
		}
	}
	return pid, set
}

// cancelOnceWaiting polls until backend pid is waiting on a lock, then calls cancel. It
// cancels anyway, and returns an error, if that has not happened within 10 seconds.
func cancelOnceWaiting(pool *pgxpool.Pool, pid int32, cancel context.CancelFunc) error {
	defer cancel()
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	for {
		var waiting bool
		err := pool.QueryRow(ctx,
			"SELECT coalesce(wait_event_type = 'Lock', false) FROM pg_stat_activity WHERE pid = $1", pid).Scan(&waiting)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("poll pg_stat_activity: %w", err)
		}
		if waiting {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("backend %d not waiting on a lock: %w", pid, ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
}
