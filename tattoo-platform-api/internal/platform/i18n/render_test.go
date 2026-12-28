package i18n

import (
	"strings"
	"testing"
	"time"
)

func TestRenderLoginLink(t *testing.T) {
	const url = "https://app.example.com/auth/verify?token=abc123"
	cases := map[string]string{
		"pt-PT": "O teu link de acesso",
		"en":    "Your sign-in link",
		"es":    "Tu enlace de acceso",
	}
	for loc, wantSubject := range cases {
		t.Run(loc, func(t *testing.T) {
			subject, text, html, err := Render(loc, "login_link", LoginLinkData{URL: url, ExpiresMinutes: 15})
			if err != nil {
				t.Fatal(err)
			}
			if subject != wantSubject {
				t.Errorf("subject = %q, want %q", subject, wantSubject)
			}
			if !strings.Contains(text, url) || !strings.Contains(text, "15") {
				t.Errorf("text missing URL or 15:\n%s", text)
			}
			if !strings.Contains(html, "15") || !strings.Contains(html, "abc123") {
				t.Errorf("html missing URL or 15:\n%s", html)
			}
		})
	}
}

func TestRenderExpiryComesFromData(t *testing.T) {
	_, text, _, err := Render("en", "login_link", LoginLinkData{URL: "https://x.test/", ExpiresMinutes: 42})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "42") || strings.Contains(text, "15") {
		t.Errorf("expiry not taken from data:\n%s", text)
	}
}

func TestRenderUnknownLocaleFallsBackToDefault(t *testing.T) {
	subject, _, _, err := Render("fr", "login_link", LoginLinkData{URL: "https://x.test/", ExpiresMinutes: 15})
	if err != nil {
		t.Fatal(err)
	}
	if subject != "O teu link de acesso" {
		t.Errorf("subject = %q", subject)
	}
}

func TestRenderUnknownTemplateErrors(t *testing.T) {
	if _, _, _, err := Render("en", "nope", nil); err == nil {
		t.Fatal("expected error for unknown template")
	}
}

