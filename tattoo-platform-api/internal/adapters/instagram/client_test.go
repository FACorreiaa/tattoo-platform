package instagram_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"tt-platform-api/internal/adapters/instagram"
	"tt-platform-api/internal/features/social"
	"tt-platform-api/internal/features/social/socialtest"
	"tt-platform-api/internal/platform/vendorapi"
)

const accountID = "17841400000000001"

// roundTrip is a transport that never leaves the process.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newClient(rt http.RoundTripper) *instagram.Client {
	return instagram.New(instagram.Config{AppID: "app-id", AppSecret: "SECRET-app", Transport: rt})
}

func serve(h http.HandlerFunc) roundTrip {
	return func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		h(rec, r)
		return rec.Result(), nil
	}
}

func answer(status int, body string) roundTrip {
	return serve(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})
}

func refusal(code, subcode int) string {
	return fmt.Sprintf(`{"error":{"message":"words of Instagram's","type":"OAuthException","code":%d,"error_subcode":%d,"error_user_msg":"more words"}}`, code, subcode)
}

type container struct {
	form   url.Values
	status string
}

// platform is a stand-in for the parts of Instagram the adapter uses.
type platform struct {
	t          *testing.T
	mux        *http.ServeMux
	n          int
	tokens     map[string]bool // the long-lived ones that work
	aged       bool
	slow       bool
	containers map[string]*container
	published  []string // container ids
	bare       bool     // answers without the "data" list around them
}

func newPlatform(t *testing.T) *platform {
	p := &platform{t: t, mux: http.NewServeMux(), n: 17900000000000000, tokens: map[string]bool{}, containers: map[string]*container{}}
	p.mux.HandleFunc("/", func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("a request Instagram has no answer for: %s %s", r.Method, r.URL)
	})
	p.mux.HandleFunc("POST api.instagram.com/oauth/access_token", p.exchange)
	p.mux.HandleFunc("GET graph.instagram.com/access_token", p.long)
	p.mux.HandleFunc("GET graph.instagram.com/refresh_access_token", p.refresh)
	p.mux.HandleFunc("GET graph.instagram.com/v27.0/me", p.signedIn(p.me))
	p.mux.HandleFunc("POST graph.instagram.com/v27.0/"+accountID+"/media", p.signedIn(p.create))
	p.mux.HandleFunc("POST graph.instagram.com/v27.0/"+accountID+"/media_publish", p.signedIn(p.publish))
	p.mux.HandleFunc("GET graph.instagram.com/v27.0/{id}", p.signedIn(p.read))
	return p
}

func (p *platform) wrap(w http.ResponseWriter, v any) {
	if !p.bare {
		v = map[string]any{"data": []any{v}}
	}
	_ = json.NewEncoder(w).Encode(v)
}

func (p *platform) refuse(w http.ResponseWriter, code, subcode int) {
	w.WriteHeader(http.StatusBadRequest)
	_, _ = io.WriteString(w, refusal(code, subcode))
}

func (p *platform) next() string {
	p.n++
	return fmt.Sprint(p.n)
}

