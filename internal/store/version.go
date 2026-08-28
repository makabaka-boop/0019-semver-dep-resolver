package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"semver-dep-resolver/internal/model"
)

// CreateVersion inserts a new version row.
func (s *Store) CreateVersion(ctx context.Context, v *model.Version) (*model.Version, error) {
	const q = `INSERT INTO versions (component_id, version, published_by)
VALUES ($1, $2, $3)
RETURNING id, component_id, version, status, published_by, created_at`
	row := s.Pool.QueryRow(ctx, q, v.ComponentID, v.Version, v.PublishedBy)
	out := &model.Version{}
	if err := row.Scan(&out.ID, &out.ComponentID, &out.Version, &out.Status, &out.PublishedBy, &out.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicate
		}
		return nil, err
	}
	return out, nil
}

// GetVersionByComponentAndVersion fetches a specific version.
func (s *Store) GetVersionByComponentAndVersion(ctx context.Context, componentID int64, version string) (*model.Version, error) {
	const q = `SELECT id, component_id, version, status, published_by, created_at
FROM versions WHERE component_id = $1 AND version = $2`
	row := s.Pool.QueryRow(ctx, q, componentID, version)
	out := &model.Version{}
	err := row.Scan(&out.ID, &out.ComponentID, &out.Version, &out.Status, &out.PublishedBy, &out.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ListVersionsByComponent returns all versions of a component ordered descending.
func (s *Store) ListVersionsByComponent(ctx context.Context, componentID int64) ([]model.Version, error) {
	const q = `SELECT id, component_id, version, status, published_by, created_at
FROM versions WHERE component_id = $1 ORDER BY id`
	rows, err := s.Pool.Query(ctx, q, componentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Version
	for rows.Next() {
		var v model.Version
		if err := rows.Scan(&v.ID, &v.ComponentID, &v.Version, &v.Status, &v.PublishedBy, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// UpdateVersionStatus transitions a version to a new lifecycle status and
// returns the updated row.
func (s *Store) UpdateVersionStatus(ctx context.Context, versionID int64, status model.VersionStatus) (*model.Version, error) {
	const q = `UPDATE versions SET status = $2 WHERE id = $1
RETURNING id, component_id, version, status, published_by, created_at`
	row := s.Pool.QueryRow(ctx, q, versionID, string(status))
	out := &model.Version{}
	if err := row.Scan(&out.ID, &out.ComponentID, &out.Version, &out.Status, &out.PublishedBy, &out.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return out, nil
}

// GetVersionByID fetches a single version by its primary key.
func (s *Store) GetVersionByID(ctx context.Context, id int64) (*model.Version, error) {
	const q = `SELECT id, component_id, version, status, published_by, created_at
FROM versions WHERE id = $1`
	row := s.Pool.QueryRow(ctx, q, id)
	out := &model.Version{}
	err := row.Scan(&out.ID, &out.ComponentID, &out.Version, &out.Status, &out.PublishedBy, &out.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return out, err
}

// AllVersions returns every non-yanked version across all components for
// resolver use. Deprecated versions participate but produce a warning.
func (s *Store) AllVersions(ctx context.Context) ([]model.Version, error) {
	const q = `SELECT v.id, v.component_id, v.version, v.status, v.published_by, v.created_at
FROM versions v WHERE v.status <> 'yanked' ORDER BY v.component_id, v.id`
	rows, err := s.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Version
	for rows.Next() {
		var v model.Version
		if err := rows.Scan(&v.ID, &v.ComponentID, &v.Version, &v.Status, &v.PublishedBy, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
