package service

import (
	"context"
	"errors"
	"sort"

	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/store"
)

// GraphService provides reverse-dependency and dependency-graph queries.
type GraphService struct {
	store *store.Store
}

// NewGraphService constructs a graph use-case service.
func NewGraphService(s *store.Store) *GraphService {
	return &GraphService{store: s}
}

// maxDependentsDepth bounds recursive reverse traversal to avoid runaway
// queries on pathological graphs.
const maxDependentsDepth = 50

// Dependents returns all transitive dependents of a component.
func (gs *GraphService) Dependents(ctx context.Context, name string, maxDepth int) (*model.DependentsResult, error) {
	c, err := gs.store.GetComponentByName(ctx, name)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if maxDepth <= 0 || maxDepth > maxDependentsDepth {
		maxDepth = maxDependentsDepth
	}
	rows, err := gs.store.ListDependents(ctx, c.ID, maxDepth)
	if err != nil {
		return nil, err
	}
	items := make([]model.Dependent, 0, len(rows))
	for _, r := range rows {
		items = append(items, model.Dependent{
			Component:  r.Component,
			Version:    r.Version,
			Constraint: r.Constraint,
			Depth:      r.Depth,
			Status:     r.Status,
		})
	}
	return &model.DependentsResult{Component: name, Items: items}, nil
}

// Graph exports the full non-yanked dependency graph. When rootName is
// non-empty the graph is the transitive closure reachable from that
// component.
func (gs *GraphService) Graph(ctx context.Context, rootName string) (*model.Graph, error) {
	edges, err := gs.store.ListDependencyEdges(ctx)
	if err != nil {
		return nil, err
	}

	if rootName != "" {
		if _, err := gs.store.GetComponentByName(ctx, rootName); errors.Is(err, store.ErrNotFound) {
			return nil, ErrNotFound
		} else if err != nil {
			return nil, err
		}
		edges = gs.filterReachable(edges, rootName)
	}

	nodeSet := map[string]model.GraphNode{}
	var outEdges []model.GraphEdge
	for _, e := range edges {
		nodeSet[e.FromComponent] = model.GraphNode{
			Component: e.FromComponent,
			Version:   e.FromVersion,
			Status:    e.Status,
		}
		outEdges = append(outEdges, model.GraphEdge{
			From:        e.FromComponent,
			FromVersion: e.FromVersion,
			To:          e.ToComponent,
			Constraint:  e.Constraint,
		})
	}

	nodes := make([]model.GraphNode, 0, len(nodeSet))
	for _, n := range nodeSet {
		nodes = append(nodes, n)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Component < nodes[j].Component })
	sort.Slice(outEdges, func(i, j int) bool {
		if outEdges[i].From != outEdges[j].From {
			return outEdges[i].From < outEdges[j].From
		}
		return outEdges[i].To < outEdges[j].To
	})

	return &model.Graph{Nodes: nodes, Edges: outEdges}, nil
}

// filterReachable keeps only edges whose source component is reachable from
// the root, via a simple breadth-first traversal over component names.
func (gs *GraphService) filterReachable(edges []store.DependencyEdge, root string) []store.DependencyEdge {
	adj := map[string][]store.DependencyEdge{}
	for _, e := range edges {
		adj[e.FromComponent] = append(adj[e.FromComponent], e)
	}
	reachable := map[string]bool{root: true}
	queue := []string{root}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range adj[cur] {
			if !reachable[e.ToComponent] {
				reachable[e.ToComponent] = true
				queue = append(queue, e.ToComponent)
			}
		}
	}
	var out []store.DependencyEdge
	for _, e := range edges {
		if reachable[e.FromComponent] || reachable[e.ToComponent] {
			out = append(out, e)
		}
	}
	return out
}
