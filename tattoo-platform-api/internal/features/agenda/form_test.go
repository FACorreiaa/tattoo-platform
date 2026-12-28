package agenda_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
)

// formBody is what a private link says of the session's form.
type formBody struct {
	State       string         `json:"state"`
	Details     map[string]any `json:"details"`
	SubmittedAt *time.Time     `json:"submittedAt"`
	Policies    *policiesBody  `json:"policies"`
	Version     int            `json:"policyVersion"`
}

// staffForm is the form as staff see it.
type staffForm struct {
	Form *struct {
		Details     map[string]any `json:"details"`
		Version     int            `json:"policyVersion"`
		SubmittedAt time.Time      `json:"submittedAt"`
	} `json:"form"`
}

// filled is every field of a form as a client sends it, with changes on top; nil takes a field away.
func filled(change map[string]any) map[string]any {
	details := map[string]any{
		"idea": "A fern on the arm", "budgetCents": 25000, "widthCm": 12.5, "designNotes": "Thin lines, no shading",
		"placement": map[string]any{"view": "front", "zone": "forearm", "side": "left"},
	}
	in := map[string]any{"adult": true, "acknowledgedPolicyVersion": 0, "details": details}
	for field, v := range change {
		of := in
		if _, ok := details[field]; ok {
			of = details
		}
		of[field] = v
	}
	maps.DeleteFunc(in, func(_ string, v any) bool { return v == nil })
	return in
}

// detailsOf are the details in a body of filled, as an answer has them.
func detailsOf(t *testing.T, in map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(in["details"])
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (s site) sendFormFrom(t *testing.T, remote, raw string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPut, bookings+"/"+raw+"/form", &buf)
	r.Header.Set("Content-Type", "application/json")
	r.RemoteAddr = remote
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

// sendForm sends a form through the private link raw, from an address of its own.
func (s site) sendForm(t *testing.T, raw string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	return s.sendFormFrom(t, address(), raw, body)
}

func (s site) form(t *testing.T, raw string) formBody {
	t.Helper()
	return want[formBody](t, s.visit(t, bookings+"/"+raw+"/form"), http.StatusOK)
}

func (s site) staffForm(t *testing.T, m member, id uuid.UUID) staffForm {
	t.Helper()
	return want[staffForm](t, s.call(t, m, http.MethodGet, appointments+"/"+id.String()+"/form", nil), http.StatusOK)
}

func (s site) formState(t *testing.T, raw string) string {
	t.Helper()
	state, _ := want[map[string]any](t, s.visit(t, bookings+"/"+raw), http.StatusOK)["form"].(string)
	return state
}

func (s site) forms(t *testing.T) string {
	t.Helper()
	return s.text(t, `SELECT count(*)::text FROM appointment_forms`)
}

// The client fills the form, sees what they sent and can change it; staff read the last one. It is
// no change of the session: nothing is mailed and its revision stays.
func TestFormFilled(t *testing.T) {
	s := newSite(t)
	id := s.session(t, s.ana(t), on(20, 10))
	raw, before := s.link(t, id), s.row(t, id)
	if got := s.form(t, raw); got.State != "open" || len(got.Details) != 0 || got.SubmittedAt != nil || got.Policies != nil {
		t.Fatalf("before it is filled: %+v", got)
	}
	if got := s.staffForm(t, s.assistant, id); got.Form != nil {
		t.Fatalf("staff see %+v before it is filled", got.Form)
	}

	first := filled(nil)
	sent := want[formBody](t, s.sendForm(t, raw, first), http.StatusOK)
	if sent.State != "submitted" || sent.SubmittedAt == nil || !reflect.DeepEqual(sent.Details, detailsOf(t, first)) {
		t.Fatalf("sent %+v, want %v", sent, detailsOf(t, first))
	}
	if got := s.form(t, raw); !reflect.DeepEqual(got, sent) {
		t.Errorf("read again: %+v, want %+v", got, sent)
	}
	if got := s.formState(t, raw); got != "submitted" {
		t.Errorf("the session says its form is %q", got)
	}

	// All of it is replaced, what is left out included.
	s.offset.Add(int64(time.Hour))
	second := map[string]any{"adult": true, "acknowledgedPolicyVersion": 0, "details": map[string]any{"idea": "  A rose\r\nwith thorns ", "designNotes": " "}}
	want[formBody](t, s.sendForm(t, raw, second), http.StatusOK)
	for _, m := range []member{s.owner, s.artist, s.other, s.assistant} {
		got := s.staffForm(t, m, id).Form
		if got == nil || !reflect.DeepEqual(got.Details, map[string]any{"idea": "A rose\nwith thorns"}) {
			t.Fatalf("staff see %+v", got)
		}
		if !got.SubmittedAt.Equal(sent.SubmittedAt.Add(time.Hour)) {
			t.Errorf("sent at %s, want an hour after %s", got.SubmittedAt, sent.SubmittedAt)
		}
	}
	if n := s.forms(t); n != "1" {
		t.Errorf("%s forms, want 1", n)
	}
	if after := s.row(t, id); after.Revision != before.Revision || !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("the session is at revision %d, updated %s", after.Revision, after.UpdatedAt)
	}
	wantMails(t, s.worked(t, 0))
}

