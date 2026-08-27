package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"

	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/store"
)

// SnapshotService persists resolution results and exports lockfiles for CI
// reproduction.
type SnapshotService struct {
	store  *store.Store
	resolv *ResolveService
}

// NewSnapshotService constructs a snapshot use-case service.
func NewSnapshotService(s *store.Store, r *ResolveService) *SnapshotService {
	return &SnapshotService{store: s, resolv: r}
}

// Create runs a resolution, persists a snapshot keyed by a canonical request
// hash, and returns the snapshot. Identical requests reuse the existing
// snapshot for idempotency.
func (ss *SnapshotService) Create(ctx context.Context, req model.CreateSnapshotRequest) (*model.SnapshotResponse, error) {
	hash := RequestHash(req.Requirements)

	if existing, err := ss.store.GetSnapshotByHash(ctx, hash); err == nil {
		return ss.toResponse(existing)
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}

	result, err := ss.resolv.Resolve(ctx, req.Requirements)
	if err != nil {
		return nil, err
	}

	payload := map[string]any{
		"requirements": req.Requirements,
		"resolved":     result.Resolved,
		"warnings":     result.Warnings,
	}
	snap, err := ss.store.CreateSnapshot(ctx, hash, payload)
	if err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			// A concurrent identical request won; re-read it.
			snap, err = ss.store.GetSnapshotByHash(ctx, hash)
			if err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	return ss.toResponse(snap)
}

// Get returns a stored snapshot by id.
func (ss *SnapshotService) Get(ctx context.Context, id int64) (*model.SnapshotResponse, error) {
	snap, err := ss.store.GetSnapshotByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return ss.toResponse(snap)
}

// Lockfile returns the pinned component/version set of a snapshot.
func (ss *SnapshotService) Lockfile(ctx context.Context, id int64) (*model.Lockfile, error) {
	snap, err := ss.store.GetSnapshotByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	var payload model.SnapshotPayload
	if err := store.UnmarshalPayload(snap.Payload, &payload); err != nil {
		return nil, err
	}
	return &model.Lockfile{Format: 1, Resolved: payload.Resolved}, nil
}

func (ss *SnapshotService) toResponse(snap *model.Snapshot) (*model.SnapshotResponse, error) {
	var payload model.SnapshotPayload
	if err := store.UnmarshalPayload(snap.Payload, &payload); err != nil {
		return nil, err
	}
	return &model.SnapshotResponse{
		ID:          snap.ID,
		RequestHash: snap.RequestHash,
		Resolved:    payload.Resolved,
		Warnings:    payload.Warnings,
		CreatedAt:   snap.CreatedAt,
	}, nil
}

// RequestHash computes a stable SHA-256 hash over a canonicalized list of
// requirements so identical requests map to the same snapshot.
func RequestHash(reqs []model.DependencyRequest) string {
	type canonReq struct {
		Component  string `json:"component"`
		Constraint string `json:"constraint"`
	}
	c := make([]canonReq, len(reqs))
	for i, r := range reqs {
		c[i] = canonReq{Component: r.Component, Constraint: r.Constraint}
	}
	sort.Slice(c, func(i, j int) bool { return c[i].Component < c[j].Component })
	data, _ := json.Marshal(c)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
