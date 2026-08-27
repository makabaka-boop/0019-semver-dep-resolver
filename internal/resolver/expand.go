package resolver

import (
	"sync"

	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/store"
)

// expand transitively resolves the dependency graph and detects cycles.
func (r *Resolver) expand(
	idToName map[int64]string,
	versionsByComponent map[int64][]model.Version,
	depsByVersion map[int64][]store.ResolvedDependency,
	selected map[int64]model.Version,
) (map[int64]model.Version, []string, error) {
	resolved := map[int64]model.Version{}
	for id, v := range selected {
		resolved[id] = v
	}

	var warnings []string

	// Iteratively resolve pending edges until fixpoint.
	for {
		changed := false
		for id, v := range resolved {
			pending := make([]store.ResolvedDependency, 0, len(depsByVersion[v.ID]))
			for _, e := range depsByVersion[v.ID] {
				if e.TargetComponentID == id {
					continue
				}
				if _, ok := resolved[e.TargetComponentID]; ok {
					continue
				}
				pending = append(pending, e)
			}

			if len(pending) == 0 {
				continue
			}

			if len(pending) == 1 {
				candidate := r.selectDependencyCandidate(pending[0], versionsByComponent)
				if candidate.err != nil {
					return nil, nil, candidate.err
				}
				resolved[candidate.dependency.TargetComponentID] = candidate.version
				if candidate.warning != "" {
					warnings = append(warnings, candidate.warning)
				}
				changed = true
				continue
			}

			results := make(chan dependencyCandidate)
			var wg sync.WaitGroup
			for _, dependency := range pending {
				dependency := dependency
				wg.Add(1)
				go func() {
					defer wg.Done()
					results <- r.selectDependencyCandidate(dependency, versionsByComponent)
				}()
			}
			// close after every sender has finished so the receive loop below
			// terminates and no goroutine ever sends on a closed channel.
			go func() {
				wg.Wait()
				close(results)
			}()

			for candidate := range results {
				if candidate.err != nil {
					return nil, nil, candidate.err
				}
				resolved[candidate.dependency.TargetComponentID] = candidate.version
				if candidate.warning != "" {
					warnings = append(warnings, candidate.warning)
				}
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	// Detect cycles over the final resolved graph.
	if cyc := detectCycles(idToName, depsByVersion, resolved); len(cyc) > 0 {
		return nil, nil, &ErrCycle{Cycles: cyc}
	}

	return resolved, dedupe(warnings), nil
}
