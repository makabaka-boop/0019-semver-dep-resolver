package service

import (
	"testing"

	"semver-dep-resolver/internal/model"
)

func TestValidateVersionTransition(t *testing.T) {
	cases := []struct {
		name    string
		current model.VersionStatus
		target  model.VersionStatus
		wantErr bool
	}{
		{"publish-to-deprecated", model.VersionPublished, model.VersionDeprecated, false},
		{"deprecated-to-deprecated", model.VersionDeprecated, model.VersionDeprecated, true},
		{"yanked-to-deprecated-unyank", model.VersionYanked, model.VersionDeprecated, false},
		{"deprecated-to-yanked", model.VersionDeprecated, model.VersionYanked, false},
		{"yanked-to-yanked", model.VersionYanked, model.VersionYanked, true},
		{"published-to-yanked-direct", model.VersionPublished, model.VersionYanked, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateVersionTransition(c.current, c.target)
			if (err != nil) != c.wantErr {
				t.Fatalf("validateVersionTransition(%q, %q) err = %v, wantErr %v", c.current, c.target, err, c.wantErr)
			}
		})
	}
}

func TestRequestHash(t *testing.T) {
	a := []model.DependencyRequest{{Component: "b", Constraint: ">=1.0.0"}, {Component: "a", Constraint: ">=2.0.0"}}
	b := []model.DependencyRequest{{Component: "a", Constraint: ">=2.0.0"}, {Component: "b", Constraint: ">=1.0.0"}}
	if RequestHash(a) != RequestHash(b) {
		t.Fatal("expected order-independent hash")
	}
	c := []model.DependencyRequest{{Component: "a", Constraint: ">=2.0.0"}}
	if RequestHash(a) == RequestHash(c) {
		t.Fatal("expected different hashes for different requirements")
	}
}

func TestDiffPayloads(t *testing.T) {
	before := map[string]any{
		"version": "1.0.0",
		"dependencies": []any{
			map[string]any{"component": "b", "constraint": ">=1.0.0"},
			map[string]any{"component": "c", "constraint": ">=2.0.0"},
		},
		"removed_key": "gone",
	}
	after := map[string]any{
		"version": "1.1.0",
		"dependencies": []any{
			map[string]any{"component": "b", "constraint": ">=1.0.0"},
			map[string]any{"component": "c", "constraint": ">=3.0.0"},
			map[string]any{"component": "d", "constraint": ">=4.0.0"},
		},
	}
	added, removed, changed := DiffPayloads(before, after)

	if len(added) != 2 {
		t.Fatalf("added = %+v, want 2 keys", added)
	}
	addedKeys := map[string]bool{}
	for _, a := range added {
		addedKeys[a.Key] = true
	}
	if !addedKeys["dependencies[2].component"] || !addedKeys["dependencies[2].constraint"] {
		t.Fatalf("added keys = %+v", addedKeys)
	}

	if len(removed) != 1 || removed[0].Key != "removed_key" {
		t.Fatalf("removed = %+v", removed)
	}

	changedKeys := map[string]bool{}
	for _, c := range changed {
		changedKeys[c.Key] = true
	}
	if !changedKeys["version"] || !changedKeys["dependencies[1].constraint"] {
		t.Fatalf("changed keys = %+v", changedKeys)
	}
}
