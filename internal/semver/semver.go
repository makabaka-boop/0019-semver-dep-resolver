// Package semver implements strict Semantic Versioning parsing,
// comparison and normalization for component versions.
package semver

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a parsed SemVer value.
type Version struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease []string
	Build      []string
	Raw        string
}

func isIdentChar(c byte) bool {
	if c >= '0' && c <= '9' {
		return true
	}
	if c >= 'a' && c <= 'z' {
		return true
	}
	if c >= 'A' && c <= 'Z' {
		return true
	}
	return c == '-'
}

func isDigit(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Parse parses a strict SemVer string of the form
// major.minor.patch[-prerelease][+build].
func Parse(s string) (Version, error) {
	var v Version
	if s == "" {
		return v, fmt.Errorf("empty version")
	}
	v.Raw = s

	rest := s
	// Split build metadata off first (allowed to contain only identifiers).
	if i := strings.IndexByte(rest, '+'); i >= 0 {
		buildPart := rest[i+1:]
		rest = rest[:i]
		if buildPart == "" {
			return v, fmt.Errorf("invalid version %q: empty build metadata", s)
		}
		parts := strings.Split(buildPart, ".")
		for _, p := range parts {
			if p == "" {
				return v, fmt.Errorf("invalid version %q: empty build identifier", s)
			}
			for j := 0; j < len(p); j++ {
				if !isIdentChar(p[j]) {
					return v, fmt.Errorf("invalid version %q: bad build identifier", s)
				}
			}
		}
		v.Build = parts
	}

	// Split prerelease off.
	if i := strings.IndexByte(rest, '-'); i >= 0 {
		prePart := rest[i+1:]
		rest = rest[:i]
		if prePart == "" {
			return v, fmt.Errorf("invalid version %q: empty prerelease", s)
		}
		parts := strings.Split(prePart, ".")
		for _, p := range parts {
			if p == "" {
				return v, fmt.Errorf("invalid version %q: empty prerelease identifier", s)
			}
			for j := 0; j < len(p); j++ {
				if !isIdentChar(p[j]) {
					return v, fmt.Errorf("invalid version %q: bad prerelease identifier", s)
				}
			}
			// A numeric identifier cannot contain leading zeros.
			if len(p) > 1 && p[0] == '0' && isDigit(p) {
				return v, fmt.Errorf("invalid version %q: numeric prerelease with leading zero", s)
			}
		}
		v.Prerelease = parts
	}

	coreParts := strings.Split(rest, ".")
	if len(coreParts) != 3 {
		return v, fmt.Errorf("invalid version %q: must be major.minor.patch", s)
	}
	ints := make([]int, 3)
	for i := 0; i < 3; i++ {
		p := coreParts[i]
		if !isDigit(p) {
			return v, fmt.Errorf("invalid version %q: non-numeric core component", s)
		}
		if len(p) > 1 && p[0] == '0' {
			return v, fmt.Errorf("invalid version %q: leading zero in core component", s)
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return v, fmt.Errorf("invalid version %q: core component overflow", s)
		}
		ints[i] = n
	}
	v.Major, v.Minor, v.Patch = ints[0], ints[1], ints[2]
	return v, nil
}

// String returns the canonical string form.
func (v Version) String() string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(v.Major))
	b.WriteByte('.')
	b.WriteString(strconv.Itoa(v.Minor))
	b.WriteByte('.')
	b.WriteString(strconv.Itoa(v.Patch))
	if len(v.Prerelease) > 0 {
		b.WriteByte('-')
		b.WriteString(strings.Join(v.Prerelease, "."))
	}
	if len(v.Build) > 0 {
		b.WriteByte('+')
		b.WriteString(strings.Join(v.Build, "."))
	}
	return b.String()
}

// Compare implements the SemVer precedence ordering. Returns -1, 0 or 1.
func Compare(a, b Version) int {
	if a.Major != b.Major {
		return cmpInt(a.Major, b.Major)
	}
	if a.Minor != b.Minor {
		return cmpInt(a.Minor, b.Minor)
	}
	if a.Patch != b.Patch {
		return cmpInt(a.Patch, b.Patch)
	}
	return comparePrerelease(a.Prerelease, b.Prerelease)
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func comparePrerelease(a, b []string) int {
	switch {
	case len(a) == 0 && len(b) == 0:
		return 0
	case len(a) == 0:
		return 1 // a release > any prerelease
	case len(b) == 0:
		return -1
	}
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] == b[i] {
			continue
		}
		ad, bd := isDigit(a[i]), isDigit(b[i])
		switch {
		case ad && bd:
			an, _ := strconv.Atoi(a[i])
			bn, _ := strconv.Atoi(b[i])
			if c := cmpInt(an, bn); c != 0 {
				return c
			}
		case ad && !bd:
			return -1 // numeric < alphanumeric
		case !ad && bd:
			return 1
		default:
			if c := strings.Compare(a[i], b[i]); c != 0 {
				if c < 0 {
					return -1
				}
				return 1
			}
		}
	}
	return cmpInt(len(a), len(b))
}

// Less reports whether a < b.
func Less(a, b Version) bool { return Compare(a, b) < 0 }

// Equal reports whether a and b have identical precedence.
func Equal(a, b Version) bool { return Compare(a, b) == 0 }
