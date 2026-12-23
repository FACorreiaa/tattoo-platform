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

func TestTake(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	l := ratelimit.New(2, time.Hour, func() time.Time { return now })
	take := func(key string) func() {
		t.Helper()
		giveBack, ok := l.Take(key)
		if !ok {
			t.Fatalf("%s: refused within the limit", key)
		}
		return giveBack
	}
	refused := func(when string) {
		t.Helper()
		if _, ok := l.Take("a"); ok {
			t.Fatalf("%s: a third was allowed", when)
		}
	}
	take("a")
	giveBack := take("a")
	// A refused Take holds nothing, so what is given back is free at once.
	refused("full")
	refused("still full")
	giveBack()
	take("a")
	refused("after the one given back")
	// Once: a second call gives nothing.
	giveBack()
	refused("given back twice")
	take("b")
}

// What is given back after the window rolled was never in the new one's count.
func TestTakeAcrossWindows(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	l := ratelimit.New(1, time.Hour, func() time.Time { return now })
	giveBack, _ := l.Take("a")
	now = now.Add(time.Hour)
	if _, ok := l.Take("a"); !ok {
		t.Fatal("refused in a new window")
	}
	giveBack()
	if _, ok := l.Take("a"); ok {
		t.Error("an old window's place made room in the new one")
	}
}
