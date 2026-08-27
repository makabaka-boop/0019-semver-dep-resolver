package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"semver-dep-resolver/internal/model"
	"semver-dep-resolver/internal/resolver"
	"semver-dep-resolver/internal/store"
)

type cycleLoader struct {
	components   map[int64]*model.Component
	versions     []model.Version
	dependencies []store.ResolvedDependency
}

func (l *cycleLoader) Components() map[int64]*model.Component   { return l.components }
func (l *cycleLoader) Versions() []model.Version                { return l.versions }
func (l *cycleLoader) Dependencies() []store.ResolvedDependency { return l.dependencies }

func TestWriteErrorEnvelope(t *testing.T) {
	rec := httptest.NewRecorder()
	writeError(rec, "NOT_FOUND", "component not found", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	var env errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if env.Error.Code != "NOT_FOUND" || env.Error.Message != "component not found" {
		t.Fatalf("unexpected envelope: %+v", env)
	}
}

func TestCodeMapping(t *testing.T) {
	cases := map[string]int{
		"INVALID_ARGUMENT": 400,
		"NOT_FOUND":        404,
		"CONFLICT":         409,
		"UNRESOLVABLE":     409,
		"CYCLE_DETECTED":   422,
		"INTERNAL":         500,
	}
	for code, want := range cases {
		if got := codeToStatus[code]; got != want {
			t.Errorf("codeToStatus[%q] = %d, want %d", code, got, want)
		}
	}
}

func TestWriteServiceErrorPreservesDependencyCycleResponse(t *testing.T) {
	l := &cycleLoader{
		components: map[int64]*model.Component{
			1: {ID: 1, Name: "api"},
			2: {ID: 2, Name: "storage"},
		},
		versions: []model.Version{
			{ID: 101, ComponentID: 1, Version: "1.0.0", Status: model.VersionPublished},
			{ID: 201, ComponentID: 2, Version: "1.0.0", Status: model.VersionPublished},
		},
		dependencies: []store.ResolvedDependency{
			{VersionID: 101, SourceComponentID: 1, SourceVersion: "1.0.0", TargetComponentID: 2, TargetComponentName: "storage", Constraint: ">=1.0.0"},
			{VersionID: 201, SourceComponentID: 2, SourceVersion: "1.0.0", TargetComponentID: 1, TargetComponentName: "api", Constraint: ">=1.0.0"},
		},
	}

	_, err := resolver.New(l).Resolve([]model.DependencyRequest{{Component: "api", Constraint: ">=1.0.0"}})
	if err == nil {
		t.Fatal("Resolve() error = nil, want dependency cycle")
	}
	var cycleErr *resolver.ErrCycle
	if !errors.As(err, &cycleErr) {
		t.Fatalf("Resolve() error = %T, want *resolver.ErrCycle", err)
	}
	if len(cycleErr.Cycles) == 0 {
		t.Fatal("Resolve() returned cycle error without path details")
	}

	rec := httptest.NewRecorder()
	writeServiceError(rec, err)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnprocessableEntity)
	}
	var response struct {
		Error struct {
			Code    string        `json:"code"`
			Message string        `json:"message"`
			Details []model.Cycle `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	if response.Error.Code != "CYCLE_DETECTED" {
		t.Errorf("error code = %q, want CYCLE_DETECTED", response.Error.Code)
	}
	if response.Error.Message != cycleErr.Error() {
		t.Errorf("error message = %q, want %q", response.Error.Message, cycleErr.Error())
	}
	if !reflect.DeepEqual(response.Error.Details, cycleErr.Cycles) {
		t.Errorf("cycle details = %#v, want %#v", response.Error.Details, cycleErr.Cycles)
	}
}
