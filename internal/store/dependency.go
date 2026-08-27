package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"semver-dep-resolver/internal/model"
)

// CreateDependency inserts a dependency row.
func (s *Store) CreateDependency(ctx context.Context, d *model.Dependency) (*model.Dependency, error) {
	const q = `INSERT INTO dependencies (version_id, target_component_id, "constraint")
VALUES ($1, $2, $3)
RETURNING id, version_id, target_component_id, "constraint", created_at`
	row := s.Pool.QueryRow(ctx, q, d.VersionID, d.TargetComponentID, d.Constraint)
	out := &model.Dependency{}
	if err := row.Scan(&out.ID, &out.VersionID, &out.TargetComponentID, &out.Constraint, &out.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicate
		}
		return nil, err
	}
	return out, nil
}

// ListDependenciesByVersion returns all constraints for a source version,
// joined with the target component name.
func (s *Store) ListDependenciesByVersion(ctx context.Context, versionID int64) ([]model.Dependency, error) {
	const q = `SELECT id, version_id, target_component_id, "constraint", created_at
FROM dependencies WHERE version_id = $1 ORDER BY id`
	rows, err := s.Pool.Query(ctx, q, versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Dependency
	for rows.Next() {
		var d model.Dependency
		if err := rows.Scan(&d.ID, &d.VersionID, &d.TargetComponentID, &d.Constraint, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ResolvedDependency is a dependency edge joined with source version and
// target component names for resolver use.
type ResolvedDependency struct {
	VersionID           int64
	SourceComponentID   int64
	SourceVersion       string
	TargetComponentID   int64
	TargetComponentName string
	Constraint          string
}

// AllDependencies loads all dependency edges for the resolver.
func (s *Store) AllDependencies(ctx context.Context) ([]ResolvedDependency, error) {
	const q = `SELECT d.version_id, v.component_id, v.version, d.target_component_id, c.name, d."constraint"
FROM dependencies d
JOIN versions v ON v.id = d.version_id
JOIN components c ON c.id = d.target_component_id
WHERE v.status <> 'yanked'
ORDER BY d.id`
	rows, err := s.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ResolvedDependency
	for rows.Next() {
		var r ResolvedDependency
		if err := rows.Scan(&r.VersionID, &r.SourceComponentID, &r.SourceVersion, &r.TargetComponentID, &r.TargetComponentName, &r.Constraint); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetVersionRef loads a component-name/version pair by version id.
func (s *Store) GetVersionRef(ctx context.Context, versionID int64) (string, string, error) {
	const q = `SELECT c.name, v.version FROM versions v
JOIN components c ON c.id = v.component_id WHERE v.id = $1`
	var name, ver string
	err := s.Pool.QueryRow(ctx, q, versionID).Scan(&name, &ver)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return name, ver, err
}

// ListDependenciesWithTarget loads all dependencies of a version joined with
// the target component name, keyed by target component name for diffing.
func (s *Store) ListDependenciesWithTarget(ctx context.Context, versionID int64) (map[string]string, error) {
	const q = `SELECT c.name, d."constraint"
FROM dependencies d
JOIN components c ON c.id = d.target_component_id
WHERE d.version_id = $1`
	rows, err := s.Pool.Query(ctx, q, versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var target, constraint string
		if err := rows.Scan(&target, &constraint); err != nil {
			return nil, err
		}
		out[target] = constraint
	}
	return out, rows.Err()
}
