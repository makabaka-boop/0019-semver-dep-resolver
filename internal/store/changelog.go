package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"semver-dep-resolver/internal/model"
)

// InsertChangelog records a mutation entry.
func (s *Store) InsertChangelog(ctx context.Context, c *model.Changelog) error {
	const q = `INSERT INTO changelogs (entity_type, entity_id, action, actor, payload)
VALUES ($1, $2, $3, $4, $5)`
	_, err := s.Pool.Exec(ctx, q, c.EntityType, c.EntityID, c.Action, c.Actor, c.Payload)
	return err
}

// ListChangelogs returns a filtered, paginated page of changelog entries.
func (s *Store) ListChangelogs(ctx context.Context, f model.ChangelogFilter) ([]model.Changelog, int, error) {
	where := "WHERE 1=1"
	args := []any{}
	argIdx := 1
	if f.EntityType != "" {
		where += " AND entity_type = $" + itoa(argIdx)
		args = append(args, f.EntityType)
		argIdx++
	}
	if f.EntityID > 0 {
		where += " AND entity_id = $" + itoa(argIdx)
		args = append(args, f.EntityID)
		argIdx++
	}
	if f.Action != "" {
		where += " AND action = $" + itoa(argIdx)
		args = append(args, f.Action)
		argIdx++
	}
	if f.Actor != "" {
		where += " AND actor = $" + itoa(argIdx)
		args = append(args, f.Actor)
		argIdx++
	}

	countQ := `SELECT count(*) FROM changelogs ` + where
	var total int
	if err := s.Pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQ := `SELECT id, entity_type, entity_id, action, actor, payload, created_at
FROM changelogs ` + where + ` ORDER BY id DESC LIMIT $` + itoa(argIdx) + ` OFFSET $` + itoa(argIdx+1)
	args = append(args, f.Limit, f.Offset)
	rows, err := s.Pool.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []model.Changelog
	for rows.Next() {
		var c model.Changelog
		var raw []byte
		if err := rows.Scan(&c.ID, &c.EntityType, &c.EntityID, &c.Action, &c.Actor, &raw, &c.CreatedAt); err != nil {
			return nil, 0, err
		}
		c.Payload = map[string]any{}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &c.Payload)
		}
		out = append(out, c)
	}
	return out, total, rows.Err()
}

// GetChangelogByID fetches a single changelog entry by primary key.
func (s *Store) GetChangelogByID(ctx context.Context, id int64) (*model.Changelog, error) {
	const q = `SELECT id, entity_type, entity_id, action, actor, payload, created_at
FROM changelogs WHERE id = $1`
	row := s.Pool.QueryRow(ctx, q, id)
	out := &model.Changelog{}
	var raw []byte
	err := row.Scan(&out.ID, &out.EntityType, &out.EntityID, &out.Action, &out.Actor, &raw, &out.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	out.Payload = map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out.Payload)
	}
	return out, nil
}

// GetPreviousChangelog returns the most recent changelog entry for the same
// entity that predates the given entry id.
func (s *Store) GetPreviousChangelog(ctx context.Context, entityType string, entityID int64, beforeID int64) (*model.Changelog, error) {
	const q = `SELECT id, entity_type, entity_id, action, actor, payload, created_at
FROM changelogs
WHERE entity_type = $1 AND entity_id = $2 AND id < $3
ORDER BY id DESC LIMIT 1`
	row := s.Pool.QueryRow(ctx, q, entityType, entityID, beforeID)
	out := &model.Changelog{}
	var raw []byte
	err := row.Scan(&out.ID, &out.EntityType, &out.EntityID, &out.Action, &out.Actor, &raw, &out.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	out.Payload = map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out.Payload)
	}
	return out, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