func TestRenderEscapesHTML(t *testing.T) {
	const evil = `https://x.test/?a="><script>alert(1)</script>`
	_, text, html, err := Render("en", "login_link", LoginLinkData{URL: evil, ExpiresMinutes: 15})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<script>") || strings.Contains(html, `"><script`) {
		t.Errorf("html not escaped:\n%s", html)
	}
	if !strings.Contains(text, "<script>") {
		t.Errorf("text part should keep the raw URL")
	}
}

// Message looks a key up in a locale's catalog, falling back to pt-PT as Render does.
func TestMessage(t *testing.T) {
	for _, tc := range []struct{ locale, want string }{
		{"en", "priority booking"},
		{"pt-PT", "marcação prioritária"},
		{"es", "reserva prioritaria"},
		{"fr", "marcação prioritária"},
		{"", "marcação prioritária"},
	} {
		got, err := Message(tc.locale, "vip.perks.gold")
		if err != nil || got != tc.want {
			t.Errorf("Message(%q, vip.perks.gold) = %q, %v; want %q", tc.locale, got, err, tc.want)
		}
	}
	if _, err := Message("en", "no.such.key"); err == nil {
		t.Error("Message with a missing key: want an error")
	}
}

func TestMissingMessageKeyIsAnError(t *testing.T) {
	cat := map[string]string{}
	if _, err := lookup(cat, "login_link.body"); err == nil {
		t.Fatal("expected error for missing key")
	}
}

func TestRenderSocialReconnect(t *testing.T) {
	data := SocialReconnectData{StudioName: "Ink <House>", URL: "https://app.example.com/app/studio#instagram"}
	for loc, want := range map[string]string{"pt-PT": "Volta a ligar a conta", "en": "Connect the account again", "es": "Vuelve a conectar la cuenta"} {
		subject, text, html, err := Render(loc, "social_reconnect", data)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(subject, "Instagram") || !strings.Contains(text, want) || !strings.Contains(text, "Ink <House>") || !strings.Contains(text, data.URL) {
			t.Errorf("%s: %q\n%s", loc, subject, text)
		}
		if strings.Contains(html, "<House>") || !strings.Contains(html, want) || !strings.Contains(html, `href="`+data.URL+`"`) {
			t.Errorf("%s: html:\n%s", loc, html)
		}
	}
}

func TestRenderCalendarReconnect(t *testing.T) {
	data := CalendarReconnectData{StudioName: "Ink <House>", URL: "https://app.example.com/app/agenda/settings#agenda-calendar"}
	for loc, want := range map[string]string{"pt-PT": "Volta a ligá-lo", "en": "Connect it again", "es": "Vuelve a conectarlo"} {
		subject, text, html, err := Render(loc, "calendar_reconnect", data)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(subject, "Google Calendar") {
			t.Errorf("%s: subject = %q", loc, subject)
		}
		for _, w := range []string{want, "Ink <House>", data.URL} {
			if !strings.Contains(text, w) {
				t.Errorf("%s: text has no %q:\n%s", loc, w, text)
			}
		}
		// The key that opens our copy of the access may have changed, and Google done nothing.
		for _, blame := range []string{"nos dar acesso", "gives us access", "nos da acceso"} {
			if strings.Contains(text, blame) {
				t.Errorf("%s: says who ended the access:\n%s", loc, text)
			}
		}
		if strings.Contains(html, "<House>") || !strings.Contains(html, want) || !strings.Contains(html, `href="`+data.URL+`"`) {
			t.Errorf("%s: html:\n%s", loc, html)
		}
	}
}

func TestRenderGuestInvite(t *testing.T) {
	data := GuestInviteData{
		StudioName: "Ink <House>",
		GuestName:  "Rui",
		StartsOn:   time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC),
		EndsOn:     time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		URL:        "https://app.example.com/login",
	}
	cases := map[string][]string{
		"pt-PT": {"12 de outubro de 2026", "2 de janeiro de 2026", "convidou-te"},
		"en":    {"12 October 2026", "2 January 2026", "invited you"},
		"es":    {"12 de octubre de 2026", "2 de enero de 2026", "te ha invitado"},
	}
	for loc, wants := range cases {
		t.Run(loc, func(t *testing.T) {
			subject, text, html, err := Render(loc, "guest_invite", data)
			if err != nil {
				t.Fatal(err)
			}
			if subject == "" {
				t.Error("empty subject")
			}
			for _, want := range append(wants, "Ink <House>", "Rui", data.URL) {
				if !strings.Contains(text, want) {
					t.Errorf("text has no %q:\n%s", want, text)
				}
			}
			if strings.Contains(html, "<House>") || !strings.Contains(html, "Ink &lt;House&gt;") || !strings.Contains(html, data.URL) {
				t.Errorf("html does not escape the studio name or has no link:\n%s", html)
			}
			if !strings.Contains(html, wants[0]) {
				t.Errorf("html has no %q", wants[0])
			}
		})
	}
}

func TestFormatDateIgnoresTheClockAndZone(t *testing.T) {
	// A date is its calendar day as given, whatever zone the time.Time carries.
	lisbon, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	got, err := formatDate(catalogs["en"], time.Date(2026, 12, 31, 23, 30, 0, 0, lisbon))
	if err != nil || got != "31 December 2026" {
		t.Fatalf("formatDate = %q, %v", got, err)
	}
}

// TestRenderBody: RenderBody renders a template with no subject key in the catalog, which
// Render refuses; for a template with one, Render's bodies are RenderBody's.
func TestRenderBody(t *testing.T) {
	data := CampaignEmailData{
		Body:           "Olá Ana,\n\n<b>x</b>\ny",
		Paragraphs:     [][]string{{"Olá Ana,"}, {"<b>x</b>", "y"}},
		StudioName:     "Tinta & Co",
		UnsubscribeURL: "http://x.test/u/abc",
	}
	wantLink := map[string]string{"pt-PT": "Cancelar subscrição", "en": "Unsubscribe", "es": "Cancelar suscripción"}
	for _, loc := range Locales {
		t.Run(loc, func(t *testing.T) {
			text, html, err := RenderBody(loc, "campaign_email", data)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{data.Body, "Tinta & Co", data.UnsubscribeURL, wantLink[loc]} {
				if !strings.Contains(text, want) {
					t.Errorf("text lacks %q:\n%s", want, text)
				}
			}
			for _, want := range []string{"&lt;b&gt;x&lt;/b&gt;<br>y</p>", "Tinta &amp; Co", `href="http://x.test/u/abc"`, wantLink[loc]} {
				if !strings.Contains(html, want) {
					t.Errorf("html lacks %q:\n%s", want, html)
				}
			}
			if strings.Contains(html, "<b>") {
				t.Errorf("html not escaped:\n%s", html)
			}
		})
	}
	if _, _, _, err := Render("en", "campaign_email", data); err == nil {
		t.Error("Render of campaign_email: want an error, it has no subject key")
	}
	ld := LoginLinkData{URL: "https://x.test/v", ExpiresMinutes: 15}
	_, text, html, err := Render("en", "login_link", ld)
	if err != nil {
		t.Fatal(err)
	}
	bt, bh, err := RenderBody("en", "login_link", ld)
	if err != nil || bt != text || bh != html {
		t.Errorf("RenderBody(login_link) differs from Render's bodies (err %v)", err)
	}
}

// A time is written in the zone given, whatever the one it carries, and says which it is.
func TestWhen(t *testing.T) {
	in := func(name string) *time.Location {
		loc, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		return loc
	}
	// In Lisbon the clocks went forward two days before.
	at := time.Date(2027, 3, 30, 9, 0, 0, 0, time.UTC)
	end := at.Add(2 * time.Hour)
	for _, tc := range []struct{ locale, zone, want string }{
		{"pt-PT", "Europe/Lisbon", "terça, 30 de março, 10:00 às 12:00 (hora de Lisboa)"},
		{"en", "Europe/Lisbon", "Tuesday 30 March, 10:00 to 12:00 (Lisbon time)"},
		{"es", "Europe/Lisbon", "martes, 30 de marzo, de 10:00 a 12:00 (hora de Lisboa)"},
		{"pt-PT", "Atlantic/Azores", "terça, 30 de março, 09:00 às 11:00 (hora dos Açores)"},
		{"es", "Atlantic/Canary", "martes, 30 de marzo, de 10:00 a 12:00 (hora de Canarias)"},
		// Any other zone is known by its city.
		{"pt-PT", "Europe/Madrid", "terça, 30 de março, 11:00 às 13:00 (hora de Madrid)"},
		{"en", "America/Argentina/Buenos_Aires", "Tuesday 30 March, 06:00 to 08:00 (Buenos Aires time)"},
		{"fr", "Asia/Tokyo", "terça, 30 de março, 18:00 às 20:00 (hora de Tokyo)"},
	} {
		if got, err := When(tc.locale, at, end, in(tc.zone)); err != nil || got != tc.want {
			t.Errorf("When(%s, %s) = %q, %v; want %q", tc.locale, tc.zone, got, err, tc.want)
		}
	}
	// One that ends on another day, in that zone, says which.
	late := time.Date(2027, 3, 30, 21, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ locale, zone, want string }{
		{"pt-PT", "Europe/Lisbon", "terça, 30 de março, 22:00, até quarta, 31 de março, 01:00 (hora de Lisboa)"},
		{"en", "Europe/Lisbon", "Tuesday 30 March, 22:00, to Wednesday 31 March, 01:00 (Lisbon time)"},
		{"es", "Europe/Lisbon", "martes, 30 de marzo, 22:00, hasta el miércoles, 31 de marzo, 01:00 (hora de Lisboa)"},
		{"en", "America/New_York", "Tuesday 30 March, 17:00 to 20:00 (New York time)"},
	} {
		if got, err := When(tc.locale, late, late.Add(3*time.Hour), in(tc.zone)); err != nil || got != tc.want {
			t.Errorf("When(%s, %s) = %q, %v; want %q", tc.locale, tc.zone, got, err, tc.want)
		}
	}
	// Every day of a week has its name.
	names := map[string]bool{}
	for day := range 7 {
		for _, loc := range Locales {
			got, err := When(loc, at.AddDate(0, 0, day), end.AddDate(0, 0, day), time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			names[loc+strings.Fields(got)[0]] = true
		}
	}
	if len(names) != 21 {
		t.Errorf("%d names of days, want 7 in each language: %v", len(names), names)
	}
}

func TestEuros(t *testing.T) {
	for _, tc := range []struct {
		locale string
		cents  int
		want   string
	}{
		{"pt-PT", 2000, "20 €"},
		{"pt-PT", 2050, "20,50 €"},
		{"pt-PT", 5, "0,05 €"},
		{"en", 2000, "€20"},
		{"en", 2050, "€20.50"},
		{"es", 2050, "20,50 €"},
	} {
		if got, err := Euros(tc.locale, tc.cents); err != nil || got != tc.want {
			t.Errorf("Euros(%s, %d) = %q, %v; want %q", tc.locale, tc.cents, got, err, tc.want)
		}
	}
}

// Every text of the appointment mail exists in every language, and both parts say the same.
func TestRenderAppointment(t *testing.T) {
	texts := []string{
		"request_received", "confirmed", "declined", "expired", "moved", "moved_request", "cancelled_by_studio",
		"request_new", "cancelled_by_client", "reminder", "aftercare",
	}
	for _, loc := range Locales {
		for _, text := range texts {
			data := AppointmentData{
				Greeting: "Olá Eva!", Text: text, Who: "Tinta <& Co>", Message: []string{"Um <b>", "", "dois"}, Service: "Flash", Artist: "Rui",
				When: "terça", Deposit: "20 €", Cancel: true, Button: "see", URL: "https://app.test/alpha/booking/abc",
			}
			if subject, err := Message(loc, "appointment."+text+".subject"); err != nil || subject == "" {
				t.Errorf("%s %s: subject %q, %v", loc, text, subject, err)
			}
			plain, html, err := RenderBody(loc, "appointment", data)
			if err != nil {
				t.Fatalf("%s %s: %v", loc, text, err)
			}
			for _, want := range []string{"Olá Eva!", "Tinta <& Co>", "Um <b>\n\ndois", "Flash", "Rui", "terça", "20 €", data.URL} {
				if !strings.Contains(plain, want) {
					t.Errorf("%s %s: the text has no %q:\n%s", loc, text, want, plain)
				}
			}
			for _, want := range []string{"Olá Eva!", "Tinta &lt;&amp; Co&gt;", "Um &lt;b&gt;<br><br>dois", "Flash", "Rui", "terça", "20 €", `href="` + data.URL} {
				if !strings.Contains(html, want) {
					t.Errorf("%s %s: the html has no %q:\n%s", loc, text, want, html)
				}
			}
			if strings.Contains(plain, "%!") || strings.Contains(html, "%!") {
				t.Errorf("%s %s: a text with the wrong verbs:\n%s", loc, text, plain)
			}
		}
	}
	// What is not given leaves no trace, and no blank line.
	plain, _, err := RenderBody("en", "appointment", AppointmentData{Text: "request_new", Who: "Eva", Service: "Flash", When: "Tuesday", Button: "open", URL: "https://app.test/x"})
	if want := "Eva asked for a booking.\n\nService: Flash\nWhen: Tuesday\n\nOpen in the agenda:\nhttps://app.test/x\n"; err != nil || plain != want {
		t.Errorf("text = %q, %v; want %q", plain, err, want)
	}
}
