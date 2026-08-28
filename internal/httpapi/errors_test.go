package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
