package i18n

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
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

// Render renders the named email template for a locale and returns the subject,
// plain-text body and HTML body. An unknown locale falls back to pt-PT; an
// unknown template name or a missing message key is an error.
func Render(locale, name string, data any) (subject, text, html string, err error) {
	cat, ok := catalogs[locale]
	if !ok {
		cat = catalogs[Default]
	}

	subject, err = lookup(cat, name+".subject")
	if err != nil {
		return "", "", "", err
	}

	// t looks up a message; tf also formats it with fmt.Sprintf arguments.
	t := func(key string) (string, error) { return lookup(cat, key) }
	tf := func(key string, args ...any) (string, error) {
		s, err := lookup(cat, key)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(s, args...), nil
	}

	txtSrc, err := templatesFS.ReadFile("templates/" + name + ".txt.tmpl")
	if err != nil {
		return "", "", "", fmt.Errorf("i18n: unknown template %q", name)
	}
	htmlSrc, err := templatesFS.ReadFile("templates/" + name + ".html.tmpl")
	if err != nil {
		return "", "", "", fmt.Errorf("i18n: unknown template %q", name)
	}

	tt, err := texttemplate.New(name + ".txt").Funcs(texttemplate.FuncMap{"t": t, "tf": tf}).Parse(string(txtSrc))
	if err != nil {
		return "", "", "", fmt.Errorf("i18n: parse %s text: %w", name, err)
	}
	var tb bytes.Buffer
	if err := tt.Execute(&tb, data); err != nil {
		return "", "", "", fmt.Errorf("i18n: render %s text: %w", name, err)
	}

	ht, err := htmltemplate.New(name + ".html").Funcs(htmltemplate.FuncMap{"t": t, "tf": tf}).Parse(string(htmlSrc))
	if err != nil {
		return "", "", "", fmt.Errorf("i18n: parse %s html: %w", name, err)
	}
	var hb bytes.Buffer
	if err := ht.Execute(&hb, data); err != nil {
		return "", "", "", fmt.Errorf("i18n: render %s html: %w", name, err)
	}

	return subject, strings.TrimSpace(tb.String()) + "\n", hb.String(), nil
}
