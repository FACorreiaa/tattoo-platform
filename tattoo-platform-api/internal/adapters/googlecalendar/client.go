// Package googlecalendar is the calendars.Calendar port on Google Calendar's API v3 and
// Google's OAuth endpoints, in plain net/http.
//
// Nothing Google sends, and nothing that identifies a person, reaches an error: a lost
// request's own error holds the address, and so the calendar's id. The package logs nothing.
package googlecalendar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"tt-platform-api/internal/features/calendars"
	"tt-platform-api/internal/platform/vendorapi"
)

const (
	authorizeURL = "https://accounts.google.com/o/oauth2/v2/auth"
	exchangeURL  = "https://oauth2.googleapis.com/token"
	revokeURL    = "https://oauth2.googleapis.com/revoke"
	apiURL       = "https://www.googleapis.com/calendar/v3"

	// requestTimeout bounds one request, the reading of its answer included.
	requestTimeout = 10 * time.Second
	// maxAnswer bounds how much of an answer is read.
	maxAnswer = 8 << 20

	defaultRetryAfter = time.Minute
	minRetryAfter     = time.Second
	maxRetryAfter     = 15 * time.Minute

	// pageSize is the most calendarList.list gives at once.
	pageSize = "250"
	// maxPages is our own limit, so that a list that never ends does not hold a worker.
	maxPages = 20
	// maxFreeBusyIDs is the most calendars one freebusy.query may expand to.
	maxFreeBusyIDs = 50
	// maxFreeBusyRange is our own limit: Google documents none.
	maxFreeBusyRange = 30 * 24 * time.Hour
)

// Codes of the PermanentErrors this package returns.
const (
	codeBadRequest   = "bad_request"
	codeForbidden    = "forbidden"
	codeNotFound     = "not_found"
	codeRefused      = "request_refused"
	codeOAuthRefused = "oauth_refused"
	// codeNoPermission is about the grant and codeAPIOff about the app's project at Google:
	// neither says anything of the calendar.
	codeNoPermission = "insufficient_permissions"
	codeAPIOff       = "api_not_enabled"
	// codeEventGone: an event whose id is taken, and which is not there to update.
	codeEventGone = "event_gone"
	// codeBadAnswer: Google said yes, and what came with it makes no sense.
	codeBadAnswer = "bad_answer"
)

// Config is the app's client at Google.
type Config struct {
	ClientID     string
	ClientSecret string
	Transport    http.RoundTripper // default http.DefaultTransport; tests pass a stub
}

// Client is a calendars.Calendar, safe for concurrent use.
type Client struct {
	id, secret string
	http       *http.Client
}

var _ calendars.Calendar = (*Client)(nil)

// New returns a Client. It sends nothing.
func New(cfg Config) *Client {
	return &Client{id: cfg.ClientID, secret: cfg.ClientSecret, http: &http.Client{
		Transport: cfg.Transport,
		Timeout:   requestTimeout,
		// Following a redirect could hand the token or the client secret to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// AuthorizeURL asks for offline access with prompt=consent, without which Google gives no
// refresh token to someone who connects again.
func (c *Client) AuthorizeURL(state, redirectURL string) string {
	return authorizeURL + "?" + url.Values{
		"client_id":     {c.id},
		"redirect_uri":  {redirectURL},
		"response_type": {"code"},
		"scope":         {strings.Join([]string{calendars.ScopeAppCalendars, calendars.ScopeCalendarList, calendars.ScopeFreeBusy}, " ")},
		"state":         {state},
		"access_type":   {"offline"},
		"prompt":        {"consent"},
	}.Encode()
}

// Exchange turns a code into a token.
func (c *Client) Exchange(ctx context.Context, code, redirectURL string) (calendars.Token, error) {
	t, err := c.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURL}})
	if err == nil && t.Refresh == "" {
		err = vendorapi.ErrReconnect
	}
	if err != nil {
		return calendars.Token{}, fmt.Errorf("googlecalendar: exchange: %w", err)
	}
	return t, nil
}

