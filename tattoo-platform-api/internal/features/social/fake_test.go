package social_test

import (
	"net/url"
	"testing"
	"time"

	"tt-platform-api/internal/features/social"
	"tt-platform-api/internal/features/social/socialtest"
)

var fakeNow = time.Date(2027, 3, 22, 9, 0, 0, 0, time.UTC)

func TestFakeContract(t *testing.T) {
	socialtest.Run(t, func(*testing.T) socialtest.Subject {
		now := fakeNow
		f := social.NewFake(func() time.Time { return now })
		return socialtest.Subject{
			Publisher: f,
			Published: func() []social.Post {
				var out []social.Post
				for _, p := range f.Published() {
					out = append(out, p.Post)
				}
				return out
			},
			Age: func(t social.Token) social.Token {
				now = now.Add(48 * time.Hour)
				return t
			},
			RevokeAccess: f.RevokeAccess,
			Slow:         func() { f.Slow(1) },
		}
	})
}

func TestFakeAuthorizeURLComesBack(t *testing.T) {
	u, err := url.Parse(social.NewFake(time.Now).AuthorizeURL("st&te", socialtest.RedirectURL))
	if err != nil {
		t.Fatal(err)
	}
	if q := u.Query(); q.Get("state") != "st&te" || q.Get("code") == "" {
		t.Errorf("query = %v", q)
	}
	if u.RawQuery = ""; u.String() != socialtest.RedirectURL {
		t.Errorf("address = %s", u)
	}
}

// Dev restarts often: a new fake takes the token and the container an older one gave.
func TestFakeSurvivesRestart(t *testing.T) {
	clock := func() time.Time { return fakeNow }
	old := social.NewFake(clock)
	a, err := old.Exchange(t.Context(), "code", socialtest.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	id, err := old.CreateContainer(t.Context(), a, social.Post{Images: []social.Image{{URL: "https://app.example.com/1.jpg"}}})
	if err != nil {
		t.Fatal(err)
	}
	f := social.NewFake(clock)
	if media, err := f.Publish(t.Context(), a, id); err != nil || media == "" {
		t.Errorf("Publish = %q, %v", media, err)
	}
	if again, err := f.Exchange(t.Context(), "code", socialtest.RedirectURL); err != nil || again.UserID != a.UserID {
		t.Errorf("the account after a restart = %q, %v; want %q", again.UserID, err, a.UserID)
	}
}
