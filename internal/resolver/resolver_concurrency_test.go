package resolver

import (
	"fmt"
	"runtime"
	"sync"
	"testing"

	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/store"
)

func TestResolveConcurrentCallsKeepWorkingStateIsolated(t *testing.T) {
	const (
		componentCount = 32
		workerCount    = 16
		roundCount     = 16
	)

	components := make(map[int64]*model.Component, componentCount)
	versions := make([]model.Version, 0, componentCount)
	dependencies := make([]store.ResolvedDependency, 0, componentCount-1)
	for i := 0; i < componentCount; i++ {
		componentID := int64(i + 1)
		versionID := int64(1000 + i)
		name := fmt.Sprintf("component-%02d", i)
		components[componentID] = &model.Component{ID: componentID, Name: name}
		versions = append(versions, model.Version{
			ID:          versionID,
			ComponentID: componentID,
			Version:     "1.0.0",
			Status:      model.VersionPublished,
		})
		if i+1 < componentCount {
			dependencies = append(dependencies, store.ResolvedDependency{
				VersionID:            versionID,
				SourceComponentID:     componentID,
				SourceVersion:         "1.0.0",
				TargetComponentID:     componentID + 1,
				TargetComponentName:   fmt.Sprintf("component-%02d", i+1),
				Constraint:            ">=1.0.0",
			})
		}
	}

	r := New(&memLoader{
		components:   components,
		versions:     versions,
		dependencies: dependencies,
	})
	requirements := []model.DependencyRequest{{
		Component:  "component-00",
		Constraint: ">=1.0.0",
	}}

	previousProcs := runtime.GOMAXPROCS(4)
	t.Cleanup(func() { runtime.GOMAXPROCS(previousProcs) })

	ready := make(chan struct{}, workerCount)
	starts := make([]chan struct{}, roundCount)
	for round := range starts {
		starts[round] = make(chan struct{})
	}

	var workers sync.WaitGroup
	workers.Add(workerCount)
	for worker := 0; worker < workerCount; worker++ {
		go func(worker int) {
			defer workers.Done()
			for round, start := range starts {
				ready <- struct{}{}
				<-start

				result, err := r.Resolve(requirements)
				if err != nil {
					t.Errorf("worker %d round %d: Resolve returned error: %v", worker, round, err)
					continue
				}
				if len(result.Resolved) != componentCount {
					t.Errorf("worker %d round %d: got %d resolved components, want %d: %+v", worker, round, len(result.Resolved), componentCount, result.Resolved)
					continue
				}
				for i, resolved := range result.Resolved {
					wantComponent := fmt.Sprintf("component-%02d", i)
					if resolved.Component != wantComponent || resolved.Version != "1.0.0" {
						t.Errorf("worker %d round %d result %d: got %+v, want component %q at version 1.0.0", worker, round, i, resolved, wantComponent)
					}
				}
			}
		}(worker)
	}

	for _, start := range starts {
		for worker := 0; worker < workerCount; worker++ {
			<-ready
		}
		close(start)
	}
	workers.Wait()
}
