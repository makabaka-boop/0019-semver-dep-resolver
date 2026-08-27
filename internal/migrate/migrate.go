// Package migrate executes embedded SQL migrations against PostgreSQL.
package migrate

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

var migrations = []string{
	`
CREATE TABLE IF NOT EXISTS components (
	id BIGSERIAL PRIMARY KEY,
	name TEXT NOT NULL UNIQUE,
	owner TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'active',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);`,
	`
CREATE TABLE IF NOT EXISTS versions (
	id BIGSERIAL PRIMARY KEY,
	component_id BIGINT NOT NULL REFERENCES components(id) ON DELETE CASCADE,
	version TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'published',
	published_by TEXT NOT NULL DEFAULT '',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	UNIQUE (component_id, version)
);`,
	`
CREATE INDEX IF NOT EXISTS idx_versions_component ON versions(component_id);`,
	`
CREATE TABLE IF NOT EXISTS dependencies (
	id BIGSERIAL PRIMARY KEY,
	version_id BIGINT NOT NULL REFERENCES versions(id) ON DELETE CASCADE,
	target_component_id BIGINT NOT NULL REFERENCES components(id) ON DELETE CASCADE,
	"constraint" TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	UNIQUE (version_id, target_component_id)
);`,
	`
CREATE INDEX IF NOT EXISTS idx_dependencies_version ON dependencies(version_id);`,
	`
CREATE TABLE IF NOT EXISTS changelogs (
	id BIGSERIAL PRIMARY KEY,
	entity_type TEXT NOT NULL,
	entity_id BIGINT NOT NULL,
	action TEXT NOT NULL,
	actor TEXT NOT NULL DEFAULT '',
	payload JSONB NOT NULL DEFAULT '{}',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);`,
	`
CREATE INDEX IF NOT EXISTS idx_changelogs_entity ON changelogs(entity_type, entity_id);`,
	`
CREATE TABLE IF NOT EXISTS snapshots (
	id BIGSERIAL PRIMARY KEY,
	request_hash TEXT NOT NULL UNIQUE,
	payload JSONB NOT NULL DEFAULT '{}',
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);`,
	`
CREATE INDEX IF NOT EXISTS idx_snapshots_created ON snapshots(created_at);`,
}

// Up runs all migrations that have not yet been applied.
func Up(ctx context.Context, pool *pgxpool.Pool) error {
	for i, m := range migrations {
		if _, err := pool.Exec(ctx, m); err != nil {
			return fmt.Errorf("migration %d failed: %w", i, err)
		}
	}
	return nil
}
