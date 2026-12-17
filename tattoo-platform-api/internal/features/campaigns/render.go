package campaigns

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"tt-platform-api/internal/platform/i18n"
)

// The placeholders a template may use, exactly these eight.
const (
	phName     = "name"
	phTier     = "tier"
	phDiscount = "discount"
	phStudio   = "studio"
	phGuest    = "guest"
	phDates    = "dates"
	phLink     = "link"
	phPage     = "page"
)

// token is a placeholder: a word between single braces. In "{{name}}" the inner
// "{name}" is the token and the outer braces stay literal; "{ name }" and "{9}" are text.
var token = regexp.MustCompile(`\{(\p{L}[\p{L}\p{N}_]*)\}`)

// ErrUnknownPlaceholder is a {word} that is not one of the eight placeholders. Name is the
// word, for developers; the API puts it in the message, never in the code.
type ErrUnknownPlaceholder struct {
	Name string
}

func (e ErrUnknownPlaceholder) Error() string {
	return fmt.Sprintf("campaigns: unknown placeholder {%s}", e.Name)
}

var (
	// ErrTierPlaceholderNeedsTiers means {tier} or {discount} in a campaign whose audience
	// includes untiered clients, who have neither.
	ErrTierPlaceholderNeedsTiers = errors.New("campaigns: {tier} and {discount} need an audience of tiers only")
	// ErrDiscountPlaceholderNeedsDiscount means {discount} in a campaign whose audience has
	// a tier that gives 0%, whose clients would read "0% off".
	ErrDiscountPlaceholderNeedsDiscount = errors.New("campaigns: {discount} needs every tier of the audience to give a discount")
	// ErrGuestPlaceholderNeedsSpot means {guest} or {dates} outside a guest_spot campaign.
	ErrGuestPlaceholderNeedsSpot = errors.New("campaigns: {guest} and {dates} need a guest_spot campaign")
	// ErrLinkNeeded means a new_post campaign, or {link} anywhere, without a link.
	ErrLinkNeeded = errors.New("campaigns: a link is needed")
	// ErrSpotNotAnnounceable means a guest_spot campaign whose spot is missing, not of this
	// studio, not confirmed or not announced.
	ErrSpotNotAnnounceable = errors.New("campaigns: the guest spot is not confirmed and announced")
)

// Vars are the values of the placeholders for one client. Discount is a percentage.
type Vars struct {
	Name     string
	Tier     string
	Discount int
	Studio   string
	Guest    string
	Dates    string
	Link     string
	// Page is the client's personal link. Sending leaves it as the literal "{page}": the
	// message is stored with the placeholder, and the email job or openCampaignMessage
	// replaces it with a link minted for that one send, so no token is ever stored.
	Page string
}

// Render replaces every placeholder in tpl with its value, in one pass: a value is never
// read for placeholders again. Any other {word} is ErrUnknownPlaceholder. {page} is the one
// exception: it is not rendered here but afterwards (renderPage), and only for the message's
// own client, once a personal link has been minted for that send.
func Render(tpl string, v Vars) (string, error) {
	var unknown error
	out := token.ReplaceAllStringFunc(tpl, func(m string) string {
		name := m[1 : len(m)-1]
		switch name {
		case phName:
			return v.Name
		case phTier:
			return v.Tier
		case phDiscount:
			return strconv.Itoa(v.Discount) + "%"
		case phStudio:
			return v.Studio
		case phGuest:
			return v.Guest
		case phDates:
			return v.Dates
		case phLink:
			return v.Link
		case phPage:
			return v.Page
		}
		if unknown == nil {
			unknown = ErrUnknownPlaceholder{Name: name}
		}
		return m
	})
	if unknown != nil {
		return "", unknown
	}
	return out, nil
}

