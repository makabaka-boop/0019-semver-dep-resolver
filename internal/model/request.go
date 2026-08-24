package model

// Request and response DTOs shared across the HTTP and service layers.

// CreateComponentRequest is the body for POST /v1/components.
type CreateComponentRequest struct {
	Name        string `json:"name"`
	Owner       string `json:"owner"`
	Description string `json:"description"`
}

// DependencyRequest describes a dependency constraint during publish/register.
type DependencyRequest struct {
	Component  string `json:"component"`
	Constraint string `json:"constraint"`
}

// PublishVersionRequest is the body for POST /v1/components/{name}/versions.
type PublishVersionRequest struct {
	Version      string              `json:"version"`
	PublishedBy  string              `json:"published_by"`
	Dependencies []DependencyRequest `json:"dependencies,omitempty"`
}

// RegisterDependenciesRequest is the body for
// POST /v1/components/{name}/versions/{version}/dependencies.
type RegisterDependenciesRequest struct {
	Actor        string              `json:"actor"`
	Dependencies []DependencyRequest `json:"dependencies"`
}

// ResolveRequest is the body for POST /v1/resolve.
type ResolveRequest struct {
	Requirements []DependencyRequest `json:"requirements"`
}

// ResolvedVersion is a locked resolution result entry.
type ResolvedVersion struct {
	Component string `json:"component"`
	Version   string `json:"version"`
}

// ResolveResult is the successful response for POST /v1/resolve.
type ResolveResult struct {
	Resolved []ResolvedVersion `json:"resolved"`
	Warnings []string          `json:"warnings"`
}

// Conflict describes an unresolvable constraint.
type Conflict struct {
	Component  string   `json:"component"`
	Constraint string   `json:"constraint"`
	Reason     string   `json:"reason"`
	Candidates []string `json:"candidates"`
}

// Cycle describes a detected dependency cycle path.
type Cycle struct {
	Path []string `json:"path"`
}
