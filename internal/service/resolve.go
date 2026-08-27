package service

import (
	"context"

	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/resolver"
	"semver-dep-resolver/internal/store"
)

// ResolveService runs dependency resolution use cases.
type ResolveService struct {
	store *store.Store
}

// NewResolveService constructs a resolve use-case service.
func NewResolveService(s *store.Store) *ResolveService {
	return &ResolveService{store: s}
}

// Resolve loads the full published graph and delegates to the resolver.
func (rs *ResolveService) Resolve(ctx context.Context, reqs []model.DependencyRequest) (model.ResolveResult, error) {
	loader, err := rs.newLoader(ctx)
	if err != nil {
		return model.ResolveResult{}, err
	}
	r := resolver.New(loader)
	return r.Resolve(reqs)
}

type loader struct {
	components   map[int64]*model.Component
	versions     []model.Version
	dependencies []store.ResolvedDependency
}

func (l *loader) Components() map[int64]*model.Component   { return l.components }
func (l *loader) Versions() []model.Version                { return l.versions }
func (l *loader) Dependencies() []store.ResolvedDependency { return l.dependencies }

func (rs *ResolveService) newLoader(ctx context.Context) (*loader, error) {
	list, err := rs.store.ListComponents(ctx, 1000, 0)
	if err != nil {
		return nil, err
	}
	components := map[int64]*model.Component{}
	for i := range list {
		components[list[i].ID] = &list[i]
	}
	versions, err := rs.store.AllVersions(ctx)
	if err != nil {
		return nil, err
	}
	deps, err := rs.store.AllDependencies(ctx)
	if err != nil {
		return nil, err
	}
	return &loader{components: components, versions: versions, dependencies: deps}, nil
}
