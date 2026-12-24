package contact

import "regexp"

// Country is a country whose own numbers are taken without its code. The zero Country is
// none: NormalizePhone then asks for the code, as the function of that name does.
type Country struct {
	prefix   string         // "+351"
	national *regexp.Regexp // a number of the country, without its code or separators
}

// The numbers taken without a code. One of another shape is refused rather than guessed,
// because a wrong guess is a client the studio cannot reach: a Spanish mobile typed in Lisbon
// starts with 6, which no Portuguese number does. A Spanish landline can start with 9, as a
// Portuguese mobile does, so in Spain only mobiles are taken.
var (
	portugal = Country{prefix: "+351", national: regexp.MustCompile(`^[29][0-9]{8}$`)}
	spain    = Country{prefix: "+34", national: regexp.MustCompile(`^[67][0-9]{8}$`)}
)

// countries are the countries of the studios, by their time zone: a studio keeps no address,
// and its zone already says where it is.
var countries = map[string]Country{
	"Europe/Lisbon":    portugal,
	"Atlantic/Madeira": portugal,
	"Atlantic/Azores":  portugal,
	"Europe/Madrid":    spain,
	"Atlantic/Canary":  spain,
	"Africa/Ceuta":     spain,
}

// CountryIn returns the country of an IANA time zone, the zero Country for one not known.
func CountryIn(timeZone string) Country { return countries[timeZone] }

// Prefix is the country's code with its "+", "" for the zero Country.
func (c Country) Prefix() string { return c.prefix }

// National is the pattern of a number without the code or separators, "" for the zero
// Country. It means the same in JavaScript.
func (c Country) National() string {
	if c.national == nil {
		return ""
	}
	return c.national.String()
}

// NormalizePhone is the function NormalizePhone, which also takes a number of c without its
// code: "912 345 678" is +351912345678 in Portugal.
func (c Country) NormalizePhone(s string) (phone string, ok bool) {
	if c.national != nil {
		if bare := bareNumber(s); c.national.MatchString(bare) {
			return c.prefix + bare, true
		}
	}
	return NormalizePhone(s)
}
