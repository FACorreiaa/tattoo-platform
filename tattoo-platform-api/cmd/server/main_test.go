package main

import (
	"testing"
	"time"

	"tt-platform-api/internal/config"
)

func TestCampaignEmailsArePacedOutsideDev(t *testing.T) {
	cfg := config.Config{PublicBaseURL: "https://x.test", CampaignEmailInterval: time.Second}
	if got := campaignConfig(cfg, false); got.EmailInterval != time.Second || got.PublicBaseURL != "https://x.test" {
		t.Errorf("with a real mailer: %+v, want the configured interval", got)
	}
	if got := campaignConfig(cfg, true); got.EmailInterval != 0 {
		t.Errorf("with the dev outbox: interval %s, want none", got.EmailInterval)
	}
}
