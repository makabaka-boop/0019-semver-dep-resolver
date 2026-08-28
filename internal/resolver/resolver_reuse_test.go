package resolver

import (
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"semver-dep-resolver/internal/model"
)

func reusableResolverFixture() (*Resolver, []model.DependencyRequest, model.ResolveResult) {
	loader := &memLoader{
		components: map[int64]*model.Component{
			1: {ID: 1, Name: "a"},
		},
		versions: []model.Version{
			{ID: 101, ComponentID: 1, Version: "1.0.0", Status: model.VersionPublished},
		},
	}
	requests := []model.DependencyRequest{{Component: "a", Constraint: ">=1.0.0"}}
	want := model.ResolveResult{
		Resolved: []model.ResolvedVersion{{Component: "a", Version: "1.0.0"}},
	}
	return New(loader), requests, want
}

func TestResolverCanBeReusedForSequentialResolve(t *testing.T) {
	resolver, requests, want := reusableResolverFixture()

	first, err := resolver.Resolve(requests)
	if err != nil {
		t.Fatalf("first Resolve returned error: %v", err)
	}
	if !reflect.DeepEqual(first, want) {
		t.Fatalf("first Resolve result = %+v, want %+v", first, want)
	}

	second, err := resolver.Resolve(requests)
	if err != nil {
		t.Fatalf("second Resolve returned error: %v", err)
	}
	if !reflect.DeepEqual(second, want) {
		t.Fatalf("second Resolve result = %+v, want %+v", second, want)
	}
	if !reflect.DeepEqual(second, first) {
		t.Fatalf("reused resolver returned different results: first=%+v second=%+v", first, second)
	}
}

func TestResolverConcurrentReuseCompletesBothCalls(t *testing.T) {
	resolver, requests, want := reusableResolverFixture()

	type outcome struct {
		result     model.ResolveResult
		err        error
		panicValue any
	}

	const calls = 2
	outcomes := make([]outcome, calls)
	var started atomic.Int32
	var positioned sync.WaitGroup
	positioned.Add(calls)
	release := make(chan struct{})
	var finished sync.WaitGroup
	finished.Add(calls)

	for i := range outcomes {
		i := i
		go func() {
			defer finished.Done()
			defer func() {
				outcomes[i].panicValue = recover()
			}()

			started.Add(1)
			positioned.Done()
			<-release
			outcomes[i].result, outcomes[i].err = resolver.Resolve(requests)
		}()
	}

	positioned.Wait()
	close(release)
	finished.Wait()

	if got := started.Load(); got != calls {
		t.Fatalf("Resolve call start count = %d, want %d", got, calls)
	}

	successes := 0
	panics := 0
	for i, got := range outcomes {
		if got.panicValue != nil {
			panics++
			continue
		}
		if got.err != nil {
			t.Errorf("Resolve call %d returned error: %v", i+1, got.err)
			continue
		}
		if !reflect.DeepEqual(got.result, want) {
			t.Errorf("Resolve call %d result = %+v, want %+v", i+1, got.result, want)
			continue
		}
		successes++
	}
	if panics != 0 {
		t.Errorf("panic count = %d, want 0; panic values: %v, %v", panics, outcomes[0].panicValue, outcomes[1].panicValue)
	}
	if successes != calls {
		t.Errorf("successful Resolve count = %d, want %d", successes, calls)
	}
}
