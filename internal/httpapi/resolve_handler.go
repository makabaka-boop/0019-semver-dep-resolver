package httpapi

import (
	"net/http"

	"semver-dep-resolver/internal/model"
)

func (s *Server) handleResolve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, "INVALID_ARGUMENT", "method not allowed", nil)
		return
	}
	var req model.ResolveRequest
	if !readBody(w, r, &req) {
		return
	}
	res, err := s.services.Resolve.Resolve(r.Context(), req.Requirements)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
