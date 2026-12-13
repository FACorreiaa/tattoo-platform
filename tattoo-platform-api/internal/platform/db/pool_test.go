package db_test

import (
	"context"
	"testing"

	"tt-platform-api/internal/platform/db"
	"tt-platform-api/internal/platform/testdb"
)

func TestOpenSetsPoolSize(t *testing.T) {
	d := testdb.New(t)
	ctx := context.Background()
	url := d.Runtime.Config().ConnString()

	pool, err := db.Open(ctx, url, 7)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if got := pool.Config().MaxConns; got != 7 {
		t.Errorf("MaxConns = %d, want 7", got)
	}

	// 0 keeps pgx's own default, which is never below 4.
	def, err := db.Open(ctx, url, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer def.Close()
	if got := def.Config().MaxConns; got < 4 {
		t.Errorf("MaxConns with 0 = %d, want pgx's default", got)
	}
}
