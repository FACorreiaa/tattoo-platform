// Package calendars connects an artist's own calendar: confirmed sessions are written to it,
// and the times it is busy are read from it.
package calendars

import (
	"context"
	"errors"
	"slices"
	"time"
)

// What the app asks for. A person can untick any of them, so Token.Scopes says what was given.
const (
	ScopeAppCalendars = "https://www.googleapis.com/auth/calendar.app.created"
	ScopeCalendarList = "https://www.googleapis.com/auth/calendar.calendarlist.readonly"
	ScopeFreeBusy     = "https://www.googleapis.com/auth/calendar.freebusy"
)

// ErrTokenExpired: the access token was refused (401). The caller refreshes, saves and tries again.
var ErrTokenExpired = errors.New("calendars: access token expired")

// ErrCalendarGone: PutEvent into a calendar that does not exist or is not the app's any more.
var ErrCalendarGone = errors.New("calendars: calendar gone")

// Calendar is a vendor's calendar, reached with one person's Token.
//
// No method but Refresh ever renews a token. When one answers ErrTokenExpired, the caller
// calls Refresh once, saves the new token and tries again, so that a refreshed token is
// always saved. The other failures are vendorapi's: ErrReconnect when the person has to
// connect again, *RetryAfterError and *PermanentError. Those two come with ErrRefused when the
// vendor said clearly that it did nothing; without it, an event may have been written, or a
// calendar made, all the same. No error holds a token, a calendar's
// id or anything the vendor wrote.
type Calendar interface {
	// AuthorizeURL is where the person's browser goes to say yes. It comes back to
	// redirectURL with a code and the same state.
	AuthorizeURL(state, redirectURL string) string
	// Exchange turns that code into a token. A refused code, or an answer without a refresh
	// token, is vendorapi.ErrReconnect.
	Exchange(ctx context.Context, code, redirectURL string) (Token, error)
	// Refresh returns t with a new access token, for the caller to save. It keeps the refresh
	// token and the scopes when the answer has none. vendorapi.ErrReconnect: access is over.
	Refresh(ctx context.Context, t Token) (Token, error)
	// Revoke ends the access. Already revoked is success.
	Revoke(ctx context.Context, t Token) error
	// ListCalendars returns every calendar the person has, from every page. The ones the app
	// made may be among them.
	ListCalendars(ctx context.Context, t Token) ([]Info, error)
	// CreateCalendar makes the app's own calendar. Two calls make two calendars.
	CreateCalendar(ctx context.Context, t Token, name, timeZone string) (id string, err error)
	// PutEvent creates the event, or overwrites the one with its id, a deleted one included.
	PutEvent(ctx context.Context, t Token, calendarID string, e Event) error
	// DeleteEvent removes an event. One that is not there, or whose calendar is not, is success.
	DeleteEvent(ctx context.Context, t Token, calendarID, eventID string) error
	// FreeBusy returns when the calendars are busy between from and to, taken together,
	// sorted. A span may reach outside the range. The calendars that could not be read are in
	// failed, in the order asked, and add nothing to busy. Ids are the ones ListCalendars
	// gives: "primary" is not one, and fails. A range that is empty or inverted answers nothing.
	FreeBusy(ctx context.Context, t Token, calendarIDs []string, from, to time.Time) (busy []Busy, failed []string, err error)
}

// Token is one person's access. ExpiresAt is about the access token, and is zero when the
// vendor did not say.
type Token struct {
	Access, Refresh string
	ExpiresAt       time.Time
	Scopes          []string
}

// CanWrite reports whether the app may make its calendar and write events to it.
func (t Token) CanWrite() bool { return slices.Contains(t.Scopes, ScopeAppCalendars) }

// CanReadBusy reports whether the app may list the calendars and read when they are busy.
func (t Token) CanReadBusy() bool {
	return slices.Contains(t.Scopes, ScopeFreeBusy) && slices.Contains(t.Scopes, ScopeCalendarList)
}

// Info is one calendar in the person's list, under the name they gave it.
type Info struct {
	ID, Name string
	Primary  bool
}

// Event is a session in the app's calendar. ID is ours: 5 to 1024 characters of a-v and 0-9.
type Event struct {
	ID, Title  string
	Start, End time.Time
	TimeZone   string
}

// Busy is a span of time the person is not free.
type Busy struct {
	Start, End time.Time
}
