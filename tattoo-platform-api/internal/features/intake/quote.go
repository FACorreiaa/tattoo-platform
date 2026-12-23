package intake

import (
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/platform/contact"
	"tt-platform-api/internal/platform/i18n"
)

// quoteInput is what the first answer to a lead is written from. Name, Phone and Handle
// are the lead's or else its client's, "" when neither has one.
type quoteInput struct {
	Name, Phone, Handle string
	Zone                string
	Width, Height       pgtype.Numeric
	Croqui              bool // the studio can see the visitor's drawing
}

// quote writes the first answer to a lead in the studio's locale, with the link that sends
// it: WhatsApp with the text typed in when there is a phone, else the Instagram profile,
// where the studio pastes the text.
func quote(locale string, in quoteInput) (api.IntakeQuote, error) {
	key := "intake_quote"
	if in.Croqui {
		key += ".croqui"
	}
	first := contact.FirstName(in.Name)
	if first == "" {
		if in.Croqui {
			key += "_no_name"
		} else {
			key += ".no_name"
		}
	}
	text, err := i18n.Message(locale, key)
	if err != nil {
		return api.IntakeQuote{}, err
	}
	zone, err := i18n.Message(locale, "zone_for."+in.Zone)
	if err != nil {
		return api.IntakeQuote{}, err
	}
	size, err := sizeText(locale, in.Width, in.Height)
	if err != nil {
		return api.IntakeQuote{}, err
	}
	out := api.IntakeQuote{Text: strings.NewReplacer("{first}", first, "{zone}", zone, "{size}", "~"+size).Replace(text)}
	switch {
	case in.Phone != "":
		link := contact.WhatsAppLink(in.Phone, out.Text)
		out.WhatsappUrl = &link
	case in.Handle != "":
		link := "https://instagram.com/" + in.Handle
		out.InstagramUrl = &link
	}
	return out, nil
}
