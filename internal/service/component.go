package service

import (
	"context"
	"errors"

	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/store"
)

// ComponentService handles component creation and queries.
type ComponentService struct {
	store *store.Store
}

// NewComponentService constructs a component use-case service.
func NewComponentService(s *store.Store) *ComponentService {
	return &ComponentService{store: s}
}

// Create validates and persists a component, recording a changelog entry.
func (cs *ComponentService) Create(ctx context.Context, req model.CreateComponentRequest) (*model.Component, error) {
	if !ValidatePackageName(req.Name) {
		return nil, ErrInvalidPackage
	}
	if req.Owner == "" {
		return nil, &svcError{"INVALID_ARGUMENT", "owner is required", nil}
	}
	c := &model.Component{Name: req.Name, Owner: req.Owner, Description: req.Description}
	out, err := cs.store.CreateComponent(ctx, c)
	if err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return nil, ErrConflict
		}
		return nil, err
	}
	cs.record(ctx, "component", out.ID, "create", req.Owner, map[string]any{"name": out.Name})
	return out, nil
}

// Get returns a component by name.
func (cs *ComponentService) Get(ctx context.Context, name string) (*model.Component, error) {
	c, err := cs.store.GetComponentByName(ctx, name)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

// List returns a page of components.
func (cs *ComponentService) List(ctx context.Context, limit, offset int) ([]model.Component, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return cs.store.ListComponents(ctx, limit, offset)
}

func (cs *ComponentService) record(ctx context.Context, entityType string, entityID int64, action, actor string, payload map[string]any) {
	_ = cs.store.InsertChangelog(ctx, &model.Changelog{
		EntityType: entityType,
		EntityID:   entityID,
		Action:     action,
		Actor:      actor,
		Payload:    payload,
	})
}
