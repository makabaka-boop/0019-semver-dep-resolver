package httpapi

import (
	"net/http"

	"semver-dep-resolver/internal/model"
)

func (s *Server) handleVersions(w http.ResponseWriter, r *http.Request, name string, rest []string) {
	// rest is parts after "versions"
	if len(rest) == 0 {
		switch r.Method {
		case http.MethodGet:
			s.listVersions(w, r, name)
		case http.MethodPost:
			s.publishVersion(w, r, name)
		default:
			writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
		}
		return
	}

	version := rest[0]
	if len(rest) == 1 {
		if r.Method != http.MethodGet {
			writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
			return
		}
		s.getVersion(w, r, name, version)
		return
	}

	if len(rest) == 2 && rest[1] == "dependencies" && r.Method == http.MethodPost {
		s.registerDependencies(w, r, name, version)
		return
	}

	if len(rest) == 2 && rest[1] == "diff" {
		s.handleDiffDependencies(w, r, name, version)
		return
	}

	if len(rest) == 2 {
		switch rest[1] {
		case "deprecate", "yank", "unyank":
			s.handleLifecycleAction(w, r, name, version, rest[1])
			return
		}
	}
	writeError(w, "NOT_FOUND", "unknown route", nil)
}

func (s *Server) publishVersion(w http.ResponseWriter, r *http.Request, name string) {
	var req model.PublishVersionRequest
	if !readBody(w, r, &req) {
		return
	}
	v, err := s.services.Versions.Publish(r.Context(), name, req)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) listVersions(w http.ResponseWriter, r *http.Request, name string) {
	list, err := s.services.Versions.ListVersions(r.Context(), name)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (s *Server) getVersion(w http.ResponseWriter, r *http.Request, name, version string) {
	v, err := s.services.Versions.GetVersion(r.Context(), name, version)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) registerDependencies(w http.ResponseWriter, r *http.Request, name, version string) {
	var req model.RegisterDependenciesRequest
	if !readBody(w, r, &req) {
		return
	}
	deps, err := s.services.Versions.RegisterDependencies(r.Context(), name, version, req)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"items": deps})
}
