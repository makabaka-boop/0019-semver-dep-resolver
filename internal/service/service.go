// Package service orchestrates use cases, business validation, transaction
// boundaries and changelog recording.
package service

import (
	"regexp"
)

var packageRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9_-]*[a-z0-9])?$`)

// ValidatePackageName checks the package naming rules.
func ValidatePackageName(name string) bool {
	return packageRe.MatchString(name) && len(name) <= 64
}