// Refresh renews t.
func (c *Client) Refresh(ctx context.Context, t calendars.Token) (calendars.Token, error) {
	fresh, err := c.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.Refresh}})
	if err != nil {
		return calendars.Token{}, fmt.Errorf("googlecalendar: refresh: %w", err)
	}
	if fresh.Refresh == "" {
		fresh.Refresh = t.Refresh
	}
	if len(fresh.Scopes) == 0 {
		fresh.Scopes = t.Scopes
	}
	return fresh, nil
}

// token asks the token endpoint, as the app.
func (c *Client) token(ctx context.Context, form url.Values) (calendars.Token, error) {
	form.Set("client_id", c.id)
	form.Set("client_secret", c.secret)
	a, err := c.postForm(ctx, exchangeURL, form)
	if err != nil {
		return calendars.Token{}, err
	}
	if !a.ok() {
		var refusal struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(a.body, &refusal) == nil && refusal.Error == "invalid_grant" {
			return calendars.Token{}, vendorapi.ErrReconnect
		}
		return calendars.Token{}, &vendorapi.PermanentError{Code: codeOAuthRefused}
	}
	var in struct {
		Access    string `json:"access_token"`
		Refresh   string `json:"refresh_token"`
		ExpiresIn int64  `json:"expires_in"`
		Scope     string `json:"scope"`
	}
	if json.Unmarshal(a.body, &in) != nil || in.Access == "" {
		return calendars.Token{}, &vendorapi.PermanentError{Code: codeBadAnswer}
	}
	t := calendars.Token{Access: in.Access, Refresh: in.Refresh, Scopes: strings.Fields(in.Scope)}
	if in.ExpiresIn > 0 {
		t.ExpiresAt = time.Now().Add(time.Duration(in.ExpiresIn) * time.Second)
	}
	return t, nil
}

// Revoke ends the grant. What Google answers for one already revoked is not in its docs, so
// any 400 counts as that.
func (c *Client) Revoke(ctx context.Context, t calendars.Token) error {
	a, err := c.postForm(ctx, revokeURL, url.Values{"token": {t.Refresh}})
	if err == nil && !a.ok() && a.status != http.StatusBadRequest {
		err = &vendorapi.PermanentError{Code: codeOAuthRefused}
	}
	if err != nil {
		return fmt.Errorf("googlecalendar: revoke: %w", err)
	}
	return nil
}

// ListCalendars reads every page of the list. One that goes past maxPages, or comes back to
// a page already read, is an error, never half a list.
func (c *Client) ListCalendars(ctx context.Context, t calendars.Token) ([]calendars.Info, error) {
	var out []calendars.Info
	query := url.Values{"maxResults": {pageSize}}
	seen := map[string]bool{}
	for range maxPages {
		var page struct {
			Next  string `json:"nextPageToken"`
			Items []struct {
				ID       string `json:"id"`
				Summary  string `json:"summary"`
				Override string `json:"summaryOverride"` // the person's own name for it
				Primary  bool   `json:"primary"`
			} `json:"items"`
		}
		if err := c.api(ctx, t, http.MethodGet, "/users/me/calendarList?"+query.Encode(), nil, &page); err != nil {
			return nil, fmt.Errorf("googlecalendar: list calendars: %w", err)
		}
		for _, item := range page.Items {
			name := item.Override
			if name == "" {
				name = item.Summary
			}
			out = append(out, calendars.Info{ID: item.ID, Name: name, Primary: item.Primary})
		}
		if page.Next == "" {
			return out, nil
		}
		if seen[page.Next] {
			break
		}
		seen[page.Next] = true
		query.Set("pageToken", page.Next)
	}
	return nil, fmt.Errorf("googlecalendar: list calendars: no last page: %w", &vendorapi.PermanentError{Code: codeBadAnswer})
}

