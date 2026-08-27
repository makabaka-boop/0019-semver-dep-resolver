package model

// Dependent describes a component/version that depends on the queried
// component, discovered through reverse dependency traversal.
type Dependent struct {
	Component  string        `json:"component"`
	Version    string        `json:"version"`
	Constraint string        `json:"constraint"`
	Depth      int           `json:"depth"`
	Status     VersionStatus `json:"status"`
}

// DependentsResult is the response for GET /v1/components/{name}/dependents.
type DependentsResult struct {
	Component string      `json:"component"`
	Items     []Dependent `json:"items"`
}

// GraphNode is a component/version vertex in the exported dependency graph.
type GraphNode struct {
	Component string        `json:"component"`
	Version   string        `json:"version"`
	Status    VersionStatus `json:"status"`
}

// GraphEdge is a directed dependency edge in the exported graph.
type GraphEdge struct {
	From        string `json:"from"`
	FromVersion string `json:"from_version"`
	To          string `json:"to"`
	Constraint  string `json:"constraint"`
}

// Graph is the response for GET /v1/components/{name}/graph.
type Graph struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

// StatusChangeRequest is the body for lifecycle transition endpoints.
type StatusChangeRequest struct {
	Actor  string `json:"actor"`
	Reason string `json:"reason"`
}

// ChangelogFilter captures query parameters for the changelog listing API.
type ChangelogFilter struct {
	EntityType string
	EntityID   int64
	Action     string
	Actor      string
	Limit      int
	Offset     int
}

// ChangelogPage is a paginated changelog listing response.
type ChangelogPage struct {
	Items []Changelog `json:"items"`
	Total int         `json:"total"`
}

// JSONDiffKeyValue pairs a flattened JSON key with its old and new values.
type JSONDiffKeyValue struct {
	Key  string `json:"key"`
	From any    `json:"from"`
	To   any    `json:"to"`
}

// ChangelogDiff is the result of comparing two changelog payloads.
type ChangelogDiff struct {
	Before  map[string]any     `json:"before"`
	After   map[string]any     `json:"after"`
	Added   []JSONDiffKeyValue `json:"added"`
	Removed []JSONDiffKeyValue `json:"removed"`
	Changed []JSONDiffKeyValue `json:"changed"`
}

// DependencyDiffRequest asks for a dependency-set diff between two versions
// of the same component.
type DependencyDiffRequest struct {
	Against string `json:"against"`
}

// DependencyDiff is the dependency-set difference of two published versions.
type DependencyDiff struct {
	Component string             `json:"component"`
	Version   string             `json:"version"`
	Against   string             `json:"against"`
	Added     []DependencyChange `json:"added"`
	Removed   []DependencyChange `json:"removed"`
	Changed   []DependencyPair   `json:"changed"`
}

// DependencyPair pairs an old and new dependency for a changed target.
type DependencyPair struct {
	Component string `json:"component"`
	From      string `json:"from"`
	To        string `json:"to"`
}

// DependencyChange is a single added or removed dependency in a diff.
type DependencyChange struct {
	Component  string `json:"component"`
	Constraint string `json:"constraint"`
}
