package main

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
)

// demoServices are what the demo studio sells, in the order they are listed.
var demoServices = []agenda.StudioService{
	{Name: "Flash pequeno", Description: "Um desenho do livro de flash, até 6 cm.", PriceCents: 80_00, DurationMinutes: 60, DepositCents: 20_00, BookableOnline: true},
	{Name: "Fine line à medida", Description: "Desenho feito para ti, em linha fina.", PriceCents: 150_00, PriceFrom: true, DurationMinutes: 120, DepositCents: 50_00, BookableOnline: true},
	{Name: "Sessão longa", Description: "Peças grandes, combinadas antes no estúdio.", PriceCents: 450_00, PriceFrom: true, DurationMinutes: 300, DepositCents: 100_00},
}

// demoOwnerName is the demo owner's public name.
const demoOwnerName = "Leonor Vaz"

// The demo owner's week: Tuesday (2) to Saturday (6), with lunch from 13:00 to 14:00.
const (
	firstOpenDay, lastOpenDay = 2, 6
	morningStart, morningEnd  = 10 * 60, 13 * 60
	afternoonStart            = 14 * 60
	afternoonEnd              = 19 * 60
)

// demoSession is a session of the demo studio. openDays counts the owner's open days from
// today, back when negative; 0 is today itself, open or not.
type demoSession struct {
	email    string
	service  int // index in demoServices
	openDays int
	startMin int
	missed   bool
	form     bool // the client sent demoForm
}

// demoSessions are for clients below every tier. The first past one still waits for its
// outcome. The other was missed, and not completed: a missed session earns nothing, so the
// ledger holds demoEvents alone and the tier spread cannot move.
var demoSessions = []demoSession{
	{email: "rafael.cardoso@example.test", service: 0, openDays: -1, startMin: morningStart},
	{email: "oliver.bennett@example.test", service: 1, openDays: -3, startMin: afternoonStart, missed: true},
	{email: "carmen.navarro@example.test", service: 1, openDays: 0, startMin: 15 * 60},
	{email: "ana.ferreira@example.test", service: 0, openDays: 1, startMin: morningStart + 60},
	{email: "larissa.barbosa@example.test", service: 2, openDays: 2, startMin: afternoonStart, form: true},
	{email: "emily.carter@example.test", service: 1, openDays: 4, startMin: morningStart},
}

// demoForm is what the client of one session to come said before it.
var demoForm = sqlc.PutAppointmentFormParams{
	Idea:        new("Uma peónia com folhas, a acompanhar a curva do ombro."),
	DesignNotes: new("Linha fina e sombra leve, sem cor."),
	BudgetCents: new(int32(600_00)),
	View:        new("back"), Zone: new("shoulder"), Side: new("right"),
	WidthCm: pgtype.Numeric{Int: big.NewInt(18), Valid: true},
}

// demoRequest is a time a visitor asked for, still waiting for an answer.
type demoRequest struct {
	name, locale, note string
	phone, email       *string
	service            int // index in demoServices
	openDays, startMin int // as in demoSession
}

// demoRequests are at least three days away, so that each waits the whole 48 hours a studio
// has to answer, and on open days demoSessions leaves free. One left a phone alone, which the
// studio answers by hand.
var demoRequests = []demoRequest{
	{
		name: "Teresa Lobo", locale: "pt-PT", email: new("teresa.lobo@example.test"), service: 1, openDays: 3, startMin: 16 * 60,
		note: "Um ramo de alfazema no antebraço, com uns 10 cm.",
	},
	{
		name: "Grace Miller", locale: "en", phone: new("+447700900401"), service: 0, openDays: 5, startMin: morningStart,
		note: "The small swallow from your flash book.",
	},
}

// The session of the seeded reminder: demoServices' first, tomorrow, whatever day that is. No
// session of demoSessions or demoRequests on the owner's next open day is this late, and the
// others are never tomorrow.
const (
	remindedService  = 0
	remindedStartMin = 17 * 60
)

// demoRequestLife is how long a studio has to answer a request, as in the agenda.
const demoRequestLife = 48 * time.Hour

