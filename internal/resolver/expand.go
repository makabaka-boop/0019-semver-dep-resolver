package resolver

import (
	"semver-dep-resolver/internal/constraint"
	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/store"
)

// expand transitively resolves the dependency graph and detects cycles.
//
// expand works on a locally owned map so that concurrent Resolve calls
// sharing the same *Resolver cannot race on shared mutable state. Each call
// is independent: nothing on r is mutated here, which keeps the Resolver
// safe for reuse by long-lived services under concurrent load.
func (r *Resolver) expand(
	idToName map[int64]string,
	versionsByComponent map[int64][]model.Version,
	depsByVersion map[int64][]store.ResolvedDependency,
	selected map[int64]model.Version,
) (map[int64]model.Version, []string, error) {
	// resolved is per-call scratch state. It is never stored on r, so two
	// goroutines entering expand at once get distinct maps and cannot trigger
	// "concurrent map read and map write".
	resolved := make(map[int64]model.Version, len(selected))
	for id, v := range selected {
		resolved[id] = v
	}

	var warnings []string

	// Iteratively resolve pending edges until fixpoint. We iterate over a
	// snapshot of the current keys so that newly inserted entries do not
	// mutate the map mid-iteration (which is both a race risk and undefined
	// behavior under the Go memory model).
	for {
		changed := false
		ids := make([]int64, 0, len(resolved))
		for id := range resolved {
			ids = append(ids, id)
		}
		for _, id := range ids {
			v := resolved[id]
			for _, e := range depsByVersion[v.ID] {
				if e.TargetComponentID == id {
					continue
				}
				if _, ok := resolved[e.TargetComponentID]; ok {
					continue
				}
				c, err := constraint.Parse(e.Constraint)
				if err != nil {
					return nil, nil, &ErrUnresolvable{Conflicts: []model.Conflict{{
						Component:  e.TargetComponentName,
						Constraint: e.Constraint,
						Reason:     err.Error(),
					}}}
				}
				best, ok := pickMax(versionsByComponent[e.TargetComponentID], c)
				if !ok {
					return nil, nil, &ErrUnresolvable{Conflicts: []model.Conflict{{
						Component:  e.TargetComponentName,
						Constraint: e.Constraint,
						Reason:     "no version satisfies constraint",
						Candidates: conflictCandidates(c, versionsByComponent[e.TargetComponentID]),
					}}}
				}
				resolved[e.TargetComponentID] = best
				if best.Status == model.VersionDeprecated {
					warnings = append(warnings, "component "+e.TargetComponentName+" version "+best.Version+" is deprecated")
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
