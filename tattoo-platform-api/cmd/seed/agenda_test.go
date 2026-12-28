package main

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/agenda"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

// seedAt runs the seed with the clock at at, until the test ends.
func seedAt(t *testing.T, d testdb.DB, at time.Time) {
	t.Helper()
	real := now
	t.Cleanup(func() { now = real })
	now = func() time.Time { return at }
	if err := Run(context.Background(), d.Owner); err != nil {
		t.Fatal(err)
	}
}

// agendaOf reads a studio's sessions of three weeks around at, as the API does.
func agendaOf(t *testing.T, d testdb.DB, p tenancy.Principal, at time.Time) (*agenda.Service, agenda.Agenda) {
	t.Helper()
	svc := agenda.NewService(rls.New(d.Runtime), func() time.Time { return at }, nil, nil, nil, nil, nil, agenda.Config{})
	got, err := svc.Agenda(context.Background(), p, at.AddDate(0, 0, -21), at.AddDate(0, 0, 21), nil)
	if err != nil {
		t.Fatal(err)
	}
	return svc, got
}

func TestSeedGivesTheDemoStudioAnAgenda(t *testing.T) {
	lisbon, err := time.LoadLocation(demoTimeZone)
	if err != nil {
		t.Fatal(err)
	}
	for name, at := range map[string]time.Time{
		"a working day":              time.Date(2026, 12, 17, 9, 0, 0, 0, lisbon),
		"a closed day":               time.Date(2026, 12, 20, 9, 0, 0, 0, lisbon),
		"an evening":                 time.Date(2026, 12, 18, 23, 30, 0, 0, lisbon),
		"around a change of clocks":  time.Date(2026, 3, 28, 9, 0, 0, 0, lisbon),
		"in summer, past UTC's date": time.Date(2026, 7, 9, 0, 30, 0, 0, lisbon),
	} {
		t.Run(name, func(t *testing.T) {
			d := testdb.New(t)
			seedAt(t, d, at)
			owner := demoOwnerIn(t, d)
			svc, got := agendaOf(t, d, owner, at)

			services, err := svc.ListServices(context.Background(), owner)
			if err != nil {
				t.Fatal(err)
			}
			if len(services) != 3 {
				t.Errorf("%d services, want 3", len(services))
			}
			artists := got.Artists
			if len(artists) != 2 || artists[0].Guest || artists[0].DisplayName == nil || len(artists[0].Rules) == 0 {
				t.Fatalf("artists = %+v, want the owner first, with a public name and hours", artists)
			}
			// The guest is here with no hours: the booking journeys count on one artist to book.
			if g := artists[1]; !g.Guest || g.GuestName != guestName || g.DisplayName != nil || len(g.Rules) != 0 {
				t.Errorf("the guest = %+v, want them with no hours", g)
			}

			today := at.Format(time.DateOnly)
			var before, onDay, after, waiting, missed, requests int
			for i := range got.Appointments {
				a := &got.Appointments[i]
				start := a.StartsAt.In(lisbon)
				weekday := (int(start.Weekday())+6)%7 + 1
				open := slices.ContainsFunc(artists[0].Rules, func(r agenda.Range) bool {
					from := start.Hour()*60 + start.Minute()
					return r.Weekday == weekday && r.StartMin <= from && from+int(a.EndsAt.Sub(a.StartsAt).Minutes()) <= r.EndMin
				})
				if !open && start.Format(time.DateOnly) != today && !isReminded(a) {
					t.Errorf("session at %s is outside the owner's hours", start)
				}
				if a.Status == "requested" {
					requests++
					// Answered or not, it is there for the two days a request waits.
					if a.ExpiresAt == nil || a.ExpiresAt.Sub(at) != 48*time.Hour || !start.After(at.AddDate(0, 0, 2)) || a.Client != nil {
						t.Errorf("request at %s = %+v, want one from a visitor, open for 48 hours", start, a)
					}
					continue
				}
				switch day := start.Format(time.DateOnly); {
				case day < today:
					before++
					if a.Status == "confirmed" {
						waiting++
					}
				case day == today:
					onDay++
				default:
					after++
				}
				if a.Status == "no_show" {
					missed++
				}
				if a.Client == nil {
					t.Errorf("session at %s has no client", start)
				}
			}
			if requests != 2 {
				t.Errorf("%d open requests, want 2", requests)
			}
			if before != 2 || onDay != 1 || after != 4 {
				t.Errorf("sessions before, on and after today = %d, %d, %d; want 2, 1, 4", before, onDay, after)
			}
			if waiting != 1 || missed != 1 {
				t.Errorf("past sessions without an outcome = %d, missed = %d; want 1 and 1", waiting, missed)
			}
		})
	}
}

