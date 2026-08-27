// Package constraint implements dependency constraint parsing and matching.
//
// A constraint is a union of intersections of comparison terms joined by
// "||". Each intersection is a sequence of comparison terms joined by comma
// (and/or whitespace). Supported comparators: >=, <=, >, <, =, ^ and ~,
// as well as the wildcard forms "1", "1.2", "1.x", "1.2.*", "x", "*".
package constraint

import (
	"fmt"
	"strconv"
	"strings"

	"semver-dep-resolver/internal/semver"
)

// Constraint is a parsed union of clauses; a version matches if it matches
// any clause (OR), where a clause is the conjunction (AND) of its terms.
type Constraint struct {
	Raw     string
	Clauses []Clause
}

// Clause is an AND-list of comparison terms.
type Clause struct {
	Terms []Term
}

// Term is a single comparator applied to a SemVer version.
type Term struct {
	Op string
	V  semver.Version
	// ExcludeBuild strips build metadata for equality comparison if true.
}

type token struct {
	kind  string // op, version, or, comma, eof
	op    string
	value string
}

const eof = "eof"

func lex(input string) ([]token, error) {
	var toks []token
	i := 0
	for i < len(input) {
		c := input[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n':
			i++
		case c == ',':
			toks = append(toks, token{kind: "comma"})
			i++
		case c == '|':
			if i+1 >= len(input) || input[i+1] != '|' {
				return nil, fmt.Errorf("unexpected '|' at %d", i)
			}
			toks = append(toks, token{kind: "or"})
			i += 2
		case c == '>' || c == '<' || c == '=' || c == '^' || c == '~':
			j := i
			for j < len(input) && (input[j] == '>' || input[j] == '<' || input[j] == '=' || input[j] == '^' || input[j] == '~') {
				j++
			}
			toks = append(toks, token{kind: "op", op: input[i:j]})
			i = j
		case isVersionStart(c):
			j := i
			for j < len(input) && isVersionChar(input[j]) {
				j++
			}
			toks = append(toks, token{kind: "version", value: input[i:j]})
			i = j
		default:
			return nil, fmt.Errorf("unexpected character %q at %d", c, i)
		}
	}
	toks = append(toks, token{kind: eof})
	return toks, nil
}

func isVersionStart(c byte) bool {
	return c == '*' || c == 'x' || c == 'X' || (c >= '0' && c <= '9')
}

func isVersionChar(c byte) bool {
	return c == '*' || c == 'x' || c == 'X' || c == '.' || (c >= '0' && c <= '9')
}

// Parse parses a constraint expression string.
func Parse(expr string) (*Constraint, error) {
	toks, err := lex(expr)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	c, err := p.parseConstraint()
	if err != nil {
		return nil, err
	}
	c.Raw = expr
	return c, nil
}

type parser struct {
	toks []token
	pos  int
}

func (p *parser) cur() token { return p.toks[p.pos] }

func (p *parser) parseConstraint() (*Constraint, error) {
	c := &Constraint{}
	for {
		cl, err := p.parseClause()
		if err != nil {
			return nil, err
		}
		c.Clauses = append(c.Clauses, cl)
		t := p.cur()
		if t.kind == "or" {
			p.pos++
			continue
		}
		if t.kind != eof {
			return nil, fmt.Errorf("unexpected token %q", t.value)
		}
		return c, nil
	}
}

func (p *parser) parseClause() (Clause, error) {
	var cl Clause
	for {
		t := p.cur()
		switch t.kind {
		case "op":
			p.pos++
			v := p.cur()
			if v.kind != "version" {
				return cl, fmt.Errorf("expected version after operator %q", t.op)
			}
			p.pos++
			term, err := buildOpTerm(t.op, v.value)
			if err != nil {
				return cl, err
			}
			cl.Terms = append(cl.Terms, term)
		case "version":
			// Bare version acts as "=" with wildcard expansion.
			p.pos++
			terms, err := buildBareTerm(t.value)
			if err != nil {
				return cl, err
			}
			cl.Terms = append(cl.Terms, terms...)
		case "comma":
			p.pos++
		case eof, "or":
			if len(cl.Terms) == 0 {
				return cl, fmt.Errorf("empty clause")
			}
			return cl, nil
		default:
			return cl, fmt.Errorf("unexpected token %q", t.value)
		}
	}
}

func parseExact(s string) (semver.Version, error) {
	v, err := semver.Parse(s)
	if err != nil {
		return v, fmt.Errorf("invalid version %q in constraint: %w", s, err)
	}
	return v, nil
}

func buildOpTerm(op, val string) (Term, error) {
	v, err := parseExact(val)
	if err != nil {
		return Term{}, err
	}
	switch op {
	case ">=", "<=", ">", "<", "=", "~", "^":
	default:
		return Term{}, fmt.Errorf("unsupported operator %q", op)
	}
	return Term{Op: op, V: v}, nil
}

// buildBareTerm expands wildcard/bare versions into >=/< bounds.
func buildBareTerm(val string) ([]Term, error) {
	lo := strings.ToLower(val)
	switch lo {
	case "*", "x":
		return []Term{{Op: ">=", V: semver.Version{Major: 0}}}, nil
	}
	// Count numeric segments before wildcard.
	parts := strings.Split(val, ".")
	last := parts[len(parts)-1]
	if last == "*" || last == "x" || last == "X" {
		return buildWildcardBounds(parts)
	}
	// Bare "1" or "1.2" means caret-like: >=1.0.0 <2.0.0 (or >=1.2.0 <1.3.0).
	return buildPrefixBounds(parts)
}