func (p *platform) exchange(w http.ResponseWriter, r *http.Request) {
	for name, want := range map[string]string{
		"client_id": "app-id", "client_secret": "SECRET-app", "grant_type": "authorization_code", "redirect_uri": socialtest.RedirectURL, "code": "a-code",
	} {
		if got := r.PostFormValue(name); got != want {
			p.t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if r.URL.RawQuery != "" {
		p.t.Error("the secret must not be in this address")
	}
	// The app's own id for the person: never to be taken for the account's.
	p.wrap(w, map[string]any{"access_token": "short", "user_id": "1020", "permissions": social.ScopeBasic + "," + social.ScopePublish})
}

func (p *platform) give(w http.ResponseWriter) {
	tok := "SECRET-long-" + p.next()
	p.tokens[tok] = true
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": tok, "token_type": "bearer", "expires_in": 5183944})
}

func (p *platform) long(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("grant_type") != "ig_exchange_token" || q.Get("client_secret") != "SECRET-app" || q.Get("access_token") != "short" {
		p.t.Error("not the documented exchange")
	}
	p.give(w)
}

func (p *platform) refresh(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch {
	case q.Get("grant_type") != "ig_refresh_token" || !p.tokens[q.Get("access_token")]:
		p.refuse(w, 190, 0)
	case !p.aged:
		p.refuse(w, 100, 0)
	default:
		p.give(w)
	}
}

func (p *platform) signedIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := r.URL.Query().Get("access_token")
		if r.Method == http.MethodPost {
			tok = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			if r.URL.RawQuery != "" {
				p.t.Error("a POST with a query")
			}
		}
		if !p.tokens[tok] {
			p.refuse(w, 190, 463)
			return
		}
		next(w, r)
	}
}

func (p *platform) me(w http.ResponseWriter, r *http.Request) {
	if got := r.URL.Query().Get("fields"); got != "user_id,username" {
		p.t.Errorf("fields = %q", got)
	}
	p.wrap(w, map[string]any{"id": "1020", "user_id": accountID, "username": "estudio"})
}

func (p *platform) create(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		p.t.Error(err)
	}
	id := p.next()
	p.containers[id] = &container{form: r.PostForm, status: "FINISHED"}
	_ = json.NewEncoder(w).Encode(map[string]string{"id": id})
}

func (p *platform) publish(w http.ResponseWriter, r *http.Request) {
	id := r.PostFormValue("creation_id")
	c := p.containers[id]
	if c == nil || c.status != "FINISHED" {
		p.refuse(w, 9007, 2207027)
		return
	}
	c.status = "PUBLISHED"
	p.published = append(p.published, id)
	_ = json.NewEncoder(w).Encode(map[string]string{"id": p.next()})
}

func (p *platform) read(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("fields") {
	case "status_code":
		c := p.containers[r.PathValue("id")]
		if c == nil {
			p.refuse(w, 100, 33)
			return
		}
		status := c.status
		if p.slow {
			status, p.slow = "IN_PROGRESS", false
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"status_code": status, "id": r.PathValue("id")})
	case "permalink":
		_ = json.NewEncoder(w).Encode(map[string]string{"permalink": "https://www.instagram.com/p/abc/"})
	default:
		p.t.Errorf("fields = %q", r.URL.Query().Get("fields"))
	}
}

func imageOf(f url.Values) social.Image {
	return social.Image{URL: f.Get("image_url"), Alt: f.Get("alt_text")}
}

func (p *platform) posts() []social.Post {
	var out []social.Post
	for _, id := range p.published {
		form := p.containers[id].form
		post := social.Post{Caption: form.Get("caption")}
		if form.Get("media_type") != "CAROUSEL" {
			post.Images = []social.Image{imageOf(form)}
		} else {
			for _, child := range strings.Split(form.Get("children"), ",") {
				f := p.containers[child].form
				if f.Get("is_carousel_item") != "true" || f.Has("caption") {
					p.t.Errorf("a carousel's item = %v", f)
				}
				post.Images = append(post.Images, imageOf(f))
			}
		}
		out = append(out, post)
	}
	return out
}

func TestContract(t *testing.T) {
	for name, bare := range map[string]bool{"documented answers": false, "answers without the list": true} {
		t.Run(name, func(t *testing.T) {
			socialtest.Run(t, func(t *testing.T) socialtest.Subject {
				p := newPlatform(t)
				p.bare = bare
				return socialtest.Subject{
					Publisher: newClient(serve(p.mux.ServeHTTP)),
					Published: p.posts,
					Age: func(t social.Token) social.Token {
						p.aged = true
						t.IssuedAt, t.ExpiresAt = t.IssuedAt.Add(-48*time.Hour), t.ExpiresAt.Add(-48*time.Hour)
						return t
					},
					RevokeAccess: func() { clear(p.tokens) },
					Slow:         func() { p.slow = true },
				}
			})
		})
	}
}

