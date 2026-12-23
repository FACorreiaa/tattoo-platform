package intake_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/intake"
	"tt-platform-api/internal/platform/jobs/jobstest"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/token"
)

type sessionBody struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// startSession asks for a session of the studio slug from the address remote, or from
// httptest's when remote is empty.
func (s site) startSession(t *testing.T, slug, remote string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		"/public/studios/"+slug+"/intake/sessions", nil)
	if remote != "" {
		r.RemoteAddr = remote
	}
	rec := httptest.NewRecorder()
	s.server.ServeHTTP(rec, r)
	return rec
}

// session starts a session of alpha and returns its token.
func (s site) session(t *testing.T) string {
	t.Helper()
	rec := s.startSession(t, "alpha", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("start session: %d %s", rec.Code, rec.Body)
	}
	var b sessionBody
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil || b.Token == "" {
		t.Fatalf("start session: %s (%v)", rec.Body, err)
	}
	return b.Token
}

// stored is the row of raw in studio alpha, expired or not.
func (s site) stored(t *testing.T, raw string) (sqlc.IntakeSession, bool) {
	t.Helper()
	ctx := context.Background()
	var row sqlc.IntakeSession
	err := s.sys.WithTenant(ctx, rls.System(s.a.ID), func(q *sqlc.Queries) error {
		var err error
		row, err = q.GetIntakeSessionByHash(ctx, sqlc.GetIntakeSessionByHashParams{TokenHash: token.Hash(raw)})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return row, true
}

func TestStartSession(t *testing.T) {
	s := newSite(t)
	rec := s.startSession(t, "alpha", "")
	var b sessionBody
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &b) != nil {
		t.Fatalf("got %d %s; want 201", rec.Code, rec.Body)
	}
	if !token.WellFormed(b.Token) {
		t.Fatalf("token %q is not a token.New token", b.Token)
	}
	if ttl := time.Until(b.ExpiresAt); ttl < 7*24*time.Hour-time.Minute || ttl > 7*24*time.Hour+time.Minute {
		t.Fatalf("expires in %v, want 7 days", ttl)
	}
	row, ok := s.stored(t, b.Token)
	if !ok || !bytes.Equal(row.TokenHash, token.Hash(b.Token)) || row.ReferenceUploads != 0 || row.CroquiUploads != 0 {
		t.Fatalf("stored %+v (%v), want the token's hash and no uploads", row, ok)
	}
	wantError(t, s.startSession(t, "nobody", ""), http.StatusNotFound, "studio_not_found")
}

func TestStartSessionRateLimited(t *testing.T) {
	s := newSite(t)
	for i := range 10 {
		if rec := s.startSession(t, "alpha", "198.51.100.7:1000"); rec.Code != http.StatusCreated {
			t.Fatalf("session %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	wantError(t, s.startSession(t, "alpha", "198.51.100.7:2000"), http.StatusTooManyRequests, "too_many_sessions")
	// The allowance is the address's, not the studio's.
	wantError(t, s.startSession(t, "bravo", "198.51.100.7:2000"), http.StatusTooManyRequests, "too_many_sessions")
	if rec := s.startSession(t, "alpha", "198.51.100.8:1000"); rec.Code != http.StatusCreated {
		t.Fatalf("another address: %d %s", rec.Code, rec.Body)
	}
	s.offset.Store(int64(61 * time.Minute))
	if rec := s.startSession(t, "alpha", "198.51.100.7:1000"); rec.Code != http.StatusCreated {
		t.Fatalf("an hour later: %d %s", rec.Code, rec.Body)
	}
}

func TestStartSessionUnknownAddressShared(t *testing.T) {
	s := newSite(t)
	ctx := context.Background()
	for i := range 10 {
		if _, _, err := s.svc.StartSession(ctx, s.a.ID, ""); err != nil {
			t.Fatalf("session %d: %v", i+1, err)
		}
	}
	if _, _, err := s.svc.StartSession(ctx, s.b.ID, ""); !errors.Is(err, intake.ErrTooManySessions) {
		t.Fatalf("the eleventh from unknown addresses: %v, want ErrTooManySessions", err)
	}
}

func TestSweepSessions(t *testing.T) {
	s := newSite(t)
	ctx := context.Background()
	old := s.session(t)
	s.offset.Store(int64(8 * 24 * time.Hour))
	live := s.session(t)
	if err := jobstest.Runner(t, s.d.Runtime).GlobalJobs(ctx, func(_ *sqlc.Queries, enq rls.Enqueuer) error {
		return enq.Enqueue(ctx, intake.SweepAllTenantsArgs{}, nil)
	}); err != nil {
		t.Fatal(err)
	}
	if n := jobstest.WorkAvailable(t, s.d.Runtime, s.workers); n != 3 {
		t.Fatalf("worked %d jobs, want 3: the fan-out and one sweep per studio", n)
	}
	if _, ok := s.stored(t, old); ok {
		t.Fatal("the expired session is still there")
	}
	if _, ok := s.stored(t, live); !ok {
		t.Fatal("the live session was deleted")
	}
}

func TestPeriodicJobs(t *testing.T) {
	if n := len(intake.PeriodicJobs()); n != 1 {
		t.Fatalf("%d periodic jobs, want the session sweep", n)
	}
}