func buildWildcardBounds(parts []string) ([]Term, error) {
	// All concrete segments left of the wildcard.
	concrete := parts[:len(parts)-1]
	if len(concrete) == 0 {
		return []Term{{Op: ">=", V: semver.Version{Major: 0}}}, nil
	}
	if _, err := strconv.Atoi(concrete[0]); err != nil {
		return nil, fmt.Errorf("invalid wildcard constraint %q", strings.Join(parts, "."))
	}
	// Fill remaining core fields with 0 for low bound, bump for high.
	core := make([]int, 3)
	for i := range core {
		if i < len(concrete) {
			n, err := strconv.Atoi(concrete[i])
			if err != nil {
				return nil, fmt.Errorf("invalid wildcard constraint %q", strings.Join(parts, "."))
			}
			core[i] = n
		}
	}
	low := semver.Version{Major: core[0], Minor: core[1], Patch: core[2]}
	high := semver.Version{Major: core[0], Minor: core[1], Patch: core[2]}
	switch len(concrete) {
	case 1:
		high.Major++
	case 2:
		high.Minor++
	default:
		high.Patch++
	}
	return []Term{{Op: ">=", V: low}, {Op: "<", V: high}}, nil
}

func buildPrefixBounds(parts []string) ([]Term, error) {
	if len(parts) > 3 {
		return nil, fmt.Errorf("invalid prefix constraint %q", strings.Join(parts, "."))
	}
	core := make([]int, 3)
	for i := 0; i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil {
			return nil, fmt.Errorf("invalid prefix constraint %q", strings.Join(parts, "."))
		}
		core[i] = n
	}
	low := semver.Version{Major: core[0], Minor: core[1], Patch: core[2]}
	high := semver.Version{Major: core[0], Minor: core[1], Patch: core[2]}
	switch len(parts) {
	case 1:
		high.Major++
	case 2:
		high.Minor++
	case 3:
		high.Patch++
	default:
		return nil, fmt.Errorf("invalid prefix constraint %q", strings.Join(parts, "."))
	}
	return []Term{{Op: ">=", V: low}, {Op: "<", V: high}}, nil
}

// Matches reports whether the version satisfies the constraint.
func (c *Constraint) Matches(v semver.Version) bool {
	for _, cl := range c.Clauses {
		ok := true
		for _, t := range cl.Terms {
			if !matchTerm(t, v) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func matchTerm(t Term, v semver.Version) bool {
	switch t.Op {
	case ">=":
		return semver.Compare(v, t.V) >= 0
	case "<=":
		return semver.Compare(v, t.V) <= 0
	case ">":
		return semver.Compare(v, t.V) > 0
	case "<":
		return semver.Compare(v, t.V) < 0
	case "=":
		return versionEqual(v, t.V)
	case "~":
		return tildeMatch(v, t.V)
	case "^":
		return caretMatch(v, t.V)
	default:
		return false
	}
}

func versionEqual(a, b semver.Version) bool {
	ab := a
	bb := b
	ab.Build = nil
	bb.Build = nil
	return semver.Equal(ab, bb)
}

func tildeMatch(v, base semver.Version) bool {
	if semver.Compare(v, base) < 0 {
		return false
	}
	upper := base
	if base.Minor > 0 || base.Patch > 0 || base.Major > 0 {
		// ~1.2.3 := >=1.2.3 <1.3.0; ~1.2 := >=1.2.0 <1.3.0; ~1 := >=1.0.0 <2.0.0
	}
	switch {
	case base.Minor > 0:
		upper.Minor++
		upper.Patch = 0
		upper.Prerelease = nil
	case base.Major > 0:
		upper.Major++
		upper.Minor = 0
		upper.Patch = 0
		upper.Prerelease = nil
	default:
		upper.Patch++
		upper.Prerelease = nil
	}
	return semver.Compare(v, upper) < 0
}

func caretMatch(v, base semver.Version) bool {
	if semver.Compare(v, base) < 0 {
		return false
	}
	upper := semver.Version{}
	switch {
	case base.Major > 0:
		upper.Major = base.Major + 1
	case base.Minor > 0:
		upper.Major = base.Major
		upper.Minor = base.Minor + 1
	default:
		upper.Major = base.Major
		upper.Minor = base.Minor
		upper.Patch = base.Patch + 1
	}
	return semver.Compare(v, upper) < 0
}

// CandidateBounds returns the inclusive lower and exclusive upper bounds
// implied by a clause, used to describe candidate intervals for conflicts.
func (c *Constraint) CandidateBounds() (lo, hi *semver.Version) {
	var lower, upper *semver.Version
	for _, cl := range c.Clauses {
		var clLo, clHi *semver.Version
		for _, t := range cl.Terms {
			switch t.Op {
			case ">=", ">":
				v := t.V
				if t.Op == ">" {
					v.Patch++
					v.Prerelease = nil
				}
				if clLo == nil || semver.Compare(v, *clLo) > 0 {
					cv := v
					clLo = &cv
				}
			case "<", "<=":
				v := t.V
				if t.Op == "<=" {
					v.Patch++
					v.Prerelease = nil
				}
				if clHi == nil || semver.Compare(v, *clHi) < 0 {
					cv := v
					clHi = &cv
				}
			}
		}
		if lower == nil || (clLo != nil && semver.Compare(*clLo, *lower) > 0) {
			lower = clLo
		}
		if upper == nil || (clHi != nil && semver.Compare(*clHi, *upper) < 0) {
			upper = clHi
		}
	}
	return lower, upper
}
