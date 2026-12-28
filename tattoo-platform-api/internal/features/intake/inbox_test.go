package intake_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/identity"
	"tt-platform-api/internal/features/identity/identitytest"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/rls"
)

// tenths is a size as the columns hold it; 0 is none.
func tenths(n int64) pgtype.Numeric {
	if n == 0 {
		return pgtype.Numeric{}
	}
	return pgtype.Numeric{Int: big.NewInt(n), Exp: -1, Valid: true}
}

// seedLeadAt stores a lead of studio, filling what in leaves empty.
func (s site) seedLeadAt(t *testing.T, studio uuid.UUID, in sqlc.CreateIntakeParams) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	in.TenantID = studio
	if in.Name == nil && in.ClientID == nil {
		name := "Ana"
		in.Name = &name
	}
	if in.PhoneE164 == nil && in.InstagramHandle == nil && in.ClientID == nil {
		phone := phoneE164
		in.PhoneE164 = &phone
	}
	if in.Zone == "" {
		in.Zone = "forearm"
	}
	if !in.WidthCm.Valid {
		in.WidthCm = tenths(100)
	}
	in.Locale, in.Mode, in.Idea, in.View, in.Side = "pt-PT", "form", ideaText, "front", "left"
	var id uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(studio), func(q *sqlc.Queries) error {
		row, err := q.CreateIntake(ctx, in)
		id = row.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func (s site) seedLead(t *testing.T, in sqlc.CreateIntakeParams) uuid.UUID {
	t.Helper()
	return s.seedLeadAt(t, s.a.ID, in)
}

// staff is a console request of alpha's artist.
func (s site) staff(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return s.call(t, method, path, s.artist, body)
}

func ok[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s; want 200", rec.Code, rec.Body)
	}
	return decode[T](t, rec)
}

func (s site) intake(t *testing.T, id uuid.UUID) api.Intake {
	t.Helper()
	return ok[api.Intake](t, s.staff(t, http.MethodGet, "/intakes/"+id.String(), nil))
}

func (s site) list(t *testing.T, query string) api.IntakeList {
	t.Helper()
	return ok[api.IntakeList](t, s.staff(t, http.MethodGet, "/intakes"+query, nil))
}

func (s site) setStatus(t *testing.T, id uuid.UUID, status string) *httptest.ResponseRecorder {
	t.Helper()
	return s.staff(t, http.MethodPost, "/intakes/"+id.String()+"/status", body{"status": status})
}

func (s site) convert(t *testing.T, id uuid.UUID) *httptest.ResponseRecorder {
	t.Helper()
	return s.staff(t, http.MethodPost, "/intakes/"+id.String()+"/client", nil)
}

func (s site) converted(t *testing.T, id uuid.UUID) api.IntakeConversion {
	t.Helper()
	return ok[api.IntakeConversion](t, s.convert(t, id))
}