// demoPolicies are the demo studio's texts, in its own words, and say so: nobody should take
// them for a studio's real terms.
var demoPolicies = agenda.Policies{
	Deposit:      "Texto de demonstração. Pedimos um sinal para guardar a hora. Combinamos contigo como o pagas e descontamo-lo no preço da sessão.",
	Cancellation: "Texto de demonstração. Podes mudar ou cancelar até 48 horas antes. Depois disso, ficamos com o sinal.",
	MinAge:       18,
	PreCare:      "Texto de demonstração. Vem com tempo, traz roupa confortável e um documento de identificação.",
	Aftercare:    "Texto de demonstração. No fim da sessão, explicamos-te como cuidar da tatuagem e damos-te as instruções por escrito.",
}

// demoSettings open the demo studio to bookings online.
var demoSettings = agenda.Settings{BookingEnabled: true, MinNoticeHours: 24, HorizonDays: 60}

// seedDemoAgenda puts the demo studio's agenda back: its services, its owner's name and
// hours, its booking settings and policies, demoSessions (one with the form its client sent)
// and demoRequests around today in the
// studio's time zone, and one reminder to send by hand. Everything else there goes, connected
// calendars and Instagram too, so the web end-to-end journeys start from the same place. It
// writes through the service the API uses, except the reset (see resetDemoAgenda) and what the
// service leaves to visitors and to the clock (seedForm, seedRequests, seedReminder).
func seedDemoAgenda(ctx context.Context, ownerPool *pgxpool.Pool) error {
	runner := rls.New(ownerPool)
	owner, err := demoOwner(ctx, runner)
	if err != nil {
		return err
	}
	if err := resetDemoAgenda(ctx, ownerPool, owner.TenantID); err != nil {
		return fmt.Errorf("reset the demo agenda: %w", err)
	}
	// No ledger and no leads: a missed session earns nothing and none here comes from a lead.
	svc := agenda.NewService(runner, now, nil, nil, nil, nil, nil, agenda.Config{})
	services := make([]uuid.UUID, len(demoServices))
	for i, s := range demoServices {
		stored, err := svc.CreateService(ctx, owner, s)
		if err != nil {
			return fmt.Errorf("demo service %s: %w", s.Name, err)
		}
		services[i] = stored.ID
	}
	week := make([]agenda.Range, 0, 2*(lastOpenDay-firstOpenDay+1))
	for day := firstOpenDay; day <= lastOpenDay; day++ {
		week = append(week,
			agenda.Range{Weekday: day, StartMin: morningStart, EndMin: morningEnd},
			agenda.Range{Weekday: day, StartMin: afternoonStart, EndMin: afternoonEnd})
	}
	if _, err := svc.PutArtist(ctx, owner, owner.UserID, agenda.ArtistInput{
		DisplayName: demoOwnerName, BookableOnline: true, Rules: week,
	}); err != nil {
		return fmt.Errorf("demo hours: %w", err)
	}
	if _, err := svc.UpdateSettings(ctx, owner, demoSettings); err != nil {
		return fmt.Errorf("demo booking settings: %w", err)
	}
	policies, err := svc.PutPolicies(ctx, owner, demoPolicies)
	if err != nil {
		return fmt.Errorf("demo policies: %w", err)
	}
	loc, err := studioLocation(ctx, svc, owner)
	if err != nil {
		return err
	}
	if err := seedSessions(ctx, runner, svc, owner, services, policies.Version, loc); err != nil {
		return err
	}
	if err := seedRequests(ctx, runner, owner, services, loc); err != nil {
		return err
	}
	return seedReminder(ctx, runner, svc, owner, services[remindedService], loc)
}

