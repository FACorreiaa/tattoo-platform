package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/campaigns"
	"tt-platform-api/internal/features/consent"
	"tt-platform-api/internal/features/vip"
	"tt-platform-api/internal/platform/i18n"
	"tt-platform-api/internal/platform/rls"
)

// demoLocale is the demo studio's language, for its tiers' perks and its campaigns.
const demoLocale = "pt-PT"

// seedEvent is one event of the demo studio's ledger. Its note, seed:<n> with n its index
// in demoEvents, is how a re-run finds it; daysAgo dates it from the run, so the demo
// never decays. Keep the indexes stable: append, never reorder.
type seedEvent struct {
	email   string
	kind    string
	euros   int64
	daysAgo int
}

// demoEvents spread the demo clients across the default tiers (Bronze 50, Silver 150,
// Gold 350, Black 700): Black 1, Gold 2, Silver 3, Bronze 4, and 15 untiered, three of
// them with a little activity below Bronze. Every tiered client's latest activity is
// under 60 days old, so recency is 1.0 and each score is its raw points, well inside its
// band. Tiago Carvalho has no events: vip.spec.ts records his and needs him untiered.
var demoEvents = []seedEvent{
	// Marta Costa, Black: 5 sessions (200) + €5,480 spent (548) + 5 bookings kept (50) +
	// 1 shop purchase (15) + 3 replies (6) = 819.
	{"marta.costa@example.test", vip.KindSession, 1500, 15},
	{"marta.costa@example.test", vip.KindSession, 1200, 95},
	{"marta.costa@example.test", vip.KindSession, 1000, 200},
	{"marta.costa@example.test", vip.KindSession, 900, 380},
	{"marta.costa@example.test", vip.KindSession, 800, 500},
	{"marta.costa@example.test", vip.KindBookingKept, 0, 15},
	{"marta.costa@example.test", vip.KindBookingKept, 0, 95},
	{"marta.costa@example.test", vip.KindBookingKept, 0, 200},
	{"marta.costa@example.test", vip.KindBookingKept, 0, 380},
	{"marta.costa@example.test", vip.KindBookingKept, 0, 500},
	{"marta.costa@example.test", vip.KindShopPurchase, 80, 30},
	{"marta.costa@example.test", vip.KindReply, 0, 14},
	{"marta.costa@example.test", vip.KindReply, 0, 94},
	{"marta.costa@example.test", vip.KindReply, 0, 199},
	// Inês Rodrigues, Gold: 4 sessions (160) + €2,620 (262) + 3 bookings (30) + 1 shop
	// purchase (15) + 2 replies (4) = 471.
	{"ines.rodrigues@example.test", vip.KindSession, 900, 10},
	{"ines.rodrigues@example.test", vip.KindSession, 700, 150},
	{"ines.rodrigues@example.test", vip.KindSession, 400, 320},
	{"ines.rodrigues@example.test", vip.KindSession, 500, 400},
	{"ines.rodrigues@example.test", vip.KindShopPurchase, 120, 40},
	{"ines.rodrigues@example.test", vip.KindBookingKept, 0, 10},
	{"ines.rodrigues@example.test", vip.KindBookingKept, 0, 150},
	{"ines.rodrigues@example.test", vip.KindBookingKept, 0, 320},
	{"ines.rodrigues@example.test", vip.KindReply, 0, 9},
	{"ines.rodrigues@example.test", vip.KindReply, 0, 149},
	// João Pereira, Gold: 3 sessions (120) + €2,450 (245) + 3 bookings (30) + 1 shop
	// purchase (15) + 4 replies (8) = 418.
	{"joao.pereira@example.test", vip.KindSession, 1000, 25},
	{"joao.pereira@example.test", vip.KindSession, 800, 180},
	{"joao.pereira@example.test", vip.KindSession, 600, 370},
	{"joao.pereira@example.test", vip.KindShopPurchase, 50, 60},
	{"joao.pereira@example.test", vip.KindBookingKept, 0, 25},
	{"joao.pereira@example.test", vip.KindBookingKept, 0, 180},
	{"joao.pereira@example.test", vip.KindBookingKept, 0, 370},
	{"joao.pereira@example.test", vip.KindReply, 0, 24},
	{"joao.pereira@example.test", vip.KindReply, 0, 59},
	{"joao.pereira@example.test", vip.KindReply, 0, 179},
	{"joao.pereira@example.test", vip.KindReply, 0, 369},
	// Diogo Martins, Silver: 2 sessions (80) + €1,200 (120) + 2 bookings (20) + 1 reply
	// (2) = 222.
	{"diogo.martins@example.test", vip.KindSession, 700, 20},
	{"diogo.martins@example.test", vip.KindSession, 500, 200},
	{"diogo.martins@example.test", vip.KindBookingKept, 0, 20},
	{"diogo.martins@example.test", vip.KindBookingKept, 0, 200},
	{"diogo.martins@example.test", vip.KindReply, 0, 19},
	// Miguel Sousa, Silver: 2 sessions (80) + €1,090 (109) + 2 bookings (20) + 1 shop
	// purchase (15) = 224.
	{"miguel.sousa@example.test", vip.KindSession, 600, 35},
	{"miguel.sousa@example.test", vip.KindSession, 450, 260},
	{"miguel.sousa@example.test", vip.KindBookingKept, 0, 35},
	{"miguel.sousa@example.test", vip.KindBookingKept, 0, 260},
	{"miguel.sousa@example.test", vip.KindShopPurchase, 40, 55},
	// Sofia Almeida, Silver, the client without email consent: 2 sessions (80) + €1,200
	// (120) + 1 booking (10) + 3 replies (6) = 216.
	{"sofia.almeida@example.test", vip.KindSession, 800, 50},
	{"sofia.almeida@example.test", vip.KindSession, 400, 210},
	{"sofia.almeida@example.test", vip.KindBookingKept, 0, 50},
	{"sofia.almeida@example.test", vip.KindReply, 0, 48},
	{"sofia.almeida@example.test", vip.KindReply, 0, 47},
	{"sofia.almeida@example.test", vip.KindReply, 0, 46},
	// Bronze: Rita Gomes 40 + 45 + 10 = 95; Pedro Ribeiro 40 + 35 + 4 = 79; Catarina Lopes
	// 40 + 50 + 10 = 100; Rui Teixeira 40 + 33 (€330) + 15 = 88.
	{"rita.gomes@example.test", vip.KindSession, 450, 30},
	{"rita.gomes@example.test", vip.KindBookingKept, 0, 30},
	{"pedro.ribeiro@example.test", vip.KindSession, 350, 40},
	{"pedro.ribeiro@example.test", vip.KindReply, 0, 39},
	{"pedro.ribeiro@example.test", vip.KindReply, 0, 38},
	{"catarina.lopes@example.test", vip.KindSession, 500, 45},
	{"catarina.lopes@example.test", vip.KindBookingKept, 0, 45},
	{"rui.teixeira@example.test", vip.KindSession, 300, 20},
	{"rui.teixeira@example.test", vip.KindShopPurchase, 30, 5},
	// Untiered, with some activity: Joana Monteiro 10, Francisco Moreira 4, Lucía
	// Fernández 15 + 6 = 21.
	{"joana.monteiro@example.test", vip.KindBookingKept, 0, 12},
	{"francisco.moreira@example.test", vip.KindReply, 0, 3},
	{"francisco.moreira@example.test", vip.KindReply, 0, 2},
	{"lucia.fernandez@example.test", vip.KindShopPurchase, 60, 25},
}