// The account's id decides whether a post was sent before, so the app's own id for the person
// must never stand in for it.
func TestAccountID(t *testing.T) {
	p := newPlatform(t)
	a, err := newClient(serve(p.mux.ServeHTTP)).Exchange(t.Context(), "a-code#_", socialtest.RedirectURL)
	if err != nil {
		t.Fatal(err)
	}
	if a.UserID != accountID || a.Username != "estudio" || !slices.Equal(a.Token.Scopes, []string{social.ScopeBasic, social.ScopePublish}) {
		t.Errorf("account %q %q with %q", a.UserID, a.Username, a.Token.Scopes)
	}
	for name, body := range map[string]string{"a number": `{"user_id":17841400000000001}`, "only the app's id": `{"id":"1020","username":"x"}`} {
		c := newClient(serve(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/me") {
				_, _ = io.WriteString(w, body)
				return
			}
			p.mux.ServeHTTP(w, r)
		}))
		a, err := c.Exchange(t.Context(), "a-code", socialtest.RedirectURL)
		if name == "a number" && (err != nil || a.UserID != accountID) {
			t.Errorf("%s: %q, %v", name, a.UserID, err)
		}
		if name != "a number" && kind(err) != "permanent bad_answer" {
			t.Errorf("%s: %v, want bad_answer", name, err)
		}
	}
}

func TestAuthorizeURL(t *testing.T) {
	u, err := url.Parse(newClient(nil).AuthorizeURL("st&te", socialtest.RedirectURL))
	if err != nil {
		t.Fatal(err)
	}
	want := url.Values{
		"client_id": {"app-id"}, "redirect_uri": {socialtest.RedirectURL}, "response_type": {"code"},
		"scope": {"instagram_business_basic,instagram_business_content_publish"}, "state": {"st&te"},
	}
	if got := u.Query().Encode(); got != want.Encode() {
		t.Errorf("query = %s, want %s", got, want.Encode())
	}
	if u.RawQuery = ""; u.String() != "https://www.instagram.com/oauth/authorize" {
		t.Errorf("address = %s", u)
	}
}

// kind names an error by what a caller can tell from it.
func kind(err error) string {
	var (
		permanent *vendorapi.PermanentError
		later     *vendorapi.RetryAfterError
		out       string
	)
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, vendorapi.ErrReconnect):
		return "reconnect"
	case errors.As(err, &permanent):
		out = "permanent " + permanent.Code
	case errors.As(err, &later):
		out = "later " + later.After.String()
	default:
		return "unknown " + err.Error()
	}
	if errors.Is(err, vendorapi.ErrRefused) {
		out = "refused, " + out
	}
	return out
}

var account = social.Account{UserID: accountID, Token: social.Token{Access: "SECRET-token"}}

