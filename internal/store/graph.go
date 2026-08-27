package store

import (
	"context"

	"semver-dep-resolver/internal/model"
)

// DependentsRow is a single reverse-dependency traversal result.
type DependentsRow struct {
	Component  string
	Version    string
	Constraint string
	Depth      int
	Status     model.VersionStatus
}

// ListDependents walks the dependency graph in reverse from a target
// component using a recursive CTE, returning all transitive dependents up to
// the given depth limit.
func (s *Store) ListDependents(ctx context.Context, componentID int64, maxDepth int) ([]DependentsRow, error) {
	const q = `
WITH RECURSIVE deps AS (
	SELECT d.version_id, v.component_id, v.version, v.status, d.constraint, c.id AS target_id, 1 AS depth
	FROM dependencies d
	JOIN versions v ON v.id = d.version_id
	JOIN components c ON c.id = v.component_id
	WHERE d.target_component_id = $1 AND v.status <> 'yanked'
	UNION ALL
	SELECT d.version_id, v.component_id, v.version, v.status, d.constraint, c.id, deps.depth + 1
	FROM dependencies d
	JOIN versions v ON v.id = d.version_id
	JOIN components c ON c.id = v.component_id
	JOIN deps ON deps.component_id = d.target_component_id
	WHERE deps.depth < $2 AND v.status <> 'yanked'
)
SELECT DISTINCT c.name, deps.version, deps.constraint, deps.depth, deps.status
FROM deps
JOIN components c ON c.id = deps.component_id
ORDER BY deps.depth, c.name`
	rows, err := s.Pool.Query(ctx, q, componentID, maxDepth)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DependentsRow
	for rows.Next() {
		var r DependentsRow
		if err := rows.Scan(&r.Component, &r.Version, &r.Constraint, &r.Depth, &r.Status); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DependencyEdge is a flattened forward dependency edge for graph export.
type DependencyEdge struct {
	FromComponentID int64
	FromComponent   string
	FromVersion     string
	ToComponent     string
	Constraint      string
	Status          model.VersionStatus
}

// ListDependencyEdges loads all forward dependency edges (non-yanked
// sources) for graph export, optionally restricted to one component's
// transitive reachable set.
func (s *Store) ListDependencyEdges(ctx context.Context) ([]DependencyEdge, error) {
	const q = `
SELECT v.component_id, c.name, v.version, tc.name, d."constraint", v.status
FROM dependencies d
JOIN versions v ON v.id = d.version_id
JOIN components c ON c.id = v.component_id
JOIN components tc ON tc.id = d.target_component_id
WHERE v.status <> 'yanked'
ORDER BY c.name, v.version, tc.name`
	rows, err := s.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DependencyEdge
	for rows.Next() {
		var e DependencyEdge
		if err := rows.Scan(&e.FromComponentID, &e.FromComponent, &e.FromVersion, &e.ToComponent, &e.Constraint, &e.Status); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