// One session to come has the form its client sent, against the policies in force, and the others
// still wait for theirs: the session page has both to show.
func TestSeedSendsOneForm(t *testing.T) {
	at := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	d := testdb.New(t)
	seedAt(t, d, at)
	seedAt(t, d, at) // the policies' version goes up, and the form is of the new one
	owner := demoOwnerIn(t, d)
	svc, got := agendaOf(t, d, owner, at)
	policies, err := svc.Policies(context.Background(), owner)
	if err != nil {
		t.Fatal(err)
	}
	sent := 0
	for i := range got.Appointments {
		a := &got.Appointments[i]
		form, err := svc.AppointmentForm(context.Background(), owner, a.ID)
		if err != nil {
			t.Fatal(err)
		}
		if form == nil {
			continue
		}
		sent++
		if a.Status != "confirmed" || !a.StartsAt.After(at) || isReminded(a) || form.PolicyVersion != policies.Version || form.SubmittedAt.After(at) || form.Details.Idea == nil {
			t.Errorf("the form %+v of the session at %s, %s; policies at version %d", form, a.StartsAt, a.Status, policies.Version)
		}
	}
	if sent != 1 {
		t.Errorf("%d forms, want 1", sent)
	}
}

// isReminded says a is the session of the seeded reminder, the one session that may be on a day
// the owner does not work.
func isReminded(a *agenda.Appointment) bool {
	return a.Client != nil && a.Client.Name == reminded.Name
}

// The demo studio has one reminder to send by hand, for tomorrow, whatever day it is, and its
// session is on top of no other. Seeding again leaves the same.
func TestSeedLeavesOneReminderToSend(t *testing.T) {
	lisbon, err := time.LoadLocation(demoTimeZone)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	d := testdb.New(t)
	for i := range 7 {
		// From late on a Monday, when it is still Monday in the studio.
		at := time.Date(2026, 12, 14+i, 23, 30, 0, 0, lisbon)
		t.Run(at.Weekday().String(), func(t *testing.T) {
			seedAt(t, d, at)
			owner := demoOwnerIn(t, d)
			svc, got := agendaOf(t, d, owner, at)

			queue, err := svc.ReminderQueue(ctx, owner)
			if err != nil {
				t.Fatal(err)
			}
			if len(queue.Reminders) != 1 || got.RemindersToSend != 1 || tenantCount(t, d, "demo", "appointment_reminders") != 1 {
				t.Fatalf("reminders = %+v, %d to send; want one", queue.Reminders, got.RemindersToSend)
			}
			r := queue.Reminders[0]
			start := time.Date(2026, 12, 15+i, 17, 0, 0, 0, lisbon)
			if r.Kind != agenda.KindH24 || r.ClientName != reminded.Name || r.Phone != reminded.Phone || r.ServiceName != "Flash pequeno" ||
				!r.StartsAt.Equal(start) || !r.EndsAt.Equal(start.Add(time.Hour)) {
				t.Errorf("reminder = %+v, want %s's, a day before a small flash at %s", r, reminded.Name, start)
			}
			for i := range got.Appointments {
				a := &got.Appointments[i]
				for j := range got.Appointments[:i] {
					if o := &got.Appointments[j]; a.StartsAt.Before(o.EndsAt) && o.StartsAt.Before(a.EndsAt) {
						t.Errorf("sessions overlap: %s to %s, and %s to %s", a.StartsAt, a.EndsAt, o.StartsAt, o.EndsAt)
					}
				}
			}
			if n := tenantCountWhere(t, d, "demo", "clients", "email IS NULL"); n != 1 {
				t.Errorf("%d demo clients without an email, want 1", n)
			}
		})
	}
}

