// Package instagram is the social.SocialPublisher port on the Instagram API with Instagram
// Login, in plain net/http. It works for professional accounts, Business or Creator. The id and
// secret are the Instagram app's, from the Meta app's "API setup with Instagram login", and not
// the Meta app's own.
//
// Ported from Postitheka's publisher. Checked on 2026-12-25 against
// https://developers.facebook.com/documentation/instagram-platform/content-publishing.md,
// .../instagram-api-with-instagram-login/business-login.md and .../get-started.md, and the
// references of ig-user/media, media_publish, ig-container and error-codes.
//
// Nothing Instagram sends reaches an error. Its tokens and the app's secret travel in addresses,
// and a lost request's own error holds the address, so that error is dropped. The package logs
// nothing.
package instagram

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"tt-platform-api/internal/features/social"
	"tt-platform-api/internal/platform/vendorapi"
)

const (
	authorizeURL = "https://www.instagram.com/oauth/authorize"
	exchangeURL  = "https://api.instagram.com/oauth/access_token"
	graphURL     = "https://graph.instagram.com"
	apiURL       = graphURL + "/v27.0"

	// requestTimeout bounds one request, the reading of its answer included. Instagram
	// fetches the image while it makes a container.
	requestTimeout = 30 * time.Second
	// maxAnswer bounds how much of an answer is read.
	maxAnswer = 1 << 20

	defaultRetryAfter = time.Minute
	minRetryAfter     = time.Second
	maxRetryAfter     = time.Hour
	// limitRetryAfter is the wait after a rate limit or the account's posts of a day. Both
	// windows move, and Instagram does not say when there is room.
	limitRetryAfter = time.Hour

	// tokenLifetime is the documented one, for an answer that leaves it out.
	tokenLifetime = 60 * 24 * time.Hour
	// maxAlt is the most Instagram takes of an image's description.
	maxAlt = 1000
)

// Codes of the PermanentErrors this package returns, beside the port's.
const (
	codeRefused      = "request_refused"
	codeOAuthRefused = "oauth_refused"
	// codeBadAnswer: Instagram said yes, and what came with it makes no sense.
	codeBadAnswer = "bad_answer"
)

// Config is the app at Instagram.
type Config struct {
	AppID     string
	AppSecret string
	Transport http.RoundTripper // default http.DefaultTransport; tests pass a stub
}

// Client is a social.SocialPublisher, safe for concurrent use.
type Client struct {
	id, secret string
	http       *http.Client
}

var _ social.SocialPublisher = (*Client)(nil)

