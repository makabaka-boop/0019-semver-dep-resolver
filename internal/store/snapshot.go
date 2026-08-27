package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"semver-dep-resolver/internal/model"
)

// CreateSnapshot persists a resolution snapshot keyed by request hash.
func (s *Store) CreateSnapshot(ctx context.Context, requestHash string, payload map[string]any) (*model.Snapshot, error) {
	const q = `INSERT INTO snapshots (request_hash, payload)
VALUES ($1, $2)
RETURNING id, request_hash, payload, created_at`
	row := s.Pool.QueryRow(ctx, q, requestHash, payload)
	out := &model.Snapshot{}
	if err := row.Scan(&out.ID, &out.RequestHash, &out.Payload, &out.CreatedAt); err != nil {
		if isUniqueViolation(err) {
			return nil, ErrDuplicate
		}
		return nil, err
	}
	return out, nil
}

// GetSnapshotByHash fetches a snapshot by its request hash for idempotency.
func (s *Store) GetSnapshotByHash(ctx context.Context, requestHash string) (*model.Snapshot, error) {
	const q = `SELECT id, request_hash, payload, created_at
FROM snapshots WHERE request_hash = $1`
	row := s.Pool.QueryRow(ctx, q, requestHash)
	out := &model.Snapshot{}
	if err := row.Scan(&out.ID, &out.RequestHash, &out.Payload, &out.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return out, nil
}

// GetSnapshotByID fetches a snapshot by primary key.
func (s *Store) GetSnapshotByID(ctx context.Context, id int64) (*model.Snapshot, error) {
	const q = `SELECT id, request_hash, payload, created_at
FROM snapshots WHERE id = $1`
	row := s.Pool.QueryRow(ctx, q, id)
	out := &model.Snapshot{}
	if err := row.Scan(&out.ID, &out.RequestHash, &out.Payload, &out.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return out, nil
}

// UnmarshalPayload decodes a snapshot's JSONB payload into a typed struct.
func UnmarshalPayload(payload map[string]any, dst any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}