// What a visitor of the demo studio finds: two services to book, free times and policies.
func TestSeedOpensTheDemoStudioToBookings(t *testing.T) {
	d := testdb.New(t)
	at := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	seedAt(t, d, at)
	seedAt(t, d, at)
	ctx := context.Background()
	owner := demoOwnerIn(t, d)
	svc, _ := agendaOf(t, d, owner, at)

	offer, err := svc.PublicBooking(ctx, owner.TenantID)
	if err != nil {
		t.Fatal(err)
	}
	if !offer.Open || len(offer.Artists) != 1 || offer.Artists[0].DisplayName != demoOwnerName {
		t.Errorf("offer = %+v, want an open studio with its owner", offer)
	}
	var bookable []uuid.UUID
	for _, s := range offer.Services {
		if s.BookableOnline {
			bookable = append(bookable, s.ID)
		}
	}
	if len(offer.Services) != 3 || len(bookable) != 2 {
		t.Fatalf("services = %+v, want 3, 2 of them to book", offer.Services)
	}
	p := offer.Policies
	if p == nil || p.Version != 1 || p.MinAge != 18 || p.Deposit == "" || p.Cancellation == "" || p.PreCare == "" || p.Aftercare == "" {
		t.Errorf("policies = %+v, want the first version, with every text", p)
	}
	free, err := svc.PublicSlots(ctx, owner.TenantID, bookable[0], owner.UserID, at, 14)
	if err != nil || len(free) == 0 {
		t.Errorf("free times = %d, %v; want some in two weeks", len(free), err)
	}
}

