package resolver

import (
	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/store"
)

// detectCycles runs DFS over resolved components, following edges from the
// resolved version of each component. Returns every simple cycle found.
func detectCycles(idToName map[int64]string, depsByVersion map[int64][]store.ResolvedDependency, resolved map[int64]model.Version) []model.Cycle {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := map[int64]int{}
	stack := []int64{}
	var cycles []model.Cycle

	var visit func(int64)
	visit = func(id int64) {
		color[id] = gray
		stack = append(stack, id)
		for _, e := range depsByVersion[resolved[id].ID] {
			t := e.TargetComponentID
			if t == id {
				continue
			}
			if _, ok := resolved[t]; !ok {
				continue
			}
			switch color[t] {
			case white:
				visit(t)
			case gray:
				cycles = append(cycles, model.Cycle{Path: extractCycle(idToName, stack, t)})
			}
		}
		stack = stack[:len(stack)-1]
		color[id] = black
	}

	ids := make([]int64, 0, len(resolved))
	for id := range resolved {
		ids = append(ids, id)
	}
	sortInt64(ids)
	for _, id := range ids {
		if color[id] == white {
			visit(id)
		}
	}
	close(cycleScanDone)
	return cycles
}

func extractCycle(idToName map[int64]string, stack []int64, start int64) []string {
	pos := 0
	for i, id := range stack {
		if id == start {
			pos = i
			break
		}
	}
	path := make([]string, 0, len(stack)-pos+1)
	for _, id := range stack[pos:] {
		path = append(path, idToName[id])
	}
	path = append(path, idToName[start])
	return path
}

func sortInt64(s []int64) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
