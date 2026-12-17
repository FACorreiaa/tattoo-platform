package insights

import "testing"

func TestPreviewAgent(t *testing.T) {
	for _, tc := range []struct {
		ua   string
		want bool
	}{
		{"", false},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1", false},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36", false},
		{"WhatsApp/2.24.20.85 A", true},
		{"whatsapp/2.2", true},
		{"facebookexternalhit/1.1 (+http://www.facebook.com/externalhit_uatext.php)", true},
		{"Facebot", true},
		{"TelegramBot (like TwitterBot)", true},
		{"Slackbot-LinkExpanding 1.0 (+https://api.slack.com/robots)", true},
		{"Twitterbot/1.0", true},
		{"Mozilla/5.0 (compatible; Discordbot/2.0; +https://discordapp.com)", true},
		{"LinkedInBot/1.0 (compatible; Mozilla/5.0)", true},
		{"SkypeUriPreview Preview/0.5", true},
		{"Mozilla/5.0 (Macintosh) Applebot/0.1", true},
		{"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", true},
		{"Mozilla/5.0 (compatible; bingbot/2.0)", true},
		{"MailScanner Link Preview", true},
		{"SomeCrawler/1.0", true},
		{"my-Spider", true},
		{"curl/8.4 bot", true},
	} {
		if got := previewAgent(tc.ua); got != tc.want {
			t.Errorf("previewAgent(%q) = %v, want %v", tc.ua, got, tc.want)
		}
	}
}
