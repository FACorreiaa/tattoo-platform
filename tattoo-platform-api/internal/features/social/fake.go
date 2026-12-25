package social

import (
	"context"
	"crypto/rand"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"tt-platform-api/internal/platform/vendorapi"
)

const (
	fakeContainer = "fake-container-"
	fakeMedia     = "fake-media-"
	fakeUserID    = "17840000000000001"
	fakeUsername  = "tp.demo.estudio"
	// fakeLifetime is how long a token lasts, as Instagram's.
	fakeLifetime = 60 * 24 * time.Hour
	fakeMinAge   = 24 * time.Hour
)

// Fake is the Instagram of dev, the tests and the demo studio: in memory, with no network, safe
// for concurrent use. Everyone who connects has the same account. It takes any token, and any
// container with its own prefix, so what was saved before a restart still works after it.
type Fake struct {
	now func() time.Time

	mu         sync.Mutex
	containers map[string]*fakeState
	published  []Published
	username   string
	userID     string
	unticked   bool
	slow       int     // how many more times a status is in_progress
	calls      int     // calls that would reach the platform
	fail       []error // what the next calls answer
	revoked    bool
	issued     map[string]bool // the tokens given since RevokeAccess
}

type fakeState struct {
	post   Post
	status Status
}

// Published is a post on the fake's profile.
type Published struct {
	MediaID string
	UserID  string
	Post    Post
}

var _ SocialPublisher = (*Fake)(nil)

// NewFake returns a Fake with nothing on its profile.
func NewFake(now func() time.Time) *Fake {
	return &Fake{now: now, containers: map[string]*fakeState{}, userID: fakeUserID, username: fakeUsername, issued: map[string]bool{}}
}

// AuthorizeURL is redirectURL itself with a code and the state: the browser comes straight back.
func (f *Fake) AuthorizeURL(state, redirectURL string) string {
	u, err := url.Parse(redirectURL)
	if err != nil {
		return redirectURL
	}
	q := u.Query()
	q.Set("code", "fake-code")
	q.Set("state", state)
	u.RawQuery = q.Encode()
	return u.String()
}

// Exchange takes any code.
func (f *Fake) Exchange(_ context.Context, code, _ string) (Account, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.nextFailure(); err != nil {
		return Account{}, err
	}
	if code == "" {
		return Account{}, vendorapi.ErrReconnect
	}
	scopes := []string{ScopeBasic, ScopePublish}
	if f.unticked {
		scopes = scopes[:1]
	}
	return Account{UserID: f.userID, Username: f.username, Token: f.newToken(scopes)}, nil
}

// Refresh gives a new token for one that is a day old.
func (f *Fake) Refresh(_ context.Context, t Token) (Token, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.check(t); err != nil {
		return Token{}, err
	}
	if f.now().Sub(t.IssuedAt) < fakeMinAge {
		return Token{}, refusedForGood()
	}
	return f.newToken(t.Scopes), nil
}

// CreateContainer keeps p until it is published.
func (f *Fake) CreateContainer(_ context.Context, a Account, p Post) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.check(a.Token); err != nil {
		return "", err
	}
	if len(p.Images) == 0 || len(p.Images) > MaxImages {
		return "", refusedForGood()
	}
	id := fakeContainer + strings.ToLower(rand.Text())
	f.containers[id] = &fakeState{post: Post{Caption: p.Caption, Images: slices.Clone(p.Images)}, status: StatusFinished}
	return id, nil
}

// ContainerStatus is finished at once, unless Slow says otherwise.
func (f *Fake) ContainerStatus(_ context.Context, a Account, id string) (Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.check(a.Token); err != nil {
		return "", err
	}
	c, err := f.container(id)
	if err != nil {
		return "", err
	}
	if c.status == StatusFinished && f.slow > 0 {
		f.slow--
		return StatusInProgress, nil
	}
	return c.status, nil
}

// Publish puts a container on the profile, once.
func (f *Fake) Publish(_ context.Context, a Account, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.check(a.Token); err != nil {
		return "", err
	}
	c, err := f.container(id)
	if err != nil {
		return "", err
	}
	if c.status != StatusFinished {
		return "", refusedForGood()
	}
	c.status = StatusPublished
	media := fakeMedia + strings.ToLower(rand.Text())
	f.published = append(f.published, Published{MediaID: media, UserID: a.UserID, Post: c.post})
	return media, nil
}

// Permalink is an address at Instagram that opens its front page: there is no such post.
func (f *Fake) Permalink(_ context.Context, a Account, mediaID string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.check(a.Token); err != nil {
		return "", err
	}
	return "https://www.instagram.com/?demo=" + url.QueryEscape(mediaID), nil
}

// FailNext makes the next calls that would reach the platform answer errs, one each, in order.
// A nil lets its call through.
func (f *Fake) FailNext(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail = append(f.fail, errs...)
}

// RevokeAccess is the person removing the app at the platform: every token given so far stops
// working. The ones Exchange gives later work.
func (f *Fake) RevokeAccess() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoked = true
	clear(f.issued)
}

// UseAccount makes whoever connects from now on have another account.
func (f *Fake) UseAccount(userID, username string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.userID, f.username = userID, username
}

// UntickPublish says whether whoever connects from now on does not let the app publish.
func (f *Fake) UntickPublish(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unticked = on
}

// Slow makes the next n statuses of a finished container in_progress.
func (f *Fake) Slow(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.slow = n
}

// SetStatus changes how far every container is.
func (f *Fake) SetStatus(s Status) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.containers {
		c.status = s
	}
}

// Calls is how many calls would have reached the platform so far, the failed ones included.
func (f *Fake) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// Containers is how many containers were made.
func (f *Fake) Containers() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.containers)
}

// Published is what is on the profile, in the order it got there.
func (f *Fake) Published() []Published {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.published)
}

// check is what every call with a token starts with. The caller holds f.mu, as for the helpers
// below.
func (f *Fake) check(t Token) error {
	if err := f.nextFailure(); err != nil {
		return err
	}
	if t.Access == "" || (f.revoked && !f.issued[t.Access]) || !f.now().Before(t.ExpiresAt) {
		return vendorapi.ErrReconnect
	}
	return nil
}

// nextFailure is where every call that would reach the platform passes, once.
func (f *Fake) nextFailure() error {
	f.calls++
	if len(f.fail) == 0 {
		return nil
	}
	err := f.fail[0]
	f.fail = f.fail[1:]
	return err
}

// container is one the fake made. One from before a restart is ready, and its post is lost.
func (f *Fake) container(id string) (*fakeState, error) {
	c := f.containers[id]
	if c == nil {
		if !strings.HasPrefix(id, fakeContainer) {
			return nil, refusedForGood()
		}
		c = &fakeState{status: StatusFinished}
		f.containers[id] = c
	}
	return c, nil
}

func (f *Fake) newToken(scopes []string) Token {
	t := Token{Access: "fake-access-" + rand.Text(), IssuedAt: f.now(), ExpiresAt: f.now().Add(fakeLifetime), Scopes: slices.Clone(scopes)}
	f.issued[t.Access] = true
	return t
}

type refusal struct{ err *vendorapi.PermanentError }

func (r refusal) Error() string   { return r.err.Error() }
func (r refusal) Unwrap() []error { return []error{vendorapi.ErrRefused, r.err} }

// refusedForGood is a clear no.
func refusedForGood() error { return refusal{&vendorapi.PermanentError{Code: "request_refused"}} }