// noEmailConsent is the one demo client without email consent: a Silver client, so a
// Gold and Black email campaign still reaches all three of its clients.
const noEmailConsent = "sofia.almeida@example.test"

// whatsAppConsent are the four demo clients with WhatsApp consent, one per tier.
var whatsAppConsent = []string{
	"marta.costa@example.test",    // Black
	"ines.rodrigues@example.test", // Gold
	"diogo.martins@example.test",  // Silver
	"rita.gomes@example.test",     // Bronze
}

// seedConsentProof is the proof the seeded consents carry.
const seedConsentProof = "Formulário em papel no estúdio (dados de demonstração)"

// The seed's two campaigns, found again by name and by having no author: every campaign a
// member creates has one.
const (
	sentCampaignName  = "Oferta Gold e Black"
	draftCampaignName = "Guest spot de @tp.demo.guest"
)

// seedDemoActivity gives the demo studio its VIP and campaign state, and puts it back on
// every run: events the seed did not write go (void rows with them), seed events are
// re-dated from now, seeded consents withdrawn since are granted again, campaigns the seed
// did not create go with their messages, and every client is rescored. It writes through
// sqlc as the system scope and enqueues nothing: the seed's runner has no job inserter.
func seedDemoActivity(ctx context.Context, runner *rls.Runner, demoID uuid.UUID) error {
	var ownerID uuid.UUID
	if err := runner.Global(ctx, func(q *sqlc.Queries) error {
		var err error
		ownerID, err = q.EnsureUserByEmail(ctx, studios[0].ownerEmail)
		return err
	}); err != nil {
		return fmt.Errorf("demo owner: %w", err)
	}
	today, err := studioToday()
	if err != nil {
		return err
	}
	at := now()
	err = runner.WithTenant(ctx, rls.System(demoID), func(q *sqlc.Queries) error {
		ids, err := demoClientIDs(ctx, q)
		if err != nil {
			return err
		}
		if err := seedEvents(ctx, q, demoID, ids, at); err != nil {
			return err
		}
		return seedConsents(ctx, q, demoID, ids, ownerID)
	})
	if err != nil {
		return fmt.Errorf("seed demo activity: %w", err)
	}
	svc := vip.NewService(runner, now)
	if err := svc.RecomputeTenant(ctx, demoID); err != nil {
		return fmt.Errorf("score demo clients: %w", err)
	}
	// After the recompute: the sent campaign's messages go to the clients holding its tiers.
	err = runner.WithTenant(ctx, rls.System(demoID), func(q *sqlc.Queries) error {
		return seedCampaigns(ctx, q, demoID, today)
	})
	if err != nil {
		return fmt.Errorf("seed demo campaigns: %w", err)
	}
	return nil
}

