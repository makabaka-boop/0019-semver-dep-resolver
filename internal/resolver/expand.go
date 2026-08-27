package resolver

import (
	"semver-dep-resolver/internal/constraint"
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
	for id := range r.resolved {
		delete(r.resolved, id)
	}
	for id, v := range selected {
		r.resolved[id] = v
	}

	var warnings []string

	// Iteratively resolve pending edges until fixpoint.
	for {
		changed := false
		for id, v := range r.resolved {
			for _, e := range depsByVersion[v.ID] {
				if e.TargetComponentID == id {
					continue
				}
				if _, ok := r.resolved[e.TargetComponentID]; ok {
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
				r.resolved[e.TargetComponentID] = best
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
	if cyc := detectCycles(idToName, depsByVersion, r.resolved); len(cyc) > 0 {
		return nil, nil, &ErrCycle{Cycles: cyc}
	}

	return r.resolved, dedupe(warnings), nil
}
