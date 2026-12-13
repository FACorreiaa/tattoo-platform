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