// New returns a Client. It sends nothing.
func New(cfg Config) *Client {
	return &Client{id: cfg.AppID, secret: cfg.AppSecret, http: &http.Client{
		Transport: cfg.Transport,
		Timeout:   requestTimeout,
		// Following a redirect could hand the token or the app's secret to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// AuthorizeURL is Instagram's own sign-in, with no Facebook Page involved.
func (c *Client) AuthorizeURL(state, redirectURL string) string {
	return authorizeURL + "?" + url.Values{
		"client_id":     {c.id},
		"redirect_uri":  {redirectURL},
		"response_type": {"code"},
		"scope":         {social.ScopeBasic + "," + social.ScopePublish},
		"state":         {state},
	}.Encode()
}

// Exchange turns a code into a token of an hour, that into one of 60 days, and asks whose it is.
func (c *Client) Exchange(ctx context.Context, code, redirectURL string) (social.Account, error) {
	short, err := c.shortToken(ctx, code, redirectURL)
	if err != nil {
		return social.Account{}, fmt.Errorf("instagram: exchange: %w", err)
	}
	tok, err := c.longToken(ctx, "/access_token", url.Values{
		"grant_type": {"ig_exchange_token"}, "client_secret": {c.secret}, "access_token": {short.Access},
	})
	if err != nil {
		return social.Account{}, fmt.Errorf("instagram: exchange for a long-lived token: %w", err)
	}
	tok.Scopes = short.Scopes
	a, err := c.account(ctx, tok)
	if err != nil {
		return social.Account{}, fmt.Errorf("instagram: account: %w", err)
	}
	return a, nil
}

// shortToken reads both the documented answer, a list of one in "data", and the object alone,
// which the endpoint has given too. Its user_id is the app's own id for the person, not the
// account's, and is left alone.
func (c *Client) shortToken(ctx context.Context, code, redirectURL string) (social.Token, error) {
	a, err := c.post(ctx, exchangeURL, "", url.Values{
		"client_id": {c.id}, "client_secret": {c.secret}, "grant_type": {"authorization_code"},
		"redirect_uri": {redirectURL}, "code": {strings.TrimSuffix(code, "#_")},
	})
	if err != nil {
		return social.Token{}, err
	}
	if !a.ok() {
		if a.status == http.StatusBadRequest {
			return social.Token{}, vendorapi.ErrReconnect
		}
		return social.Token{}, a.refusal(codeOAuthRefused)
	}
	type grant struct {
		Access      string      `json:"access_token"`
		Permissions permissions `json:"permissions"`
	}
	got, ok := one[grant](a.body, func(g grant) bool { return g.Access != "" })
	if !ok {
		return social.Token{}, &vendorapi.PermanentError{Code: codeBadAnswer}
	}
	return social.Token{Access: got.Access, Scopes: got.Permissions}, nil
}

// permissions reads a comma-separated text, as documented, or a list.
type permissions []string

func (p *permissions) UnmarshalJSON(raw []byte) error {
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		*p = list
		return nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return err
	}
	*p = strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' })
	return nil
}

// one is the answer body holds, as an object or as a list of one in "data".
func one[T any](body []byte, valid func(T) bool) (T, bool) {
	var direct T
	if json.Unmarshal(body, &direct) == nil && valid(direct) {
		return direct, true
	}
	var wrapped struct {
		Data []T `json:"data"`
	}
	if json.Unmarshal(body, &wrapped) == nil && len(wrapped.Data) > 0 && valid(wrapped.Data[0]) {
		return wrapped.Data[0], true
	}
	return direct, false
}

// longToken asks for a token of 60 days, by exchange or refresh; both answer alike.
func (c *Client) longToken(ctx context.Context, path string, query url.Values) (social.Token, error) {
	var in struct {
		Access    string `json:"access_token"`
		ExpiresIn int64  `json:"expires_in"`
	}
	if err := c.get(ctx, graphURL+path, query, &in); err != nil {
		return social.Token{}, err
	}
	if in.Access == "" {
		return social.Token{}, &vendorapi.PermanentError{Code: codeBadAnswer}
	}
	now, lasts := time.Now(), tokenLifetime
	if in.ExpiresIn > 0 {
		lasts = time.Duration(in.ExpiresIn) * time.Second
	}
	return social.Token{Access: in.Access, IssuedAt: now, ExpiresAt: now.Add(lasts)}, nil
}

// account asks whose token it is. user_id is the professional account's id, which posts are made
// under; id is another one, the app's own for the person.
func (c *Client) account(ctx context.Context, t social.Token) (social.Account, error) {
	var raw json.RawMessage
	if err := c.get(ctx, apiURL+"/me", url.Values{"fields": {"user_id,username"}, "access_token": {t.Access}}, &raw); err != nil {
		return social.Account{}, err
	}
	type profile struct {
		UserID   json.Number `json:"user_id"` // a text or a number
		Username string      `json:"username"`
	}
	me, ok := one[profile](raw, func(p profile) bool { return p.UserID != "" })
	if !ok {
		return social.Account{}, &vendorapi.PermanentError{Code: codeBadAnswer}
	}
	return social.Account{UserID: me.UserID.String(), Username: me.Username, Token: t}, nil
}

// Refresh renews t.
func (c *Client) Refresh(ctx context.Context, t social.Token) (social.Token, error) {
	fresh, err := c.longToken(ctx, "/refresh_access_token", url.Values{"grant_type": {"ig_refresh_token"}, "access_token": {t.Access}})
	if err != nil {
		return social.Token{}, fmt.Errorf("instagram: refresh: %w", err)
	}
	fresh.Scopes = t.Scopes
	return fresh, nil
}

// CreateContainer makes the container of one image, or one for each image of a carousel and then
// the carousel's. The caption goes on the carousel alone: Instagram takes none on its items. When
// it says that an item is not ready for the carousel, all of them are made again next time; what
// is left over expires in a day.
func (c *Client) CreateContainer(ctx context.Context, a social.Account, p social.Post) (string, error) {
	var (
		id  string
		err error
	)
	switch n := len(p.Images); {
	case n == 0 || n > social.MaxImages:
		err = fmt.Errorf("%w: %w", vendorapi.ErrRefused, &vendorapi.PermanentError{Code: codeRefused})
	case n == 1:
		form := imageForm(p.Images[0])
		form.Set("caption", p.Caption)
		id, err = c.container(ctx, a, form)
	default:
		items := make([]string, 0, n)
		for _, image := range p.Images {
			form := imageForm(image)
			form.Set("is_carousel_item", "true")
			if id, err = c.container(ctx, a, form); err != nil {
				return "", fmt.Errorf("instagram: create carousel item: %w", err)
			}
			items = append(items, id)
		}
		id, err = c.container(ctx, a, url.Values{
			"media_type": {"CAROUSEL"}, "children": {strings.Join(items, ",")}, "caption": {p.Caption},
		})
	}
	if err != nil {
		return "", fmt.Errorf("instagram: create container: %w", err)
	}
	return id, nil
}

func imageForm(i social.Image) url.Values {
	form := url.Values{"image_url": {i.URL}}
	if alt := []rune(i.Alt); len(alt) > 0 {
		form.Set("alt_text", string(alt[:min(len(alt), maxAlt)]))
	}
	return form
}

func (c *Client) container(ctx context.Context, a social.Account, form url.Values) (string, error) {
	return c.make(ctx, a, "/media", form)
}

// make posts form under the account and returns the id of what came of it.
func (c *Client) make(ctx context.Context, a social.Account, path string, form url.Values) (string, error) {
	ans, err := c.post(ctx, apiURL+"/"+url.PathEscape(a.UserID)+path, a.Token.Access, form)
	if err != nil {
		return "", err
	}
	if !ans.ok() {
		return "", ans.graphError()
	}
	var made struct {
		ID json.Number `json:"id"`
	}
	if json.Unmarshal(ans.body, &made) != nil || made.ID == "" {
		// Something was made, and nobody knows what.
		return "", fmt.Errorf("an answer without an id: %w", &vendorapi.RetryAfterError{After: defaultRetryAfter})
	}
	return made.ID.String(), nil
}

// ContainerStatus reads a container's status_code.
func (c *Client) ContainerStatus(ctx context.Context, a social.Account, containerID string) (social.Status, error) {
	var in struct {
		Code string `json:"status_code"`
	}
	if err := c.read(ctx, a, containerID, "status_code", &in); err != nil {
		return "", fmt.Errorf("instagram: container status: %w", err)
	}
	switch in.Code {
	case "IN_PROGRESS":
		return social.StatusInProgress, nil
	case "FINISHED":
		return social.StatusFinished, nil
	case "PUBLISHED":
		return social.StatusPublished, nil
	case "ERROR":
		return social.StatusError, nil
	case "EXPIRED":
		return social.StatusExpired, nil
	}
	return "", fmt.Errorf("instagram: container status: %w", &vendorapi.PermanentError{Code: codeBadAnswer})
}

// Publish publishes a container.
func (c *Client) Publish(ctx context.Context, a social.Account, containerID string) (string, error) {
	id, err := c.make(ctx, a, "/media_publish", url.Values{"creation_id": {containerID}})
	if err != nil {
		return "", fmt.Errorf("instagram: publish: %w", err)
	}
	return id, nil
}

// Permalink reads the address of a published post. Only one at Instagram counts: it ends up as a
// link in the console.
func (c *Client) Permalink(ctx context.Context, a social.Account, mediaID string) (string, error) {
	var in struct {
		Permalink string `json:"permalink"`
	}
	err := c.read(ctx, a, mediaID, "permalink", &in)
	if err == nil && !strings.HasPrefix(in.Permalink, "https://www.instagram.com/") {
		err = &vendorapi.PermanentError{Code: codeBadAnswer}
	}
	if err != nil {
		return "", fmt.Errorf("instagram: permalink: %w", err)
	}
	return in.Permalink, nil
}

func (c *Client) read(ctx context.Context, a social.Account, id, field string, out any) error {
	return c.get(ctx, apiURL+"/"+url.PathEscape(id), url.Values{"fields": {field}, "access_token": {a.Token.Access}}, out)
}

// get reads a graph address into out.
func (c *Client) get(ctx context.Context, address string, query url.Values, out any) error {
	a, err := c.do(ctx, http.MethodGet, address+"?"+query.Encode(), "", nil)
	switch {
	case err != nil:
		return err
	case !a.ok():
		return a.graphError()
	case json.Unmarshal(a.body, out) != nil:
		return &vendorapi.PermanentError{Code: codeBadAnswer}
	}
	return nil
}

func (c *Client) post(ctx context.Context, address, bearer string, form url.Values) (answer, error) {
	return c.do(ctx, http.MethodPost, address, bearer, form)
}

// answer is what Instagram said, but for the failures do already turned into an error.
type answer struct {
	status     int
	retryAfter string
	body       []byte
}

func (a answer) ok() bool { return a.status >= 200 && a.status <= 299 }

// refusal is a clear no, for good.
func (a answer) refusal(code string) error {
	return fmt.Errorf("answered %d: %w: %w", a.status, vendorapi.ErrRefused, &vendorapi.PermanentError{Code: code})
}

// later is a clear no, for now.
func (a answer) later(after time.Duration) error {
	return fmt.Errorf("answered %d: %w: %w", a.status, vendorapi.ErrRefused, &vendorapi.RetryAfterError{After: after})
}

// Subcodes of the error-codes reference that say what a failure means where its code does not.
const (
	subFetchFailed   = 2207052 // it could not fetch the image from our address
	subTimeout       = 2207003 // nor in time
	subDailyLimit    = 2207042
	subContainerGone = 2207008 // "does not exist or has been expired"; try again in 30 seconds to 2 minutes
	subNotReady      = 2207027
	subSpam          = 2207051 // Instagram restricts what the account does
	subRestricted    = 2207050
	subTooLarge      = 2207004
	subFormat        = 2207005
	subAspect        = 2207009
	subCaption       = 2207010
	subTags          = 2207040 // too many @ tags
)

// graphError reads the error of a 4xx. All of them say that nothing was done.
func (a answer) graphError() error {
	var in struct {
		Error struct {
			Code    int `json:"code"`
			Subcode int `json:"error_subcode"`
		} `json:"error"`
	}
	_ = json.Unmarshal(a.body, &in) // without a body it can read, the status alone decides
	switch in.Error.Subcode {
	case subDailyLimit:
		return a.later(limitRetryAfter)
	case subContainerGone, subNotReady, subTimeout:
		return a.later(defaultRetryAfter)
	case subSpam, subRestricted:
		return a.refusal(social.CodeRestricted)
	case subCaption, subTags:
		return a.refusal(social.CodeCaption)
	case subFetchFailed, subTooLarge, subFormat, subAspect:
		return a.refusal(social.CodePhoto)
	}
	switch code := in.Error.Code; {
	case code == 190 || a.status == http.StatusUnauthorized:
		return vendorapi.ErrReconnect
	case code == 4, code == 9, code == 17, code == 32, code == 613:
		return a.later(limitRetryAfter)
	case code == 1, code == 2, code == -1, code == -2: // Instagram's own trouble
		return fmt.Errorf("answered %d: %w", a.status, &vendorapi.RetryAfterError{After: defaultRetryAfter})
	case code == 10, code >= 200 && code <= 299:
		return a.refusal(social.CodeNoPermission)
	}
	return a.refusal(codeRefused)
}

// do sends one request, with form as its body unless it is nil. No answer, half an answer, a 408,
// a 429 and any 5xx are a RetryAfterError. The error http.Client gives is dropped: it holds the
// address, and that the token.
func (c *Client) do(ctx context.Context, method, address, bearer string, form url.Values) (answer, error) {
	req, err := http.NewRequestWithContext(ctx, method, address, strings.NewReader(form.Encode()))
	if err != nil {
		return answer{}, &vendorapi.PermanentError{Code: codeRefused}
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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
	switch {
	case a.status == http.StatusTooManyRequests:
		return answer{}, a.later(a.wait(limitRetryAfter))
	case a.status == http.StatusRequestTimeout, a.status >= 500:
		return answer{}, fmt.Errorf("answered %d: %w", a.status, &vendorapi.RetryAfterError{After: a.wait(defaultRetryAfter)})
	}
	if a.body, err = io.ReadAll(io.LimitReader(resp.Body, maxAnswer)); err != nil {
		return answer{}, fmt.Errorf("half an answer: %w", &vendorapi.RetryAfterError{After: defaultRetryAfter})
	}
	return a, nil
}

// wait is the answer's Retry-After in seconds, kept within minRetryAfter and maxRetryAfter, or
// otherwise when it has none that can be read.
func (a answer) wait(otherwise time.Duration) time.Duration {
	secs, err := strconv.ParseInt(strings.TrimSpace(a.retryAfter), 10, 64)
	if err != nil || secs < 0 {
		return otherwise
	}
	return max(time.Duration(min(secs, int64(maxRetryAfter/time.Second)))*time.Second, minRetryAfter)
}
