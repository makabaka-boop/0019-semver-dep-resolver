package httpapi

import (
	"encoding/json"
	"net/http"

	"semver-dep-resolver/internal/service"
	"semver-dep-resolver/internal/store"
)

// Server wires the HTTP routes to the service layer.
type Server struct {
	services *service.Services
	store    *store.Store
}

// NewServer constructs an HTTP server around services and store.
func NewServer(svcs *service.Services, st *store.Store) *Server {
	return &Server{services: svcs, store: st}
}

// Handler returns the fully-routed http.Handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/v1/components", s.handleComponents)
	mux.HandleFunc("/v1/components/", s.handleComponentPath)
	mux.HandleFunc("/v1/resolve", s.handleResolve)
	mux.HandleFunc("/v1/resolve/snapshots", s.handleCreateSnapshot)
	mux.HandleFunc("/v1/snapshots/", s.handleSnapshotPath)
	mux.HandleFunc("/v1/changelogs", s.handleChangelogs)
	mux.HandleFunc("/v1/changelogs/", s.handleChangelogPath)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, "INTERNAL", "method not allowed", nil)
		return
	}
	dbErr := ""
	if err := s.store.Ping(r.Context()); err != nil {
		dbErr = err.Error()
	}
	if dbErr != "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "degraded",
			"db":     dbErr,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "db": "ok"})
}

func readBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		writeError(w, "INVALID_ARGUMENT", "invalid JSON body", err.Error())
		return false
	}
	return true
}
