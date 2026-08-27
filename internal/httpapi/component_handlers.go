package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"semver-dep-resolver/internal/model"
)

func (s *Server) handleComponents(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listComponents(w, r)
	case http.MethodPost:
		s.createComponent(w, r)
	default:
		writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
	}
}

func (s *Server) createComponent(w http.ResponseWriter, r *http.Request) {
	var req model.CreateComponentRequest
	if !readBody(w, r, &req) {
		return
	}
	c, err := s.services.Components.Create(r.Context(), req)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) listComponents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	list, err := s.services.Components.List(r.Context(), limit, offset)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

// handleComponentPath dispatches /v1/components/{name}[...].
func (s *Server) handleComponentPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/v1/components/")
	parts := strings.Split(rest, "/")
	name := parts[0]
	if name == "" {
		writeError(w, "NOT_FOUND", "component name required", nil)
		return
	}

	if len(parts) == 1 {
		if r.Method != http.MethodGet {
			writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
			return
		}
		s.getComponent(w, r, name)
		return
	}

	switch parts[1] {
	case "versions":
		s.handleVersions(w, r, name, parts[2:])
	case "dependents":
		s.handleDependents(w, r, name)
	case "graph":
		s.handleGraph(w, r, name)
	case "deprecate":
		s.handleDeprecateComponent(w, r, name)
	default:
		writeError(w, "NOT_FOUND", "unknown route", nil)
	}
}

func (s *Server) getComponent(w http.ResponseWriter, r *http.Request, name string) {
	c, err := s.services.Components.Get(r.Context(), name)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, c)
}