func seedSessions(ctx context.Context, runner *rls.Runner, svc *agenda.Service, owner tenancy.Principal, services []uuid.UUID, policyVersion int, loc *time.Location) error {
	var clients map[string]uuid.UUID
	err := runner.WithTenant(ctx, rls.System(owner.TenantID), func(q *sqlc.Queries) error {
		var err error
		clients, err = demoClientIDs(ctx, q)
		return err
	})
	if err != nil {
		return fmt.Errorf("demo sessions: %w", err)
	}
	for _, s := range demoSessions {
		client, err := clientID(clients, s.email)
		if err != nil {
			return err
		}
		y, m, d := openDay(now().In(loc), s.openDays).Date()
		booked, err := svc.CreateAppointment(ctx, owner, agenda.AppointmentInput{
			ArtistID: owner.UserID, ServiceID: &services[s.service], ClientID: &client,
			StartsAt: agenda.WallTime(y, m, d, s.startMin, loc), DurationMinutes: demoServices[s.service].DurationMinutes,
			Quiet: true, // nobody asked for these, and the seed has no job queue
		})
		if err != nil {
			return fmt.Errorf("demo session of %s: %w", s.email, err)
		}
		if s.form {
			if err := seedForm(ctx, runner, owner.TenantID, booked.Appointment.ID, policyVersion); err != nil {
				return fmt.Errorf("demo form of %s: %w", s.email, err)
			}
		}
		if !s.missed {
			continue
		}
		if _, err := svc.SetOutcome(ctx, owner, booked.Appointment.ID, "no_show", nil); err != nil {
			return fmt.Errorf("demo missed session of %s: %w", s.email, err)
		}
	}
	return nil
}

// seedForm stores demoForm for a session. The service takes a form only through the session's
// private link, which nobody has here, so it is written as the service would write it.
func seedForm(ctx context.Context, runner *rls.Runner, tenantID, appointmentID uuid.UUID, policyVersion int) error {
	form := demoForm
	form.TenantID, form.AppointmentID, form.SubmittedAt = tenantID, appointmentID, now()
	form.PolicyVersion = int32(policyVersion) //nolint:gosec // it came from an int4
	return runner.WithTenant(ctx, rls.System(tenantID), func(q *sqlc.Queries) error {
		_, err := q.PutAppointmentForm(ctx, form)
		return err
	})
}

