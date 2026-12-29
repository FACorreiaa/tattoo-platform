package agenda

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/testdb"
)

func TestDueKinds(t *testing.T) {
	lisbon := zone(t, "Europe/Lisbon")
	utc := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2027, month, day, hour, minute, 0, 0, time.UTC)
	}
	// An hour from 15:00, in Lisbon too, which staff booked a month before.
	start := utc(1, 20, 15, 0)
	end := start.Add(time.Hour)
	booked := func(before time.Duration) func(*sqlc.Appointment) {
		return func(a *sqlc.Appointment) { at := a.StartsAt.Add(-before); a.TimeSetAt, a.ConfirmedAt = at, &at }
	}
	status := func(s string) func(*sqlc.Appointment) { return func(a *sqlc.Appointment) { a.Status = s } }
	asked := func(a *sqlc.Appointment) { // 60 hours before, and confirmed 30 before
		at := a.StartsAt.Add(-30 * time.Hour)
		a.TimeSetAt, a.ConfirmedAt = a.StartsAt.Add(-60*time.Hour), &at
	}
	moved := func(a *sqlc.Appointment) { a.TimeSetAt = a.StartsAt.Add(-30 * time.Hour) }
	never := func(a *sqlc.Appointment) { a.ConfirmedAt = nil }
	// At 10:00 on the Monday after the clocks went forward in Lisbon.
	spring := func(a *sqlc.Appointment) { a.StartsAt, a.EndsAt = utc(3, 29, 9, 0), utc(3, 29, 10, 0) }
	h, sec := time.Hour, time.Second
	const care = "Lava com água."
	for _, c := range []struct {
		name   string
		change func(*sqlc.Appointment)
		now    time.Time
		want   Kind // "" for none
	}{
		{"48 h and a second before", nil, start.Add(-48*h - sec), ""},
		{"48 h before", nil, start.Add(-48 * h), KindH48},
		{"47 h before", nil, start.Add(-47 * h), KindH48},
		{"25 h before", nil, start.Add(-25 * h), KindH48},
		{"24 h and a second before", nil, start.Add(-24*h - sec), KindH48},
		{"24 h before", nil, start.Add(-24 * h), KindH24},
		{"23 h before", nil, start.Add(-23 * h), KindH24},
		{"2 h and a second before", nil, start.Add(-2*h - sec), KindH24},
		{"2 h before", nil, start.Add(-2 * h), ""},
		{"1 h before", nil, start.Add(-h), ""},
		{"just over", nil, end, ""},
		{"a second short of 24 h after", nil, end.Add(24*h - sec), ""},
		{"24 h after", nil, end.Add(24 * h), KindAftercare},
		{"a second short of 72 h after", nil, end.Add(72*h - sec), KindAftercare},
		{"72 h after", nil, end.Add(72 * h), ""},

		{"08:59", nil, utc(1, 20, 8, 59), ""},
		{"09:00", nil, utc(1, 20, 9, 0), KindH24},
		{"20:59", nil, utc(1, 19, 20, 59), KindH24},
		{"21:00", nil, utc(1, 19, 21, 0), ""},

		{"booked 50 h before, at 47", booked(50 * h), start.Add(-47 * h), KindH48},
		{"booked a second later", booked(50*h - sec), start.Add(-47 * h), ""},
		{"booked 30 h before, at 29", booked(30 * h), start.Add(-29 * h), ""},
		{"booked 30 h before, at 23", booked(30 * h), start.Add(-23 * h), KindH24},
		{"booked 26 h before, at 23", booked(26 * h), start.Add(-23 * h), KindH24},
		{"booked a second later, at 23", booked(26*h - sec), start.Add(-23 * h), ""},
		{"booked 20 h before, at 19", booked(20 * h), start.Add(-19 * h), ""},
		{"booked 20 h before, at 3", booked(20 * h), start.Add(-3 * h), ""},
		{"asked 60 h and confirmed 30 h before, at 29", asked, start.Add(-29 * h), ""},
		{"asked 60 h and confirmed 30 h before, at 23", asked, start.Add(-23 * h), KindH24},
		{"moved 30 h before, at 29", moved, start.Add(-29 * h), ""},
		{"moved 30 h before, at 23", moved, start.Add(-23 * h), KindH24},
		{"no time of confirmation", never, start.Add(-47 * h), KindH48},

		{"requested", status(statusRequested), start.Add(-23 * h), ""},
		{"cancelled", status(statusCancelled), start.Add(-23 * h), ""},
		{"completed, before", status(statusCompleted), start.Add(-23 * h), ""},
		{"completed, after", status(statusCompleted), end.Add(25 * h), KindAftercare},
		{"cancelled, after", status(statusCancelled), end.Add(25 * h), ""},
		{"no show", status(statusNoShow), end.Add(25 * h), ""},
		{"entered a second before it began", booked(sec), end.Add(25 * h), KindAftercare},
		{"entered as it began", booked(0), end.Add(25 * h), ""},
		{"entered once it was over", booked(-3 * h), end.Add(25 * h), ""},

		// 48 hours before are 48 hours, and the day is the studio's own.
		{"the 27th at 08:59 in Lisbon", spring, utc(3, 27, 8, 59), ""},
		{"the 27th at 09:00", spring, utc(3, 27, 9, 0), KindH48},
		{"the 28th at 08:59", spring, utc(3, 28, 7, 59), ""},
		{"the 28th at 09:00", spring, utc(3, 28, 8, 0), KindH48},
		{"the 28th at 10:00", spring, utc(3, 28, 9, 0), KindH24},
		{"the 28th at 20:59", spring, utc(3, 28, 19, 59), KindH24},
		{"the 28th at 21:00", spring, utc(3, 28, 20, 0), ""},
	} {
		set := start.AddDate(0, -1, 0)
		a := sqlc.Appointment{Status: statusConfirmed, StartsAt: start, EndsAt: end, TimeSetAt: set, ConfirmedAt: &set}
		if c.change != nil {
			c.change(&a)
		}
		var want []Kind
		if c.want != "" {
			want = []Kind{c.want}
		}
		got := dueKinds(&a, care, c.now, lisbon)
		if !slices.Equal(got, want) {
			t.Errorf("%s: due %q, want %q", c.name, got, want)
		}
		// What is due is worth sending.
		for _, k := range got {
			if !k.worthSending(&a, a.StartsAt, care, c.now) {
				t.Errorf("%s: %s is due and not worth sending", c.name, k)
			}
		}
		// Without a text there is no aftercare, and all the rest is the same.
		if got := dueKinds(&a, "", c.now, lisbon); c.want == KindAftercare && len(got) != 0 || c.want != KindAftercare && !slices.Equal(got, want) {
			t.Errorf("%s, in a studio with no aftercare text: due %q", c.name, got)
		}
	}
}

