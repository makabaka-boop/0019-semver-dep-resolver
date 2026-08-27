package constraint

import (
	"testing"

	"semver-dep-resolver/internal/semver"
)

func mustParse(t *testing.T, s string) *Constraint {
	t.Helper()
	c, err := Parse(s)
	if err != nil {
		t.Fatalf("Parse(%q): %v", s, err)
	}
	return c
}

func ver(t *testing.T, s string) semver.Version {
	t.Helper()
	v, err := semver.Parse(s)
	if err != nil {
		t.Fatalf("semver.Parse(%q): %v", s, err)
	}
	return v
}

func TestComparators(t *testing.T) {
	cases := []struct {
		expr    string
		version string
		want    bool
	}{
		{">=1.0.0", "1.0.0", true},
		{">=1.0.0", "0.9.9", false},
		{">1.0.0", "1.0.0", false},
		{">1.0.0", "1.0.1", true},
		{"<=2.0.0", "2.0.0", true},
		{"<=2.0.0", "2.0.1", false},
		{"<2.0.0", "2.0.0", false},
		{"<2.0.0", "1.9.9", true},
		{"=1.5.0", "1.5.0", true},
		{"=1.5.0", "1.5.1", false},
		{">=1.0.0 <2.0.0", "1.5.0", true},
		{">=1.0.0 <2.0.0", "2.0.0", false},
		{">=1.0.0 <2.0.0", "0.9.0", false},
	}
	for _, c := range cases {
		got := mustParse(t, c.expr).Matches(ver(t, c.version))
		if got != c.want {
			t.Errorf("%q matches %q = %v, want %v", c.expr, c.version, got, c.want)
		}
	}
}

func TestUnion(t *testing.T) {
	c := mustParse(t, ">=1.0.0 <2.0.0 || >=3.0.0 <4.0.0")
	checks := map[string]bool{
		"1.5.0": true,
		"2.5.0": false,
		"3.5.0": true,
		"4.0.0": false,
		"0.5.0": false,
	}
	for v, want := range checks {
		if got := c.Matches(ver(t, v)); got != want {
			t.Errorf("matches %q = %v, want %v", v, got, want)
		}
	}
}

func TestWildcards(t *testing.T) {
	cases := []struct {
		expr    string
		version string
		want    bool
	}{
		{"*", "9.9.9", true},
		{"x", "0.0.0", true},
		{"1", "1.9.9", true},
		{"1", "2.0.0", false},
		{"1.2", "1.2.9", true},
		{"1.2", "1.3.0", false},
		{"1.x", "1.9.9", true},
		{"1.x", "2.0.0", false},
		{"1.2.*", "1.2.99", true},
		{"1.2.*", "1.3.0", false},
		{"1.2.3", "1.2.3", true},
		{"1.2.3", "1.2.4", false},
	}
	for _, c := range cases {
		got := mustParse(t, c.expr).Matches(ver(t, c.version))
		if got != c.want {
			t.Errorf("%q matches %q = %v, want %v", c.expr, c.version, got, c.want)
		}
	}
}

func TestCaretTilde(t *testing.T) {
	cases := []struct {
		expr    string
		version string
		want    bool
	}{
		{"^1.2.3", "1.9.9", true},
		{"^1.2.3", "2.0.0", false},
		{"^0.2.3", "0.2.9", true},
		{"^0.2.3", "0.3.0", false},
		{"^0.0.3", "0.0.3", true},
		{"^0.0.3", "0.0.4", false},
		{"~1.2.3", "1.2.9", true},
		{"~1.2.3", "1.3.0", false},
		{"~1.2.0", "1.2.9", true},
		{"~1.2.0", "1.3.0", false},
		{"~1.0.0", "1.9.9", true},
		{"~1.0.0", "2.0.0", false},
	}
	for _, c := range cases {
		got := mustParse(t, c.expr).Matches(ver(t, c.version))
		if got != c.want {
			t.Errorf("%q matches %q = %v, want %v", c.expr, c.version, got, c.want)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	for _, e := range []string{"", ">=", "1.2.3.4", ">=a.b.c", "||", "1.2.3 ||", "!1.0.0"} {
		if _, err := Parse(e); err == nil {
			t.Errorf("Parse(%q) expected error, got none", e)
		}
	}
}

func TestCandidateBounds(t *testing.T) {
	c := mustParse(t, ">=1.0.0 <2.0.0")
	lo, hi := c.CandidateBounds()
	if lo == nil || hi == nil {
		t.Fatal("expected bounds")
	}
	if lo.Major != 1 || hi.Major != 2 {
		t.Errorf("bounds = [%v, %v)", lo, hi)
	}
}
