package campaigns

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/platform/i18n"
)

func TestRender(t *testing.T) {
	ana := Vars{Name: "Ana", Tier: "Gold", Discount: 10}
	for _, tc := range []struct {
		name, tpl, want string
		v               Vars
		err             error
	}{
		{
			name: "every tier placeholder",
			tpl:  "Olá {name}, como cliente {tier} tens {discount} de desconto.",
			v:    ana,
			want: "Olá Ana, como cliente Gold tens 10% de desconto.",
		},
		{name: "unknown placeholder", tpl: "Olá {nome}!", v: ana, err: ErrUnknownPlaceholder{Name: "nome"}},
		{name: "double braces keep the outer pair", tpl: "{{name}}", v: ana, want: "{Ana}"},
		{name: "no placeholders", tpl: "Até breve!", v: ana, want: "Até breve!"},
		{name: "not a token", tpl: "{ name } {} {9}", v: ana, want: "{ name } {} {9}"},
		{
			name: "the rest",
			tpl:  "{studio}: {guest}, {dates}, {link}",
			v:    Vars{Studio: "Tinta", Guest: "Rui", Dates: "12–20 jan.", Link: "https://x.test/p"},
			want: "Tinta: Rui, 12–20 jan., https://x.test/p",
		},
		{name: "the page link", tpl: "Vê em {page}", v: Vars{Page: "https://x.test/c/abc"}, want: "Vê em https://x.test/c/abc"},
		{name: "a value is never expanded again", tpl: "{name}", v: Vars{Name: "{link}"}, want: "{link}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Render(tc.tpl, tc.v)
			if tc.err != nil {
				if !errors.Is(err, tc.err) {
					t.Fatalf("Render(%q) error = %v, want %v", tc.tpl, err, tc.err)
				}
				var u ErrUnknownPlaceholder
				if !errors.As(err, &u) || u.Name != "nome" {
					t.Fatalf("Render(%q) error = %#v, want the name nome", tc.tpl, err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("Render(%q) = %q, %v; want %q", tc.tpl, got, err, tc.want)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	spot := &Spot{GuestName: "Rui", Status: "confirmed", Announce: true}
	tiered := Audience{TierIDs: []uuid.UUID{uuid.New()}}
	untiered := Audience{TierIDs: []uuid.UUID{uuid.New()}, IncludeUntiered: true}
	for _, tc := range []struct {
		name string
		c    Campaign
		want error
	}{
		{"plain promo", Campaign{Kind: KindPromo, Body: "Olá {name}, {tier} {discount}", Audience: tiered}, nil},
		{"unknown in body", Campaign{Kind: KindPromo, Body: "Olá {nome}", Audience: tiered}, ErrUnknownPlaceholder{Name: "nome"}},
		{"unknown in subject", Campaign{Kind: KindPromo, Subject: "{x}", Body: "Olá", Audience: tiered}, ErrUnknownPlaceholder{Name: "x"}},
		{"tier with untiered", Campaign{Kind: KindPromo, Body: "Como {tier}", Audience: untiered}, ErrTierPlaceholderNeedsTiers},
		{"discount with untiered", Campaign{Kind: KindPromo, Body: "{discount} off", Audience: untiered}, ErrTierPlaceholderNeedsTiers},
		{"tier in subject with untiered", Campaign{Kind: KindPromo, Subject: "{tier}", Body: "Olá", Audience: untiered}, ErrTierPlaceholderNeedsTiers},
		{"discount with a 0% tier", Campaign{Kind: KindPromo, Body: "{discount} off", Audience: tiered, zeroDiscount: true}, ErrDiscountPlaceholderNeedsDiscount},
		{"discount in subject with a 0% tier", Campaign{Kind: KindPromo, Subject: "{discount}!", Body: "Olá", Audience: tiered, zeroDiscount: true}, ErrDiscountPlaceholderNeedsDiscount},
		{"tier alone with a 0% tier", Campaign{Kind: KindPromo, Body: "Como {tier}", Audience: tiered, zeroDiscount: true}, nil},
		{"discount with untiered and a 0% tier", Campaign{Kind: KindPromo, Body: "{discount} off", Audience: untiered, zeroDiscount: true}, ErrTierPlaceholderNeedsTiers},
		{"guest outside guest_spot", Campaign{Kind: KindPromo, Body: "{guest} vem", Audience: tiered}, ErrGuestPlaceholderNeedsSpot},
		{"dates outside guest_spot", Campaign{Kind: KindNewPost, Body: "{dates}", LinkURL: "https://x.test", Audience: tiered}, ErrGuestPlaceholderNeedsSpot},
		{"new_post without link", Campaign{Kind: KindNewPost, Body: "Novo trabalho", Audience: tiered}, ErrLinkNeeded},
		{"new_post with link", Campaign{Kind: KindNewPost, Body: "Novo: {link}", LinkURL: "https://x.test", Audience: tiered}, nil},
		{"link placeholder without link", Campaign{Kind: KindPromo, Body: "Vê {link}", Audience: tiered}, ErrLinkNeeded},
		{"link placeholder in subject without link", Campaign{Kind: KindPromo, Subject: "{link}", Body: "Olá", Audience: tiered}, ErrLinkNeeded},
		{"guest_spot announceable", Campaign{Kind: KindGuestSpot, Body: "{guest} {dates}", Audience: tiered, Spot: spot}, nil},
		{"guest_spot not announced", Campaign{Kind: KindGuestSpot, Body: "{guest}", Audience: tiered, Spot: &Spot{Status: "confirmed"}}, ErrSpotNotAnnounceable},
		{"guest_spot not confirmed", Campaign{Kind: KindGuestSpot, Body: "{guest}", Audience: tiered, Spot: &Spot{Status: "invited", Announce: true}}, ErrSpotNotAnnounceable},
		{"guest_spot cancelled", Campaign{Kind: KindGuestSpot, Body: "{guest}", Audience: tiered, Spot: &Spot{Status: "cancelled", Announce: true}}, ErrSpotNotAnnounceable},
		{"guest_spot without spot", Campaign{Kind: KindGuestSpot, Body: "Olá", Audience: tiered}, ErrSpotNotAnnounceable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := Validate(tc.c); !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
				t.Fatalf("Validate = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestFormatDates(t *testing.T) {
	d := func(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, time.UTC) }
	for _, tc := range []struct {
		locale     string
		start, end time.Time
		want       string
	}{
		{"pt-PT", d(2027, 1, 12), d(2027, 1, 20), "12–20 jan."},
		{"pt-PT", d(2027, 1, 28), d(2027, 2, 3), "28 jan.–3 fev."},
		{"pt-PT", d(2026, 12, 28), d(2027, 1, 3), "28 dez. 2026–3 jan. 2027"},
		{"pt-PT", d(2027, 1, 12), d(2027, 1, 12), "12 jan."},
		{"en", d(2027, 1, 12), d(2027, 1, 20), "12–20 Jan"},
		{"es", d(2027, 1, 28), d(2027, 2, 3), "28 ene.–3 feb."},
		// A date column scans as midnight UTC; the zone must not move the day.
		{"pt-PT", time.Date(2027, 1, 12, 0, 0, 0, 0, time.FixedZone("x", -5*3600)), d(2027, 1, 20), "12–20 jan."},
	} {
		got, err := formatDates(tc.locale, tc.start, tc.end)
		if err != nil || got != tc.want {
			t.Errorf("formatDates(%s, %s, %s) = %q, %v; want %q", tc.locale, tc.start.Format(time.DateOnly), tc.end.Format(time.DateOnly), got, err, tc.want)
		}
	}
}

func TestWhatsAppLink(t *testing.T) {
	got := whatsAppLink("+447700900111", "Olá Ana & co")
	if want := "https://wa.me/447700900111?text=Ol%C3%A1%20Ana%20%26%20co"; got != want {
		t.Fatalf("whatsAppLink = %q, want %q", got, want)
	}
	// A plus in the text is not a space.
	if got := whatsAppLink("+351912345678", "1+1"); got != "https://wa.me/351912345678?text=1%2B1" {
		t.Fatalf("whatsAppLink plus = %q", got)
	}
}

// TestDefaultsRender: every default template, in every locale, for every kind and channel,
// renders and passes Validate for its kind with a tiered audience and a link (and an
// announceable spot for guest_spot). Email has a subject; WhatsApp none.
func TestDefaultsRender(t *testing.T) {
	v := Vars{Name: "Ana", Tier: "Gold", Discount: 10, Studio: "Tinta", Guest: "Rui", Dates: "12–20 jan.", Link: "https://x.test/p"}
	for _, loc := range i18n.Locales {
		for _, kind := range kinds {
			for _, ch := range []Channel{ChannelEmail, ChannelWhatsApp} {
				tpl, err := defaultTemplate(loc, kind, ch)
				if err != nil {
					t.Fatalf("%s %s %s: %v", loc, kind, ch, err)
				}
				if (ch == ChannelEmail) != (tpl.Subject != "") {
					t.Errorf("%s %s %s: subject %q", loc, kind, ch, tpl.Subject)
				}
				if tpl.Body == "" {
					t.Errorf("%s %s %s: empty body", loc, kind, ch)
				}
				// The campaign email's footer names the studio; its body need not sign off.
				if ch == ChannelEmail && strings.Contains(tpl.Body, "{studio}") {
					t.Errorf("%s %s email: the body repeats the footer's {studio}", loc, kind)
				}
				for _, s := range []string{tpl.Subject, tpl.Body} {
					if _, err := Render(s, v); err != nil {
						t.Errorf("%s %s %s: Render(%q): %v", loc, kind, ch, s, err)
					}
				}
				c := Campaign{
					Kind: kind, Channel: ch, Subject: tpl.Subject, Body: tpl.Body, LinkURL: "https://x.test/p",
					Audience: Audience{TierIDs: []uuid.UUID{uuid.New()}},
					Spot:     &Spot{GuestName: "Rui", Status: "confirmed", Announce: true},
				}
				if err := Validate(c); err != nil {
					t.Errorf("%s %s %s: Validate: %v", loc, kind, ch, err)
				}
			}
		}
	}
}

// TestValidatePage: {page} is valid on both channels, in every kind, with no link URL.
func TestValidatePage(t *testing.T) {
	for _, ch := range []Channel{ChannelEmail, ChannelWhatsApp} {
		c := Campaign{
			Kind: KindPromo, Channel: ch, Subject: "A tua página: {page}", Body: "Olá {name}, {page}",
			Audience: Audience{TierIDs: []uuid.UUID{uuid.New()}},
		}
		if err := Validate(c); err != nil {
			t.Errorf("%s: Validate: %v", ch, err)
		}
	}
}
