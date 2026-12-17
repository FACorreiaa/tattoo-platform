package ratelimit_test

import (
	"testing"
	"time"

	"tt-platform-api/internal/platform/ratelimit"
)

func TestLimiterWindow(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	l := ratelimit.New(2, time.Minute, func() time.Time { return now })
	for i := 0; i < 2; i++ {
		if !l.Allow("a") {
			t.Fatalf("call %d of the limit was refused", i+1)
		}
	}
	if l.Allow("a") {
		t.Error("the call over the limit was allowed")
	}
	if !l.Allow("b") {
		t.Error("another key shares a's count")
	}
	now = now.Add(59 * time.Second)
	if l.Allow("a") {
		t.Error("allowed before the window rolled")
	}
	now = now.Add(time.Second)
	if !l.Allow("a") {
		t.Error("refused after the window rolled")
	}
	if l.Size() != 1 {
		t.Errorf("tracked keys after the roll = %d, want 1 (b was swept)", l.Size())
	}
}
