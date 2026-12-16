// Package storage is the port for binary objects (uploaded photos and their variants).
// It has three adapters: Disk for development, R2 (Cloudflare, S3-compatible) for
// production, and Disabled for a deployment with no bucket yet, so a missing bucket
// never stops the pod. Every adapter passes the same contract suite.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Store keeps objects by key. Keys are slash-separated, never start with a slash and
// have no "." or ".." segments.
type Store interface {
	// PresignPut returns a URL the browser PUTs the file to, with the headers it must
	// send. The URL signs the length and the content type, so it takes neither a bigger
	// file nor another type.
	PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (Upload, error)
	// Put writes an object from the server, for variants made by a job.
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	// Open streams an object. A missing key is ErrNotFound.
	Open(ctx context.Context, key string) (io.ReadCloser, Object, error)
	// Stat describes an object. A missing key is ErrNotFound.
	Stat(ctx context.Context, key string) (Object, error)
	// Delete removes objects; a missing key is not an error.
	Delete(ctx context.Context, keys ...string) error
}

// Upload is what a client needs to send one file straight to storage.
type Upload struct {
	URL string
	// Headers must be sent with the PUT: Content-Type always.
	Headers   map[string]string
	ExpiresAt time.Time
}

// Object describes a stored object.
type Object struct {
	Size        int64
	ContentType string
	ETag        string
}

var (
	// ErrNotFound means no object has the key.
	ErrNotFound = errors.New("storage: object not found")
	// ErrUnavailable means storage is not configured (the disabled adapter).
	ErrUnavailable = errors.New("storage: not configured")
	// ErrBadKey means the key is empty or could leave the store's directory.
	ErrBadKey = errors.New("storage: bad key")
)

// Settings are read from the environment, with no prefix.
type Settings struct {
	Endpoint        string `env:"R2_ENDPOINT"` // host only, as <account>.r2.cloudflarestorage.com
	Bucket          string `env:"R2_BUCKET"`
	AccessKeyID     string `env:"R2_ACCESS_KEY_ID"`
	SecretAccessKey string `env:"R2_SECRET_ACCESS_KEY"`
	// Dir is where the dev disk store keeps its files. Ignored outside dev.
	Dir string `env:"BLOB_DIR" envDefault:".blobs"`
}

// New returns the disk store in dev, R2 when all four R2 settings are set, the
// disabled store when none are, and an error when only some are. kind is "disk", "r2"
// or "disabled", for the boot log.
func New(s Settings, env, publicBaseURL string) (st Store, kind string, err error) {
	if env == "dev" {
		d, err := newDisk(s.Dir, publicBaseURL)
		if err != nil {
			return nil, "", err
		}
		return d, "disk", nil
	}
	var missing []string
	for _, f := range []struct{ name, val string }{
		{"R2_ENDPOINT", s.Endpoint},
		{"R2_BUCKET", s.Bucket},
		{"R2_ACCESS_KEY_ID", s.AccessKeyID},
		{"R2_SECRET_ACCESS_KEY", s.SecretAccessKey},
	} {
		if f.val == "" {
			missing = append(missing, f.name)
		}
	}
	switch len(missing) {
	case 0:
		r, err := newR2(s.Endpoint, s.Bucket, s.AccessKeyID, s.SecretAccessKey, true)
		if err != nil {
			return nil, "", err
		}
		return r, "r2", nil
	case 4:
		return Disabled{}, "disabled", nil
	default:
		return nil, "", fmt.Errorf("storage: R2 is partly configured, missing %s", strings.Join(missing, ", "))
	}
}

// DevHandler serves PUT /dev/blobs/{key...} for the disk store; nil for the others.
func DevHandler(st Store) http.Handler {
	if d, ok := st.(*Disk); ok {
		return d.handler()
	}
	return nil
}

// validKey rejects keys that are empty, absolute, or hold empty, "." or ".." segments.
func validKey(key string) error {
	if key == "" || strings.ContainsAny(key, "\\\x00") {
		return ErrBadKey
	}
	for seg := range strings.SplitSeq(key, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return ErrBadKey
		}
	}
	return nil
}