// addAgenda gives a studio a service, a session with a private link, time off, booking
// settings and policies of its own, as its owner, who has connected a calendar and sent a post to
// the studio's Instagram.
func addAgenda(t *testing.T, d testdb.DB, slug string) {
	t.Helper()
	ctx := context.Background()
	p := tenancy.Principal{TenantID: tenantID(t, d, slug), Role: string(rls.RoleOwner)}
	err := d.Owner.QueryRow(ctx, `SELECT user_id FROM memberships WHERE tenant_id = $1 AND role = 'owner'`, p.TenantID).Scan(&p.UserID)
	if err != nil {
		t.Fatal(err)
	}
	svc := agenda.NewService(rls.New(d.Runtime), now, nil, nil, nil, nil, nil, agenda.Config{})
	service, err := svc.CreateService(ctx, p, agenda.StudioService{Name: "Do teste", PriceCents: 50_00, DurationMinutes: 60})
	if err != nil {
		t.Fatal(err)
	}
	start := now().AddDate(0, 0, 30)
	booked, err := svc.CreateAppointment(ctx, p, agenda.AppointmentInput{
		ArtistID: p.UserID, ServiceID: &service.ID, StartsAt: start, DurationMinutes: 60, ClientID: anyClient(t, d, slug), Quiet: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateBusyBlock(ctx, p, agenda.BusyInput{ArtistID: p.UserID, StartsAt: start, EndsAt: start.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateSettings(ctx, p, agenda.Settings{MinNoticeHours: 1, HorizonDays: 10}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutPolicies(ctx, p, agenda.Policies{Deposit: "Do teste"}); err != nil {
		t.Fatal(err)
	}
	err = rls.New(d.Runtime).WithTenant(ctx, rls.System(p.TenantID), func(q *sqlc.Queries) error {
		if _, _, err := svc.MintLinkIn(ctx, q, p.TenantID, booked.Appointment.ID); err != nil {
			return err
		}
		expires := now().Add(time.Minute)
		if err := q.StartCalendarConnection(ctx, sqlc.StartCalendarConnectionParams{
			TenantID: p.TenantID, UserID: p.UserID, StateHash: []byte("state"), StateExpiresAt: &expires,
		}); err != nil {
			return err
		}
		if _, err := q.StartSocialConnection(ctx, sqlc.StartSocialConnectionParams{
			TenantID: p.TenantID, Platform: "instagram", StateHash: []byte("state"), StateUserID: p.UserID, StateExpiresAt: expires,
		}); err != nil {
			return err
		}
		post, err := q.CreatePost(ctx, sqlc.CreatePostParams{TenantID: p.TenantID, ArtistUserID: p.UserID, Caption: "Do teste"})
		if err != nil {
			return err
		}
		_, err = q.CreateCrosspost(ctx, sqlc.CreateCrosspostParams{
			TenantID: p.TenantID, PostID: post.ID, ExternalID: "1", Caption: "Do teste", MediaIds: []uuid.UUID{uuid.New()}, RequestedAt: now(),
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func anyClient(t *testing.T, d testdb.DB, slug string) *uuid.UUID {
	t.Helper()
	ctx := context.Background()
	tx, err := d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`,
		tenantID(t, d, slug).String()); err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM clients ORDER BY name LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return &id
}

func TestSeedResetsOnlyTheDemoAgenda(t *testing.T) {
	d := testdb.New(t)
	seedAt(t, d, time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC))
	tables := []string{
		"services", "agenda_artists", "availability_rules", "appointments", "busy_blocks", "agenda_settings",
		"studio_policies", "appointment_links", "appointment_reminders", "calendar_connections",
		"social_connections", "crossposts",
	}
	seeded := map[string]int{}
	for _, table := range tables {
		seeded[table] = tenantCount(t, d, "demo", table)
	}
	addAgenda(t, d, "demo")
	addAgenda(t, d, "outro")
	if n := tenantCount(t, d, "demo", "appointments"); n != 10 {
		t.Fatalf("demo appointments before the reset = %d, want 10", n)
	}
	outro := map[string]int{}
	for _, table := range tables {
		outro[table] = tenantCount(t, d, "outro", table)
	}

	seedAt(t, d, time.Date(2027, 2, 3, 12, 0, 0, 0, time.UTC))

	for _, table := range tables {
		if n := tenantCount(t, d, "demo", table); n != seeded[table] {
			t.Errorf("demo %s = %d after a reseed, want the seed's %d", table, n, seeded[table])
		}
		if n := tenantCount(t, d, "outro", table); n != outro[table] {
			t.Errorf("outro %s = %d after a reseed, want its own %d", table, n, outro[table])
		}
	}
	if outro["appointments"] != 1 || outro["busy_blocks"] != 1 || outro["studio_policies"] != 1 || outro["appointment_links"] != 1 || outro["calendar_connections"] != 1 ||
		outro["social_connections"] != 1 || outro["crossposts"] != 1 {
		t.Errorf("outro agenda = %v, want the test's session with its link, time off, policies, calendar and Instagram", outro)
	}
}

// The missed session is booked and marked through the service, and a missed one earns
// nothing: the ledger, and so the tiers, stay what demoEvents says.
func TestSeedAgendaAddsNothingToTheLedger(t *testing.T) {
	d := testdb.New(t)
	seedAt(t, d, time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC))
	if n := tenantCount(t, d, "demo", "client_events"); n != len(demoEvents) {
		t.Errorf("demo client_events = %d, want the %d of demoEvents", n, len(demoEvents))
	}
}
