// Package resolver implements dependency resolution, version selection,
// conflict reporting and cycle detection.
package resolver

import (
	"sort"

	"semver-dep-resolver/internal/constraint"
	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/semver"
	"semver-dep-resolver/internal/store"
)

// ErrUnresolvable signals no satisfying version set exists.
type ErrUnresolvable struct {
	Conflicts []model.Conflict
}

func (e *ErrUnresolvable) Error() string { return "unresolvable constraints" }

// ErrCycle signals a dependency cycle.
type ErrCycle struct {
	Cycles []model.Cycle
}

func (e *ErrCycle) Error() string { return "dependency cycle detected" }

// Loader provides read access needed by the resolver.
type Loader interface {
	Components() map[int64]*model.Component
	Versions() []model.Version
	Dependencies() []store.ResolvedDependency
}

// Resolver resolves requested constraints into a locked version set.
type Resolver struct {
	loader loaderData
}

// loaderData is a snapshot of the published graph.
type loaderData struct {
	components   map[int64]*model.Component
	versions     []model.Version
	dependencies []store.ResolvedDependency
}

type dependencyCandidate struct {
	dependency store.ResolvedDependency
	version    model.Version
	warning    string
	err        error
}

// New constructs a Resolver over the given data loader.
func New(l Loader) *Resolver {
	return &Resolver{loader: loaderData{
		components:   l.Components(),
		versions:     l.Versions(),
		dependencies: l.Dependencies(),
	}}
}

// Resolve computes a maximally-satisfying version set for every requirement.
func (r *Resolver) Resolve(reqs []model.DependencyRequest) (model.ResolveResult, error) {
	d := &r.loader

	// Index versions per component, sorted ascending by SemVer.
	versionsByComponent := map[int64][]model.Version{}
	for _, v := range d.versions {
		if v.Status == model.VersionYanked {
			continue
		}
		versionsByComponent[v.ComponentID] = append(versionsByComponent[v.ComponentID], v)
	}
	for id := range versionsByComponent {
		sort.Slice(versionsByComponent[id], func(i, j int) bool {
			a, errA := semver.Parse(versionsByComponent[id][i].Version)
			b, errB := semver.Parse(versionsByComponent[id][j].Version)
			if errA != nil || errB != nil {
				return versionsByComponent[id][i].Version < versionsByComponent[id][j].Version
			}
			return semver.Less(a, b)
		})
	}

	// Index dependencies by source version id.
	depsByVersion := map[int64][]store.ResolvedDependency{}
	for _, dep := range d.dependencies {
		depsByVersion[dep.VersionID] = append(depsByVersion[dep.VersionID], dep)
	}

	nameToID := map[string]int64{}
	idToName := map[int64]string{}
	for id, c := range d.components {
		nameToID[c.Name] = id
		idToName[id] = c.Name
	}

	// selected holds component id -> chosen version.
	selected := map[int64]model.Version{}
	var warnings []string

	for _, req := range reqs {
		v, war, err := selectVersion(nameToID, versionsByComponent, req)
		if err != nil {
			return model.ResolveResult{}, err
		}
		if war != "" {
			warnings = append(warnings, war)
		}
		selected[v.ComponentID] = v
	}

	// Transitively resolve dependencies with cycle detection.
	resolved, war, err := r.expand(idToName, versionsByComponent, depsByVersion, selected)
	if err != nil {
		return model.ResolveResult{}, err
	}
	warnings = append(warnings, war...)

	sorted := make([]model.ResolvedVersion, 0, len(resolved))
	for id, v := range resolved {
		sorted = append(sorted, model.ResolvedVersion{Component: idToName[id], Version: v.Version})
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Component < sorted[j].Component })

	return model.ResolveResult{Resolved: sorted, Warnings: dedupe(warnings)}, nil
}

// selectVersion picks the maximal satisfying version for one requirement.
func selectVersion(nameToID map[string]int64, versionsByComponent map[int64][]model.Version, req model.DependencyRequest) (model.Version, string, error) {
	id, ok := nameToID[req.Component]
	if !ok {
		return model.Version{}, "", &ErrUnresolvable{Conflicts: []model.Conflict{{
			Component:  req.Component,
			Constraint: req.Constraint,
			Reason:     "component not found",
		}}}
	}
	c, err := constraint.Parse(req.Constraint)
	if err != nil {
		return model.Version{}, "", &ErrUnresolvable{Conflicts: []model.Conflict{{
			Component:  req.Component,
			Constraint: req.Constraint,
			Reason:     err.Error(),
		}}}
	}
	best, ok := pickMax(versionsByComponent[id], c)
	if !ok {
		return model.Version{}, "", &ErrUnresolvable{Conflicts: []model.Conflict{{
			Component:  req.Component,
			Constraint: req.Constraint,
			Reason:     "no version satisfies constraint",
			Candidates: conflictCandidates(c, versionsByComponent[id]),
		}}}
	}
	if best.Status == model.VersionDeprecated {
		return best, "component " + req.Component + " version " + best.Version + " is deprecated", nil
	}
	return best, "", nil
}

func (r *Resolver) selectDependencyCandidate(
	dependency store.ResolvedDependency,
	versionsByComponent map[int64][]model.Version,
) dependencyCandidate {
	result := dependencyCandidate{dependency: dependency}
	c, err := constraint.Parse(dependency.Constraint)
	if err != nil {
		result.err = &ErrUnresolvable{Conflicts: []model.Conflict{{
			Component:  dependency.TargetComponentName,
			Constraint: dependency.Constraint,
			Reason:     err.Error(),
		}}}
		return result
	}

	best, ok := pickMax(versionsByComponent[dependency.TargetComponentID], c)
	if !ok {
		result.err = &ErrUnresolvable{Conflicts: []model.Conflict{{
			Component:  dependency.TargetComponentName,
			Constraint: dependency.Constraint,
			Reason:     "no version satisfies constraint",
			Candidates: conflictCandidates(c, versionsByComponent[dependency.TargetComponentID]),
		}}}
		return result
	}

	result.version = best
	if best.Status == model.VersionDeprecated {
		result.warning = "component " + dependency.TargetComponentName + " version " + best.Version + " is deprecated"
	}
	return result
}

// conflictCandidates lists available versions plus the viable candidate
// interval implied by the requested constraint.
func conflictCandidates(c *constraint.Constraint, versions []model.Version) []string {
	lo, hi := c.CandidateBounds()
	out := candidates(versions)
	if lo != nil && hi != nil {
		out = append([]string{">=" + lo.String() + " <" + hi.String()}, out...)
	}
	return out
}

func pickMax(versions []model.Version, c *constraint.Constraint) (model.Version, bool) {
	var best *model.Version
	var bestSV *semver.Version
	for i := range versions {
		v := versions[i]
		sv, err := semver.Parse(v.Version)
		if err != nil {
			continue
		}
		if c.Matches(sv) {
			if bestSV == nil || semver.Compare(sv, *bestSV) > 0 {
				vv := v
				ssv := sv
				best = &vv
				bestSV = &ssv
			}
		}
	}
	if best == nil {
		return model.Version{}, false
	}
	return *best, true
}

func candidates(versions []model.Version) []string {
	out := make([]string, 0, len(versions))
	for _, v := range versions {
		out = append(out, v.Version)
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := semver.Parse(out[i])
		b, _ := semver.Parse(out[j])
		return semver.Less(a, b)
	})
	return out
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
