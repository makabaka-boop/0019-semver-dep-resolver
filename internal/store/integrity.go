package store

import (
	"context"
)

// IntegrityFinding is a single consistency issue detected by the background
// worker's periodic scan.
type IntegrityFinding struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// ScanIntegrity runs a set of defensive consistency checks over persisted
// data. It reports deprecated components that are still depended on by active
// versions and dependency edges whose source version has been yanked (stale
// edges that should be reviewed by a release engineer).
func (s *Store) ScanIntegrity(ctx context.Context) ([]IntegrityFinding, error) {
	var findings []IntegrityFinding

	deprecated, err := s.scanDeprecatedTargets(ctx)
	if err != nil {
		return nil, err
	}
	findings = append(findings, deprecated...)

	stale, err := s.scanStaleYankedEdges(ctx)
	if err != nil {
		return nil, err
	}
	findings = append(findings, stale...)

	return findings, nil
}

// scanDeprecatedTargets finds deprecated components still targeted by the
// dependency of a non-yanked version.
func (s *Store) scanDeprecatedTargets(ctx context.Context) ([]IntegrityFinding, error) {
	const q = `
SELECT DISTINCT c.name, vc.name, v.version
FROM dependencies d
JOIN components c ON c.id = d.target_component_id
JOIN versions v ON v.id = d.version_id
JOIN components vc ON vc.id = v.component_id
WHERE c.status = 'deprecated' AND v.status <> 'yanked'
ORDER BY c.name, vc.name`
	rows, err := s.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IntegrityFinding
	for rows.Next() {
		var target, source, version string
		if err := rows.Scan(&target, &source, &version); err != nil {
			return nil, err
		}
		out = append(out, IntegrityFinding{
			Kind:    "deprecated_target",
			Message: source + "@" + version + " depends on deprecated component " + target,
		})
	}
	return out, rows.Err()
}

// scanStaleYankedEdges finds dependency edges whose source version has been
// yanked, leaving behind no-longer-active edges.
func (s *Store) scanStaleYankedEdges(ctx context.Context) ([]IntegrityFinding, error) {
	const q = `
SELECT c.name, v.version, tc.name
FROM dependencies d
JOIN versions v ON v.id = d.version_id
JOIN components c ON c.id = v.component_id
JOIN components tc ON tc.id = d.target_component_id
WHERE v.status = 'yanked'
ORDER BY c.name, v.version`
	rows, err := s.Pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IntegrityFinding
	for rows.Next() {
		var source, version, target string
		if err := rows.Scan(&source, &version, &target); err != nil {
			return nil, err
		}
		out = append(out, IntegrityFinding{
			Kind:    "stale_yanked_edge",
			Message: source + "@" + version + " has a stale dependency on " + target,
		})
	}
	return out, rows.Err()
}
