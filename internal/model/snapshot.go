package model

import "time"

// Snapshot is a persisted resolution result used by CI to reproduce an
// installable dependency set.
type Snapshot struct {
	ID          int64          `json:"id"`
	RequestHash string         `json:"request_hash"`
	Payload     map[string]any `json:"payload"`
	CreatedAt   time.Time      `json:"created_at"`
}

// CreateSnapshotRequest is the body for POST /v1/resolve/snapshots.
type CreateSnapshotRequest struct {
	Actor        string              `json:"actor"`
	Requirements []DependencyRequest `json:"requirements"`
}

// SnapshotPayload is the structured content stored inside a Snapshot.
type SnapshotPayload struct {
	Requirements []DependencyRequest `json:"requirements"`
	Resolved     []ResolvedVersion   `json:"resolved"`
	Warnings     []string            `json:"warnings"`
}

// SnapshotResponse is the enriched snapshot returned to API callers.
type SnapshotResponse struct {
	ID          int64             `json:"id"`
	RequestHash string            `json:"request_hash"`
	Resolved    []ResolvedVersion `json:"resolved"`
	Warnings    []string          `json:"warnings"`
	CreatedAt   time.Time         `json:"created_at"`
}

// Lockfile is a machine-readable pin of resolved component versions.
type Lockfile struct {
	Format   int               `json:"format"`
	Resolved []ResolvedVersion `json:"resolved"`
}
