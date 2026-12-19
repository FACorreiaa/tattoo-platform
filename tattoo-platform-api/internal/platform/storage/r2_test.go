package storage

import (
	"bufio"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// s3stub implements PUT, GET, HEAD and DELETE of objects, path style, with no signature
// check. minio-go signs streaming uploads over plain HTTP, so PUT decodes aws-chunked.
type s3stub struct {
	mu   sync.Mutex
	objs map[string]stubObj
}

type stubObj struct {
	data  []byte
	ctype string
}

func newS3Stub(t *testing.T) *httptest.Server {
	t.Helper()
	s := &s3stub{objs: map[string]stubObj{}}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	return srv
}

func (s *s3stub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := r.URL.Path // /bucket/key
	switch r.Method {
	case http.MethodPut:
		var data []byte
		if strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") {
			data = readAwsChunked(r.Body)
		} else {
			data, _ = io.ReadAll(r.Body)
		}
		s.objs[key] = stubObj{data: data, ctype: r.Header.Get("Content-Type")}
		w.Header().Set("ETag", `"stub"`)
		w.WriteHeader(http.StatusOK)
	case http.MethodGet, http.MethodHead:
		o, ok := s.objs[key]
		if !ok {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusNotFound)
			if r.Method == http.MethodGet {
				_, _ = io.WriteString(w, `<?xml version="1.0"?><Error><Code>NoSuchKey</Code><Message>missing</Message></Error>`)
			}
			return
		}
		w.Header().Set("Content-Type", o.ctype)
		w.Header().Set("Content-Length", strconv.Itoa(len(o.data)))
		w.Header().Set("ETag", `"stub"`)
		w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
		if r.Method == http.MethodGet {
			_, _ = w.Write(o.data)
		}
	case http.MethodDelete:
		delete(s.objs, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

// readAwsChunked decodes "<hex size>;chunk-signature=...\r\n<data>\r\n" frames.
func readAwsChunked(body io.Reader) []byte {
	br := bufio.NewReader(body)
	var out bytes.Buffer
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return out.Bytes()
		}
		n, _ := strconv.ParseInt(strings.SplitN(strings.TrimSpace(line), ";", 2)[0], 16, 64)
		if n == 0 {
			return out.Bytes()
		}
		_, _ = io.CopyN(&out, br, n)
		_, _ = br.Discard(2)
	}
}

func newStubR2(t *testing.T) *R2 {
	t.Helper()
	srv := newS3Stub(t)
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	r, err := newR2(u.Host, "bkt", "AK", "SK", false)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestR2PresignSignsLengthAndType(t *testing.T) {
	r, err := newR2("acct.r2.cloudflarestorage.com", "bkt", "AK", "SK", true)
	if err != nil {
		t.Fatal(err)
	}
	up, err := r.PresignPut(t.Context(), "t/m/orig", "image/jpeg", 1234, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(up.URL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	signed := strings.Split(q.Get("X-Amz-SignedHeaders"), ";")
	for _, want := range []string{"content-length", "content-type"} {
		if !contains(signed, want) {
			t.Errorf("X-Amz-SignedHeaders = %v, missing %s", signed, want)
		}
	}
	if got := q.Get("X-Amz-Expires"); got != "900" {
		t.Errorf("X-Amz-Expires = %q, want 900", got)
	}
	if up.Headers["Content-Type"] != "image/jpeg" {
		t.Errorf("Headers = %v", up.Headers)
	}
	if u.Scheme != "https" {
		t.Errorf("scheme = %q, want https", u.Scheme)
	}
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
