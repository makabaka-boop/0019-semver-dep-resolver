// Package model defines the pure domain data structures and enums shared
// across store, resolver and service layers.
package model

import "time"

type ComponentStatus string

const (
	ComponentActive     ComponentStatus = "active"
	ComponentDeprecated ComponentStatus = "deprecated"
)

type VersionStatus string

const (
	VersionPublished  VersionStatus = "published"
	VersionDeprecated VersionStatus = "deprecated"
	VersionYanked     VersionStatus = "yanked"
)

// Component is a publishable software component.
type Component struct {
	ID          int64           `json:"id"`
	Name        string          `json:"name"`
	Owner       string          `json:"owner"`
	Description string          `json:"description"`
	Status      ComponentStatus `json:"status"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// Version is a published SemVer version of a component.
type Version struct {
	ID          int64         `json:"id"`
	ComponentID int64         `json:"component_id"`
	Version     string        `json:"version"`
	Status      VersionStatus `json:"status"`
	PublishedBy string        `json:"published_by"`
	CreatedAt   time.Time     `json:"created_at"`
}

// Dependency is a constraint on a target component imposed by a version.
type Dependency struct {
	ID                int64     `json:"id"`
	VersionID         int64     `json:"version_id"`
	TargetComponentID int64     `json:"target_component_id"`
	Constraint        string    `json:"constraint"`
	CreatedAt         time.Time `json:"created_at"`
}

// Changelog records a mutating operation for auditability.
type Changelog struct {
	ID         int64
	EntityType string
	EntityID   int64
	Action     string
	Actor      string
	Payload    map[string]any
	CreatedAt  time.Time
}