// CreateCalendar makes a calendar the app may write to.
func (c *Client) CreateCalendar(ctx context.Context, t calendars.Token, name, timeZone string) (string, error) {
	in := struct {
		Summary  string `json:"summary"`
		TimeZone string `json:"timeZone"`
	}{name, timeZone}
	var made struct {
		ID string `json:"id"`
	}
	err := c.api(ctx, t, http.MethodPost, "/calendars", in, &made)
	if err == nil && made.ID == "" {
		err = &vendorapi.PermanentError{Code: codeBadAnswer}
	}
	if err != nil {
		return "", fmt.Errorf("googlecalendar: create calendar: %w", err)
	}
	return made.ID, nil
}

type eventTime struct {
	DateTime string `json:"dateTime"`
	TimeZone string `json:"timeZone"`
}

// event is all that Google is told of a session.
type event struct {
	ID      string    `json:"id"`
	Summary string    `json:"summary"`
	Start   eventTime `json:"start"`
	End     eventTime `json:"end"`
	Status  string    `json:"status"`
}

// PutEvent inserts e. When its id is taken, by an earlier try or by an event since deleted,
// it updates that one instead. Status confirmed is there to bring a deleted one back, which
// Google's docs neither promise nor rule out. A taken id also shows that the calendar is
// there, so a 404 on the update is about the event.
func (c *Client) PutEvent(ctx context.Context, t calendars.Token, calendarID string, e calendars.Event) error {
	in := event{
		ID: e.ID, Summary: e.Title, Status: "confirmed",
		Start: eventTime{e.Start.UTC().Format(time.RFC3339), e.TimeZone},
		End:   eventTime{e.End.UTC().Format(time.RFC3339), e.TimeZone},
	}
	path := eventsPath(calendarID)
	err := c.api(ctx, t, http.MethodPost, path, in, nil)
	taken := refusedWith(err) == http.StatusConflict
	if taken {
		err = c.api(ctx, t, http.MethodPut, path+"/"+url.PathEscape(e.ID), in, nil)
	}
	switch {
	case taken && refusedWith(err) == http.StatusNotFound:
		err = &vendorapi.PermanentError{Code: codeEventGone}
	case calendarRefused(err):
		err = calendars.ErrCalendarGone
	}
	if err != nil {
		return fmt.Errorf("googlecalendar: put event: %w", err)
	}
	return nil
}

// DeleteEvent deletes an event of the app's calendar.
func (c *Client) DeleteEvent(ctx context.Context, t calendars.Token, calendarID, eventID string) error {
	err := c.api(ctx, t, http.MethodDelete, eventsPath(calendarID)+"/"+url.PathEscape(eventID), nil, nil)
	if err == nil || refusedWith(err) == http.StatusGone || calendarRefused(err) {
		return nil
	}
	return fmt.Errorf("googlecalendar: delete event: %w", err)
}

func eventsPath(calendarID string) string {
	return "/calendars/" + url.PathEscape(calendarID) + "/events"
}

// FreeBusy asks for at most maxFreeBusyIDs calendars and maxFreeBusyRange at a time, and
// joins the answers. Any call that fails fails it whole.
func (c *Client) FreeBusy(ctx context.Context, t calendars.Token, calendarIDs []string, from, to time.Time) (busy []calendars.Busy, failed []string, err error) {
	if !from.Before(to) {
		return nil, nil, nil
	}
	var asked, readable []string
	for _, id := range calendarIDs {
		if !slices.Contains(asked, id) {
			asked = append(asked, id)
			if id != "primary" { // never sent: the port takes real ids only
				readable = append(readable, id)
			}
		}
	}
	spans := map[string][]calendars.Busy{}
	unread := map[string]bool{"primary": true}
	for ids := range slices.Chunk(readable, maxFreeBusyIDs) {
		for start := from; start.Before(to); start = start.Add(maxFreeBusyRange) {
			end := start.Add(maxFreeBusyRange)
			if end.After(to) {
				end = to
			}
			if err := c.freeBusy(ctx, t, ids, start, end, spans, unread); err != nil {
				return nil, nil, fmt.Errorf("googlecalendar: free busy: %w", err)
			}
		}
	}
	for _, id := range asked {
		if unread[id] {
			failed = append(failed, id)
		} else {
			busy = append(busy, spans[id]...)
		}
	}
	return merge(busy), failed, nil
}

