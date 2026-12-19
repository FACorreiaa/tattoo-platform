package storage

import (
	"context"
	"crypto/hmac"
	"crypto/md5" //nolint:gosec // an ETag, not a security use
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Disk keeps objects under a directory, for development and tests. Objects live in
// <dir>/objects/<key>, their type and ETag in <dir>/meta/<key>. Uploads go through the
// dev handler, which checks an HMAC-signed URL the way R2 checks a presigned one.
type Disk struct {
	dir     string
	baseURL string
	hmacKey []byte // made at boot: URLs do not outlive the process
	now     func() time.Time
}

func newDisk(dir, publicBaseURL string) (*Disk, error) {
	if dir == "" {
		dir = ".blobs"
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("storage: disk key: %w", err)
	}
	for _, sub := range []string{"objects", "meta"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o750); err != nil {
			return nil, fmt.Errorf("storage: disk: %w", err)
		}
	}
	return &Disk{dir: dir, baseURL: strings.TrimRight(publicBaseURL, "/"), hmacKey: key, now: time.Now}, nil
}

func (d *Disk) path(kind, key string) string {
	return filepath.Join(d.dir, kind, filepath.FromSlash(key))
}

func (d *Disk) sign(key string, exp, size int64, contentType string) string {
	m := hmac.New(sha256.New, d.hmacKey)
	fmt.Fprintf(m, "%s\n%d\n%d\n%s", key, exp, size, contentType)
	return hex.EncodeToString(m.Sum(nil))
}

func (d *Disk) PresignPut(_ context.Context, key, contentType string, size int64, ttl time.Duration) (Upload, error) {
	if err := validKey(key); err != nil {
		return Upload{}, err
	}
	exp := d.now().Add(ttl)
	q := url.Values{}
	q.Set("exp", strconv.FormatInt(exp.Unix(), 10))
	q.Set("len", strconv.FormatInt(size, 10))
	q.Set("type", contentType)
	q.Set("sig", d.sign(key, exp.Unix(), size, contentType))
	// The browser reaches the API through the web dev server's /api proxy.
	u := d.baseURL + "/api/dev/blobs/" + (&url.URL{Path: key}).EscapedPath() + "?" + q.Encode()
	return Upload{URL: u, Headers: map[string]string{"Content-Type": contentType}, ExpiresAt: exp}, nil
}

type diskMeta struct {
	ContentType string `json:"contentType"`
	ETag        string `json:"etag"`
}

func (d *Disk) Put(_ context.Context, key string, r io.Reader, size int64, contentType string) error {
	if err := validKey(key); err != nil {
		return err
	}
	obj := d.path("objects", key)
	if err := os.MkdirAll(filepath.Dir(obj), 0o750); err != nil {
		return fmt.Errorf("storage: disk put: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(obj), ".upload-*")
	if err != nil {
		return fmt.Errorf("storage: disk put: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // a no-op after the rename
	sum := md5.New()                             //nolint:gosec // an ETag
	n, err := io.Copy(io.MultiWriter(tmp, sum), r)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("storage: disk put: %w", err)
	}
	if size >= 0 && n != size {
		return fmt.Errorf("storage: disk put: wrote %d bytes, want %d", n, size)
	}
	if err := os.Rename(tmp.Name(), obj); err != nil {
		return fmt.Errorf("storage: disk put: %w", err)
	}
	// Metadata goes after the object and by the same temp-and-rename, so a reader never
	// finds metadata for an object that is not there, nor half-written metadata.
	meta, _ := json.Marshal(diskMeta{ContentType: contentType, ETag: hex.EncodeToString(sum.Sum(nil))})
	mp := d.path("meta", key)
	if err := os.MkdirAll(filepath.Dir(mp), 0o750); err != nil {
		return fmt.Errorf("storage: disk put: %w", err)
	}
	mt, err := os.CreateTemp(filepath.Dir(mp), ".meta-*")
	if err != nil {
		return fmt.Errorf("storage: disk put: %w", err)
	}
	defer func() { _ = os.Remove(mt.Name()) }()
	_, err = mt.Write(meta)
	if cerr := mt.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("storage: disk put: %w", err)
	}
	if err := os.Rename(mt.Name(), mp); err != nil {
		return fmt.Errorf("storage: disk put: %w", err)
	}
	return nil
}

func (d *Disk) Open(_ context.Context, key string) (io.ReadCloser, Object, error) {
	o, err := d.Stat(context.Background(), key)
	if err != nil {
		return nil, Object{}, err
	}
	f, err := os.Open(d.path("objects", key))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, Object{}, ErrNotFound
		}
		return nil, Object{}, fmt.Errorf("storage: disk open: %w", err)
	}
	return f, o, nil
}

func (d *Disk) Stat(_ context.Context, key string) (Object, error) {
	if err := validKey(key); err != nil {
		return Object{}, err
	}
	fi, err := os.Stat(d.path("objects", key))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Object{}, ErrNotFound
		}
		return Object{}, fmt.Errorf("storage: disk stat: %w", err)
	}
	if fi.IsDir() {
		return Object{}, ErrNotFound
	}
	o := Object{Size: fi.Size(), ContentType: "application/octet-stream"}
	if b, err := os.ReadFile(d.path("meta", key)); err == nil {
		var m diskMeta
		if json.Unmarshal(b, &m) == nil {
			o.ContentType, o.ETag = m.ContentType, m.ETag
		}
	}
	return o, nil
}

func (d *Disk) Delete(_ context.Context, keys ...string) error {
	for _, k := range keys {
		if err := validKey(k); err != nil {
			return err
		}
	}
	for _, k := range keys {
		for _, kind := range []string{"objects", "meta"} {
			if err := os.Remove(d.path(kind, k)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("storage: disk delete: %w", err)
			}
		}
	}
	return nil
}

const devBlobsPrefix = "/dev/blobs/"

// handler serves PUT /dev/blobs/{key...}: the target of a disk presigned URL. It checks
// the signature and expiry (403), then the body's length and the request's type against
// what was signed (400), and writes the file atomically.
func (d *Disk) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		key := strings.TrimPrefix(r.URL.Path, devBlobsPrefix)
		q := r.URL.Query()
		exp, err1 := strconv.ParseInt(q.Get("exp"), 10, 64)
		size, err2 := strconv.ParseInt(q.Get("len"), 10, 64)
		ctype := q.Get("type")
		if validKey(key) != nil || err1 != nil || err2 != nil || size < 0 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		want := d.sign(key, exp, size, ctype)
		if !hmac.Equal([]byte(want), []byte(q.Get("sig"))) || d.now().Unix() > exp {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if r.Header.Get("Content-Type") != ctype {
			http.Error(w, "content type differs from the signed one", http.StatusBadRequest)
			return
		}
		if r.ContentLength != size {
			http.Error(w, "length differs from the signed one", http.StatusBadRequest)
			return
		}
		// One byte over the signed length is enough to tell a lying client.
		body := http.MaxBytesReader(w, r.Body, size)
		if err := d.Put(r.Context(), key, body, size, ctype); err != nil {
			http.Error(w, "bad upload", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
}
