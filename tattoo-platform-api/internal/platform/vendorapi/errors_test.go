package vendorapi

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestErrReconnectWrapped(t *testing.T) {
	err := fmt.Errorf("calendar: refresh: %w", ErrReconnect)
	if !errors.Is(err, ErrReconnect) {
		t.Fatalf("errors.Is(%v, ErrReconnect) = false", err)
	}
}

func TestRetryAfterErrorWrapped(t *testing.T) {
	err := fmt.Errorf("calendar: insert event: %w", &RetryAfterError{After: 90 * time.Second})
	var got *RetryAfterError
	if !errors.As(err, &got) || got.After != 90*time.Second {
		t.Fatalf("errors.As(%v) = %+v, want After 90s", err, got)
	}
	if want := "vendorapi: try again after 1m30s"; got.Error() != want {
		t.Fatalf("Error() = %q, want %q", got.Error(), want)
	}
}

func TestPermanentErrorWrapped(t *testing.T) {
	err := fmt.Errorf("calendar: insert event: %w", &PermanentError{Code: "bad_request"})
	var got *PermanentError
	if !errors.As(err, &got) || got.Code != "bad_request" {
		t.Fatalf("errors.As(%v) = %+v, want Code bad_request", err, got)
	}
	if want := "vendorapi: refused for good: bad_request"; got.Error() != want {
		t.Fatalf("Error() = %q, want %q", got.Error(), want)
	}
}