// freeBusy makes one call, adding to spans, and to unread the calendars Google could not
// read: they carry an error inside the 200, or are missing from it.
func (c *Client) freeBusy(ctx context.Context, t calendars.Token, ids []string, from, to time.Time, spans map[string][]calendars.Busy, unread map[string]bool) error {
	type item struct {
		ID string `json:"id"`
	}
	in := struct {
		TimeMin      string `json:"timeMin"`
		TimeMax      string `json:"timeMax"`
		ExpansionMax int    `json:"calendarExpansionMax"`
		Items        []item `json:"items"`
	}{from.UTC().Format(time.RFC3339Nano), to.UTC().Format(time.RFC3339Nano), maxFreeBusyIDs, nil}
	for _, id := range ids {
		in.Items = append(in.Items, item{id})
	}
	var out struct {
		Calendars map[string]struct {
			Errors []json.RawMessage `json:"errors"`
			Busy   []struct {
				Start time.Time `json:"start"`
				End   time.Time `json:"end"`
			} `json:"busy"`
		} `json:"calendars"`
	}
	if err := c.api(ctx, t, http.MethodPost, "/freeBusy", in, &out); err != nil {
		return err
	}
	for _, id := range ids {
		answered, ok := out.Calendars[id]
		if !ok || len(answered.Errors) > 0 {
			unread[id] = true
			continue
		}
		for _, b := range answered.Busy {
			spans[id] = append(spans[id], calendars.Busy{Start: b.Start, End: b.End})
		}
	}
	return nil
}