// move puts a new lead of alpha in status, as it is.
func (s site) move(t *testing.T, id uuid.UUID, status string) {
	t.Helper()
	if status == "new" {
		return
	}
	ctx := context.Background()
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		_, err := q.SetIntakeStatus(ctx, sqlc.SetIntakeStatusParams{ID: id, FromStatus: "new", ToStatus: status})
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestStatusTransitions(t *testing.T) {
	s := newSite(t)
	allowed := map[string][]string{
		"new":      {"replied", "booked", "archived"},
		"replied":  {"booked", "archived"},
		"booked":   {"archived"},
		"archived": {"new"},
	}
	statuses := []string{"new", "replied", "booked", "archived"}
	for _, from := range statuses {
		for _, to := range statuses {
			id := s.seedLead(t, sqlc.CreateIntakeParams{})
			s.move(t, id, from)
			changed := s.text(t, `SELECT status_changed_at::text FROM intakes WHERE id = $1`, id)
			rec := s.setStatus(t, id, to)
			now := s.text(t, `SELECT status FROM intakes WHERE id = $1`, id)
			moved := s.text(t, `SELECT status_changed_at::text FROM intakes WHERE id = $1`, id) != changed
			switch {
			case from == to || slices.Contains(allowed[from], to):
				if got := ok[api.Intake](t, rec); string(got.Status) != to || now != to || moved != (from != to) {
					t.Errorf("%s to %s: answered %s, stored %s, moved %t", from, to, got.Status, now, moved)
				}
			default:
				wantError(t, rec, http.StatusConflict, "invalid_transition")
				if now != from || moved {
					t.Errorf("%s to %s refused but stored %s", from, to, now)
				}
			}
		}
	}
	id := s.seedLead(t, sqlc.CreateIntakeParams{})
	// Both writes need the tab's studio.
	for _, path := range []string{"/status", "/client"} {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/intakes/"+id.String()+path,
			strings.NewReader(`{"status":"archived"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Cookie", "tp_session="+s.artist)
		rec := httptest.NewRecorder()
		s.server.ServeHTTP(rec, r)
		wantError(t, rec, http.StatusBadRequest, "studio_header_required")
	}
	wantError(t, s.setStatus(t, id, "lost"), http.StatusBadRequest, "invalid_request")
	wantError(t, s.setStatus(t, uuid.New(), "replied"), http.StatusNotFound, "intake_not_found")
}

// The time of the first answer is kept: neither a later booking nor a second answer, after the
// request was archived and opened again, moves it. Archiving is no answer.
func TestFirstReplyIsKept(t *testing.T) {
	s := newSite(t)
	replied := func(id uuid.UUID) string {
		t.Helper()
		return s.text(t, `SELECT coalesce(replied_at::text, '') FROM intakes WHERE id = $1`, id)
	}
	for name, tc := range map[string]struct {
		moves []string
		first int // the move that answers, or -1
	}{
		"replied, then booked":          {[]string{"replied", "booked", "archived"}, 0},
		"booked straight away":          {[]string{"booked", "archived"}, 0},
		"archived, never answered":      {[]string{"archived", "new"}, -1},
		"answered once it was reopened": {[]string{"archived", "new", "replied"}, 2},
		"answered twice":                {[]string{"replied", "archived", "new", "replied"}, 0},
	} {
		id := s.seedLead(t, sqlc.CreateIntakeParams{})
		want := ""
		for i, to := range tc.moves {
			ok[api.Intake](t, s.setStatus(t, id, to))
			got := replied(id)
			if i == tc.first {
				if want = got; got == "" {
					t.Errorf("%s: no time after %s", name, to)
				}
			}
			if got != want {
				t.Errorf("%s: replied_at = %q after %s, want %q", name, got, to, want)
			}
		}
	}
}

// hold runs query as alpha's system scope in a transaction of its own, which keeps its
// locks until release commits it.
func (s site) hold(t *testing.T, query string, args ...any) (release func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := s.d.Owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true), set_config('app.role', 'system', true)`, s.a.ID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// blocked waits until n database sessions wait for another's lock.
func (s site) blocked(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		var got int
		if err := s.d.Owner.QueryRow(context.Background(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND cardinality(pg_blocking_pids(pid)) > 0`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got >= n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d sessions are blocked, want %d", got, n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// later runs request in its own goroutine.
func later(request func() *httptest.ResponseRecorder) <-chan *httptest.ResponseRecorder {
	out := make(chan *httptest.ResponseRecorder, 1)
	go func() { out <- request() }()
	return out
}

func answer(t *testing.T, ch <-chan *httptest.ResponseRecorder) *httptest.ResponseRecorder {
	t.Helper()
	select {
	case rec := <-ch:
		return rec
	case <-time.After(30 * time.Second):
		t.Fatal("no answer")
		return nil
	}
}

// Another tab moves the lead between the read and the write.
func TestStatusLostRace(t *testing.T) {
	for _, c := range []struct {
		to     string
		status int
	}{{"booked", http.StatusConflict}, {"archived", http.StatusOK}} {
		t.Run(c.to, func(t *testing.T) {
			s := newSite(t)
			id := s.seedLead(t, sqlc.CreateIntakeParams{})
			release := s.hold(t, `UPDATE intakes SET status = 'archived' WHERE id = $1`, id)
			rec := later(func() *httptest.ResponseRecorder { return s.setStatus(t, id, c.to) })
			s.blocked(t, 1)
			release()
			got := answer(t, rec)
			if got.Code != c.status || (c.status == http.StatusConflict) != strings.Contains(got.Body.String(), "invalid_transition") {
				t.Errorf("%d %s; want %d", got.Code, got.Body, c.status)
			}
		})
	}
}

// clientRow is every column of one of alpha's clients.
func (s site) clientRow(t *testing.T, id uuid.UUID) string {
	t.Helper()
	return s.text(t, `SELECT row_to_json(c)::text FROM clients c WHERE id = $1`, id)
}

func (s site) clients(t *testing.T) string {
	t.Helper()
	return s.text(t, `SELECT count(*)::text FROM clients`)
}

func (s site) newClient(t *testing.T, studio uuid.UUID, in sqlc.CreateClientFromIntakeParams) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	in.TenantID = studio
	if in.Locale == nil {
		locale := "es"
		in.Locale = &locale
	}
	if in.Name == "" {
		in.Name = "Old name"
	}
	var id uuid.UUID
	if err := s.sys.WithTenant(ctx, rls.System(studio), func(q *sqlc.Queries) error {
		row, err := q.CreateClientFromIntake(ctx, in)
		id = row.ID
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestConvertIntake(t *testing.T) {
	name, email, phone, handle, source := "Mariana Segredo", "mariana@example.pt", phoneE164, "mariana.tattoo", "referral"
	lead := sqlc.CreateIntakeParams{Name: &name, Email: &email, PhoneE164: &phone, InstagramHandle: &handle, Source: &source}

	t.Run("no match makes a client", func(t *testing.T) {
		s := newSite(t)
		id := s.seedLead(t, lead)
		got := s.converted(t, id)
		if !got.Created {
			t.Error("created false for a new client")
		}
		row := s.text(t, `SELECT concat_ws('|', name, email, phone_e164, instagram_handle, locale, source) FROM clients WHERE id = $1`, got.ClientId)
		if want := "Mariana Segredo|mariana@example.pt|" + phoneE164 + "|mariana.tattoo|pt-PT|referral"; row != want {
			t.Errorf("client %q, want %q", row, want)
		}
		if n := s.text(t, `SELECT count(*)::text FROM client_artists a JOIN users u ON u.id = a.user_id
			WHERE a.client_id = $1 AND u.email = 'artist@alpha.test'`, got.ClientId); n != "1" {
			t.Errorf("%s assignments to the artist who converted, want 1", n)
		}
		in := s.intake(t, id)
		if in.Status != "new" || in.Client == nil || in.Client.Id != got.ClientId || in.Client.Name != name {
			t.Errorf("lead %+v, want it new and linked", in)
		}
		again := s.converted(t, id)
		if again.Created || again.ClientId != got.ClientId || s.clients(t) != "1" {
			t.Errorf("second convert %+v with %s clients", again, s.clients(t))
		}
	})

	for field, match := range map[string]sqlc.CreateClientFromIntakeParams{
		"email":     {Email: &email},
		"phone":     {PhoneE164: &phone},
		"instagram": {InstagramHandle: &handle},
	} {
		t.Run("the same "+field, func(t *testing.T) {
			s := newSite(t)
			existing := s.newClient(t, s.a.ID, match)
			before := s.clientRow(t, existing)
			got := s.converted(t, s.seedLead(t, lead))
			if got.Created || got.ClientId != existing || s.clients(t) != "1" {
				t.Errorf("%+v with %s clients, want the existing one", got, s.clients(t))
			}
			if after := s.clientRow(t, existing); after != before {
				t.Errorf("the client changed:\n%s\n%s", before, after)
			}
		})
	}

	t.Run("email before phone before handle", func(t *testing.T) {
		s := newSite(t)
		byHandle := s.newClient(t, s.a.ID, sqlc.CreateClientFromIntakeParams{InstagramHandle: &handle})
		byPhone := s.newClient(t, s.a.ID, sqlc.CreateClientFromIntakeParams{PhoneE164: &phone})
		byEmail := s.newClient(t, s.a.ID, sqlc.CreateClientFromIntakeParams{Email: &email})
		otherPhone := "+351900000009"
		for i, c := range []struct {
			want uuid.UUID
			in   sqlc.CreateIntakeParams
		}{
			{byEmail, lead},
			{byPhone, sqlc.CreateIntakeParams{PhoneE164: &phone, InstagramHandle: &handle}},
			{byHandle, sqlc.CreateIntakeParams{InstagramHandle: &handle, PhoneE164: &otherPhone}},
		} {
			if got := s.converted(t, s.seedLead(t, c.in)); got.ClientId != c.want || got.Created {
				t.Errorf("case %d: %+v, want %s", i, got, c.want)
			}
		}
	})

	t.Run("another studio's client", func(t *testing.T) {
		s := newSite(t)
		theirs := s.newClient(t, s.b.ID, sqlc.CreateClientFromIntakeParams{Email: &email, PhoneE164: &phone, InstagramHandle: &handle})
		if got := s.converted(t, s.seedLead(t, lead)); !got.Created || got.ClientId == theirs {
			t.Errorf("%+v, want a new client of alpha", got)
		}
	})

	t.Run("an archived lead", func(t *testing.T) {
		s := newSite(t)
		id := s.seedLead(t, lead)
		s.move(t, id, "archived")
		if got := s.converted(t, id); !got.Created {
			t.Errorf("%+v", got)
		}
		if st := s.intake(t, id).Status; st != "archived" {
			t.Errorf("status %s, want archived", st)
		}
	})

	t.Run("a known client's lead", func(t *testing.T) {
		s := newSite(t)
		clientID, cookie := s.client(t, "Maria", false)
		s.send201(t, s.session(t), cookie, with("asKnownClient", true))
		if got := s.converted(t, s.leads(t)[0].Intake.ID); got.Created || got.ClientId != clientID {
			t.Errorf("%+v, want the lead's client", got)
		}
	})

	t.Run("no such lead", func(t *testing.T) {
		s := newSite(t)
		theirs := s.seedLeadAt(t, s.b.ID, lead)
		for _, id := range []uuid.UUID{theirs, uuid.New()} {
			wantError(t, s.convert(t, id), http.StatusNotFound, "intake_not_found")
			wantError(t, s.setStatus(t, id, "archived"), http.StatusNotFound, "intake_not_found")
			wantError(t, s.staff(t, http.MethodGet, "/intakes/"+id.String(), nil), http.StatusNotFound, "intake_not_found")
		}
		if s.clients(t) != "0" {
			t.Error("a client was made")
		}
	})

	// Two staff tap at once.
	t.Run("one lead twice at once", func(t *testing.T) {
		s := newSite(t)
		// No email, so nothing but the lead's lock stands between the two and a second client.
		id := s.seedLead(t, sqlc.CreateIntakeParams{Name: &name, PhoneE164: &phone})
		release := s.hold(t, `SELECT 1 FROM intakes WHERE id = $1 FOR UPDATE`, id)
		first := later(func() *httptest.ResponseRecorder { return s.convert(t, id) })
		second := later(func() *httptest.ResponseRecorder { return s.convert(t, id) })
		s.blocked(t, 2)
		release()
		a := ok[api.IntakeConversion](t, answer(t, first))
		b := ok[api.IntakeConversion](t, answer(t, second))
		if a.ClientId != b.ClientId || a.Created == b.Created || s.clients(t) != "1" {
			t.Errorf("%+v and %+v with %s clients, want one client made once", a, b, s.clients(t))
		}
	})

	// The email's client appears after the match looked and before the insert.
	t.Run("the email taken meanwhile", func(t *testing.T) {
		s := newSite(t)
		id := s.seedLead(t, lead)
		other := uuid.New()
		release := s.hold(t, `INSERT INTO clients (tenant_id, id, name, email) VALUES ($1, $2, 'Other', $3)`, s.a.ID, other, email)
		rec := later(func() *httptest.ResponseRecorder { return s.convert(t, id) })
		s.blocked(t, 1)
		release()
		got := ok[api.IntakeConversion](t, answer(t, rec))
		if got.Created || got.ClientId != other || s.clients(t) != "1" {
			t.Errorf("%+v with %s clients, want the other's client", got, s.clients(t))
		}
	})
}

func ids(l api.IntakeList) []uuid.UUID {
	out := []uuid.UUID{}
	for _, it := range l.Items {
		out = append(out, it.Id)
	}
	return out
}

func TestListIntakes(t *testing.T) {
	s := newSite(t)
	empty := s.list(t, "")
	if empty.Items == nil || len(empty.Items) != 0 || empty.Counts != (api.IntakeCounts{}) || empty.NextCursor != nil {
		t.Errorf("empty inbox %+v", empty)
	}
	s.seedLeadAt(t, s.b.ID, sqlc.CreateIntakeParams{})
	var all []uuid.UUID // newest first
	for i := range 30 {
		id := s.seedLead(t, sqlc.CreateIntakeParams{})
		// Three leads share each instant, so pages break inside a tie.
		s.hold(t, `UPDATE intakes SET created_at = timestamptz '2026-12-01' + $2::int * interval '1 minute' WHERE id = $1`, id, i/3)()
		all = append(all, id)
	}
	rank := func(id uuid.UUID) string {
		return s.text(t, `SELECT created_at::text || ' ' || id::text FROM intakes WHERE id = $1`, id)
	}
	ranks := map[uuid.UUID]string{}
	for _, id := range all {
		ranks[id] = rank(id)
	}
	slices.SortFunc(all, func(a, b uuid.UUID) int { return strings.Compare(ranks[b], ranks[a]) })
	for _, id := range all[:4] {
		s.move(t, id, "archived")
	}
	for _, id := range all[4:7] {
		s.move(t, id, "replied")
	}
	s.move(t, all[7], "booked")
	counts := api.IntakeCounts{New: 22, Replied: 3, Booked: 1, Archived: 4}

	var got []uuid.UUID
	query := "?limit=7"
	for page := 0; ; page++ {
		l := s.list(t, query)
		if l.Counts != counts {
			t.Fatalf("counts %+v, want %+v", l.Counts, counts)
		}
		got = append(got, ids(l)...)
		if l.NextCursor == nil {
			break
		}
		if page > 10 {
			t.Fatal("the pages never end")
		}
		query = "?limit=7&cursor=" + *l.NextCursor
	}
	if !slices.Equal(got, all) {
		t.Errorf("pages\n got %v\nwant %v", got, all)
	}
	first := s.list(t, "")
	if len(first.Items) != 20 || first.NextCursor == nil {
		t.Errorf("%d items by default, want 20 and a next page", len(first.Items))
	}
	if l := s.list(t, "?limit=500"); len(l.Items) != 30 || l.NextCursor != nil {
		t.Errorf("%d items at limit 500, want all 30", len(l.Items))
	}
	archived := s.list(t, "?status=archived")
	if !slices.Equal(ids(archived), all[:4]) || archived.Counts != counts || archived.NextCursor != nil {
		t.Errorf("archived %v %+v, want %v and the studio's counts", ids(archived), archived.Counts, all[:4])
	}
	wantError(t, s.staff(t, http.MethodGet, "/intakes?status=lost", nil), http.StatusBadRequest, "invalid_request")
	cursor := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	for _, bad := range []string{
		"garbage",
		cursor("r.1." + uuid.NewString()), // the public gallery's
		cursor("i.9000000000000000000." + uuid.NewString()),
		cursor("i.-1." + uuid.NewString()),
	} {
		wantError(t, s.staff(t, http.MethodGet, "/intakes?cursor="+bad, nil), http.StatusBadRequest, "invalid_cursor")
	}
}

// The inbox shows the croqui, else the first reference, of the ready images; the detail
// shows every ready image.
func TestIntakeImages(t *testing.T) {
	s := newSite(t)
	style := s.alphaStyles(t)[0]
	styleName := s.text(t, `SELECT name FROM styles WHERE id = $1`, style)
	raw := s.session(t)
	first := s.send(t, raw, "reference", "image/jpeg", photo(t, 600, 300))
	broken := s.send(t, raw, "reference", "image/jpeg", []byte("not a picture"))
	second := s.send(t, raw, "reference", "image/jpeg", photo(t, 64, 64))
	sketch := s.send(t, raw, "croqui", "image/png", drawing(t))
	s.work(t, 4)
	croqui := body{"x": 0.5, "y": 0.5, "scale": 1, "rotation": 0, "opacity": 1, "flipped": false, "artworkMediaId": first}
	s.send201(t, raw, "", with("styleId", style, "referenceMediaIds", []uuid.UUID{broken, first, second},
		"croqui", croqui, "croquiMediaId", sketch, "heightCm", 8, "budgetMaxCents", 15000, "firstTattoo", false,
		"email", "ana@example.pt", "instagram", "ana.tattoo", "referrerName", "Rita", "preferredDays", []string{"mon"},
		"availabilityNote", "depois das 18h"))
	s.work(t, 1) // the owners' mail
	id := s.leads(t)[0].Intake.ID

	got := s.intake(t, id)
	refs := []uuid.UUID{}
	for _, r := range got.References {
		refs = append(refs, r.MediaId)
	}
	if !slices.Equal(refs, []uuid.UUID{first, second}) {
		t.Errorf("references %v, want the ready ones in the visitor's order", refs)
	}
	if got.ReferencesProcessing != 0 || got.ReferencesFailed != 1 {
		t.Errorf("%d processing and %d failed, want the broken one failed", got.ReferencesProcessing, got.ReferencesFailed)
	}
	if got.Croqui == nil || got.Croqui.MediaId != sketch {
		t.Errorf("croqui %+v", got.Croqui)
	}
	ref := got.References[0]
	if ref.Width != 600 || ref.Height != 300 || len(ref.Sources) == 0 ||
		ref.Sources[0].Url != fmt.Sprintf("/api/media/%s/%d.jpg", first, ref.Sources[0].Box) {
		t.Errorf("reference %+v, want its console sources", ref)
	}
	if rec := s.staff(t, http.MethodGet, strings.TrimPrefix(ref.Sources[0].Url, "/api"), nil); rec.Code != http.StatusOK {
		t.Errorf("the source answers %d", rec.Code)
	}
	num := func(p *float64) string {
		if p == nil {
			return "<nil>"
		}
		return strconv.FormatFloat(*p, 'f', -1, 64)
	}
	fields := []string{
		string(got.Status), got.Name, str(got.Phone), str(got.Instagram), str(got.Email), string(got.Locale),
		str(got.ReferrerName), str(got.StyleName), got.Idea, string(got.Placement.View), string(got.Placement.Zone),
		string(got.Placement.Side), num(&got.WidthCm), num(got.HeightCm), str(got.AvailabilityNote), string(got.Mode),
	}
	want := []string{
		"new", "Ana Segredo", phoneE164, "ana.tattoo", "ana@example.pt", "pt-PT",
		"Rita", styleName, ideaText, "front", "forearm", "left", "12.5", "8", "depois das 18h", "form",
	}
	if !slices.Equal(fields, want) {
		t.Errorf("lead\n got %q\nwant %q", fields, want)
	}
	if got.Source == nil || *got.Source != "instagram" || got.StyleId == nil || *got.StyleId != style ||
		got.FirstTattoo == nil || *got.FirstTattoo || got.CoverUp || got.BudgetAcknowledged ||
		got.BudgetMaxCents == nil || *got.BudgetMaxCents != 15000 || !slices.Equal(got.PreferredDays, []api.Weekday{"mon"}) ||
		got.CroquiPlacement == nil || got.CroquiPlacement.ArtworkMediaId != first || got.Client != nil ||
		got.CreatedAt.IsZero() || got.StatusChangedAt.IsZero() {
		t.Errorf("lead %+v", got)
	}

	thumb := func() *api.MediaRef {
		t.Helper()
		it := s.list(t, "").Items[0]
		if it.Id != id || it.Name != "Ana Segredo" || str(it.StyleName) != styleName || it.Zone != "forearm" ||
			it.WidthCm != 12.5 || it.Status != "new" || !it.CreatedAt.Equal(got.CreatedAt) {
			t.Fatalf("summary %+v", it)
		}
		return it.Thumbnail
	}
	if th := thumb(); th == nil || th.MediaId != sketch || len(th.Sources) == 0 {
		t.Errorf("thumbnail %+v, want the croqui", th)
	}
	notReady := func(media uuid.UUID) {
		s.hold(t, `UPDATE media SET state = 'processing' WHERE id = $1`, media)()
	}
	notReady(sketch)
	if th := thumb(); th == nil || th.MediaId != first {
		t.Errorf("thumbnail %+v, want the first ready reference", th)
	}
	if in := s.intake(t, id); in.Croqui != nil || in.ReferencesProcessing != 0 {
		t.Errorf("croqui %+v while processing, %d references processing", in.Croqui, in.ReferencesProcessing)
	}
	notReady(first)
	notReady(second)
	if th := thumb(); th != nil {
		t.Errorf("thumbnail %+v, want none", th)
	}
	if in := s.intake(t, id); in.References == nil || len(in.References) != 0 || in.ReferencesProcessing != 2 || in.ReferencesFailed != 1 {
		t.Errorf("references %+v, %d processing, %d failed, want an empty list, 2 and 1",
			in.References, in.ReferencesProcessing, in.ReferencesFailed)
	}
}

// A known client's lead has no name or contacts of its own.
func TestKnownClientLeadInInbox(t *testing.T) {
	s := newSite(t)
	clientID, cookie := s.client(t, "Maria Sobrenome", false)
	s.send201(t, s.session(t), cookie, with("asKnownClient", true))
	it := s.list(t, "").Items[0]
	got := s.intake(t, it.Id)
	if it.Name != "Maria Sobrenome" || got.Name != "Maria Sobrenome" || got.Phone != nil || got.Email != nil ||
		got.Client == nil || got.Client.Id != clientID {
		t.Errorf("summary %+v, lead %+v", it, got)
	}
}

// activeGuest is a guest of alpha with a confirmed spot from yesterday to tomorrow, signed in.
func (s site) activeGuest(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	s.member(t, "guest@alpha.test", "guest")
	user, err := sqlc.New(s.d.Owner).EnsureUserByEmail(ctx, "guest@alpha.test")
	if err != nil {
		t.Fatal(err)
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	if err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		_, err := q.SeedGuestSpot(ctx, sqlc.SeedGuestSpotParams{
			TenantID: s.a.ID, UserID: user, GuestName: "Guest",
			StartsOn: today.AddDate(0, 0, -1), EndsOn: today.AddDate(0, 0, 1), Status: "confirmed",
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	idSvc := identity.NewService(jobstest.Runner(t, s.d.Runtime), s.outbox, identity.Config{PublicBaseURL: baseURL}, time.Now)
	return identitytest.SignIn(t, s.d, idSvc, s.outbox, "guest@alpha.test")
}

// A lead that is for the studio is not there for a guest, and making a client of one, or erasing it,
// is not for guests at all.
func TestGuestSeesNoIntakes(t *testing.T) {
	s := newSite(t)
	guest := s.activeGuest(t)
	path := "/intakes/" + s.seedLead(t, sqlc.CreateIntakeParams{}).String()

	for _, c := range []struct {
		method, path string
		body         any
		status       int
		code         string
	}{
		{http.MethodGet, path, nil, http.StatusNotFound, "intake_not_found"},
		{http.MethodPost, path + "/status", body{"status": "archived"}, http.StatusNotFound, "intake_not_found"},
		{http.MethodPost, path + "/client", nil, http.StatusForbidden, "forbidden_for_guest"},
		{http.MethodDelete, path, nil, http.StatusForbidden, "forbidden_for_guest"},
	} {
		wantError(t, s.call(t, c.method, c.path, guest, c.body), c.status, c.code)
		wantError(t, s.call(t, c.method, c.path, "", c.body), http.StatusUnauthorized, "unauthenticated")
	}
	if l := ok[api.IntakeList](t, s.call(t, http.MethodGet, "/intakes", guest, nil)); len(l.Items) != 0 || l.Counts.New != 0 {
		t.Errorf("a guest's inbox %+v, want it empty", l)
	}
	wantError(t, s.call(t, http.MethodGet, "/intakes", "", nil), http.StatusUnauthorized, "unauthenticated")
	if got := s.text(t, `SELECT status FROM intakes`) + " " + s.clients(t); got != "new 0" {
		t.Errorf("lead and clients %q, want them untouched", got)
	}
}