// seedRequests stores demoRequests. The service takes a request only from a visitor, with a
// job for the studio's mail in the same transaction, and the seed has no job queue; so these
// are written here, as it would write them. Nobody has their private links.
func seedRequests(ctx context.Context, runner *rls.Runner, owner tenancy.Principal, services []uuid.UUID, loc *time.Location) error {
	at := now()
	expires := at.Add(demoRequestLife)
	err := runner.WithTenant(ctx, rls.System(owner.TenantID), func(q *sqlc.Queries) error {
		for i := range demoRequests {
			r := &demoRequests[i]
			s, err := q.GetService(ctx, services[r.service])
			if err != nil {
				return fmt.Errorf("of %s: %w", r.name, err)
			}
			y, m, d := openDay(at.In(loc), r.openDays).Date()
			start := agenda.WallTime(y, m, d, r.startMin, loc)
			_, err = q.CreateAppointment(ctx, sqlc.CreateAppointmentParams{
				TenantID: owner.TenantID, ArtistUserID: owner.UserID, ServiceID: &s.ID, ServiceName: s.Name,
				PriceCents: &s.PriceCents, PriceFrom: s.PriceFrom, DepositCents: s.DepositCents,
				StartsAt: start, EndsAt: start.Add(time.Duration(s.DurationMinutes) * time.Minute), Status: "requested",
				ExpiresAt: &expires, TimeSetAt: at, RequestedAt: &at,
				Name: &r.name, PhoneE164: r.phone, Email: r.email, Locale: &r.locale, ClientNote: &r.note,
			})
			if err != nil {
				return fmt.Errorf("of %s: %w", r.name, err)
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("demo requests: %w", err)
	}
	return nil
}

// seedReminder books reminded for tomorrow, with the reminder of the day before already for
// staff to send. The agenda makes reminders by the clock, and none for a session booked this
// late, so this one is written here, as it would write it.
func seedReminder(ctx context.Context, runner *rls.Runner, svc *agenda.Service, owner tenancy.Principal, service uuid.UUID, loc *time.Location) error {
	var client uuid.UUID
	err := runner.WithTenant(ctx, rls.System(owner.TenantID), func(q *sqlc.Queries) error {
		var err error
		client, err = remindedID(ctx, q, owner.TenantID)
		return err
	})
	if err != nil {
		return fmt.Errorf("demo reminder: %w", err)
	}
	y, m, d := now().In(loc).Date()
	booked, err := svc.CreateAppointment(ctx, owner, agenda.AppointmentInput{
		ArtistID: owner.UserID, ServiceID: &service, ClientID: &client,
		StartsAt: agenda.WallTime(y, m, d+1, remindedStartMin, loc), DurationMinutes: demoServices[remindedService].DurationMinutes,
		Quiet: true, // as in seedSessions
	})
	if err != nil {
		return fmt.Errorf("demo reminder: %w", err)
	}
	err = runner.WithTenant(ctx, rls.System(owner.TenantID), func(q *sqlc.Queries) error {
		_, err := q.CreateReminder(ctx, sqlc.CreateReminderParams{
			TenantID: owner.TenantID, AppointmentID: booked.Appointment.ID, Kind: string(agenda.KindH24),
			StartsAt: booked.Appointment.StartsAt, State: "to_send",
		})
		return err
	})
	if err != nil {
		return fmt.Errorf("demo reminder: %w", err)
	}
	return nil
}

// studioLocation is the demo studio's own time zone, which its owner can change.
func studioLocation(ctx context.Context, svc *agenda.Service, owner tenancy.Principal) (*time.Location, error) {
	at := now()
	studio, err := svc.Agenda(ctx, owner, at, at.Add(time.Hour), nil)
	if err != nil {
		return nil, fmt.Errorf("demo time zone: %w", err)
	}
	loc, err := time.LoadLocation(studio.TimeZone)
	if err != nil {
		return nil, fmt.Errorf("demo time zone: %w", err)
	}
	return loc, nil
}

// openDay is the nth day the owner works after today, before it when n is negative, and
// today when n is 0. The time of day means nothing.
func openDay(today time.Time, n int) time.Time {
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	y, m, d := today.Date()
	day := time.Date(y, m, d, 12, 0, 0, 0, time.UTC)
	for n > 0 {
		day = day.AddDate(0, 0, step)
		// Sunday (0) and Monday (1) are the days off.
		if w := int(day.Weekday()); w >= firstOpenDay && w <= lastOpenDay {
			n--
		}
	}
	return day
}

// resetDemoAgenda deletes the whole agenda of one studio, and what it connected. app_runtime may not delete most
// of it, and nothing in the app does, so there are no queries for it: these run here, on the
// owner pool, with the studio set for this transaction alone. The tables have FORCE ROW
// LEVEL SECURITY, so another studio's rows are out of reach even without the WHERE.
func resetDemoAgenda(ctx context.Context, ownerPool *pgxpool.Pool, demoID uuid.UUID) error {
	return pgx.BeginFunc(ctx, ownerPool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', $2, true)`,
			demoID.String(), string(rls.RoleSystem)); err != nil {
			return err
		}
		// Sessions name services; hours go with their artist, private links and reminders with
		// their session, and a calendar's own busy times and events with its connection.
		for _, sql := range []string{
			`DELETE FROM appointments WHERE tenant_id = $1`,
			`DELETE FROM calendar_connections WHERE tenant_id = $1`,
			`DELETE FROM social_connections WHERE tenant_id = $1`,
			`DELETE FROM crossposts WHERE tenant_id = $1`,
			`DELETE FROM busy_blocks WHERE tenant_id = $1`,
			`DELETE FROM agenda_artists WHERE tenant_id = $1`,
			`DELETE FROM services WHERE tenant_id = $1`,
			`DELETE FROM agenda_settings WHERE tenant_id = $1`,
			`DELETE FROM studio_policies WHERE tenant_id = $1`,
		} {
			if _, err := tx.Exec(ctx, sql, demoID); err != nil {
				return err
			}
		}
		return nil
	})
}
