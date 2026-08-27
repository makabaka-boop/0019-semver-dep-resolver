package resolver

import (
	"errors"
	"testing"

	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/store"
)

type memLoader struct {
	components   map[int64]*model.Component
	versions     []model.Version
	dependencies []store.ResolvedDependency
}

func (l *memLoader) Components() map[int64]*model.Component   { return l.components }
func (l *memLoader) Versions() []model.Version                { return l.versions }
func (l *memLoader) Dependencies() []store.ResolvedDependency { return l.dependencies }

func TestResolveSingleCandidate(t *testing.T) {
	l := &memLoader{
		components: map[int64]*model.Component{
			1: {ID: 1, Name: "a"},
		},
		versions: []model.Version{
			{ID: 101, ComponentID: 1, Version: "1.0.0", Status: model.VersionPublished},
		},
	}
	r := New(l)
	res, err := r.Resolve([]model.DependencyRequest{{Component: "a", Constraint: ">=1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Resolved) != 1 || res.Resolved[0].Version != "1.0.0" {
		t.Fatalf("unexpected result: %+v", res.Resolved)
	}
}

func TestResolveMaxVersion(t *testing.T) {
	l := &memLoader{
		components: map[int64]*model.Component{
			1: {ID: 1, Name: "a"},
		},
		versions: []model.Version{
			{ID: 101, ComponentID: 1, Version: "1.0.0", Status: model.VersionPublished},
			{ID: 102, ComponentID: 1, Version: "1.5.0", Status: model.VersionPublished},
			{ID: 103, ComponentID: 1, Version: "2.0.0", Status: model.VersionPublished},
		},
	}
	r := New(l)
	res, err := r.Resolve([]model.DependencyRequest{{Component: "a", Constraint: ">=1.0.0 <2.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Resolved) != 1 || res.Resolved[0].Version != "1.5.0" {
		t.Fatalf("unexpected result: %+v", res.Resolved)
	}
}

func TestResolveTransitive(t *testing.T) {
	l := &memLoader{
		components: map[int64]*model.Component{
			1: {ID: 1, Name: "a"},
			2: {ID: 2, Name: "b"},
		},
		versions: []model.Version{
			{ID: 101, ComponentID: 1, Version: "1.0.0", Status: model.VersionPublished},
			{ID: 201, ComponentID: 2, Version: "1.5.0", Status: model.VersionPublished},
		},
		dependencies: []store.ResolvedDependency{
			{VersionID: 101, SourceComponentID: 1, SourceVersion: "1.0.0", TargetComponentID: 2, TargetComponentName: "b", Constraint: ">=1.0.0 <2.0.0"},
		},
	}
	r := New(l)
	res, err := r.Resolve([]model.DependencyRequest{{Component: "a", Constraint: ">=1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Resolved) != 2 {
		t.Fatalf("unexpected result: %+v", res.Resolved)
	}
}

func TestResolveTransitiveDependencyWithoutCandidateIsUnresolvable(t *testing.T) {
	l := &memLoader{
		components: map[int64]*model.Component{
			1: {ID: 1, Name: "a"},
			2: {ID: 2, Name: "b"},
		},
		versions: []model.Version{
			{ID: 101, ComponentID: 1, Version: "1.0.0", Status: model.VersionPublished},
			{ID: 201, ComponentID: 2, Version: "1.0.0", Status: model.VersionPublished},
		},
		dependencies: []store.ResolvedDependency{
			{VersionID: 101, SourceComponentID: 1, SourceVersion: "1.0.0", TargetComponentID: 2, TargetComponentName: "b", Constraint: ">=2.0.0"},
		},
	}

	result, err := New(l).Resolve([]model.DependencyRequest{{Component: "a", Constraint: ">=1.0.0"}})
	if err == nil {
		t.Fatalf("expected ErrUnresolvable, got nil with partial result: %+v", result.Resolved)
	}
	var unresolvable *ErrUnresolvable
	if !errors.As(err, &unresolvable) {
		t.Fatalf("expected ErrUnresolvable, got %T: %v", err, err)
	}
	if len(unresolvable.Conflicts) != 1 {
		t.Fatalf("expected one conflict, got %+v", unresolvable.Conflicts)
	}
	conflict := unresolvable.Conflicts[0]
	if conflict.Component != "b" || conflict.Constraint != ">=2.0.0" || conflict.Reason != "no version satisfies constraint" {
		t.Fatalf("unexpected conflict: %+v", conflict)
	}
	if len(result.Resolved) != 0 {
		t.Fatalf("unresolvable dependency graph returned usable partial result: %+v", result.Resolved)
	}
}

func TestResolveConflict(t *testing.T) {
	l := &memLoader{
		components: map[int64]*model.Component{
			1: {ID: 1, Name: "a"},
		},
		versions: []model.Version{
			{ID: 101, ComponentID: 1, Version: "1.0.0", Status: model.VersionPublished},
		},
	}
	r := New(l)
	_, err := r.Resolve([]model.DependencyRequest{{Component: "a", Constraint: ">=2.0.0"}})
	if err == nil {
		t.Fatal("expected unresolvable error")
	}
	ue, ok := err.(*ErrUnresolvable)
	if !ok || len(ue.Conflicts) == 0 || ue.Conflicts[0].Component != "a" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestResolveCycle(t *testing.T) {
	l := &memLoader{
		components: map[int64]*model.Component{
			1: {ID: 1, Name: "a"},
			2: {ID: 2, Name: "b"},
		},
		versions: []model.Version{
			{ID: 101, ComponentID: 1, Version: "1.0.0", Status: model.VersionPublished},
			{ID: 201, ComponentID: 2, Version: "1.0.0", Status: model.VersionPublished},
		},
		dependencies: []store.ResolvedDependency{
			{VersionID: 101, SourceComponentID: 1, SourceVersion: "1.0.0", TargetComponentID: 2, TargetComponentName: "b", Constraint: ">=1.0.0"},
			{VersionID: 201, SourceComponentID: 2, SourceVersion: "1.0.0", TargetComponentID: 1, TargetComponentName: "a", Constraint: ">=1.0.0"},
		},
	}
	r := New(l)
	_, err := r.Resolve([]model.DependencyRequest{{Component: "a", Constraint: ">=1.0.0"}})
	if err == nil {
		t.Fatal("expected cycle error")
	}
	ce, ok := err.(*ErrCycle)
	if !ok || len(ce.Cycles) == 0 {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestYankedExcluded(t *testing.T) {
	l := &memLoader{
		components: map[int64]*model.Component{
			1: {ID: 1, Name: "a"},
		},
		versions: []model.Version{
			{ID: 101, ComponentID: 1, Version: "1.0.0", Status: model.VersionPublished},
			{ID: 102, ComponentID: 1, Version: "2.0.0", Status: model.VersionYanked},
		},
	}
	r := New(l)
	res, err := r.Resolve([]model.DependencyRequest{{Component: "a", Constraint: ">=1.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Resolved) != 1 || res.Resolved[0].Version != "1.0.0" {
		t.Fatalf("yanked version should be excluded: %+v", res.Resolved)
	}
}

func TestDeprecatedWarns(t *testing.T) {
	l := &memLoader{
		components: map[int64]*model.Component{
			1: {ID: 1, Name: "a"},
		},
		versions: []model.Version{
			{ID: 101, ComponentID: 1, Version: "1.0.0", Status: model.VersionPublished},
			{ID: 102, ComponentID: 1, Version: "2.0.0", Status: model.VersionDeprecated},
		},
	}
	r := New(l)
	res, err := r.Resolve([]model.DependencyRequest{{Component: "a", Constraint: ">=2.0.0"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Resolved) != 1 || res.Resolved[0].Version != "2.0.0" {
		t.Fatalf("deprecated version should participate: %+v", res.Resolved)
	}
	if len(res.Warnings) == 0 {
		t.Fatalf("expected deprecation warning, got none")
	}
}