// merge sorts spans and joins those that touch or overlap.
func merge(spans []calendars.Busy) []calendars.Busy {
	slices.SortFunc(spans, func(a, b calendars.Busy) int { return a.Start.Compare(b.Start) })
	var out []calendars.Busy
	for _, s := range spans {
		if n := len(out); n > 0 && !s.Start.After(out[n-1].End) {
			if s.End.After(out[n-1].End) {
				out[n-1].End = s.End
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

// apiRefusal is a PermanentError from the Calendar API, with the status PutEvent and
// DeleteEvent need to read it otherwise.
type apiRefusal struct {
	status int
	err    *vendorapi.PermanentError
}

func (e *apiRefusal) Error() string { return fmt.Sprintf("answered %d: %v", e.status, e.err) }
func (e *apiRefusal) Unwrap() []error {
	if refused(e.status) {
		return []error{vendorapi.ErrRefused, e.err}
	}
	return []error{e.err}
}

// refused reports whether Google's answer with this status says that it did nothing. A 408 is
// about a request it may have, and a 5xx says nothing of what was done.
func refused(status int) bool {
	return status >= 400 && status <= 499 && status != http.StatusRequestTimeout
}

// refusedWith returns the status of an apiRefusal, or 0.
func refusedWith(err error) int {
	var r *apiRefusal
	if errors.As(err, &r) {
		return r.status
	}
	return 0
}

// calendarRefused reports whether err says the calendar is not there, or not the app's: a
// 404, or a 403 that api found to be about nothing else.
func calendarRefused(err error) bool {
	var r *apiRefusal
	return errors.As(err, &r) && (r.status == http.StatusNotFound || r.err.Code == codeForbidden)
}

// api calls the Calendar API with in as JSON, and decodes the answer into out unless it is
// nil. A 401 is ErrTokenExpired: the caller refreshes, so that the new token is saved.
func (c *Client) api(ctx context.Context, t calendars.Token, method, path string, in, out any) error {
	var body []byte
	contentType := ""
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return &vendorapi.PermanentError{Code: codeBadRequest}
		}
		contentType = "application/json"
	}
	a, err := c.do(ctx, method, apiURL+path, contentType, t.Access, body, out != nil)
	if err != nil {
		return err
	}
	switch {
	case a.ok():
		if out != nil && json.Unmarshal(a.body, out) != nil {
			return &vendorapi.PermanentError{Code: codeBadAnswer}
		}
		return nil
	case a.status == http.StatusUnauthorized:
		return calendars.ErrTokenExpired
	}
	code := codeRefused
	switch a.status {
	case http.StatusBadRequest:
		code = codeBadRequest
	case http.StatusForbidden:
		reasons := a.reasons()
		switch {
		case len(reasons) == 0:
			// Neither proof that the calendar is gone nor a refusal for good.
			return fmt.Errorf("answered 403 without a reason: %w: %w", vendorapi.ErrRefused, &vendorapi.RetryAfterError{After: maxRetryAfter})
		case slices.ContainsFunc(reasons, isRateLimit):
			return a.retry()
		case slices.Contains(reasons, "insufficientPermissions"):
			code = codeNoPermission
		case slices.Contains(reasons, "accessNotConfigured"):
			code = codeAPIOff
		default:
			code = codeForbidden
		}
	case http.StatusNotFound:
		code = codeNotFound
	}
	return &apiRefusal{status: a.status, err: &vendorapi.PermanentError{Code: code}}
}

func isRateLimit(reason string) bool {
	return reason == "rateLimitExceeded" || reason == "userRateLimitExceeded" || reason == "quotaExceeded"
}

func (c *Client) postForm(ctx context.Context, address string, form url.Values) (answer, error) {
	return c.do(ctx, http.MethodPost, address, "application/x-www-form-urlencoded", "", []byte(form.Encode()), true)
}

// answer is what Google said, but for the failures do already turned into an error.
type answer struct {
	status     int
	retryAfter string
	body       []byte
}

func (a answer) ok() bool { return a.status >= 200 && a.status <= 299 }

// reasons are the reasons in an error answer of the Calendar API.
func (a answer) reasons() []string {
	var in struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	if json.Unmarshal(a.body, &in) != nil {
		return nil
	}
	var out []string
	for _, e := range in.Error.Errors {
		if e.Reason != "" {
			out = append(out, e.Reason)
		}
	}
	return out
}

// retry is the answer as a RetryAfterError, with its Retry-After, seconds or a date, kept
// within minRetryAfter and maxRetryAfter. Without one that can be read it is defaultRetryAfter.
func (a answer) retry() error {
	wait := defaultRetryAfter
	v := strings.TrimSpace(a.retryAfter)
	if secs, err := strconv.ParseInt(v, 10, 64); err == nil && secs >= 0 {
		wait = time.Duration(min(secs, int64(maxRetryAfter/time.Second))) * time.Second
	} else if at, err := http.ParseTime(v); err == nil {
		wait = time.Until(at)
	}
	err := &vendorapi.RetryAfterError{After: min(max(wait, minRetryAfter), maxRetryAfter)}
	if refused(a.status) {
		return fmt.Errorf("answered %d: %w: %w", a.status, vendorapi.ErrRefused, err)
	}
	return fmt.Errorf("answered %d: %w", a.status, err)
}

// do sends one request. No answer, half an answer, a 408, a 429 and any 5xx are a
// RetryAfterError. The error http.Client gives is dropped: it holds the address. readBody
// false leaves the body of a success unread, so that one cut short is still a success.
func (c *Client) do(ctx context.Context, method, address, contentType, bearer string, body []byte, readBody bool) (answer, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return answer{}, &vendorapi.PermanentError{Code: codeBadRequest}
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return answer{}, fmt.Errorf("no answer: %w", &vendorapi.RetryAfterError{After: defaultRetryAfter})
	}
	defer resp.Body.Close()
	a := answer{status: resp.StatusCode, retryAfter: resp.Header.Get("Retry-After")}
	if a.status == http.StatusRequestTimeout || a.status == http.StatusTooManyRequests || a.status >= 500 {
		return answer{}, a.retry()
	}
	if a.ok() && !readBody {
		return a, nil
	}
	if a.body, err = io.ReadAll(io.LimitReader(resp.Body, maxAnswer)); err != nil {
		return answer{}, fmt.Errorf("half an answer: %w", &vendorapi.RetryAfterError{After: defaultRetryAfter})
	}
	return a, nil
}
