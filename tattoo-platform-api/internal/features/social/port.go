// Package social connects a studio's own Instagram account and sends published posts to it.
package social

import (
	"context"
	"errors"
	"slices"
	"time"
)

// What the app asks for. A person can untick the second, so Token.Scopes says what was given.
const (
	ScopeBasic   = "instagram_business_basic"
	ScopePublish = "instagram_business_content_publish"
)

// SocialPublisher is a platform a studio publishes to, reached with one account's Token.
//
// The failures are vendorapi's: ErrReconnect when the account has to be connected again,
// *RetryAfterError and *PermanentError. Those two come with ErrRefused when the platform said
// clearly that it did nothing; without it, whether something was made or published is not known.
// No error holds a token, an address or anything the platform wrote.
type SocialPublisher interface {
	// AuthorizeURL is where the person's browser goes to say yes. It comes back to
	// redirectURL with a code and the same state.
	AuthorizeURL(state, redirectURL string) string
	// Exchange turns that code into an account with a token that lasts weeks. A refused code
	// is vendorapi.ErrReconnect.
	Exchange(ctx context.Context, code, redirectURL string) (Account, error)
	// Refresh returns t renewed, for the caller to save; t itself goes on working until it
	// expires. The platform refuses a token less than a day old, which says nothing of the
	// access. vendorapi.ErrReconnect: access is over.
	Refresh(ctx context.Context, t Token) (Token, error)
	// CreateContainer hands over a post, one image or a carousel of 2 to MaxImages, and
	// returns the container it waits in. Nothing is on the profile yet. The platform fetches
	// each image from its address, which must be public. Two calls make two containers.
	CreateContainer(ctx context.Context, a Account, p Post) (containerID string, err error)
	// ContainerStatus is how far a container is.
	ContainerStatus(ctx context.Context, a Account, containerID string) (Status, error)
	// Publish puts a finished container on the profile. It is the only call that does.
	Publish(ctx context.Context, a Account, containerID string) (mediaID string, err error)
	// Permalink is the public address of something published.
	Permalink(ctx context.Context, a Account, mediaID string) (string, error)
}

// MaxImages is the most a carousel holds.
const MaxImages = 20

// Token is one account's access. Nothing else renews it: the token renews itself, while it
// still works.
type Token struct {
	Access              string
	IssuedAt, ExpiresAt time.Time
	Scopes              []string
}

// CanPublish reports whether the person let the app publish.
func (t Token) CanPublish() bool { return slices.Contains(t.Scopes, ScopePublish) }

// Account is whose profile it is. UserID is the platform's id of the professional account, the
// same every time it is connected.
type Account struct {
	UserID, Username string
	Token            Token
}

// Post is what is sent. A carousel is shown in the shape of its first image.
type Post struct {
	Caption string
	Images  []Image
}

// Image is a JPEG at a public address.
type Image struct {
	URL, Alt string
}

// Status is how far a container is.
type Status string

// The states of a container.
const (
	StatusInProgress Status = "in_progress"
	StatusFinished   Status = "finished" // ready to be published
	StatusPublished  Status = "published"
	StatusError      Status = "error"   // it will never be published
	StatusExpired    Status = "expired" // it was not published in time, and cannot be any more
)

// Codes of the PermanentErrors that a studio can do something about. An adapter returns them,
// and any other code means only that the platform refused.
const (
	CodeNoPermission = "no_permission" // the person did not let the app publish
	CodeRestricted   = "restricted"    // the platform has limited the account
	CodeCaption      = "caption"       // the platform does not take the text
	CodePhoto        = "photo"         // the platform does not take, or could not fetch, a photo
)

// ErrNoPermission means the person connected the account and did not let the app publish.
var ErrNoPermission = errors.New("social: not allowed to publish")
