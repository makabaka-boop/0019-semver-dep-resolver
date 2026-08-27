package resolver

import (
	"sync"
	"sync/atomic"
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

func TestResolveConcurrentMultiTargetTransitiveDependencies(t *testing.T) {
	l := &memLoader{
		components: map[int64]*model.Component{
			1: {ID: 1, Name: "a"},
			2: {ID: 2, Name: "b"},
			3: {ID: 3, Name: "c"},
		},
		versions: []model.Version{
			{ID: 101, ComponentID: 1, Version: "1.0.0", Status: model.VersionPublished},
			{ID: 201, ComponentID: 2, Version: "1.0.0", Status: model.VersionPublished},
			{ID: 301, ComponentID: 3, Version: "1.0.0", Status: model.VersionPublished},
		},
		dependencies: []store.ResolvedDependency{
			{VersionID: 101, SourceComponentID: 1, SourceVersion: "1.0.0", TargetComponentID: 2, TargetComponentName: "b", Constraint: ">=1.0.0 <2.0.0"},
			{VersionID: 101, SourceComponentID: 1, SourceVersion: "1.0.0", TargetComponentID: 3, TargetComponentName: "c", Constraint: ">=1.0.0 <2.0.0"},
		},
	}
	r := New(l)

	const attempts = 8
	type outcome struct {
		result model.ResolveResult
		err    error
	}

	start := make(chan struct{})
	outcomes := make(chan outcome, attempts)
	var ready sync.WaitGroup
	var finished sync.WaitGroup
	var calls int64
	ready.Add(attempts)
	finished.Add(attempts)
	for i := 0; i < attempts; i++ {
		go func() {
			defer finished.Done()
			ready.Done()
			<-start
			atomic.AddInt64(&calls, 1)
			result, err := r.Resolve([]model.DependencyRequest{{Component: "a", Constraint: ">=1.0.0 <2.0.0"}})
			outcomes <- outcome{result: result, err: err}
		}()
	}

	ready.Wait()
	close(start)
	finished.Wait()
	close(outcomes)

	if got := atomic.LoadInt64(&calls); got != attempts {
		t.Fatalf("Resolve call count = %d, want %d", got, attempts)
	}

	completed := 0
	for got := range outcomes {
		completed++
		if got.err != nil {
			t.Fatalf("Resolve returned error: %v", got.err)
		}
		if len(got.result.Warnings) != 0 {
			t.Fatalf("Resolve returned unexpected warnings: %v", got.result.Warnings)
		}
		want := []model.ResolvedVersion{
			{Component: "a", Version: "1.0.0"},
			{Component: "b", Version: "1.0.0"},
			{Component: "c", Version: "1.0.0"},
		}
		if len(got.result.Resolved) != len(want) {
			t.Fatalf("resolved records = %+v, want %+v", got.result.Resolved, want)
		}
		for i := range want {
			if got.result.Resolved[i] != want[i] {
				t.Fatalf("resolved record %d = %+v, want %+v", i, got.result.Resolved[i], want[i])
			}
		}
	}
	if completed != attempts {
		t.Fatalf("completed result count = %d, want %d", completed, attempts)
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
