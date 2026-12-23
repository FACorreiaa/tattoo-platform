package intake_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/i18n"
)

func (s site) quote(t *testing.T, id uuid.UUID) api.IntakeQuote {
	t.Helper()
	return s.intake(t, id).Quote
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func TestQuote(t *testing.T) {
	const (
		withPhone = "+351912345678"
		ptText    = "Olá Mariana! Vi o teu pedido para o antebraço (~14 × 6 cm). Vamos falar sobre os detalhes?"
	)
	name, phone, handle := "Mariana Segredo", withPhone, "mariana.tattoo"
	stranger := "https://evil.example/login"
	mariana := sqlc.CreateIntakeParams{
		Name: &name, PhoneE164: &phone, InstagramHandle: &handle, Zone: "forearm",
		WidthCm: tenths(140), HeightCm: tenths(60),
	}

	t.Run("a phone lead in pt-PT", func(t *testing.T) {
		s := newSite(t)
		s.studioLocale(t, "pt-PT")
		q := s.quote(t, s.seedLead(t, mariana))
		if q.Text != ptText {
			t.Errorf("text %q\nwant %q", q.Text, ptText)
		}
		link := str(q.WhatsappUrl)
		if link != contact.WhatsAppLink(withPhone, ptText) || !strings.Contains(link, "%20") || strings.Contains(link, "+") {
			t.Errorf("whatsappUrl %q", link)
		}
		if u, err := url.Parse(link); err != nil || u.Query().Get("text") != ptText {
			t.Errorf("whatsappUrl %q does not carry the text: %v", link, err)
		}
		if q.InstagramUrl != nil {
			t.Errorf("instagramUrl %q with a phone", *q.InstagramUrl)
		}
	})

	t.Run("a handle only", func(t *testing.T) {
		s := newSite(t)
		in := mariana
		in.PhoneE164 = nil
		q := s.quote(t, s.seedLead(t, in))
		if str(q.InstagramUrl) != "https://instagram.com/mariana.tattoo" || q.WhatsappUrl != nil {
			t.Errorf("quote %+v", q)
		}
	})

	t.Run("each locale, one size, a name that is none", func(t *testing.T) {
		for _, c := range []struct {
			locale, zone string
			name         *string
			want         string
		}{
			{"pt-PT", "ribs", &stranger, "Olá! Vi o teu pedido para as costelas (~12,5 cm). Vamos falar sobre os detalhes?"},
			{"en", "forearm", &name, "Hi Mariana! I saw your request for your forearm (~12.5 cm). Shall we talk about the details?"},
			{"en", "hand", &stranger, "Hi! I saw your request for your hand (~12.5 cm). Shall we talk about the details?"},
			{"es", "calf", &name, "¡Hola, Mariana! He visto tu solicitud para el gemelo (~12,5 cm). ¿Hablamos de los detalles?"},
			{"es", "other", &stranger, "¡Hola! He visto tu solicitud para la zona que has indicado (~12,5 cm). ¿Hablamos de los detalles?"},
		} {
			s := newSite(t)
			s.studioLocale(t, c.locale)
			in := mariana
			in.Name, in.Zone, in.WidthCm, in.HeightCm = c.name, c.zone, tenths(125), tenths(0)
			if got := s.quote(t, s.seedLead(t, in)).Text; got != c.want {
				t.Errorf("%s %s:\n got %q\nwant %q", c.locale, c.zone, got, c.want)
			}
		}
	})

	t.Run("the croqui is mentioned when there is one", func(t *testing.T) {
		for locale, want := range map[string][2]string{
			"pt-PT": {
				"Olá Ana! Vi o teu pedido e o croqui para o antebraço (~12,5 cm). Vamos falar sobre os detalhes?",
				"Olá! Vi o teu pedido e o croqui para o antebraço (~12,5 cm). Vamos falar sobre os detalhes?",
			},
			"en": {
				"Hi Ana! I saw your request and the sketch for your forearm (~12.5 cm). Shall we talk about the details?",
				"Hi! I saw your request and the sketch for your forearm (~12.5 cm). Shall we talk about the details?",
			},
			"es": {
				"¡Hola, Ana! He visto tu solicitud y el boceto para el antebrazo (~12,5 cm). ¿Hablamos de los detalles?",
				"¡Hola! He visto tu solicitud y el boceto para el antebrazo (~12,5 cm). ¿Hablamos de los detalles?",
			},
		} {
			s := newSite(t)
			s.studioLocale(t, locale)
			for i, leadName := range []string{"Ana", "912345678"} {
				raw := s.session(t)
				sketch := s.send(t, raw, "croqui", "image/png", drawing(t))
				s.send201(t, raw, "", with("name", leadName, "croquiMediaId", sketch))
				id := s.leads(t)[0].Intake.ID
				// The studio cannot see it yet, so the text does not say it did.
				if got := s.quote(t, id).Text; strings.Contains(got, "croqui ") || strings.Contains(got, "sketch") || strings.Contains(got, "boceto") {
					t.Errorf("%s: %q mentions a croqui that is not ready", locale, got)
				}
				s.work(t, 2) // the variants and the owners' mail
				if got := s.quote(t, id).Text; got != want[i] {
					t.Errorf("%s:\n got %q\nwant %q", locale, got, want[i])
				}
			}
		}
	})

	t.Run("a known client", func(t *testing.T) {
		s := newSite(t)
		_, cookie := s.client(t, "Maria Sobrenome", false)
		s.send201(t, s.session(t), cookie, with("asKnownClient", true))
		q := s.quote(t, s.leads(t)[0].Intake.ID)
		if !strings.HasPrefix(q.Text, "Hi Maria! ") || str(q.WhatsappUrl) != contact.WhatsAppLink("+351900000001", q.Text) {
			t.Errorf("quote %+v, want the client's name and phone", q)
		}
	})

	t.Run("a handle lead linked to a client with a phone", func(t *testing.T) {
		s := newSite(t)
		clientID, _ := s.client(t, "Maria", false)
		in := mariana
		in.PhoneE164, in.ClientID = nil, &clientID
		q := s.quote(t, s.seedLead(t, in))
		if !strings.HasPrefix(q.Text, "Hi Mariana! ") || q.InstagramUrl != nil ||
			str(q.WhatsappUrl) != contact.WhatsAppLink("+351900000001", q.Text) {
			t.Errorf("quote %+v, want the lead's name and the client's phone", q)
		}
	})
}

// Every zone has its phrase in every locale.
func TestQuoteZones(t *testing.T) {
	for _, locale := range i18n.Locales {
		for _, z := range []string{
			"head_neck", "chest", "stomach", "ribs", "upper_back", "lower_back", "shoulder", "upper_arm",
			"forearm", "hand", "fingers", "hip", "thigh", "calf", "ankle_foot", "other",
		} {
			if phrase, err := i18n.Message(locale, "zone_for."+z); err != nil || phrase == "" {
				t.Errorf("%s %s: %q %v", locale, z, phrase, err)
			}
		}
	}
}