func TestNextMorning(t *testing.T) {
	lisbon := zone(t, "Europe/Lisbon")
	for _, c := range []struct{ now, want string }{
		{"2027-01-19T22:00:00Z", "2027-01-20T09:00:00Z"},
		{"2027-01-20T03:00:00Z", "2027-01-20T09:00:00Z"},
		{"2027-03-27T22:00:00Z", "2027-03-28T08:00:00Z"}, // the clocks go forward that night
		{"2027-10-30T21:00:00Z", "2027-10-31T09:00:00Z"}, // and back that one
	} {
		now, err := time.Parse(time.RFC3339, c.now)
		if err != nil {
			t.Fatal(err)
		}
		got := nextMorning(now, lisbon)
		if s := got.UTC().Format(time.RFC3339); s != c.want || !daytime(got, lisbon) {
			t.Errorf("after %s comes %s, want %s", c.now, s, c.want)
		}
	}
}

// The queue and its count, which are SQL, and the rest, which is Go, agree on which reminders
// are still worth sending, for every kind and status, on each side of every limit, and whether
// the studio never had an aftercare text, has one or took it away.
func TestWorthSendingMatchesSQL(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	tenant := newTenant(t, d, "studio-a")
	client, owner := newClient(t, d, tenant), newUser(t, d, "owner")
	start, end := at(10), at(12)
	type card struct {
		kind     Kind
		startsAt time.Time
		session  sqlc.Appointment
	}
	cards := map[uuid.UUID]card{}
	for _, status := range []string{
		statusRequested, statusConfirmed, statusDeclined, statusExpired, statusCancelled, statusCompleted, statusNoShow,
	} {
		id := session{tenant: tenant, artist: newUser(t, d, status), client: &client, status: status, from: start, to: end}.mustInsert(t, d)
		if err := rls.New(d.Runtime).WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
			row, err := q.GetAppointment(ctx, id)
			if err != nil {
				return err
			}
			for _, kind := range []Kind{KindH48, KindH24, KindAftercare, KindExpired} {
				for _, startsAt := range []time.Time{start, start.Add(time.Hour)} { // the second was moved away
					if _, err := q.CreateReminder(ctx, sqlc.CreateReminderParams{
						TenantID: tenant, AppointmentID: id, Kind: string(kind), StartsAt: startsAt, State: reminderToSend,
					}); err != nil {
						return err
					}
					r, err := q.GetSessionReminder(ctx, sqlc.GetSessionReminderParams{AppointmentID: id, Kind: string(kind), StartsAt: startsAt})
					if err != nil {
						return err
					}
					cards[r.ID] = card{kind, startsAt, row}
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	for version, aftercare := range []string{"", "Lava com água.", ""} {
		if version > 0 { // before the first the studio has saved nothing
			if err := rls.New(d.Runtime).WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
				_, err := q.CreateStudioPolicies(ctx, sqlc.CreateStudioPoliciesParams{TenantID: tenant, Aftercare: aftercare, CreatedBy: owner})
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
		most := 0
		for _, edge := range []time.Time{
			start.Add(-48 * time.Hour), start.Add(-24 * time.Hour), start.Add(-2 * time.Hour), start, end,
			end.Add(24 * time.Hour), end.Add(72 * time.Hour),
		} {
			for _, now := range []time.Time{edge.Add(-time.Microsecond), edge, edge.Add(time.Microsecond)} {
				listed := map[uuid.UUID]bool{}
				if err := rls.New(d.Runtime).WithTenant(ctx, rls.System(tenant), func(q *sqlc.Queries) error {
					rows, err := q.ListReminderQueue(ctx, sqlc.ListReminderQueueParams{Now: now, MaxRows: 1000})
					for i := range rows {
						listed[rows[i].ID] = true
					}
					return err
				}); err != nil {
					t.Fatal(err)
				}
				for id, c := range cards {
					if want := c.kind.worthSending(&c.session, c.startsAt, aftercare, now); listed[id] != want {
						t.Errorf("version %d: %s of a %s session at %s, made for %s: SQL says %t, Go %t",
							version, c.kind, c.session.Status, now, c.startsAt, listed[id], want)
					}
				}
				most = max(most, len(listed))
			}
		}
		want := 3 // h48 and h24 of the confirmed session, and that the expired one expired
		if aftercare != "" {
			want = 5 // and aftercare of the confirmed one and the completed one
		}
		if most != want {
			t.Errorf("version %d: at most %d were worth sending at once, want %d", version, most, want)
		}
	}
}
