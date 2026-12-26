package social_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/features/social"
	"tt-platform-api/internal/platform/token"
	"tt-platform-api/internal/platform/vendorapi"
)

func TestConnect(t *testing.T) {
	s := newSite(t)
	if got := s.status(t, s.owner); got.Status != "none" || got.Username != nil {
		t.Fatalf("before: %+v", got)
	}
	query := s.start(t, s.owner)
	if got := s.status(t, s.owner); got.Status != "none" {
		t.Fatalf("a connection that was only started is %q, want none", got.Status)
	}
	if got := s.back(t, s.owner.session, query); got != "connected" {
		t.Fatalf("outcome = %q", got)
	}
	// It is the studio's: its other owner sees it, and the other studio does not.
	if got := s.status(t, s.second); got.Status != "active" || got.Username == nil || *got.Username != "tp.demo.estudio" {
		t.Errorf("after: %+v", got)
	}
	s.switchTo(t, &s.owner, s.b)
	if got := s.status(t, s.owner); got.Status != "none" {
		t.Errorf("beta's status = %q, want none", got.Status)
	}
	c := s.row(t, s.a.ID)
	for _, secret := range []string{"fake-access-", query.Get("state")} {
		if bytes.Contains(c.TokenSealed, []byte(secret)) || s.count(t, `SELECT count(*) FROM social_connections c WHERE strpos(c::text, $1) > 0`, secret) != 0 {
			t.Error("the row holds a secret's text")
		}
	}
}

func TestStateSingleUse(t *testing.T) {
	s := newSite(t)
	query := s.start(t, s.owner)
	if c := s.row(t, s.a.ID); !bytes.Equal(c.StateHash, token.Hash(query.Get("state"))) {
		t.Fatal("the row must hold the hash of the state")
	}
	outcomes := make([]string, 8)
	var wg sync.WaitGroup
	for i := range outcomes {
		wg.Go(func() { outcomes[i] = s.back(t, s.owner.session, query) })
	}
	wg.Wait()
	slices.Sort(outcomes)
	if outcomes[0] != "connected" || outcomes[1] != "failed" || outcomes[7] != "failed" || s.fake.Calls() != 1 {
		t.Fatalf("outcomes = %q after %d calls, want one connected by one", outcomes, s.fake.Calls())
	}
	first, second := s.start(t, s.owner), s.start(t, s.owner)
	if got := s.back(t, s.owner.session, first); got != "failed" {
		t.Errorf("the state of an earlier tab: %q, want failed", got)
	}
	if got := s.back(t, s.owner.session, second); got != "connected" {
		t.Errorf("the state of the last tab: %q, want connected", got)
	}
}

// A state works for who started, where they started, for ten minutes. Otherwise somebody could
// have an owner connect an account that is not the studio's.
func TestStateIsTheirs(t *testing.T) {
	s := newSite(t)
	query := s.start(t, s.owner)
	for name, session := range map[string]string{"another owner": s.second.session, "an artist": s.artist.session, "nobody": ""} {
		if got := s.back(t, session, query); got != "failed" {
			t.Errorf("%s: %q, want failed", name, got)
		}
	}
	s.switchTo(t, &s.owner, s.b)
	if got := s.back(t, s.owner.session, query); got != "failed" {
		t.Errorf("in another studio: %q, want failed", got)
	}
	s.switchTo(t, &s.owner, s.a)
	s.later(10 * time.Minute)
	if got := s.back(t, s.owner.session, query); got != "failed" {
		t.Errorf("after ten minutes: %q, want failed", got)
	}
	if n := s.fake.Calls(); n != 0 {
		t.Errorf("%d calls to the platform, want none", n)
	}
	query = s.start(t, s.owner)
	s.later(10*time.Minute - time.Second)
	if got := s.back(t, s.owner.session, query); got != "connected" {
		t.Errorf("a second before: %q, want connected", got)
	}
}

