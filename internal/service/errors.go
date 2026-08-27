package service

// Errors exposed by the service layer to the HTTP API.
var (
	ErrInvalidPackage    = &svcError{"INVALID_ARGUMENT", "invalid package name", nil}
	ErrInvalidVersion    = &svcError{"INVALID_ARGUMENT", "invalid semver version", nil}
	ErrInvalidConstraint = &svcError{"INVALID_ARGUMENT", "invalid constraint syntax", nil}
	ErrNotFound          = &svcError{"NOT_FOUND", "resource not found", nil}
	ErrConflict          = &svcError{"CONFLICT", "resource conflict", nil}
	ErrSelfDependency    = &svcError{"UNRESOLVABLE", "self dependency forbidden", nil}
)

// svcError carries a domain error code, message and optional details.
type svcError struct {
	Code    string
	Message string
	Details any
}

func (e *svcError) Error() string { return e.Message }
