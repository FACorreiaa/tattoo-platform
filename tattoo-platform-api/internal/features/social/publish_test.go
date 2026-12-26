package social_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tt-platform-api/internal/features/social"
	"tt-platform-api/internal/platform/vendorapi"
)

var (
	lost    = &vendorapi.RetryAfterError{After: time.Minute}
	limited = fmt.Errorf("%w: %w", vendorapi.ErrRefused, &vendorapi.RetryAfterError{After: time.Hour})
)

func no(code string) error {
	return fmt.Errorf("%w: %w", vendorapi.ErrRefused, &vendorapi.PermanentError{Code: code})
}

func connected(t *testing.T) *site {
	t.Helper()
	s := newSite(t)
	s.connect(t, s.owner)
	return s
}

func TestPublish(t *testing.T) {
	s := connected(t)
	post, ids := s.post(t, portrait, size{1080, 1350})
	if v := s.view(t, post); v.Problem != nil || v.Crosspost != nil || v.Shape == nil || v.Shape.Width*5 != v.Shape.Height*4 {
		t.Fatalf("before: %+v", v)
	}
	if v := want[view](t, s.send(t, post, "  Fineline\r\n#tattoo "), http.StatusAccepted); v.Crosspost.State != "sending" || !v.Crosspost.RequestedAt.Equal(fakeNow) {
		t.Fatalf("sent: %+v", v.Crosspost)
	}
	s.works(t, 1)
	s.ends(t, post, "published", "")
	if link := s.view(t, post).Crosspost.Permalink; link == nil || !strings.HasPrefix(*link, "https://www.instagram.com/") {
		t.Errorf("permalink = %v", link)
	}
	got := s.fake.Published()
	if len(got) != 1 || got[0].Post.Caption != "Fineline\n#tattoo" || len(got[0].Post.Images) != 2 {
		t.Fatalf("on the profile: %+v", got)
	}
	for i, image := range got[0].Post.Images {
		if wanted := "http://app.test/api/public/media/alpha/" + ids[i].String() + "/ig.jpg"; image.URL != wanted || image.Alt != "Foto "+string(rune('A'+i)) {
			t.Errorf("photo %d = %+v, want %s", i, image, wanted)
		}
	}
}

func TestPublishTwiceRefused(t *testing.T) {
	s := connected(t)
	post, _ := s.post(t, portrait)
	s.sent(t, post)
	wantError(t, s.send(t, post, "x"), http.StatusConflict, "already_crossposted") // on its way
	s.works(t, 1)
	wantError(t, s.send(t, post, "x"), http.StatusConflict, "already_crossposted")
	s.disconnect(t)
	s.ends(t, post, "published", "") // it is still known
	wantError(t, s.send(t, post, "x"), http.StatusConflict, "instagram_not_connected")
	s.connect(t, s.owner)
	wantError(t, s.send(t, post, "x"), http.StatusConflict, "already_crossposted")
	// Another account has not had it.
	s.fake.UseAccount("2", "other")
	s.connect(t, s.owner)
	if v := s.view(t, post); v.Crosspost != nil {
		t.Errorf("at another account: %+v", v.Crosspost)
	}
	s.sent(t, post)
	s.works(t, 1)
	if got := s.fake.Published(); len(got) != 2 || got[0].UserID == got[1].UserID {
		t.Errorf("on the profiles: %+v", got)
	}
}

// The job stops after the container is stored: the next run goes on with it.
func TestPublishResumes(t *testing.T) {
	s := connected(t)
	post, _ := s.post(t, portrait)
	s.sent(t, post)
	s.fake.Slow(2)
	s.works(t, 1)
	if c := s.crosspost(t, post); c.State != "container" || c.PollCount != 1 {
		t.Fatalf("state %s after %d polls", c.State, c.PollCount)
	}
	if _, attempts := s.waiting(t); attempts != 0 {
		t.Errorf("waiting spent %d attempts, want none", attempts)
	}
	s.wake(t)
	s.wake(t)
	s.ends(t, post, "published", "")
	if n := s.fake.Containers(); n != 1 {
		t.Errorf("%d containers, want 1", n)
	}
}