// Starting again and giving up, in any way, leaves a working connection as it was.
func TestAbandonedReconnectKeepsConnection(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.owner)
	before := s.row(t, s.a.ID)
	same := func(name string) {
		t.Helper()
		if after := s.row(t, s.a.ID); after.Status != "active" || !bytes.Equal(after.TokenSealed, before.TokenSealed) {
			t.Fatalf("%s: the connection changed", name)
		}
	}
	query := s.start(t, s.owner)
	same("started")
	if got := s.back(t, s.owner.session, url.Values{"error": {"access_denied"}, "error_reason": {"user_denied"}, "state": query["state"]}); got != "denied" {
		t.Fatalf("outcome = %q, want denied", got)
	}
	same("denied")
	for _, failure := range []error{vendorapi.ErrReconnect, &vendorapi.RetryAfterError{After: time.Minute}, &vendorapi.PermanentError{Code: "oauth_refused"}} {
		query = s.start(t, s.owner)
		s.fake.FailNext(failure)
		if got := s.back(t, s.owner.session, query); got != "failed" {
			t.Fatalf("Exchange answering %v ended as %q, want failed", failure, got)
		}
		same(failure.Error())
	}
	s.fake.UntickPublish(true)
	if got := s.back(t, s.owner.session, s.start(t, s.owner)); got != "permission" {
		t.Fatalf("without the permission to publish: %q, want permission", got)
	}
	same("no permission")
}

func TestOwnerOnly(t *testing.T) {
	s := newSite(t)
	post, _ := s.post(t, portrait)
	for method, paths := range map[string][]string{
		http.MethodGet: {"/studio/instagram", path(post)}, http.MethodPost: {"/studio/instagram/connect", path(post)}, http.MethodDelete: {"/studio/instagram"},
	} {
		for _, p := range paths {
			var body any
			if method == http.MethodPost {
				body = map[string]string{"caption": ""}
			}
			wantError(t, s.call(t, s.artist, method, p, body), http.StatusForbidden, "owner_only")
		}
	}
	if s.row(t, s.a.ID) != nil || s.fake.Calls() != 0 {
		t.Error("an artist got somewhere")
	}
}

func TestOff(t *testing.T) {
	s := newSite(t)
	post, _ := s.post(t, portrait)
	s.connect(t, s.owner)
	cfg := s.config()
	cfg.FakeAll = false
	noKey := s.config()
	noKey.Box = nil
	for name, c := range map[string]social.Config{"not configured": cfg, "no key": noKey} {
		svc := s.use(c)
		if got := s.status(t, s.owner); got.Status != "off" || got.Username != nil {
			t.Errorf("%s: %+v, want off", name, got)
		}
		wantError(t, s.call(t, s.owner, http.MethodPost, "/studio/instagram/connect", nil), http.StatusConflict, "instagram_off")
		wantError(t, s.send(t, post, ""), http.StatusConflict, "instagram_off")
		if n := len(svc.PeriodicJobs()); (n == 0) != (c.Box == nil) {
			t.Errorf("%s: %d periodic jobs", name, n)
		}
	}
	cfg.FakeSlugs = []string{"alpha"}
	s.use(cfg)
	if got := s.status(t, s.owner); got.Status != "active" {
		t.Errorf("a studio that has the fake: %+v", got)
	}
	s.disconnect(t)
}

// The row stays when it is disconnected, so a sign-in that ends after that must not bring the
// connection back.
func TestDisconnectDuringCallback(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.owner)
	query := s.start(t, s.owner)
	s.fake.during("exchange", func() { s.disconnect(t) })
	if got := s.back(t, s.owner.session, query); got != "failed" {
		t.Errorf("outcome = %q, want failed", got)
	}
	if c := s.row(t, s.a.ID); c.Status != "disconnected" || c.TokenSealed != nil {
		t.Errorf("status %q, with a token: %t", c.Status, c.TokenSealed != nil)
	}
	if got := s.status(t, s.owner); got.Status != "none" {
		t.Errorf("status = %+v, want none", got)
	}
	query = s.start(t, s.owner)
	s.disconnect(t)
	if got := s.back(t, s.owner.session, query); got != "failed" {
		t.Errorf("a state from before disconnecting: %q, want failed", got)
	}
	s.connect(t, s.owner)
	if got := s.status(t, s.owner); got.Status != "active" {
		t.Errorf("connected again: %+v", got)
	}
}

