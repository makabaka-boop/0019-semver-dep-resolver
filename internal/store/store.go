// Package store provides PostgreSQL persistence via pgxpool.
package store

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store wraps the connection pool and provides repositories.
type Store struct {
	Pool *pgxpool.Pool
}

// New creates a Store from a pgxpool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{Pool: pool}
}

// Ping verifies database connectivity.
func (s *Store) Ping(ctx context.Context) error {
	return s.Pool.Ping(ctx)
}

// Close releases the underlying pool.
func (s *Store) Close() {
	s.Pool.Close()
}
