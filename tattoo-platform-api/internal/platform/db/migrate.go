package db

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	"tt-platform-api/db/migrations"
)

// Migrate applies every pending embedded migration, then River's. ownerURL must connect
// as app_owner so that app_owner owns everything both create.
//
// It grants nothing itself. app_runtime's access to River's tables and sequence comes
// from the default privileges set by 00001 (tables) and 00009 (sequences), which is why
// goose runs first. A blanket GRANT here would undo any later REVOKE, such as an
// append-only ledger's, on every run.
func Migrate(ctx context.Context, ownerURL string) error {
	if err := migrateGoose(ctx, ownerURL); err != nil {
		return err
	}
	return migrateRiver(ctx, ownerURL)
}

func migrateGoose(ctx context.Context, ownerURL string) error {
	conn, err := sql.Open("pgx", ownerURL)
	if err != nil {
		return fmt.Errorf("open migration connection: %w", err)
	}
	defer conn.Close()

	provider, err := goose.NewProvider(goose.DialectPostgres, conn, migrations.FS)
	if err != nil {
		return fmt.Errorf("create goose provider: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

func migrateRiver(ctx context.Context, ownerURL string) error {
	pool, err := pgxpool.New(ctx, ownerURL)
	if err != nil {
		return fmt.Errorf("open river migration pool: %w", err)
	}
	defer pool.Close()

	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return fmt.Errorf("create river migrator: %w", err)
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("apply river migrations: %w", err)
	}
	return nil
}