func (s *site) refresh(t *testing.T) {
	t.Helper()
	s.queue(t, social.RefreshArgs{TenantID: s.a.ID})
	s.works(t, 1)
}

func TestRefreshAtSevenDays(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.owner)
	before := s.row(t, s.a.ID)
	s.later(7*24*time.Hour - time.Second)
	s.refresh(t)
	if s.fake.Calls() != 1 {
		t.Fatalf("%d calls, want the Exchange alone", s.fake.Calls())
	}
	s.later(time.Second)
	s.queue(t, social.RefreshAllArgs{})
	s.works(t, 3) // the round and a studio each
	after := s.row(t, s.a.ID)
	if s.fake.Calls() != 2 || bytes.Equal(after.TokenSealed, before.TokenSealed) || !after.IssuedAt.Equal(s.now()) || after.ExpiresAt.Sub(*before.ExpiresAt) != 7*24*time.Hour {
		t.Errorf("%d calls, issued %v, expires %v", s.fake.Calls(), after.IssuedAt, after.ExpiresAt)
	}
	// One that cannot be had now waits, and one refused for good leaves the token that works.
	s.later(8 * 24 * time.Hour)
	s.fake.FailNext(&vendorapi.RetryAfterError{After: time.Hour})
	s.refresh(t)
	if wait, attempts := s.waiting(t); wait != time.Hour || attempts != 0 {
		t.Errorf("waits %s after %d attempts, want an hour after none", wait, attempts)
	}
	s.fake.FailNext(&vendorapi.PermanentError{Code: "request_refused"})
	s.wake(t)
	if got := s.row(t, s.a.ID); got.Status != "active" || !bytes.Equal(got.TokenSealed, after.TokenSealed) {
		t.Errorf("status = %q, the token kept: %t", got.Status, bytes.Equal(got.TokenSealed, after.TokenSealed))
	}
}

// While a token is renewed the owner connects another account: the renewed one is dropped, and so
// is the news that the old one is refused.
func TestRefreshDoesNotOverwriteNewerToken(t *testing.T) {
	for name, answer := range map[string]error{"renewed": nil, "refused": vendorapi.ErrReconnect} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			s.connect(t, s.owner)
			s.later(8 * 24 * time.Hour)
			var newer []byte
			s.fake.during("refresh", func() {
				s.fake.UseAccount("2", "other")
				s.connect(t, s.owner)
				newer = s.row(t, s.a.ID).TokenSealed
				s.fake.FailNext(answer)
			})
			s.refresh(t)
			if c := s.row(t, s.a.ID); newer == nil || c.Status != "active" || !bytes.Equal(c.TokenSealed, newer) || *c.ExternalID != "2" {
				t.Errorf("status %q, account %s", c.Status, *c.ExternalID)
			}
		})
	}
}

