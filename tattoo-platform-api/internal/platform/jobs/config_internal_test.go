package jobs

import (
	"testing"
	"time"
)

// The server's client must not run River's reindexer: app_runtime does not own
// river_job's indexes, so every REINDEX would fail. A nil list means River's defaults;
// only a non-nil empty one turns it off.
func TestClientConfigTurnsOffTheReindexer(t *testing.T) {
	c := clientConfig(nil, nil)
	if c.ReindexerIndexNames == nil || len(c.ReindexerIndexNames) != 0 {
		t.Fatalf("ReindexerIndexNames = %#v, want a non-nil empty list", c.ReindexerIndexNames)
	}
	if c.DiscardedJobRetentionPeriod != 24*time.Hour {
		t.Fatalf("DiscardedJobRetentionPeriod = %v, want 24h", c.DiscardedJobRetentionPeriod)
	}
}

// Campaign mail is worked one at a time; sign-in links keep more than one worker of
// their own, so they are never paced behind a campaign.
func TestMailQueuePacing(t *testing.T) {
	q := Queues()
	if n := q[QueueEmail].MaxWorkers; n != 1 {
		t.Errorf("%s works %d at a time, want 1", QueueEmail, n)
	}
	if n := q[QueueAuthEmail].MaxWorkers; n < 2 {
		t.Errorf("%s works %d at a time, want at least 2", QueueAuthEmail, n)
	}
}

// Image variants are made one at a time, so two large decodes never share the pod's memory.
func TestMediaQueueOneAtATime(t *testing.T) {
	if n := Queues()[QueueMedia].MaxWorkers; n != 1 {
		t.Errorf("%s works %d at a time, want 1", QueueMedia, n)
	}
}

// Integration jobs run one at a time, so two jobs never refresh one token at once.
func TestIntegrationsQueueOneAtATime(t *testing.T) {
	if n := Queues()[QueueIntegrations].MaxWorkers; n != 1 {
		t.Errorf("%s works %d at a time, want 1", QueueIntegrations, n)
	}
}
