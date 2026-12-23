package agenda_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"tt-platform-api/internal/db/sqlc"
)

type settingsBody struct {
	BookingEnabled bool `json:"bookingEnabled"`
	MinNoticeHours int  `json:"minNoticeHours"`
	HorizonDays    int  `json:"horizonDays"`
}

func TestAgendaSettings(t *testing.T) {
	s := newSite(t)
	saved := func() int {
		return s.rows(t, s.a.ID, func(q *sqlc.Queries) (int, error) {
			_, err := q.GetAgendaSettings(context.Background(), s.a.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				return 0, nil
			}
			return 1, err
		})
	}
	get := func() settingsBody {
		return want[settingsBody](t, s.call(t, s.owner, http.MethodGet, "/agenda/settings", nil), http.StatusOK)
	}
	put := func(body any) int {
		return s.call(t, s.owner, http.MethodPut, "/agenda/settings", body).Code
	}

	if got := get(); got != (settingsBody{MinNoticeHours: 24, HorizonDays: 60}) || saved() != 0 {
		t.Fatalf("defaults = %+v with %d rows", got, saved())
	}
	for name, c := range map[string]struct {
		notice, horizon any
		code            string
	}{
		"negative notice": {-1, 60, "invalid_min_notice"},
		"337 hours":       {337, 60, "invalid_min_notice"},
		"over int16":      {65536 + 24, 60, "invalid_min_notice"},
		"no notice given": {nil, 60, "invalid_min_notice"},
		"6 days":          {24, 6, "invalid_horizon"},
		"91 days":         {24, 91, "invalid_horizon"},
		"no horizon":      {24, nil, "invalid_horizon"},
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, s.call(t, s.owner, http.MethodPut, "/agenda/settings",
				map[string]any{"bookingEnabled": true, "minNoticeHours": c.notice, "horizonDays": c.horizon}),
				http.StatusUnprocessableEntity, c.code)
		})
	}
	if saved() != 0 {
		t.Fatal("a refused save wrote the row")
	}

	for _, in := range []settingsBody{{true, 0, 7}, {false, 336, 90}} {
		if code := put(in); code != http.StatusOK || get() != in {
			t.Fatalf("save %+v: %d, read back %+v", in, code, get())
		}
	}

	for _, m := range []member{s.artist, s.assistant} {
		wantError(t, s.call(t, m, http.MethodGet, "/agenda/settings", nil), http.StatusForbidden, "owner_only")
		wantError(t, s.call(t, m, http.MethodPut, "/agenda/settings", settingsBody{true, 1, 30}), http.StatusForbidden, "owner_only")
	}
}
