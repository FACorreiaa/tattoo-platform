// Package ratelimit is a fixed-window counter per key, in memory, standard library only.
// It is for the one API pod: a second pod would count on its own. The whole map is swept
// when the window rolls, so it never holds more than one window's keys.
package ratelimit

import (
	"sync"
	"time"
)

// Limiter allows at most limit calls per key in each window.
type Limiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	now    func() time.Time
	start  time.Time
	counts map[string]int
}

// New returns a Limiter that allows limit calls per key every window, by the clock now.
func New(limit int, window time.Duration, now func() time.Time) *Limiter {
	return &Limiter{limit: limit, window: window, now: now, start: now(), counts: map[string]int{}}
}

// Allow counts a call for key and says whether it is within the limit. A refused call
// still counts, so a caller that keeps going stays refused until the window rolls.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.roll()
	l.counts[key]++
	return l.counts[key] <= l.limit
}

// Take is Allow for a limit on what calls achieve and not on the calls: a call that
// achieved nothing gives its place back, once, and calls at the same time cannot pass the
// limit together. A refused Take holds no place. A place of an earlier window is not given
// back: the new one never counted it.
func (l *Limiter) Take(key string) (giveBack func(), ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.roll()
	if l.counts[key] >= l.limit {
		return func() {}, false
	}
	l.counts[key]++
	window := l.start
	return sync.OnceFunc(func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.start.Equal(window) {
			l.counts[key]--
		}
	}), true
}

// roll starts a new window once the current one is over. The caller holds mu.
func (l *Limiter) roll() {
	if t := l.now(); t.Sub(l.start) >= l.window {
		l.start = t
		clear(l.counts)
	}
}

// Size is the number of keys counted in the current window.
func (l *Limiter) Size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.counts)
}