// What Publish makes of an answer decides whether a post is ever sent twice: only an answer that
// says no may count as one.
func TestPublishFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		rt   roundTrip
		want string
	}{
		{"no answer", func(*http.Request) (*http.Response, error) { return nil, errors.New("reset") }, "later 1m0s"},
		{"500", answer(500, "x"), "later 1m0s"},
		{"503 with an error it can read", answer(503, refusal(2, 0)), "later 1m0s"},
		{"Instagram's own trouble in a 400", answer(400, refusal(1, 0)), "later 1m0s"},
		{"yes without an id", answer(200, `{}`), "later 1m0s"},
		{"yes, unreadable", answer(200, `<html>`), "later 1m0s"},
		{"429", answer(429, ""), "refused, later 1h0m0s"},
		{"the posts of a day", answer(400, refusal(9, 2207042)), "refused, later 1h0m0s"},
		{"requests of the app", answer(400, refusal(4, 0)), "refused, later 1h0m0s"},
		{"not ready", answer(400, refusal(9007, 2207027)), "refused, later 1m0s"},
		{"restricted for spam", answer(400, refusal(4, 2207051)), "refused, permanent restricted"},
		{"restricted", answer(400, refusal(25, 2207050)), "refused, permanent restricted"},
		{"caption", answer(400, refusal(36004, 2207010)), "refused, permanent caption"},
		{"image not fetched", answer(400, refusal(9004, 2207052)), "refused, permanent photo"},
		{"image too large", answer(400, refusal(36000, 2207004)), "refused, permanent photo"},
		{"shape", answer(400, refusal(36003, 2207009)), "refused, permanent photo"},
		{"no permission", answer(403, refusal(10, 0)), "refused, permanent no_permission"},
		{"another no", answer(400, refusal(100, 0)), "refused, permanent request_refused"},
		{"a no without a body", answer(404, ""), "refused, permanent request_refused"},
		{"access over", answer(400, refusal(190, 460)), "reconnect"},
		{"401", answer(401, ""), "reconnect"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newClient(tc.rt).Publish(t.Context(), account, "1")
			if got := kind(err); got != tc.want {
				t.Errorf("%s, want %s", got, tc.want)
			}
		})
	}
}

func TestExchangeRefused(t *testing.T) {
	c := newClient(answer(400, `{"error_type":"OAuthException","code":400,"error_message":"Matching code was not found or was already used"}`))
	if _, err := c.Exchange(t.Context(), "code", socialtest.RedirectURL); kind(err) != "reconnect" {
		t.Errorf("err = %v, want ErrReconnect", err)
	}
}

func TestPermalinkIsInstagrams(t *testing.T) {
	for link, want := range map[string]string{
		"https://www.instagram.com/p/x/": "ok", "javascript:alert(1)": "permanent bad_answer", "https://www.instagram.com.evil.test/": "permanent bad_answer", "": "permanent bad_answer",
	} {
		body, _ := json.Marshal(map[string]string{"permalink": link})
		if _, err := newClient(answer(200, string(body))).Permalink(t.Context(), account, "1"); kind(err) != want {
			t.Errorf("%q: %s, want %s", link, kind(err), want)
		}
	}
}

// Tokens and the app's secret are in addresses, and every error of net/http holds its own.
func TestErrorsHoldNoSecret(t *testing.T) {
	redirect := serve(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host == "elsewhere.test" {
			t.Error("a redirect was followed")
		}
		w.Header().Set("Location", "https://elsewhere.test/?access_token=SECRET-token")
		w.WriteHeader(http.StatusFound)
	})
	broken := roundTrip(func(r *http.Request) (*http.Response, error) { return nil, fmt.Errorf("lost %s", r.URL) })
	for name, rt := range map[string]roundTrip{"lost": broken, "redirect": redirect, "refused": answer(400, `{"error":{"message":"SECRET-token","code":100}}`), "garbage": answer(200, "SECRET-token")} {
		c := newClient(rt)
		_, exchange := c.Exchange(t.Context(), "SECRET-code", socialtest.RedirectURL)
		_, refresh := c.Refresh(t.Context(), account.Token)
		_, create := c.CreateContainer(t.Context(), account, social.Post{Images: []social.Image{{URL: "https://x.test/1.jpg"}}})
		_, status := c.ContainerStatus(t.Context(), account, "1")
		_, publish := c.Publish(t.Context(), account, "1")
		_, link := c.Permalink(t.Context(), account, "1")
		for call, err := range map[string]error{"exchange": exchange, "refresh": refresh, "create": create, "status": status, "publish": publish, "permalink": link} {
			if err == nil {
				t.Errorf("%s, %s: no error", name, call)
			} else if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "http") {
				t.Errorf("%s, %s: the error tells too much", name, call)
			}
		}
	}
}
