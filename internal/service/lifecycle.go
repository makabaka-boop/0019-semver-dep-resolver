package service

import (
	"context"
	"errors"

	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/store"
)

// LifecycleService handles component and version status transitions.
type LifecycleService struct {
	store *store.Store
}

// NewLifecycleService constructs a lifecycle use-case service.
func NewLifecycleService(s *store.Store) *LifecycleService {
	return &LifecycleService{store: s}
}

// DeprecateComponent transitions a component from active to deprecated.
// Deprecated components may no longer receive new versions.
func (ls *LifecycleService) DeprecateComponent(ctx context.Context, name string, req model.StatusChangeRequest) (*model.Component, error) {
	c, err := ls.store.GetComponentByName(ctx, name)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if c.Status == model.ComponentDeprecated {
		return nil, &svcError{"CONFLICT", "component already deprecated", nil}
	}
	out, err := ls.store.UpdateComponentStatus(ctx, c.ID, model.ComponentDeprecated)
	if err != nil {
		return nil, err
	}
	ls.store.InsertChangelog(ctx, &model.Changelog{
		EntityType: "component",
		EntityID:   out.ID,
		Action:     "deprecate",
		Actor:      req.Actor,
		Payload:    map[string]any{"name": out.Name, "reason": req.Reason, "from": string(c.Status), "to": "deprecated"},
	})
	return out, nil
}

// DeprecateVersion transitions a version from published to deprecated.
func (ls *LifecycleService) DeprecateVersion(ctx context.Context, componentName, version string, req model.StatusChangeRequest) (*model.Version, error) {
	c, err := ls.store.GetComponentByName(ctx, componentName)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	v, err := ls.store.GetVersionByComponentAndVersion(ctx, c.ID, version)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return ls.transitionVersion(ctx, v, model.VersionDeprecated, req)
}

// YankVersion transitions a version from deprecated to yanked. Yanked
// versions are excluded from resolution.
func (ls *LifecycleService) YankVersion(ctx context.Context, componentName, version string, req model.StatusChangeRequest) (*model.Version, error) {
	c, err := ls.store.GetComponentByName(ctx, componentName)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	v, err := ls.store.GetVersionByComponentAndVersion(ctx, c.ID, version)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return ls.transitionVersion(ctx, v, model.VersionYanked, req)
}

// UnyankVersion reverses a mistaken yank, returning the version to
// deprecated status.
func (ls *LifecycleService) UnyankVersion(ctx context.Context, componentName, version string, req model.StatusChangeRequest) (*model.Version, error) {
	c, err := ls.store.GetComponentByName(ctx, componentName)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	v, err := ls.store.GetVersionByComponentAndVersion(ctx, c.ID, version)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return ls.transitionVersion(ctx, v, model.VersionDeprecated, req)
}

// transitionVersion enforces the version lifecycle state machine:
// published -> deprecated -> yanked (with yanked -> deprecated for unyank).
func (ls *LifecycleService) transitionVersion(ctx context.Context, v *model.Version, target model.VersionStatus, req model.StatusChangeRequest) (*model.Version, error) {
	action := string(target)
	if target == model.VersionDeprecated && v.Status == model.VersionYanked {
		action = "unyank"
	}
	if err := validateVersionTransition(v.Status, target); err != nil {
		return nil, err
	}

	out, err := ls.store.UpdateVersionStatus(ctx, v.ID, target)
	if err != nil {
		return nil, err
	}
	ls.store.InsertChangelog(ctx, &model.Changelog{
		EntityType: "version",
		EntityID:   out.ID,
		Action:     action,
		Actor:      req.Actor,
		Payload: map[string]any{
			"version": out.Version,
			"from":    string(v.Status),
			"to":      string(out.Status),
			"reason":  req.Reason,
		},
	})
	return out, nil
}

// validateVersionTransition returns a service error when the requested
// transition violates the allowed lifecycle state machine.
func validateVersionTransition(current, target model.VersionStatus) error {
	switch {
	case target == model.VersionDeprecated && current == model.VersionPublished:
		// published -> deprecated
	case target == model.VersionDeprecated && current == model.VersionDeprecated:
		return &svcError{"CONFLICT", "version already deprecated", nil}
	case target == model.VersionDeprecated && current == model.VersionYanked:
		// unyank: yanked -> deprecated
	case target == model.VersionYanked && current == model.VersionDeprecated:
		// deprecated -> yanked
	case target == model.VersionYanked && current == model.VersionYanked:
		return &svcError{"CONFLICT", "version already yanked", nil}
	case target == model.VersionYanked && current == model.VersionPublished:
		return &svcError{"CONFLICT", "version must be deprecated before yanking", nil}
	default:
		return &svcError{"CONFLICT", "invalid version status transition", nil}
	}
	return nil
}