// demoClientIDs maps each demo client's email to its id.
func demoClientIDs(ctx context.Context, q *sqlc.Queries) (map[string]uuid.UUID, error) {
	cs, err := q.ListClients(ctx)
	if err != nil {
		return nil, err
	}
	ids := make(map[string]uuid.UUID, len(cs))
	for i := range cs {
		if cs[i].Email != nil {
			ids[*cs[i].Email] = cs[i].ID
		}
	}
	return ids, nil
}

func clientID(ids map[string]uuid.UUID, email string) (uuid.UUID, error) {
	id, ok := ids[email]
	if !ok {
		return uuid.Nil, fmt.Errorf("no demo client %s", email)
	}
	return id, nil
}

// seedEvents deletes the events the seed did not write, then writes each seed event,
// updating it in place when it exists.
func seedEvents(ctx context.Context, q *sqlc.Queries, demoID uuid.UUID, ids map[string]uuid.UUID, at time.Time) error {
	if _, err := q.DeleteUnseededClientEvents(ctx); err != nil {
		return fmt.Errorf("delete unseeded events: %w", err)
	}
	for i, e := range demoEvents {
		id, err := clientID(ids, e.email)
		if err != nil {
			return err
		}
		note := fmt.Sprintf("seed:%d", i)
		occurred := at.Add(-time.Duration(e.daysAgo) * 24 * time.Hour)
		n, err := q.UpdateSeedClientEvent(ctx, sqlc.UpdateSeedClientEventParams{
			ClientID: id, Kind: e.kind, ValueCents: e.euros * 100, OccurredAt: occurred, Note: &note,
		})
		if err != nil {
			return fmt.Errorf("event %s: %w", note, err)
		}
		if n > 0 {
			continue
		}
		if _, err := q.InsertClientEvent(ctx, sqlc.InsertClientEventParams{
			TenantID: demoID, ClientID: id, Kind: e.kind, ValueCents: e.euros * 100, OccurredAt: occurred, Note: &note,
		}); err != nil {
			return fmt.Errorf("event %s: %w", note, err)
		}
	}
	return nil
}

