// Package testdb provisions a throwaway, fully migrated database for a test.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tt-platform-api/db/bootstrap"
	"tt-platform-api/internal/platform/db"
)

// bootstrapLockKey serialises role bootstrap and CREATE DATABASE across test packages that
// run in parallel against one server. Roles are cluster-wide and CREATE DATABASE copies
// template1, which fails if another session is using it.
const bootstrapLockKey = 7_483_920_115

// DB is a migrated test database with one pool per role.
type DB struct {
	Owner   *pgxpool.Pool // app_owner: owns every object
	Runtime *pgxpool.Pool // app_runtime: what the API uses
	Name    string

	runtimeURL string
}

// RuntimePool opens another app_runtime pool on the same database, with at most maxConns
// connections, for tests that need a small pool (a code path that would wait for a second
// connection while holding one). It is closed when the test ends.
func (d DB) RuntimePool(t *testing.T, maxConns int32) *pgxpool.Pool {
	t.Helper()
	p, err := db.Open(context.Background(), d.runtimeURL, maxConns)
	if err != nil {
		t.Fatalf("open small runtime pool: %v", err)
	}
	t.Cleanup(p.Close)
	return p
}

// New creates a database owned by app_owner, migrates it and returns pools for both roles.
// The database is dropped when the test ends. It skips when TEST_DATABASE_URL is unset,
// unless CI=true, where that is a failure.
func New(t *testing.T) DB {
	t.Helper()
	superURL := os.Getenv("TEST_DATABASE_URL")
	if superURL == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("TEST_DATABASE_URL is required when CI=true")
		}
		t.Skip("TEST_DATABASE_URL not set")
	}

	ctx := context.Background()
	name := "tp_test_" + randomSuffix(t)

	super, err := pgx.Connect(ctx, superURL)
	if err != nil {
		t.Fatalf("connect as superuser: %v", err)
	}
	defer super.Close(ctx)

	if err := provision(ctx, super, name); err != nil {
		t.Fatalf("provision test database: %v", err)
	}
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := dropDatabase(c, superURL, name); err != nil {
			t.Errorf("drop test database: %v", err)
		}
	})

	ownerURL := roleURL(t, superURL, "app_owner", name)
	runtimeURL := roleURL(t, superURL, "app_runtime", name)
	if err := db.Migrate(ctx, ownerURL); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	owner, err := db.Open(ctx, ownerURL, 0)
	if err != nil {
		t.Fatalf("open owner pool: %v", err)
	}
	t.Cleanup(owner.Close)
	runtime, err := db.Open(ctx, runtimeURL, 0)
	if err != nil {
		t.Fatalf("open runtime pool: %v", err)
	}
	t.Cleanup(runtime.Close)

	return DB{Owner: owner, Runtime: runtime, Name: name, runtimeURL: runtimeURL}
}

// provision creates the roles and the database while holding the advisory lock on a
// dedicated connection. The lock is session-level, so it is released on unlock or close.
func provision(ctx context.Context, super *pgx.Conn, name string) error {
	if _, err := super.Exec(ctx, "SELECT pg_advisory_lock($1)", bootstrapLockKey); err != nil {
		return fmt.Errorf("take advisory lock: %w", err)
	}
	defer func() { _, _ = super.Exec(ctx, "SELECT pg_advisory_unlock($1)", bootstrapLockKey) }()

	if _, err := super.Exec(ctx, bootstrap.RolesSQL); err != nil {
		return fmt.Errorf("run roles.sql: %w", err)
	}
	if _, err := super.Exec(ctx, "CREATE DATABASE "+name+" OWNER app_owner"); err != nil {
		return fmt.Errorf("create database: %w", err)
	}
	return nil
}

// dropDatabase drops the test database on a fresh superuser connection.
func dropDatabase(ctx context.Context, superURL, name string) error {
	c, err := pgx.Connect(ctx, superURL)
	if err != nil {
		return err
	}
	defer c.Close(ctx)
	_, err = c.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	return err
}

// roleURL rewrites the superuser URL to log in as role (password = role name) to database.
func roleURL(t *testing.T, superURL, role, database string) string {
	t.Helper()
	u, err := url.Parse(superURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	u.User = url.UserPassword(role, role)
	u.Path = "/" + database
	return u.String()
}

func randomSuffix(t *testing.T) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("random suffix: %v", err)
	}
	return hex.EncodeToString(b)
}
