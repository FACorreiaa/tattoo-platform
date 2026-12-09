// Package clients lists a studio's clients. clients is a tenant table, so every read goes
// through rls.WithTenant.
package clients

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/platform/rls"
)

// Client is a studio's client as the list shows it.
type Client struct {
	ID              uuid.UUID
	Name            string
	Email           *string
	InstagramHandle *string
}

// Service reads clients through an rls.Runner, never a pool.
type Service struct {
	db *rls.Runner
}

// NewService returns a Service on db.
func NewService(db *rls.Runner) *Service { return &Service{db: db} }

// List returns every client of tenantID ordered by name, and their count. Both reads
// run in one transaction, so the total always matches the items. No pagination yet.
func (s *Service) List(ctx context.Context, tenantID uuid.UUID) ([]Client, int, error) {
	var out []Client
	var total int
	err := s.db.WithTenant(ctx, tenantID, func(q *sqlc.Queries) error {
		rows, err := q.ListClients(ctx)
		if err != nil {
			return err
		}
		n, err := q.CountClients(ctx)
		if err != nil {
			return err
		}
		total = int(n)
		out = make([]Client, 0, len(rows))
		for _, r := range rows {
			out = append(out, Client{ID: r.ID, Name: r.Name, Email: r.Email, InstagramHandle: r.InstagramHandle})
		}
		return nil
	})
	if err != nil {
		return nil, 0, fmt.Errorf("clients: list: %w", err)
	}
	return out, total, nil
}
