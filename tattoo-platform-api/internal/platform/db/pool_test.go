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

// Postgres compiles a query it thinks is long, which took 20 to 30 ms of one that runs in 6.
func TestOpenTurnsJITOff(t *testing.T) {
	d := testdb.New(t)
	url := d.Runtime.Config().ConnString()
	pool, err := db.Open(t.Context(), url, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var jit string
	if err := pool.QueryRow(t.Context(), "SHOW jit").Scan(&jit); err != nil || jit != "off" {
		t.Errorf("jit = %q, %v, want off", jit, err)
	}
}