// Only a confirmed session that has not started has a form to fill. One that is closed shows
// nothing of what was sent.
func TestFormStates(t *testing.T) {
	s := newSite(t)
	flash := s.openBooking(t)
	refused := func(name, raw string) {
		t.Helper()
		if got := s.form(t, raw); got.State != "closed" || len(got.Details) != 0 {
			t.Errorf("%s: the form is %+v", name, got)
		}
		if got := s.formState(t, raw); got != "closed" {
			t.Errorf("%s: the session says its form is %q", name, got)
		}
		wantError(t, s.sendForm(t, raw, filled(nil)), http.StatusConflict, "form_closed")
	}
	asked, row := s.booked(t, "", s.asked(flash, on(20, 10), nil))
	refused("requested", asked.Token)
	s.confirm(t, row.ID)
	if got := s.formState(t, asked.Token); got != "open" {
		t.Fatalf("confirmed: the form is %q, want open", got)
	}
	want[formBody](t, s.sendForm(t, asked.Token, filled(nil)), http.StatusOK)

	s.setClock(on(20, 10).Add(-time.Second))
	want[formBody](t, s.sendForm(t, asked.Token, filled(nil)), http.StatusOK)
	s.setClock(on(20, 10))
	refused("started", asked.Token)
	if s.staffForm(t, s.artist, row.ID).Form == nil {
		t.Error("staff no longer see the form once the session has started")
	}

	s.offset.Store(0)
	late, row := s.booked(t, "", s.asked(flash, on(21, 10), nil))
	s.setClock(on(20, 9))
	refused("a request past its expiry", late.Token)
	s.offset.Store(0)

	called := s.session(t, s.ana(t), on(22, 10))
	raw := s.link(t, called)
	want[api.Appointment](t, s.post(t, "/"+called.String()+"/cancel", nil), http.StatusOK)
	refused("cancelled", raw)
	_ = row

	// A link that opens nothing, and another studio's.
	for name, path := range map[string]string{"unknown": bookings + "/" + raw + "x/form", "of another studio": "/public/studios/beta/bookings/" + raw + "/form"} {
		if rec := s.visit(t, path); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	wantError(t, s.sendForm(t, raw+"x", filled(nil)), http.StatusNotFound, "appointment_not_found")
}

// Someone who says they are under 18 leaves nothing behind.
func TestFormUnderage(t *testing.T) {
	s := newSite(t)
	raw := s.link(t, s.session(t, s.ana(t), on(20, 10)))
	for _, change := range []map[string]any{{"adult": false}, {"adult": nil}} {
		wantError(t, s.sendForm(t, raw, filled(change)), http.StatusUnprocessableEntity, "adult_required")
	}
	if n := s.forms(t); n != "0" {
		t.Errorf("%s forms were stored", n)
	}
}

// What a client accepts is the text they read: one the studio has changed since is not it.
func TestFormPolicyChanged(t *testing.T) {
	s := newSite(t)
	id := s.session(t, s.ana(t), on(20, 10))
	raw := s.link(t, id)
	s.savePolicies(t, s.owner, nil)
	if got := s.form(t, raw); got.Version != 1 || got.Policies == nil || got.Policies.PreCare != "Dorme bem." {
		t.Fatalf("the form has %+v", got)
	}
	s.savePolicies(t, s.owner, map[string]any{"preCare": "Come bem."})
	for _, version := range []any{0, 1, 3, nil} {
		wantError(t, s.sendForm(t, raw, filled(map[string]any{"acknowledgedPolicyVersion": version})), http.StatusUnprocessableEntity, "policy_outdated")
	}
	if n := s.forms(t); n != "0" {
		t.Fatalf("%s forms were stored", n)
	}
	want[formBody](t, s.sendForm(t, raw, filled(map[string]any{"acknowledgedPolicyVersion": 2})), http.StatusOK)
	// It still names the text they read, whatever the studio writes later.
	s.savePolicies(t, s.owner, nil)
	if got := s.staffForm(t, s.owner, id).Form; got == nil || got.Version != 2 {
		t.Errorf("staff see %+v, want version 2", got)
	}
}

// A studio that emptied its policies shows none, so nobody accepted any.
func TestFormWithPoliciesTakenBack(t *testing.T) {
	s := newSite(t)
	id := s.session(t, s.ana(t), on(20, 10))
	raw := s.link(t, id)
	for _, text := range []string{"Old terms.", ""} {
		want[api.StudioPolicies](t, s.call(t, s.owner, http.MethodPut, "/agenda/policies", map[string]any{
			"deposit": text, "cancellation": "", "minAge": 0, "preCare": "", "aftercare": "",
		}), http.StatusOK)
	}
	now := s.form(t, raw)
	if now.Policies != nil || now.Version == 0 {
		t.Fatalf("the form is %+v, want a version and no policies", now)
	}
	want[formBody](t, s.sendForm(t, raw, filled(map[string]any{"acknowledgedPolicyVersion": now.Version})), http.StatusOK)
	if got := s.staffForm(t, s.artist, id).Form; got == nil || got.Version != 0 {
		t.Errorf("staff see %+v, want no policies accepted", got)
	}
}

func TestFormRefusesFields(t *testing.T) {
	s := newSite(t)
	raw := s.link(t, s.session(t, s.ana(t), on(20, 10)))
	place := func(view, zone, side string) map[string]any {
		return map[string]any{"placement": map[string]any{"view": view, "zone": zone, "side": side}}
	}
	for _, c := range []struct {
		change map[string]any
		code   string
	}{
		{map[string]any{"idea": strings.Repeat("ã", 1001)}, "invalid_idea"},
		{map[string]any{"idea": "a\x00b"}, "invalid_idea"},
		{map[string]any{"designNotes": strings.Repeat("ã", 1001)}, "invalid_design_notes"},
		{map[string]any{"budgetCents": -1}, "invalid_budget"},
		{map[string]any{"budgetCents": 10_000_001}, "invalid_budget"},
		{map[string]any{"widthCm": 0.9}, "invalid_size"},
		{map[string]any{"widthCm": 200.1}, "invalid_size"},
		{map[string]any{"widthCm": 1.25}, "invalid_size"},
		{place("above", "forearm", "left"), "invalid_placement"},
		{place("front", "tail", "left"), "invalid_placement"},
		{place("front", "forearm", ""), "invalid_placement"},
	} {
		wantError(t, s.sendForm(t, raw, filled(c.change)), http.StatusUnprocessableEntity, c.code)
	}
	if n := s.forms(t); n != "0" {
		t.Errorf("%s forms were stored", n)
	}
	longest := filled(map[string]any{"idea": strings.Repeat("ã", 1000), "budgetCents": 10_000_000, "widthCm": 200})
	want[formBody](t, s.sendForm(t, raw, longest), http.StatusOK)
}

// A session booked from a request starts its form with what the client said there; once they
// have sent the form, only that counts.
func TestFormFromLead(t *testing.T) {
	s := newSite(t)
	budget := int32(30000)
	lead := s.lead(t, s.a.ID, "new", sqlc.CreateIntakeParams{BudgetMaxCents: &budget})
	saved := want[api.AppointmentSaved](t, s.post(t, "", booking(s.artist, on(20, 10), fromLead(lead))), http.StatusCreated)
	raw := s.link(t, saved.Appointment.Id)
	lent := map[string]any{
		"idea": "A fern", "budgetCents": 30000.0, "widthCm": 10.0,
		"placement": map[string]any{"view": "front", "zone": "forearm", "side": "left"},
	}
	if got := s.form(t, raw); got.State != "open" || got.SubmittedAt != nil || !reflect.DeepEqual(got.Details, lent) {
		t.Errorf("the form starts with %+v, want %v", got, lent)
	}
	if got := s.staffForm(t, s.owner, saved.Appointment.Id); got.Form != nil {
		t.Errorf("staff see a form nobody sent: %+v", got.Form)
	}
	want[formBody](t, s.sendForm(t, raw, map[string]any{"adult": true, "acknowledgedPolicyVersion": 0}), http.StatusOK)
	if got := s.form(t, raw); len(got.Details) != 0 {
		t.Errorf("the lead's answers came back: %v", got.Details)
	}
}

// The mails before a session ask for the form until it is there, and say nothing of what is in it.
func TestFormInMails(t *testing.T) {
	const ask = "Antes da sessão, preenche a ficha na página da marcação."
	s := newSite(t)
	flash := s.openBooking(t)
	_, row := s.booked(t, "", s.asked(flash, on(20, 15), map[string]any{"email": "eva@example.pt", "locale": "pt-PT"}))
	s.worked(t, 2)
	if m := s.latest(t, "eva@example.pt"); strings.Contains(m.Text, ask) {
		t.Errorf("a request asks for the form:\n%s", m.Text)
	}
	s.confirm(t, row.ID)
	s.worked(t, 1)
	confirmed := s.latest(t, "eva@example.pt")
	if strings.Count(confirmed.Text, ask) != 1 || strings.Count(confirmed.HTML, ask) != 1 {
		t.Errorf("the confirmation:\n%s", confirmed.Text)
	}
	s.setClock(on(18, 16))
	s.tick(t, 1)
	if m := s.latest(t, "eva@example.pt"); !strings.Contains(m.Text, ask) {
		t.Errorf("the reminder, with no form yet:\n%s", m.Text)
	}
	want[formBody](t, s.sendForm(t, linkIn(t, confirmed.Text), filled(nil)), http.StatusOK)
	s.setClock(on(19, 16))
	wantMails(t, s.tick(t, 1), "appointment_h24 to eva@example.pt")
	m := s.latest(t, "eva@example.pt")
	for _, not := range []string{ask, "fern", "Thin lines"} {
		if strings.Contains(m.Text, not) {
			t.Errorf("the reminder, with the form there, has %q:\n%s", not, m.Text)
		}
	}
}

func TestFormIsForStaffAndItsArtist(t *testing.T) {
	s := newSite(t)
	id := s.session(t, s.ana(t), on(20, 10))
	path := appointments + "/" + id.String() + "/form"
	// A guest in their window, which is by the real clock.
	s.hold(t, `INSERT INTO guest_spots (tenant_id, user_id, guest_name, starts_on, ends_on, status)
		VALUES ($1, $2, 'Gui', CURRENT_DATE - 1, CURRENT_DATE + 1, 'confirmed')`, s.a.ID, s.guest.id)()
	wantError(t, s.call(t, s.guest, http.MethodGet, path, nil), http.StatusNotFound, "appointment_not_found")
	s.hold(t, `UPDATE appointments SET artist_user_id = $1`, s.guest.id)()
	if rec := s.call(t, s.guest, http.MethodGet, path, nil); rec.Code != http.StatusOK {
		t.Errorf("the form of the guest's own session: %d %s", rec.Code, rec.Body)
	}
	wantError(t, s.call(t, s.bOwner, http.MethodGet, path, nil), http.StatusNotFound, "appointment_not_found")
	wantError(t, s.visit(t, path), http.StatusUnauthorized, "unauthenticated")
}

func TestFormRateLimit(t *testing.T) {
	s := newSite(t)
	raw := s.link(t, s.session(t, s.ana(t), on(20, 10)))
	remote := address()
	for range 10 {
		want[formBody](t, s.sendFormFrom(t, remote, raw, filled(nil)), http.StatusOK)
	}
	wantError(t, s.sendFormFrom(t, remote, raw, filled(nil)), http.StatusTooManyRequests, "too_many_requests")
	want[formBody](t, s.sendForm(t, raw, filled(nil)), http.StatusOK) // from another address
}

// Sending a form waits for the artist's agenda before it takes the session, as every change
// of one: its row holds the session through the foreign key.
func TestFormTakesTheAgendaFirst(t *testing.T) {
	s := newSite(t)
	id := s.session(t, s.ana(t), on(20, 10))
	raw := s.link(t, id)
	release := s.hold(t, `SELECT pg_advisory_xact_lock(hashtextextended('agenda.artist:' || $1::text || ':' || $2::text, 0))`,
		s.a.ID.String(), s.artist.id.String())
	rec := later(func() *httptest.ResponseRecorder { return s.sendForm(t, raw, filled(nil)) })
	s.blocked(t, 1)
	s.hold(t, `SELECT 1 FROM appointments WHERE id = $1 FOR UPDATE NOWAIT`, id)()
	release()
	if got := answer(t, rec); got.Code != http.StatusOK {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
}