// Publishing was done and its answer lost, in each way it can be.
func TestAmbiguousPublish(t *testing.T) {
	for name, answer := range map[string]error{
		"timeout":                lost,
		"nobody knows, for good": &vendorapi.PermanentError{Code: "bad_answer"},
		"our own failure":        errors.New("broken"),
	} {
		t.Run(name, func(t *testing.T) {
			s := connected(t)
			post, _ := s.post(t, portrait)
			s.sent(t, post)
			s.fake.lose("publish", answer)
			s.works(t, 1)
			if name == "nobody knows, for good" {
				s.ends(t, post, "failed", "check_instagram")
				s.exec(t, `UPDATE posts SET state = 'unpublished'`) // how the post is by now does not matter
				if v := want[view](t, s.send(t, post, "Another caption"), http.StatusAccepted); v.Crosspost.State != "sending" {
					t.Fatalf("asked again: %+v", v.Crosspost)
				}
			} else {
				s.ends(t, post, "sending", "")
			}
			s.wake(t)
			s.ends(t, post, "published", "")
			if n := len(s.fake.Published()); n != 1 || s.fake.Containers() != 1 {
				t.Errorf("%d posts from %d containers, want one of each", n, s.fake.Containers())
			}
			wantError(t, s.send(t, post, "x"), http.StatusConflict, "already_crossposted")
		})
	}
}

// The request to publish never arrived, so the container still waits.
func TestLostPublishIsAskedAgain(t *testing.T) {
	s := connected(t)
	post, _ := s.post(t, portrait)
	s.sent(t, post)
	s.fake.FailNext(nil, nil, lost) // the container, its status, publishing
	s.works(t, 1)
	s.ends(t, post, "sending", "")
	if s.crosspost(t, post).PublishAskedAt == nil {
		t.Fatal("that it was asked for is not stored")
	}
	s.wake(t)
	s.ends(t, post, "published", "")
	if len(s.fake.Published()) != 1 || s.fake.Containers() != 1 {
		t.Error("want one post from one container")
	}
}

// After an answer that was lost, a no proves nothing: the platform may refuse because it has the
// post already. It must not free the way for another.
func TestRefusalAfterLostAnswer(t *testing.T) {
	s := connected(t)
	post, _ := s.post(t, portrait)
	s.sent(t, post)
	s.fake.lose("publish", lost)
	s.works(t, 1)
	s.fake.SetStatus(social.StatusFinished) // what it says is behind
	s.fake.FailNext(nil, no("request_refused"))
	s.wake(t)
	s.ends(t, post, "failed", "check_instagram")
	if c := s.crosspost(t, post); c.ContainerID == nil || c.PublishAskedAt == nil {
		t.Error("the container was forgotten")
	}
	s.fake.SetStatus(social.StatusPublished)
	s.sent(t, post)
	s.works(t, 1)
	s.ends(t, post, "published", "")
	if len(s.fake.Published()) != 1 {
		t.Errorf("on the profile: %q", s.profile())
	}
}

func TestNeverSure(t *testing.T) {
	s := connected(t)
	post, _ := s.post(t, portrait)
	s.sent(t, post)
	s.fake.lose("publish", lost)
	s.works(t, 1)
	for i := range 9 {
		s.fake.FailNext(lost)
		s.wake(t)
		if i < 8 {
			s.ends(t, post, "sending", "")
		}
	}
	s.ends(t, post, "failed", "check_instagram")
}

// A clear no means that nothing is on the profile, so the owner may try again from the start.
func TestRefusedPublish(t *testing.T) {
	for code, wanted := range map[string]string{
		social.CodeCaption: "caption", social.CodePhoto: "photo", social.CodeRestricted: "restricted", social.CodeNoPermission: "no_permission", "anything": "refused",
	} {
		for i, call := range []string{"container", "publish"} {
			t.Run(code+" "+call, func(t *testing.T) {
				s := connected(t)
				post, _ := s.post(t, portrait)
				s.sent(t, post)
				if i == 1 {
					s.fake.FailNext(nil, nil)
				}
				s.fake.FailNext(no(code))
				s.works(t, 1)
				s.ends(t, post, "failed", wanted)
				want[view](t, s.send(t, post, "Better"), http.StatusAccepted)
				s.works(t, 1)
				s.ends(t, post, "published", "")
				if got := s.profile(); len(got) != 1 || got[0] != "Better" {
					t.Errorf("on the profile: %q", got)
				}
			})
		}
	}
}

