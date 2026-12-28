package i18n

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	htmltemplate "html/template"
	"strconv"
	"strings"
	texttemplate "text/template"
	"time"
)

//go:embed messages/*.json
var messagesFS embed.FS

//go:embed templates/*.tmpl
var templatesFS embed.FS

// LoginLinkData is the data for the "login_link" template.
// ExpiresMinutes is shown to the reader as the link lifetime; callers pass the
// real magic-link TTL in minutes (15).
type LoginLinkData struct {
	URL            string
	ExpiresMinutes int
}

// GuestInviteData is the data for the "guest_invite" template. StartsOn and EndsOn are
// calendar dates: only their year, month and day are shown, in the template's locale.
type GuestInviteData struct {
	StudioName string
	GuestName  string
	StartsOn   time.Time
	EndsOn     time.Time
	URL        string
}

// SocialReconnectData is the data for the "social_reconnect" template, the mail to a studio's
// owners when the app can no longer reach its Instagram. It names neither the account nor a cause:
// it may have been our own key.
type SocialReconnectData struct {
	StudioName string
	URL        string
}

// CalendarReconnectData is the data for the "calendar_reconnect" template, the mail to an artist
// whose connected calendar the app can no longer reach. It names neither the account nor a cause:
// it may have been our own key.
type CalendarReconnectData struct {
	StudioName string
	URL        string
}

// NewIntakeData is the data for the "new_intake" template, the mail to a studio's owners
// about a new lead. Zone is a body zone's code; Style is empty when none was chosen. It
// holds no contact details and nothing the visitor wrote but a first name.
type NewIntakeData struct {
	FirstName string
	Style     string
	Zone      string
	Size      string
	URL       string
}

// CampaignEmailData is the data for the "campaign_email" template, which has no subject
// in the catalogs: the subject is the campaign message's, rendered already. Body is the
// message as the text part shows it; Paragraphs is the same body split into paragraphs of
// lines, for the HTML part, which escapes every line.
type CampaignEmailData struct {
	Body           string
	Paragraphs     [][]string
	StudioName     string
	UnsubscribeURL string
}

// AppointmentData is the data for the "appointment" template, every mail and WhatsApp text
// about a session. Its subject is the catalog's "appointment.<Text>.subject". It has no field
// for the client's note: that may say something about their health and is in no message.
type AppointmentData struct {
	Greeting string // "" for the studio's own mail
	Text     string // which "appointment.<Text>.body" it says
	Who      string // the studio, or in the studio's own mail who asked or cancelled
	// Message is what the studio wrote to the client, in lines.
	Message []string
	Service string
	Artist  string // "" is left out, and so is Deposit
	When    string // from When
	Deposit string // from Euros
	Paid    bool   // the deposit was paid
	Cancel  bool   // the client can cancel at URL
	Form    bool   // the client has a form to fill at URL
	Button  string // "see" or "open"
	URL     string
}

var catalogs = mustLoadCatalogs()

func mustLoadCatalogs() map[string]map[string]string {
	out := make(map[string]map[string]string, len(Locales))
	for _, loc := range Locales {
		raw, err := messagesFS.ReadFile("messages/" + loc + ".json")
		if err != nil {
			panic(fmt.Sprintf("i18n: read %s: %v", loc, err))
		}
		var m map[string]string
		if err := json.Unmarshal(raw, &m); err != nil {
			panic(fmt.Sprintf("i18n: parse %s: %v", loc, err))
		}
		out[loc] = m
	}
	return out
}

func lookup(cat map[string]string, key string) (string, error) {
	v, ok := cat[key]
	if !ok {
		return "", fmt.Errorf("i18n: missing message key %q", key)
	}
	return v, nil
}

// Message returns the message for key in locale's catalog, for text the server writes
// outside an email template (the default tiers' perks, for one). An unknown locale falls
// back to pt-PT, as in Render; a missing key is an error.
func Message(locale, key string) (string, error) {
	return lookup(catalog(locale), key)
}

// Render renders the named email template for a locale and returns the subject, from
// the catalog's "<name>.subject", and the bodies of RenderBody. An unknown locale falls
// back to pt-PT; an unknown template name or a missing message key is an error.
func Render(locale, name string, data any) (subject, text, html string, err error) {
	subject, err = lookup(catalog(locale), name+".subject")
	if err != nil {
		return "", "", "", err
	}
	text, html, err = RenderBody(locale, name, data)
	if err != nil {
		return "", "", "", err
	}
	return subject, text, html, nil
}

