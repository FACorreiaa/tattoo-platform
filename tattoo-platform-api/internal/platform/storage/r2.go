package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// R2 stores objects in a Cloudflare R2 bucket over the S3 API. It never creates the
// bucket and never sets CORS: its token is object read and write only, and both are
// set once by hand.
type R2 struct {
	client *minio.Client
	bucket string
}

func newR2(endpoint, bucket, accessKey, secretKey string, secure bool) (*R2, error) {
	c, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: secure,
		Region: "auto",
	})
	if err != nil {
		return nil, fmt.Errorf("storage: r2: %w", err)
	}
	return &R2{client: c, bucket: bucket}, nil
}

func (r *R2) PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (Upload, error) {
	if err := validKey(key); err != nil {
		return Upload{}, err
	}
	// Both headers are signed, so the URL takes only this length and this type.
	h := http.Header{}
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	u, err := r.client.PresignHeader(ctx, http.MethodPut, r.bucket, key, ttl, url.Values{}, h)
	if err != nil {
		return Upload{}, fmt.Errorf("storage: r2 presign: %w", err)
	}
	return Upload{
		URL:       u.String(),
		Headers:   map[string]string{"Content-Type": contentType},
		ExpiresAt: time.Now().Add(ttl),
	}, nil
}

func (r *R2) Put(ctx context.Context, key string, rd io.Reader, size int64, contentType string) error {
	if err := validKey(key); err != nil {
		return err
	}
	_, err := r.client.PutObject(ctx, r.bucket, key, rd, size, minio.PutObjectOptions{ContentType: contentType})
	if err != nil {
		return fmt.Errorf("storage: r2 put: %w", err)
	}
	return nil
}

func (r *R2) Open(ctx context.Context, key string) (io.ReadCloser, Object, error) {
	if err := validKey(key); err != nil {
		return nil, Object{}, err
	}
	obj, err := r.client.GetObject(ctx, r.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, Object{}, fmt.Errorf("storage: r2 get: %w", err)
	}
	// GetObject is lazy: Stat is where a missing key shows.
	info, err := obj.Stat()
	if err != nil {
		_ = obj.Close()
		return nil, Object{}, mapErr("get", err)
	}
	return obj, Object{Size: info.Size, ContentType: info.ContentType, ETag: info.ETag}, nil
}

func (r *R2) Stat(ctx context.Context, key string) (Object, error) {
	if err := validKey(key); err != nil {
		return Object{}, err
	}
	info, err := r.client.StatObject(ctx, r.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		return Object{}, mapErr("stat", err)
	}
	return Object{Size: info.Size, ContentType: info.ContentType, ETag: info.ETag}, nil
}

func (r *R2) Delete(ctx context.Context, keys ...string) error {
	for _, k := range keys {
		if err := validKey(k); err != nil {
			return err
		}
	}
	// S3 deletes are idempotent: a missing key is a success.
	for _, k := range keys {
		if err := r.client.RemoveObject(ctx, r.bucket, k, minio.RemoveObjectOptions{}); err != nil {
			if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
				continue
			}
			return fmt.Errorf("storage: r2 delete: %w", err)
		}
	}
	return nil
}

func mapErr(op string, err error) error {
	if minio.ToErrorResponse(err).StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	return fmt.Errorf("storage: r2 %s: %w", op, err)
}