func TestDailyLimitWaits(t *testing.T) {
	s := connected(t)
	post, _ := s.post(t, portrait)
	s.sent(t, post)
	s.fake.FailNext(nil, nil, limited)
	s.works(t, 1)
	s.ends(t, post, "sending", "")
	if wait, attempts := s.waiting(t); wait != time.Hour || attempts != 0 {
		t.Errorf("waits %s after %d attempts, want an hour after none", wait, attempts)
	}
	if s.crosspost(t, post).PublishAskedAt != nil {
		t.Error("a clear no is stored as if nobody knew")
	}
	s.wake(t)
	s.ends(t, post, "published", "")
	if s.fake.Containers() != 1 {
		t.Errorf("%d containers, want 1", s.fake.Containers())
	}
}

func TestContainerGoesWrong(t *testing.T) {
	for status, code := range map[social.Status]string{social.StatusError: "photo", social.StatusExpired: "not_ready", social.StatusInProgress: "not_ready"} {
		t.Run(string(status), func(t *testing.T) {
			s := connected(t)
			post, _ := s.post(t, portrait)
			s.sent(t, post)
			s.fake.during("create", func() { s.fake.SetStatus(status) })
			s.works(t, 1)
			if status == social.StatusInProgress {
				for range 9 {
					s.ends(t, post, "sending", "")
					s.wake(t)
				}
			}
			s.ends(t, post, "failed", code)
			if s.crosspost(t, post).ContainerID != nil {
				t.Error("a next try would go on with a container that is no good")
			}
		})
	}
}

func TestWaitsForCopies(t *testing.T) {
	s := connected(t)
	post, ids := s.post(t, portrait, portrait)
	s.copies.hold.Store(true)
	s.sent(t, post)
	calls := s.fake.Calls()
	s.works(t, 1)
	s.exec(t, `UPDATE media SET ig_width = 1080, ig_height = 1350 WHERE id = $1`, ids[0])
	s.wake(t)
	if s.fake.Calls() != calls {
		t.Fatal("sent before every photo has its copy")
	}
	s.exec(t, `UPDATE media SET ig_width = 1080, ig_height = 1350 WHERE id = $1`, ids[1])
	s.wake(t)
	s.ends(t, post, "published", "")

	failed, ids := s.post(t, portrait)
	s.sent(t, failed)
	s.exec(t, `UPDATE media SET ig_failure = 'unsupported' WHERE id = $1`, ids[0])
	s.works(t, 1)
	s.ends(t, failed, "failed", "photo")

	forgotten, _ := s.post(t, portrait)
	s.sent(t, forgotten)
	s.later(time.Hour)
	s.works(t, 1)
	s.ends(t, forgotten, "failed", "photo")
}

func TestUnpublishedPostRefused(t *testing.T) {
	s := connected(t)
	post, _ := s.post(t, portrait)
	s.exec(t, `UPDATE posts SET state = 'unpublished' WHERE id = $1`, post)
	wantError(t, s.send(t, post, ""), http.StatusConflict, "post_not_published")
	wantError(t, s.send(t, uuid.New(), ""), http.StatusNotFound, "post_not_found")
	wantError(t, s.call(t, s.owner, http.MethodGet, path(uuid.New()), nil), http.StatusNotFound, "post_not_found")

	// And one that is taken off the page before Instagram fetched it, or before it is published.
	s.exec(t, `UPDATE posts SET state = 'published' WHERE id = $1`, post)
	s.sent(t, post)
	s.fake.during("create", func() { s.exec(t, `UPDATE posts SET state = 'unpublished' WHERE id = $1`, post) })
	s.works(t, 1)
	s.ends(t, post, "failed", "post_not_published")
	if len(s.fake.Published()) != 0 {
		t.Error("it was published all the same")
	}
	// Deleted, it takes its cross-post along.
	s.exec(t, `UPDATE posts SET state = 'published' WHERE id = $1`, post)
	s.sent(t, post)
	s.exec(t, `DELETE FROM posts WHERE id = $1`, post)
	calls := s.fake.Calls()
	s.works(t, 1)
	if s.fake.Calls() != calls {
		t.Error("a deleted post reached the platform")
	}
}