// Validate checks a campaign's subject and body against its kind, audience, link and
// spot: an unknown placeholder, then ErrTierPlaceholderNeedsTiers,
// ErrDiscountPlaceholderNeedsDiscount, ErrGuestPlaceholderNeedsSpot, ErrLinkNeeded and
// ErrSpotNotAnnounceable, in that order. c.Spot must be the spot c.GuestSpotID names, and
// c.zeroDiscount must say whether a tier of the audience gives 0%, as prepare loads them.
func Validate(c Campaign) error {
	used := map[string]bool{}
	for _, s := range []string{c.Subject, c.Body} {
		for _, m := range token.FindAllStringSubmatch(s, -1) {
			switch name := m[1]; name {
			case phName, phTier, phDiscount, phStudio, phGuest, phDates, phLink, phPage:
				used[name] = true
			default:
				return ErrUnknownPlaceholder{Name: name}
			}
		}
	}
	if (used[phTier] || used[phDiscount]) && c.Audience.IncludeUntiered {
		return ErrTierPlaceholderNeedsTiers
	}
	if used[phDiscount] && c.zeroDiscount {
		return ErrDiscountPlaceholderNeedsDiscount
	}
	if (used[phGuest] || used[phDates]) && c.Kind != KindGuestSpot {
		return ErrGuestPlaceholderNeedsSpot
	}
	if c.LinkURL == "" && (c.Kind == KindNewPost || used[phLink]) {
		return ErrLinkNeeded
	}
	if c.Kind == KindGuestSpot && (c.Spot == nil || c.Spot.Status != spotConfirmed || !c.Spot.Announce) {
		return ErrSpotNotAnnounceable
	}
	return nil
}

// formatDates writes a guest spot's days with the locale's short month names: "12–20
// jan." within a month, "28 jan.–3 fev." across months, the year on both ends across
// years ("28 dez. 2026–3 jan. 2027"), and "12 jan." for one day. The dates are calendar
// dates: only their year, month and day are read.
func formatDates(locale string, start, end time.Time) (string, error) {
	sm, err := i18n.Message(locale, fmt.Sprintf("date.month_short.%d", int(start.Month())))
	if err != nil {
		return "", err
	}
	em, err := i18n.Message(locale, fmt.Sprintf("date.month_short.%d", int(end.Month())))
	if err != nil {
		return "", err
	}
	switch {
	case start.Year() != end.Year():
		return fmt.Sprintf("%d %s %d–%d %s %d", start.Day(), sm, start.Year(), end.Day(), em, end.Year()), nil
	case start.Month() != end.Month():
		return fmt.Sprintf("%d %s–%d %s", start.Day(), sm, end.Day(), em), nil
	case start.Day() != end.Day():
		return fmt.Sprintf("%d–%d %s", start.Day(), end.Day(), em), nil
	default:
		return fmt.Sprintf("%d %s", start.Day(), em), nil
	}
}

// pageKeep is the value of {page} when a campaign is sent: the placeholder itself.
const pageKeep = "{" + phPage + "}"

// usesPage reports whether any of the texts has a {page} placeholder.
func usesPage(texts ...string) bool {
	for _, s := range texts {
		for _, m := range token.FindAllStringSubmatch(s, -1) {
			if m[1] == phPage {
				return true
			}
		}
	}
	return false
}

// renderPage replaces every {page} placeholder in text, and nothing else, with link.
func renderPage(text, link string) string {
	return token.ReplaceAllStringFunc(text, func(m string) string {
		if m[1:len(m)-1] == phPage {
			return link
		}
		return m
	})
}

// whatsAppLink is the wa.me link that opens a chat with phone (E.164) with text typed in.
// Spaces are %20, not +, which WhatsApp would show.
func whatsAppLink(phone, text string) string {
	return "https://wa.me/" + strings.TrimPrefix(phone, "+") + "?text=" + strings.ReplaceAll(url.QueryEscape(text), "+", "%20")
}

// defaultTemplate is the starting text of a kind and channel in locale, from the Go
// catalogs. WhatsApp has no subject.
func defaultTemplate(locale string, kind Kind, channel Channel) (Template, error) {
	prefix := "campaign." + string(kind) + "." + string(channel) + "."
	body, err := i18n.Message(locale, prefix+"body")
	if err != nil {
		return Template{}, err
	}
	t := Template{Body: body}
	if channel == ChannelEmail {
		if t.Subject, err = i18n.Message(locale, prefix+"subject"); err != nil {
			return Template{}, err
		}
	}
	return t, nil
}
