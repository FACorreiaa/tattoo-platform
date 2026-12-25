// Package vendorapi holds the errors every vendor adapter returns, so that features which
// may not import each other handle a connected account's failures the same way. No error
// here carries anything a vendor sent.
package vendorapi

import (
	"errors"
	"fmt"
	"time"
)

// ErrReconnect means the person has to connect their account again.
var ErrReconnect = errors.New("vendorapi: access revoked or expired")

// ErrRefused is wrapped, beside one of the errors below, around a vendor's clear answer that it
// did not do what was asked. Without it, only ErrReconnect says so too: any other error leaves
// open whether the request was carried out and its answer lost.
var ErrRefused = errors.New("vendorapi: refused")

// RetryAfterError is a rate limit or a server failure: try again after After. It is
// returned as a pointer.
type RetryAfterError struct {
	After time.Duration
}

func (e *RetryAfterError) Error() string {
	return fmt.Sprintf("vendorapi: try again after %v", e.After)
}

// PermanentError is a request that will never work. Code is ours, never the vendor's text,
// so it is safe to show and to log. It is returned as a pointer.
type PermanentError struct {
	Code string
}

func (e *PermanentError) Error() string {
	return "vendorapi: refused for good: " + e.Code
}