// seedConsents grants email consent to every demo client but noEmailConsent and WhatsApp
// consent to whatsAppConsent, appending a grant only where the current consent is not
// granted: none yet, or withdrawn since the last run.
func seedConsents(ctx context.Context, q *sqlc.Queries, demoID uuid.UUID, ids map[string]uuid.UUID, ownerID uuid.UUID) error {
	type grant struct{ email, channel string }
	grants := make([]grant, 0, len(demoClients)+len(whatsAppConsent))
	for _, c := range demoClients {
		if c.Email != noEmailConsent {
			grants = append(grants, grant{c.Email, string(consent.ChannelEmail)})
		}
	}
	for _, email := range whatsAppConsent {
		grants = append(grants, grant{email, string(consent.ChannelWhatsApp)})
	}
	for _, g := range grants {
		id, err := clientID(ids, g.email)
		if err != nil {
			return err
		}
		cur, err := q.CurrentClientConsent(ctx, sqlc.CurrentClientConsentParams{ClientID: id, Channel: g.channel})
		switch {
		case err == nil && cur.Status == string(consent.StatusGranted):
			continue
		case err != nil && !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("consent of %s: %w", g.email, err)
		}
		if _, err := q.InsertConsent(ctx, sqlc.InsertConsentParams{
			TenantID: demoID, ClientID: id, Channel: g.channel, Status: string(consent.StatusGranted),
			Proof: seedConsentProof, WordingVersion: consent.WordingVersion, RecordedBy: &ownerID,
		}); err != nil {
			return fmt.Errorf("consent of %s: %w", g.email, err)
		}
	}
	return nil
}

// seedCampaigns keeps the seed's two campaigns and deletes every other: a sent email promo
// for Gold and Black, and a guest-spot email draft announcing the guest's current spot. A
// seed campaign in the wrong state (the draft sent from the console) is deleted and made
// again; the draft is pointed at today's spot on every run.
func seedCampaigns(ctx context.Context, q *sqlc.Queries, demoID uuid.UUID, today time.Time) error {
	tiers, err := q.ListVipTiers(ctx)
	if err != nil {
		return err
	}
	spotID, err := announcedSpot(ctx, q, today)
	if err != nil {
		return err
	}
	existing, err := q.ListCampaignsWithCounts(ctx)
	if err != nil {
		return err
	}
	var sentID, draftID uuid.UUID
	for i := range existing {
		c := &existing[i].Campaign
		switch {
		case c.CreatedBy == nil && c.Name == sentCampaignName && c.Status == string(campaigns.StatusSent) && sentID == uuid.Nil:
			sentID = c.ID
		case c.CreatedBy == nil && c.Name == draftCampaignName && c.Status == string(campaigns.StatusDraft) && draftID == uuid.Nil:
			draftID = c.ID
		default:
			if err := q.DeleteCampaign(ctx, c.ID); err != nil {
				return fmt.Errorf("delete campaign %s: %w", c.ID, err)
			}
		}
	}
	if sentID == uuid.Nil {
		if err := seedSentCampaign(ctx, q, demoID, tiers); err != nil {
			return err
		}
	}
	return seedDraftCampaign(ctx, q, demoID, draftID, tiers, spotID)
}