func TestAccessOver(t *testing.T) {
	for name, end := range map[string]func(*testing.T, *site){
		"revoked":    func(_ *testing.T, s *site) { s.fake.RevokeAccess(); s.later(8 * 24 * time.Hour) },
		"expired":    func(_ *testing.T, s *site) { s.later(61 * 24 * time.Hour) },
		"a lost key": func(t *testing.T, s *site) { s.exec(t, `UPDATE social_connections SET token_sealed = 'x'`) },
		"another row's": func(t *testing.T, s *site) {
			s.switchTo(t, &s.owner, s.b)
			s.connect(t, s.owner)
			s.switchTo(t, &s.owner, s.a)
			s.exec(t, `UPDATE social_connections SET token_sealed = $1`, s.row(t, s.b.ID).TokenSealed)
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSite(t)
			s.connect(t, s.owner)
			end(t, s)
			s.queue(t, social.RefreshArgs{TenantID: s.a.ID})
			s.works(t, 2) // it, and the mail
			if got := s.status(t, s.owner); got.Status != "needs_reauth" || got.Username == nil {
				t.Errorf("status = %+v", got)
			}
			mails := s.mail.All()
			if len(mails) != 2 || mails[0].To != "a-owner@alpha.test" || mails[1].To != "b-owner@alpha.test" {
				t.Fatalf("mails = %+v, want one to each owner", mails)
			}
			if m := mails[0]; m.Purpose != "social_reconnect" || !strings.Contains(m.Subject, "Instagram") || !strings.Contains(m.Text, "http://app.test/app/studio#instagram") {
				t.Errorf("mail = %+v", m)
			}
			s.refresh(t) // of a broken connection: nothing, and no more mail
			if n := len(s.mail.All()); n != 2 {
				t.Errorf("%d mails, want still 2", n)
			}
			post, _ := s.post(t, portrait)
			wantError(t, s.send(t, post, ""), http.StatusConflict, "instagram_needs_reauth")
			s.connect(t, s.owner)
			if got := s.status(t, s.owner); got.Status != "active" {
				t.Errorf("connected again: %+v", got)
			}
		})
	}
}

func TestReconnectMailIsNotLate(t *testing.T) {
	s := newSite(t)
	s.connect(t, s.owner)
	s.later(61 * 24 * time.Hour)
	s.mail.RateLimitNext(1, time.Minute)
	s.queue(t, social.RefreshArgs{TenantID: s.a.ID})
	s.works(t, 2)
	s.connect(t, s.owner) // before the mail went
	s.wake(t)
	if n := len(s.mail.All()); n != 0 {
		t.Errorf("%d mails, want none", n)
	}
}

// echoing is a platform whose failures name what they were given, which the port forbids. What is
// logged must hold even then.
type echoing struct{ *hooked }

func (e echoing) Exchange(_ context.Context, code, _ string) (social.Account, error) {
	return social.Account{}, errors.New("bad code " + code)
}

func TestSocialTokenNeverLogged(t *testing.T) {
	s := newSite(t)
	log := captured(t)
	const code = "code-that-must-not-be-logged"
	secrets := []string{code, "vendor-text", "fake-access-"}
	next := func() url.Values {
		q := s.start(t, s.owner)
		q.Set("code", code)
		secrets = append(secrets, q.Get("state"))
		return q
	}
	outcomes := []string{s.back(t, s.owner.session, next()), s.back(t, "", next())}
	q := next()
	q.Set("error", "vendor-text")
	outcomes = append(outcomes, s.back(t, s.owner.session, q))
	post, _ := s.post(t, portrait)
	s.sent(t, post)
	s.fake.FailNext(&vendorapi.PermanentError{Code: "request_refused"})
	s.works(t, 1)
	var args string
	s.tx(t, s.a.ID, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT string_agg(args::text, ' ') FROM river_job`).Scan(&args)
	})
	cfg := s.config()
	cfg.Fake = echoing{s.fake}
	s.use(cfg)
	outcomes = append(outcomes, s.back(t, s.owner.session, next()))
	if want := []string{"connected", "failed", "failed", "failed"}; !slices.Equal(outcomes, want) {
		t.Fatalf("outcomes = %q, want %q", outcomes, want)
	}
	text := log.String()
	if strings.Count(text, `"path":"/oauth/instagram/callback"`) < 4 || !strings.Contains(text, "request_refused") {
		t.Fatal("the capture does not work")
	}
	for _, secret := range secrets {
		if strings.Contains(text, secret) || strings.Contains(args, secret) {
			t.Errorf("the log or a job holds %q", secret)
		}
	}
}