// RenderBody renders the named email template for a locale and returns the plain-text
// and HTML bodies, for an email whose subject does not come from the catalog. An unknown
// locale falls back to pt-PT; an unknown template name or a missing message key is an
// error.
func RenderBody(locale, name string, data any) (text, html string, err error) {
	cat := catalog(locale)

	// t looks up a message; tf also formats it with fmt.Sprintf arguments.
	t := func(key string) (string, error) { return lookup(cat, key) }
	tf := func(key string, args ...any) (string, error) {
		s, err := lookup(cat, key)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(s, args...), nil
	}
	// date formats a calendar date the long way for the locale.
	date := func(d time.Time) (string, error) { return formatDate(cat, d) }

	txtSrc, err := templatesFS.ReadFile("templates/" + name + ".txt.tmpl")
	if err != nil {
		return "", "", fmt.Errorf("i18n: unknown template %q", name)
	}
	htmlSrc, err := templatesFS.ReadFile("templates/" + name + ".html.tmpl")
	if err != nil {
		return "", "", fmt.Errorf("i18n: unknown template %q", name)
	}

	tt, err := texttemplate.New(name + ".txt").Funcs(texttemplate.FuncMap{"t": t, "tf": tf, "date": date}).Parse(string(txtSrc))
	if err != nil {
		return "", "", fmt.Errorf("i18n: parse %s text: %w", name, err)
	}
	var tb bytes.Buffer
	if err := tt.Execute(&tb, data); err != nil {
		return "", "", fmt.Errorf("i18n: render %s text: %w", name, err)
	}

	ht, err := htmltemplate.New(name + ".html").Funcs(htmltemplate.FuncMap{"t": t, "tf": tf, "date": date}).Parse(string(htmlSrc))
	if err != nil {
		return "", "", fmt.Errorf("i18n: parse %s html: %w", name, err)
	}
	var hb bytes.Buffer
	if err := ht.Execute(&hb, data); err != nil {
		return "", "", fmt.Errorf("i18n: render %s html: %w", name, err)
	}

	return strings.TrimSpace(tb.String()) + "\n", hb.String(), nil
}

// catalog is locale's catalog, or pt-PT's for an unknown locale.
func catalog(locale string) map[string]string {
	if cat, ok := catalogs[locale]; ok {
		return cat
	}
	return catalogs[Default]
}

// formatDate writes d's calendar date with the catalog's date.long layout and month
// names ("12 de outubro de 2026"). The clock and the zone of d are ignored.
func formatDate(cat map[string]string, d time.Time) (string, error) {
	layout, err := lookup(cat, "date.long")
	if err != nil {
		return "", err
	}
	month, err := lookup(cat, fmt.Sprintf("date.month.%d", int(d.Month())))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(layout, d.Day(), month, d.Year()), nil
}

// When writes a span of time for locale as the clocks of loc show it, and says whose they are:
// "terça, 30 de março, 10:00 às 12:00 (hora de Lisboa)". The end has a day of its own when it is
// another. A zone the catalogs do not name goes by its city.
func When(locale string, start, end time.Time, loc *time.Location) (string, error) {
	cat := catalog(locale)
	start, end = start.In(loc), end.In(loc)
	from, err := weekday(cat, start)
	if err != nil {
		return "", err
	}
	to, err := weekday(cat, end)
	if err != nil {
		return "", err
	}
	key := "date.when"
	if start.Format(time.DateOnly) != end.Format(time.DateOnly) {
		key = "date.when_days"
	}
	layout, err := lookup(cat, key)
	if err != nil {
		return "", err
	}
	zone, ok := cat["date.zone."+loc.String()]
	if !ok {
		if zone, err = lookup(cat, "date.zone"); err != nil {
			return "", err
		}
		name := loc.String()
		zone = fmt.Sprintf(zone, strings.ReplaceAll(name[strings.LastIndex(name, "/")+1:], "_", " "))
	}
	args := []any{from, start.Format("15:04"), end.Format("15:04"), zone}
	if key == "date.when_days" {
		args = []any{from, start.Format("15:04"), to, end.Format("15:04"), zone}
	}
	return fmt.Sprintf(layout, args...), nil
}

// weekday is the day of at with its name: "terça, 30 de março".
func weekday(cat map[string]string, at time.Time) (string, error) {
	layout, err := lookup(cat, "date.day")
	if err != nil {
		return "", err
	}
	day, err := lookup(cat, fmt.Sprintf("date.weekday.%d", int(at.Weekday())))
	if err != nil {
		return "", err
	}
	month, err := lookup(cat, fmt.Sprintf("date.month.%d", int(at.Month())))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(layout, day, at.Day(), month), nil
}

// Euros writes an amount in cents for locale, without cents when it has none: "20 €".
func Euros(locale string, cents int) (string, error) {
	cat := catalog(locale)
	layout, err := lookup(cat, "money.eur")
	if err != nil {
		return "", err
	}
	amount := strconv.Itoa(cents / 100)
	if cents%100 != 0 {
		decimal, err := lookup(cat, "number.decimal")
		if err != nil {
			return "", err
		}
		amount += fmt.Sprintf("%s%02d", decimal, cents%100)
	}
	return fmt.Sprintf(layout, amount), nil
}
