package tenancy_test

import (
	"errors"
	"testing"

	"tt-platform-api/internal/features/tenancy"
)

func TestNormalizeSlug(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr error
	}{
		{"Demo", "demo", nil},
		{" ink-house ", "ink-house", nil},
		{"app", "", tenancy.ErrReservedSlug},
		{"APP", "", tenancy.ErrReservedSlug},
		{"a", "", tenancy.ErrInvalidSlug},
		{"-x-", "", tenancy.ErrInvalidSlug},
		{"tattoo_studio", "", tenancy.ErrInvalidSlug},
		{"", "", tenancy.ErrInvalidSlug},
	}
	for _, tt := range tests {
		got, err := tenancy.NormalizeSlug(tt.in)
		if !errors.Is(err, tt.wantErr) || got != tt.want {
			t.Errorf("NormalizeSlug(%q) = %q, %v; want %q, %v", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestNormalizeSlugEveryReservedRejected(t *testing.T) {
	for _, s := range []string{"app", "api", "admin", "auth", "static", "assets", "dev", "healthz", "login", "www", "help", "legal"} {
		if _, err := tenancy.NormalizeSlug(s); !errors.Is(err, tenancy.ErrReservedSlug) {
			t.Errorf("%q: err = %v, want ErrReservedSlug", s, err)
		}
	}
}
