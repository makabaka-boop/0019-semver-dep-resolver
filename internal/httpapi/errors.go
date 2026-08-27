package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"semver-dep-resolver/internal/resolver"
)

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details"`
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

var codeToStatus = map[string]int{
	"INVALID_ARGUMENT": http.StatusBadRequest,
	"NOT_FOUND":        http.StatusNotFound,
	"CONFLICT":         http.StatusConflict,
	"UNRESOLVABLE":     http.StatusConflict,
	"CYCLE_DETECTED":   http.StatusUnprocessableEntity,
	"INTERNAL":         http.StatusInternalServerError,
}

func writeError(w http.ResponseWriter, code, message string, details any) {
	status := codeToStatus[code]
	if status == 0 {
		status = http.StatusInternalServerError
	}
	writeJSON(w, status, errorEnvelope{Error: errorBody{Code: code, Message: message, Details: details}})
}

func writeServiceError(w http.ResponseWriter, err error) {
	var e *svcErr
	if errors.As(err, &e) {
		writeError(w, e.code, e.message, e.details)
		return
	}
	// ErrCycle wraps ErrUnresolvable, so the cycle must be matched first
	// against the full error chain. Stripping the chain to the innermost
	// error (or checking ErrUnresolvable first) would collapse the cycle
	// and its path details into a plain unresolvable conflict (HTTP 409).
	var ce *resolver.ErrCycle
	if errors.As(err, &ce) {
		writeError(w, "CYCLE_DETECTED", ce.Error(), ce.Cycles)
		return
	}
	var ue *resolver.ErrUnresolvable
	if errors.As(err, &ue) {
		writeError(w, "UNRESOLVABLE", ue.Error(), ue.Conflicts)
		return
	}
	writeError(w, "INTERNAL", err.Error(), nil)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
