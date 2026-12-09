package i18n

import (
	"strings"
	"testing"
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

func TestMissingMessageKeyIsAnError(t *testing.T) {
	cat := map[string]string{}
	if _, err := lookup(cat, "login_link.body"); err == nil {
		t.Fatal("expected error for missing key")
	}
}