func TestTallPhotoRefusedAtOnce(t *testing.T) {
	s := connected(t)
	calls := s.fake.Calls()
	for name, c := range map[string]struct {
		sizes []size
		code  string
		photo int
	}{
		"9:16":         {[]size{portrait, {1080, 1920}}, "aspect_unsupported", 1},
		"small":        {[]size{{300, 300}}, "aspect_unsupported", 0},
		"mixed shapes": {[]size{portrait, portrait, {1080, 1080}}, "aspect_mixed", 2},
	} {
		post, ids := s.post(t, c.sizes...)
		wantError(t, s.send(t, post, ""), http.StatusUnprocessableEntity, c.code)
		if v := s.view(t, post); v.Problem == nil || v.Problem.Code != c.code || v.Problem.MediaID != ids[c.photo] || v.Shape != nil || v.Crosspost != nil {
			t.Errorf("%s: %+v", name, v)
		}
	}
	if s.fake.Calls() != calls {
		t.Error("it reached the platform")
	}
}

func TestCaptionLimits(t *testing.T) {
	s := connected(t)
	post, _ := s.post(t, portrait)
	for name, caption := range map[string]string{
		"2201 characters": strings.Repeat("é", 2201), "31 hashtags": strings.Repeat("#a ", 31), "21 mentions": strings.Repeat("@a ", 21), "a NUL": "a\x00b",
	} {
		if rec := s.send(t, post, caption); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "invalid_caption") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	// As much as it takes, with an address and a # alone that are neither mention nor hashtag.
	long := strings.Repeat("#ã ", 30) + strings.Repeat("@a ", 20) + "ola@estudio.pt # "
	long += strings.Repeat("é", 2200-len([]rune(long)))
	want[view](t, s.send(t, post, long), http.StatusAccepted)
}

func TestConnectionChangesWhileSending(t *testing.T) {
	for name, change := range map[string]func(*testing.T, *site){
		"disconnected":    func(t *testing.T, s *site) { s.disconnect(t) },
		"another account": func(t *testing.T, s *site) { s.fake.UseAccount("2", "other"); s.connect(t, s.owner) },
	} {
		for call, ended := range map[string]string{"create": "not_connected", "publish": "check_instagram"} {
			t.Run(name+" during "+call, func(t *testing.T) {
				s := connected(t)
				post, _ := s.post(t, portrait)
				s.sent(t, post)
				first := s.row(t, s.a.ID)
				s.fake.during(call, func() { change(t, s) })
				if call == "publish" {
					s.fake.lose(call, lost)
				}
				s.works(t, 1)
				if call == "publish" {
					s.wake(t)
				}
				if s.count(t, `SELECT count(*) FROM crossposts WHERE external_id = $1 AND state = 'failed' AND error_code = $2`, *first.ExternalID, ended) != 1 {
					t.Errorf("want it failed as %s", ended)
				}
				if n := len(s.fake.Published()); (n == 1) != (call == "publish") {
					t.Errorf("%d posts on the profile", n)
				}
			})
		}
	}
}

func TestRevokedToken(t *testing.T) {
	s := connected(t)
	post, _ := s.post(t, portrait)
	s.sent(t, post)
	s.fake.during("create", s.fake.RevokeAccess)
	s.works(t, 2) // it, and the mail
	s.ends(t, post, "failed", "not_connected")
	if got := s.status(t, s.owner); got.Status != "needs_reauth" || len(s.mail.All()) != 2 {
		t.Errorf("status %q and %d mails", got.Status, len(s.mail.All()))
	}
	s.connect(t, s.owner)
	s.sent(t, post)
	s.works(t, 1)
	s.ends(t, post, "published", "")
}

// Without its address a post is published all the same.
func TestPermalinkIsACourtesy(t *testing.T) {
	s := connected(t)
	post, _ := s.post(t, portrait)
	s.sent(t, post)
	s.fake.FailNext(nil, nil, nil, lost)
	s.works(t, 1)
	s.ends(t, post, "published", "")
	if s.view(t, post).Crosspost.Permalink != nil {
		t.Fatal("an address from nowhere")
	}
	s.wake(t)
	if s.view(t, post).Crosspost.Permalink == nil {
		t.Error("it was not asked for again")
	}
	other, _ := s.post(t, portrait)
	s.sent(t, other)
	s.fake.FailNext(nil, nil, nil, no("request_refused"))
	s.works(t, 1)
	s.ends(t, other, "published", "")
	if n := len(s.fake.Published()); n != 2 {
		t.Errorf("%d posts, want 2", n)
	}
}

// Failures of our own until River gives up must not leave the console waiting.
func TestGivesUp(t *testing.T) {
	s := connected(t)
	post, _ := s.post(t, portrait)
	s.sent(t, post)
	for range 7 {
		s.fake.FailNext(errors.New("broken"))
		s.wake(t)
	}
	s.ends(t, post, "failed", "refused")
}
