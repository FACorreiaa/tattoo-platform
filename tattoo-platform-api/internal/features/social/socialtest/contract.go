// Package socialtest is what every social.SocialPublisher must do. It runs against the fake and
// against the Instagram adapter pointed at a stub.
package socialtest

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"tt-platform-api/internal/features/social"
	"tt-platform-api/internal/platform/vendorapi"
)

// Subject is a SocialPublisher and the ways to look behind it.
type Subject struct {
	Publisher social.SocialPublisher
	// Published are the posts on the profile, in order.
	Published func() []social.Post
	// Age makes every token given so far two days older, and returns t so.
	Age func(t social.Token) social.Token
	// RevokeAccess ends every token given so far.
	RevokeAccess func()
	// Slow makes the next status in_progress.
	Slow func()
}

// RedirectURL is the address Run exchanges its codes with.
const RedirectURL = "https://app.example.com/api/oauth/instagram/callback"

// Run is the contract. newSubject gives a fresh one each time.
func Run(t *testing.T, newSubject func(t *testing.T) Subject) {
	t.Helper()

	t.Run("exchange and refresh", func(t *testing.T) {
		s := newSubject(t)
		a := connect(t, s)
		if a.UserID == "" || a.Username == "" || a.Token.Access == "" || a.Token.IssuedAt.IsZero() ||
			!a.Token.ExpiresAt.After(a.Token.IssuedAt) || !a.Token.CanPublish() {
			t.Fatal("Exchange gave an account that lacks a part or the permission")
		}
		if again := connect(t, s); again.UserID != a.UserID {
			t.Error("one account has two ids")
		}
		old := s.Age(a.Token)
		fresh, err := s.Publisher.Refresh(t.Context(), old)
		if err != nil {
			t.Fatalf("Refresh: %v", err)
		}
		if fresh.Access == "" || !fresh.ExpiresAt.After(old.ExpiresAt) || !slices.Equal(fresh.Scopes, old.Scopes) {
			t.Error("Refresh must give a token that lasts longer and keep the scopes")
		}
	})

	t.Run("a token too young to be renewed still works", func(t *testing.T) {
		s := newSubject(t)
		a := connect(t, s)
		if _, err := s.Publisher.Refresh(t.Context(), a.Token); err == nil || errors.Is(err, vendorapi.ErrReconnect) {
			t.Fatalf("Refresh at once = %v, want a refusal that is not ErrReconnect", err)
		}
		create(t, s, a, post(1))
	})

	t.Run("one image and a carousel", func(t *testing.T) {
		for _, n := range []int{1, 2, social.MaxImages} {
			s := newSubject(t)
			a := connect(t, s)
			p := post(n)
			id := create(t, s, a, p)
			wantStatus(t, s, a, id, social.StatusFinished)
			if len(s.Published()) != 0 {
				t.Fatal("a container is on the profile before Publish")
			}
			media, err := s.Publisher.Publish(t.Context(), a, id)
			if err != nil || media == "" {
				t.Fatalf("Publish = %q, %v", media, err)
			}
			wantStatus(t, s, a, id, social.StatusPublished)
			got := s.Published()
			if len(got) != 1 || got[0].Caption != p.Caption || !slices.Equal(got[0].Images, p.Images) {
				t.Errorf("%d images: on the profile %+v", n, got)
			}
			link, err := s.Publisher.Permalink(t.Context(), a, media)
			if err != nil || link == "" {
				t.Errorf("Permalink = %q, %v", link, err)
			}
		}
	})

	t.Run("no images, or too many", func(t *testing.T) {
		s := newSubject(t)
		a := connect(t, s)
		for _, n := range []int{0, social.MaxImages + 1} {
			_, err := s.Publisher.CreateContainer(t.Context(), a, post(n))
			var permanent *vendorapi.PermanentError
			if !errors.As(err, &permanent) || !errors.Is(err, vendorapi.ErrRefused) {
				t.Errorf("%d images: %v, want a clear refusal for good", n, err)
			}
		}
	})

	t.Run("not ready yet", func(t *testing.T) {
		s := newSubject(t)
		a := connect(t, s)
		id := create(t, s, a, post(1))
		s.Slow()
		wantStatus(t, s, a, id, social.StatusInProgress)
		wantStatus(t, s, a, id, social.StatusFinished)
	})

	t.Run("access is over", func(t *testing.T) {
		s := newSubject(t)
		a := connect(t, s)
		id := create(t, s, a, post(1))
		s.RevokeAccess()
		_, refreshed := s.Publisher.Refresh(t.Context(), a.Token)
		_, created := s.Publisher.CreateContainer(t.Context(), a, post(1))
		_, status := s.Publisher.ContainerStatus(t.Context(), a, id)
		_, published := s.Publisher.Publish(t.Context(), a, id)
		_, link := s.Publisher.Permalink(t.Context(), a, "1")
		for name, err := range map[string]error{"Refresh": refreshed, "CreateContainer": created, "ContainerStatus": status, "Publish": published, "Permalink": link} {
			if !errors.Is(err, vendorapi.ErrReconnect) {
				t.Errorf("%s = %v, want ErrReconnect", name, err)
			}
		}
		if len(s.Published()) != 0 {
			t.Error("something was published")
		}
	})
}

func post(n int) social.Post {
	p := social.Post{Caption: "Fineline & flores\n#tattoo"}
	for i := range n {
		p.Images = append(p.Images, social.Image{URL: fmt.Sprintf("https://app.example.com/%d.jpg", i), Alt: fmt.Sprintf("Foto %d", i)})
	}
	return p
}

func connect(t *testing.T, s Subject) social.Account {
	t.Helper()
	a, err := s.Publisher.Exchange(t.Context(), "a-code", RedirectURL)
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	return a
}

func create(t *testing.T, s Subject, a social.Account, p social.Post) string {
	t.Helper()
	id, err := s.Publisher.CreateContainer(t.Context(), a, p)
	if err != nil || id == "" {
		t.Fatalf("CreateContainer = %q, %v", id, err)
	}
	return id
}

func wantStatus(t *testing.T, s Subject, a social.Account, id string, want social.Status) {
	t.Helper()
	if got, err := s.Publisher.ContainerStatus(t.Context(), a, id); err != nil || got != want {
		t.Fatalf("ContainerStatus = %q, %v; want %q", got, err, want)
	}
}
