package contact

import "testing"

func TestWhatsAppLink(t *testing.T) {
	got := WhatsAppLink("+447700900111", "Olá Ana & co")
	if want := "https://wa.me/447700900111?text=Ol%C3%A1%20Ana%20%26%20co"; got != want {
		t.Fatalf("WhatsAppLink = %q, want %q", got, want)
	}
	// A plus in the text is not a space.
	if got := WhatsAppLink("+351912345678", "1+1"); got != "https://wa.me/351912345678?text=1%2B1" {
		t.Fatalf("WhatsAppLink plus = %q", got)
	}
}
