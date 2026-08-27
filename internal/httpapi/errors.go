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
	for {
		inner := errors.Unwrap(err)
		if inner == nil {
			break
		}
		err = inner
	}

	if e, ok := err.(*svcErr); ok {
		writeError(w, e.code, e.message, e.details)
		return
	}
	var ue *resolver.ErrUnresolvable
	if errors.As(err, &ue) {
		writeError(w, "UNRESOLVABLE", ue.Error(), ue.Conflicts)
		return
	}
	var ce *resolver.ErrCycle
	if errors.As(err, &ce) {
		writeError(w, "CYCLE_DETECTED", ce.Error(), ce.Cycles)
		return
	}
	writeError(w, "INTERNAL", err.Error(), nil)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
