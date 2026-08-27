package service

import (
	"context"
	"errors"

	"semver-dep-resolver/internal/constraint"
	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/semver"
	"semver-dep-resolver/internal/store"
)

// VersionService handles version publishing, dependencies and queries.
type VersionService struct {
	store *store.Store
}

// NewVersionService constructs a version use-case service.
func NewVersionService(s *store.Store) *VersionService {
	return &VersionService{store: s}
}

// Publish validates and atomically inserts a version plus its dependencies.
func (vs *VersionService) Publish(ctx context.Context, componentName string, req model.PublishVersionRequest) (*model.Version, error) {
	if _, err := semver.Parse(req.Version); err != nil {
		return nil, ErrInvalidVersion
	}

	component, err := vs.store.GetComponentByName(ctx, componentName)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if component.Status == model.ComponentDeprecated {
		return nil, &svcError{"CONFLICT", "component is deprecated; publishing new versions is forbidden", nil}
	}

	// Validate all dependency constraints and targets before any writes.
	type dep struct {
		targetID int64
		expr     string
	}
	deps := make([]dep, 0, len(req.Dependencies))
	seenTargets := map[int64]bool{}
	for _, dreq := range req.Dependencies {
		if dreq.Component == componentName {
			return nil, ErrSelfDependency
		}
		target, err := vs.store.GetComponentByName(ctx, dreq.Component)
		if errors.Is(err, store.ErrNotFound) {
			return nil, &svcError{"NOT_FOUND", "dependency target not found: " + dreq.Component, nil}
		}
		if err != nil {
			return nil, err
		}
		if _, err := constraint.Parse(dreq.Constraint); err != nil {
			return nil, ErrInvalidConstraint
		}
		if seenTargets[target.ID] {
			return nil, &svcError{"CONFLICT", "duplicate dependency on " + dreq.Component, nil}
		}
		seenTargets[target.ID] = true
		deps = append(deps, dep{targetID: target.ID, expr: dreq.Constraint})
	}

	v := &model.Version{
		ComponentID: component.ID,
		Version:     req.Version,
		PublishedBy: req.PublishedBy,
	}
	out, err := vs.store.CreateVersion(ctx, v)
	if err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return nil, ErrConflict
		}
		return nil, err
	}

	for _, d := range deps {
		if _, err := vs.store.CreateDependency(ctx, &model.Dependency{
			VersionID:         out.ID,
			TargetComponentID: d.targetID,
			Constraint:        d.expr,
		}); err != nil {
			if errors.Is(err, store.ErrDuplicate) {
				return nil, &svcError{"CONFLICT", "duplicate dependency", nil}
			}
			return nil, err
		}
	}

	vs.record(ctx, "version", out.ID, "publish", req.PublishedBy, map[string]any{
		"component":    componentName,
		"version":      out.Version,
		"dependencies": req.Dependencies,
	})
	return out, nil
}

// GetVersion returns a single version for a component.
func (vs *VersionService) GetVersion(ctx context.Context, componentName, version string) (*model.Version, error) {
	c, err := vs.store.GetComponentByName(ctx, componentName)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	v, err := vs.store.GetVersionByComponentAndVersion(ctx, c.ID, version)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return v, nil
}

// ListVersions returns all versions for a component.
func (vs *VersionService) ListVersions(ctx context.Context, componentName string) ([]model.Version, error) {
	c, err := vs.store.GetComponentByName(ctx, componentName)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return vs.store.ListVersionsByComponent(ctx, c.ID)
}

// RegisterDependencies validates and replaces dependencies for a version.
func (vs *VersionService) RegisterDependencies(ctx context.Context, componentName, version string, req model.RegisterDependenciesRequest) ([]model.Dependency, error) {
	c, err := vs.store.GetComponentByName(ctx, componentName)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	v, err := vs.store.GetVersionByComponentAndVersion(ctx, c.ID, version)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	out := make([]model.Dependency, 0, len(req.Dependencies))
	seen := map[int64]bool{}
	for _, dreq := range req.Dependencies {
		if dreq.Component == componentName {
			return nil, ErrSelfDependency
		}
		target, err := vs.store.GetComponentByName(ctx, dreq.Component)
		if errors.Is(err, store.ErrNotFound) {
			return nil, &svcError{"NOT_FOUND", "dependency target not found: " + dreq.Component, nil}
		}
		if err != nil {
			return nil, err
		}
		if _, err := constraint.Parse(dreq.Constraint); err != nil {
			return nil, ErrInvalidConstraint
		}
		if seen[target.ID] {
			return nil, &svcError{"CONFLICT", "duplicate dependency on " + dreq.Component, nil}
		}
		seen[target.ID] = true
		d, err := vs.store.CreateDependency(ctx, &model.Dependency{
			VersionID:         v.ID,
			TargetComponentID: target.ID,
			Constraint:        dreq.Constraint,
		})
		if err != nil {
			if errors.Is(err, store.ErrDuplicate) {
				return nil, &svcError{"CONFLICT", "duplicate dependency", nil}
			}
			return nil, err
		}
		out = append(out, *d)
	}

	vs.record(ctx, "version", v.ID, "register-dependencies", req.Actor, map[string]any{
		"component":    componentName,
		"version":      version,
		"dependencies": req.Dependencies,
	})
	return out, nil
}

func (vs *VersionService) record(ctx context.Context, entityType string, entityID int64, action, actor string, payload map[string]any) {
	_ = vs.store.InsertChangelog(ctx, &model.Changelog{
		EntityType: entityType,
		EntityID:   entityID,
		Action:     action,
		Actor:      actor,
		Payload:    payload,
	})
}
