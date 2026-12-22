package contact

import (
	"net/url"
	"strings"
)

// WhatsAppLink is the wa.me link that opens a chat with phone (E.164) with text typed in.
// Spaces are %20, not +, which WhatsApp would show.
func WhatsAppLink(phone, text string) string {
	return "https://wa.me/" + strings.TrimPrefix(phone, "+") + "?text=" + strings.ReplaceAll(url.QueryEscape(text), "+", "%20")
}
