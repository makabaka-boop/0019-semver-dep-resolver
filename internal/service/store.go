package service

import (
	"semver-dep-resolver/internal/store"
)

// Services aggregates all use-case services over a single store.
type Services struct {
	Components *ComponentService
	Versions   *VersionService
	Resolve    *ResolveService
	Lifecycle  *LifecycleService
	Snapshots  *SnapshotService
	Graph      *GraphService
	Changelogs *ChangelogService
}

// NewServices constructs all use-case services.
func NewServices(s *store.Store) *Services {
	resolve := NewResolveService(s)
	return &Services{
		Components: NewComponentService(s),
		Versions:   NewVersionService(s),
		Resolve:    resolve,
		Lifecycle:  NewLifecycleService(s),
		Snapshots:  NewSnapshotService(s, resolve),
		Graph:      NewGraphService(s),
		Changelogs: NewChangelogService(s),
	}
}
