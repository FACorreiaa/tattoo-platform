package storage

import (
	"context"
	"io"
	"time"
)

// Disabled is the store of a deployment with no bucket: every method is ErrUnavailable,
// so the rest of the app runs and only uploads say why they cannot.
type Disabled struct{}

func (Disabled) PresignPut(context.Context, string, string, int64, time.Duration) (Upload, error) {
	return Upload{}, ErrUnavailable
}

func (Disabled) Put(context.Context, string, io.Reader, int64, string) error {
	return ErrUnavailable
}

func (Disabled) Open(context.Context, string) (io.ReadCloser, Object, error) {
	return nil, Object{}, ErrUnavailable
}

func (Disabled) Stat(context.Context, string) (Object, error) { return Object{}, ErrUnavailable }

func (Disabled) Delete(context.Context, ...string) error { return ErrUnavailable }

// Available reports whether st can take uploads: false for no store and for Disabled.
func Available(st Store) bool {
	if st == nil {
		return false
	}
	_, off := st.(Disabled)
	return !off
}
