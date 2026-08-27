package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"semver-dep-resolver/internal/model"
)

// handleDependents handles GET /v1/components/{name}/dependents.
func (s *Server) handleDependents(w http.ResponseWriter, r *http.Request, name string) {
	if r.Method != http.MethodGet {
		writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
		return
	}
	depth, _ := strconv.Atoi(r.URL.Query().Get("max_depth"))
	res, err := s.services.Graph.Dependents(r.Context(), name, depth)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleGraph handles GET /v1/components/{name}/graph.
func (s *Server) handleGraph(w http.ResponseWriter, r *http.Request, name string) {
	if r.Method != http.MethodGet {
		writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
		return
	}
	g, err := s.services.Graph.Graph(r.Context(), name)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, g)
}

// handleDiffDependencies handles the dependency diff request at
// /v1/components/{name}/versions/{version}/diff.
func (s *Server) handleDiffDependencies(w http.ResponseWriter, r *http.Request, name, version string) {
	if r.Method != http.MethodGet {
		writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
		return
	}
	against := r.URL.Query().Get("against")
	if against == "" {
		writeError(w, "INVALID_ARGUMENT", "against is required", nil)
		return
	}
	diff, err := s.services.Changelogs.DiffDependencies(r.Context(), name, version, against)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, diff)
}

// handleChangelogs handles GET /v1/changelogs with filtering and pagination.
func (s *Server) handleChangelogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	entityID, _ := strconv.ParseInt(q.Get("entity_id"), 10, 64)
	filter := model.ChangelogFilter{
		EntityType: q.Get("entity_type"),
		EntityID:   entityID,
		Action:     q.Get("action"),
		Actor:      q.Get("actor"),
		Limit:      limit,
		Offset:     offset,
	}
	page, err := s.services.Changelogs.List(r.Context(), filter)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// handleChangelogPath dispatches GET /v1/changelogs/{id} and /{id}/diff.
func (s *Server) handleChangelogPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/v1/changelogs/")
	parts := strings.Split(rest, "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeError(w, "INVALID_ARGUMENT", "invalid changelog id", nil)
		return
	}
	if len(parts) == 2 && parts[1] == "diff" {
		if r.Method != http.MethodGet {
			writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
			return
		}
		s.getChangelogDiff(w, r, id)
		return
	}
	writeError(w, "NOT_FOUND", "unknown route", nil)
}

func (s *Server) getChangelogDiff(w http.ResponseWriter, r *http.Request, id int64) {
	diff, err := s.services.Changelogs.Diff(r.Context(), id)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, diff)
}
