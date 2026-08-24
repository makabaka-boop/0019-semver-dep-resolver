package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"semver-dep-resolver/internal/model"
)

// handleVersionAction dispatches lifecycle actions at
// /v1/components/{name}/versions/{version}/{action} where action is one of
// deprecate, yank or unyank.
func (s *Server) handleLifecycleAction(w http.ResponseWriter, r *http.Request, name, version, action string) {
	if r.Method != http.MethodPost {
		writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
		return
	}
	var req model.StatusChangeRequest
	if !readBody(w, r, &req) {
		return
	}
	var (
		v   *model.Version
		err error
	)
	switch action {
	case "deprecate":
		v, err = s.services.Lifecycle.DeprecateVersion(r.Context(), name, version, req)
	case "yank":
		v, err = s.services.Lifecycle.YankVersion(r.Context(), name, version, req)
	case "unyank":
		v, err = s.services.Lifecycle.UnyankVersion(r.Context(), name, version, req)
	default:
		writeError(w, "NOT_FOUND", "unknown action", nil)
		return
	}
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// handleDeprecateComponent handles POST /v1/components/{name}/deprecate.
func (s *Server) handleDeprecateComponent(w http.ResponseWriter, r *http.Request, name string) {
	if r.Method != http.MethodPost {
		writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
		return
	}
	var req model.StatusChangeRequest
	if !readBody(w, r, &req) {
		return
	}
	c, err := s.services.Lifecycle.DeprecateComponent(r.Context(), name, req)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// handleCreateSnapshot handles POST /v1/resolve/snapshots.
func (s *Server) handleCreateSnapshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
		return
	}
	var req model.CreateSnapshotRequest
	if !readBody(w, r, &req) {
		return
	}
	snap, err := s.services.Snapshots.Create(r.Context(), req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, snap)
}

// handleSnapshotPath dispatches GET /v1/snapshots/{id} and its /lockfile.
func (s *Server) handleSnapshotPath(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/v1/snapshots/")
	parts := strings.Split(rest, "/")
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeError(w, "INVALID_ARGUMENT", "invalid snapshot id", nil)
		return
	}
	if l := len(parts); l == 1 {
		if r.Method != http.MethodGet {
			writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
			return
		}
		s.getSnapshot(w, r, id)
		return
	} else if l == 2 && parts[1] == "lockfile" {
		if r.Method != http.MethodGet {
			writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
			return
		}
		s.getLockfile(w, r, id)
		return
	}
	writeError(w, "NOT_FOUND", "unknown route", nil)
}

func (s *Server) getSnapshot(w http.ResponseWriter, r *http.Request, id int64) {
	snap, err := s.services.Snapshots.Get(r.Context(), id)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) getLockfile(w http.ResponseWriter, r *http.Request, id int64) {
	lf, err := s.services.Snapshots.Lockfile(r.Context(), id)
	if err != nil {
		writeServiceError(w, wrapSvc(err))
		return
	}
	writeJSON(w, http.StatusOK, lf)
}
