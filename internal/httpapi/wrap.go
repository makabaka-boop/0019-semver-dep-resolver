package httpapi

import (
	"errors"

	"semver-dep-resolver/internal/service"
)

// svcErr carries a domain error code, message and optional details.
type svcErr struct {
	code    string
	message string
	details any
}

func (e *svcErr) Error() string { return e.message }

// wrapSvc converts service-layer errors into the httpapi svcErr type so that
// writeServiceError can map them to the correct HTTP status.
func wrapSvc(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(*svcErr); ok {
		return err
	}
	switch {
	case errors.Is(err, service.ErrInvalidPackage),
		errors.Is(err, service.ErrInvalidVersion),
		errors.Is(err, service.ErrInvalidConstraint):
		return &svcErr{code: "INVALID_ARGUMENT", message: err.Error()}
	case errors.Is(err, service.ErrNotFound):
		return &svcErr{code: "NOT_FOUND", message: err.Error()}
	case errors.Is(err, service.ErrConflict):
		return &svcErr{code: "CONFLICT", message: err.Error()}
	case errors.Is(err, service.ErrSelfDependency):
		return &svcErr{code: "UNRESOLVABLE", message: err.Error()}
	default:
		return &svcErr{code: "INTERNAL", message: err.Error()}
	}
}
