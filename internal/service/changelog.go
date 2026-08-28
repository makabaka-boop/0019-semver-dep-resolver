package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/store"
)

// ChangelogService exposes the audit trail for querying and diffing.
type ChangelogService struct {
	store *store.Store
}

// NewChangelogService constructs a changelog use-case service.
func NewChangelogService(s *store.Store) *ChangelogService {
	return &ChangelogService{store: s}
}

// List returns a filtered page of changelog entries.
func (cs *ChangelogService) List(ctx context.Context, f model.ChangelogFilter) (*model.ChangelogPage, error) {
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 20
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	items, total, err := cs.store.ListChangelogs(ctx, f)
	if err != nil {
		return nil, err
	}
	return &model.ChangelogPage{Items: items, Total: total}, nil
}

// Diff compares two changelog entries and returns a flattened JSON diff.
func (cs *ChangelogService) Diff(ctx context.Context, id int64) (*model.ChangelogDiff, error) {
	cur, err := cs.store.GetChangelogByID(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	prev, err := cs.store.GetPreviousChangelog(ctx, cur.EntityType, cur.EntityID, cur.ID)
	if errors.Is(err, store.ErrNotFound) {
		return &model.ChangelogDiff{Before: nil, After: cur.Payload, Added: nil, Removed: nil, Changed: nil}, nil
	}
	if err != nil {
		return nil, err
	}

	added, removed, changed := DiffPayloads(prev.Payload, cur.Payload)
	return &model.ChangelogDiff{
		Before:  prev.Payload,
		After:   cur.Payload,
		Added:   added,
		Removed: removed,
		Changed: changed,
	}, nil
}

// DiffDependencies compares the dependency sets of two versions of the same
// component, producing added/removed/changed constraints.
func (cs *ChangelogService) DiffDependencies(ctx context.Context, componentName, version, against string) (*model.DependencyDiff, error) {
	c, err := cs.store.GetComponentByName(ctx, componentName)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	v, err := cs.store.GetVersionByComponentAndVersion(ctx, c.ID, version)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	av, err := cs.store.GetVersionByComponentAndVersion(ctx, c.ID, against)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}

	cur, err := cs.store.ListDependenciesWithTarget(ctx, v.ID)
	if err != nil {
		return nil, err
	}
	base, err := cs.store.ListDependenciesWithTarget(ctx, av.ID)
	if err != nil {
		return nil, err
	}

	result := &model.DependencyDiff{Component: componentName, Version: version, Against: against}
	for target, con := range cur {
		old, ok := base[target]
		if !ok {
			result.Added = append(result.Added, model.DependencyChange{Component: target, Constraint: con})
		} else if old != con {
			result.Changed = append(result.Changed, model.DependencyPair{Component: target, From: old, To: con})
		}
	}
	for target, con := range base {
		if _, ok := cur[target]; !ok {
			result.Removed = append(result.Removed, model.DependencyChange{Component: target, Constraint: con})
		}
	}
	return result, nil
}

// DiffPayloads flattens two JSON objects into sorted added/removed/changed
// key lists.
func DiffPayloads(before, after map[string]any) (added, removed, changed []model.JSONDiffKeyValue) {
	b := flatten(before)
	a := flatten(after)

	for k, v := range a {
		old, ok := b[k]
		if !ok {
			added = append(added, model.JSONDiffKeyValue{Key: k, From: nil, To: v})
		} else if !jsonEqual(old, v) {
			changed = append(changed, model.JSONDiffKeyValue{Key: k, From: old, To: v})
		}
	}
	for k, v := range b {
		if _, ok := a[k]; !ok {
			removed = append(removed, model.JSONDiffKeyValue{Key: k, From: v, To: nil})
		}
	}
	sort.Slice(added, func(i, j int) bool { return added[i].Key < added[j].Key })
	sort.Slice(removed, func(i, j int) bool { return removed[i].Key < removed[j].Key })
	sort.Slice(changed, func(i, j int) bool { return changed[i].Key < changed[j].Key })
	return added, removed, changed
}

func flatten(m map[string]any) map[string]any {
	out := map[string]any{}
	var walk func(prefix string, v any)
	walk = func(prefix string, v any) {
		switch t := v.(type) {
		case map[string]any:
			for k, val := range t {
				key := k
				if prefix != "" {
					key = prefix + "." + k
				}
				walk(key, val)
			}
		case []any:
			for i, val := range t {
				walk(fmt.Sprintf("%s[%d]", prefix, i), val)
			}
		default:
			out[prefix] = v
		}
	}
	walk("", m)
	return out
}

func jsonEqual(a, b any) bool {
	aj, errA := json.Marshal(a)
	bj, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return false
	}
	return string(aj) == string(bj)
}