// announcedSpot is the demo guest's confirmed, announced spot covering today; seedGuest
// has made sure there is one.
func announcedSpot(ctx context.Context, q *sqlc.Queries, today time.Time) (uuid.UUID, error) {
	spots, err := q.ListGuestSpots(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	for i := range spots {
		s := &spots[i]
		if s.Email == guestEmail && s.Status == "confirmed" && s.Announce && !s.StartsOn.After(today) && !s.EndsOn.Before(today) {
			return s.ID, nil
		}
	}
	return uuid.Nil, errors.New("the demo guest has no announced spot today")
}

func tierIDs(tiers []sqlc.VipTier, names ...string) []uuid.UUID {
	out := []uuid.UUID{}
	for _, t := range tiers {
		if slices.Contains(names, t.Name) {
			out = append(out, t.ID)
		}
	}
	return out
}

func audience(ids []uuid.UUID, untiered bool) (json.RawMessage, error) {
	return json.Marshal(map[string]any{"tierIds": ids, "includeUntiered": untiered})
}

// template is the studio's default subject and body for a kind of email campaign.
func template(kind campaigns.Kind) (subject, body string, err error) {
	prefix := "campaign." + string(kind) + ".email."
	if subject, err = i18n.Message(demoLocale, prefix+"subject"); err != nil {
		return "", "", err
	}
	body, err = i18n.Message(demoLocale, prefix+"body")
	return subject, body, err
}

// seedSentCampaign writes the sent Gold and Black promo with one sent message per client
// it reached, rendered as the send would: Gold and Black clients with email consent.
func seedSentCampaign(ctx context.Context, q *sqlc.Queries, demoID uuid.UUID, tiers []sqlc.VipTier) error {
	subject, body, err := template(campaigns.KindPromo)
	if err != nil {
		return err
	}
	ids := tierIDs(tiers, "Gold", "Black")
	aud, err := audience(ids, false)
	if err != nil {
		return err
	}
	c, err := q.InsertCampaign(ctx, sqlc.InsertCampaignParams{
		TenantID: demoID, Kind: string(campaigns.KindPromo), Channel: string(campaigns.ChannelEmail),
		Name: sentCampaignName, Audience: aud, Subject: &subject, Body: body,
	})
	if err != nil {
		return fmt.Errorf("sent campaign: %w", err)
	}
	if _, err := q.MarkCampaignSent(ctx, c.ID); err != nil {
		return fmt.Errorf("sent campaign: %w", err)
	}
	st, err := q.GetCampaignStudio(ctx, demoID)
	if err != nil {
		return err
	}
	clients, err := q.CampaignAudience(ctx, sqlc.CampaignAudienceParams{Channel: string(campaigns.ChannelEmail), TierIds: ids})
	if err != nil {
		return err
	}
	for i := range clients {
		cl := &clients[i]
		if !cl.Consented || cl.Email == nil || cl.TierName == nil || cl.DiscountPct == nil {
			continue
		}
		v := campaigns.Vars{Name: cl.Name, Tier: *cl.TierName, Discount: int(*cl.DiscountPct), Studio: st.Name}
		s, err := campaigns.Render(subject, v)
		if err != nil {
			return err
		}
		b, err := campaigns.Render(body, v)
		if err != nil {
			return err
		}
		msgID, err := q.InsertCampaignMessage(ctx, sqlc.InsertCampaignMessageParams{
			TenantID: demoID, CampaignID: c.ID, ClientID: cl.ID, Channel: string(campaigns.ChannelEmail), Subject: &s, Body: b,
		})
		if err != nil {
			return fmt.Errorf("message to %s: %w", cl.Name, err)
		}
		if _, err := q.FinishCampaignEmail(ctx, sqlc.FinishCampaignEmailParams{ID: msgID, Status: campaigns.MessageSent}); err != nil {
			return fmt.Errorf("message to %s: %w", cl.Name, err)
		}
	}
	return nil
}

// seedDraftCampaign writes the guest-spot draft for every client, tiered or not, or puts
// the existing one back to the seed's text and today's spot.
func seedDraftCampaign(ctx context.Context, q *sqlc.Queries, demoID, draftID uuid.UUID, tiers []sqlc.VipTier, spotID uuid.UUID) error {
	subject, body, err := template(campaigns.KindGuestSpot)
	if err != nil {
		return err
	}
	all := make([]uuid.UUID, 0, len(tiers))
	for _, t := range tiers {
		all = append(all, t.ID)
	}
	aud, err := audience(all, true)
	if err != nil {
		return err
	}
	if draftID != uuid.Nil {
		_, err = q.UpdateCampaignDraft(ctx, sqlc.UpdateCampaignDraftParams{
			ID: draftID, Kind: string(campaigns.KindGuestSpot), Channel: string(campaigns.ChannelEmail), Name: draftCampaignName,
			Audience: aud, Subject: &subject, Body: body, GuestSpotID: &spotID,
		})
	} else {
		_, err = q.InsertCampaign(ctx, sqlc.InsertCampaignParams{
			TenantID: demoID, Kind: string(campaigns.KindGuestSpot), Channel: string(campaigns.ChannelEmail), Name: draftCampaignName,
			Audience: aud, Subject: &subject, Body: body, GuestSpotID: &spotID,
		})
	}
	if err != nil {
		return fmt.Errorf("guest-spot draft: %w", err)
	}
	return nil
}
