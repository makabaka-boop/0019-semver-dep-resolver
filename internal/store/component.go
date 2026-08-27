package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"semver-dep-resolver/internal/model"
)

// ErrDuplicate indicates a unique constraint violation.
var ErrDuplicate = errors.New("duplicate record")

// ErrNotFound indicates the queried row does not exist.
var ErrNotFound = errors.New("not found")

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}

// CreateComponent inserts a new component.
func (s *Store) CreateComponent(ctx context.Context, c *model.Component) (*model.Component, error) {
	const q = `INSERT INTO components (name, owner, description)
VALUES ($1, $2, $3)
RETURNING id, name, owner, description, status, created_at, updated_at`
	row := s.Pool.QueryRow(ctx, q, c.Name, c.Owner, c.Description)
	out := &model.Component{}
	if err := row.Scan(&out.ID, &out.Name, &out.Owner, &out.Description, &out.Status, &out.CreatedAt, &out.UpdatedAt); err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicate
		}
		return nil, err
	}
	return out, nil
}

// GetComponentByName fetches a component by its unique name.
func (s *Store) GetComponentByName(ctx context.Context, name string) (*model.Component, error) {
	const q = `SELECT id, name, owner, description, status, created_at, updated_at
FROM components WHERE name = $1`
	row := s.Pool.QueryRow(ctx, q, name)
	out := &model.Component{}
	err := row.Scan(&out.ID, &out.Name, &out.Owner, &out.Description, &out.Status, &out.CreatedAt, &out.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// GetComponentByID fetches a component by id.
func (s *Store) GetComponentByID(ctx context.Context, id int64) (*model.Component, error) {
	const q = `SELECT id, name, owner, description, status, created_at, updated_at
FROM components WHERE id = $1`
	row := s.Pool.QueryRow(ctx, q, id)
	out := &model.Component{}
	err := row.Scan(&out.ID, &out.Name, &out.Owner, &out.Description, &out.Status, &out.CreatedAt, &out.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListComponents returns a page of components ordered by id.
func (s *Store) ListComponents(ctx context.Context, limit, offset int) ([]model.Component, error) {
	const q = `SELECT id, name, owner, description, status, created_at, updated_at
FROM components ORDER BY id LIMIT $1 OFFSET $2`
	rows, err := s.Pool.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Component
	for rows.Next() {
		var c model.Component
		if err := rows.Scan(&c.ID, &c.Name, &c.Owner, &c.Description, &c.Status, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// UpdateComponentStatus transitions a component to a new status and returns
// the updated row.
func (s *Store) UpdateComponentStatus(ctx context.Context, componentID int64, status model.ComponentStatus) (*model.Component, error) {
	const q = `UPDATE components SET status = $2, updated_at = now() WHERE id = $1
RETURNING id, name, owner, description, status, created_at, updated_at`
	row := s.Pool.QueryRow(ctx, q, componentID, string(status))
	out := &model.Component{}
	if err := row.Scan(&out.ID, &out.Name, &out.Owner, &out.Description, &out.Status, &out.CreatedAt, &out.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return out, nil
}
