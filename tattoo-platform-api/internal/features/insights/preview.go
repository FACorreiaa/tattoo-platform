package insights

import "strings"

// previewAgents are lower-case substrings of the User-Agent of messengers that unfurl a
// link and of crawlers and mail scanners that fetch it: none of them is the client. The
// last four are generic on purpose; a real browser says none of them. Cost if wrong: a
// browser whose UA says "bot" or "preview" is not counted as an open.
var previewAgents = []string{
	"whatsapp", "facebookexternalhit", "facebot", "telegrambot", "slackbot", "twitterbot",
	"discordbot", "linkedinbot", "skypeuripreview", "applebot", "googlebot", "bingbot",
	"preview", "bot", "crawler", "spider",
}

// previewAgent reports whether the User-Agent is a known link-preview or scanner agent,
// matched case-insensitively.
func previewAgent(ua string) bool {
	ua = strings.ToLower(ua)
	for _, p := range previewAgents {
		if strings.Contains(ua, p) {
			return true
		}
	}
	return false
}
