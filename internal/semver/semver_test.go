package semver

import "testing"

func TestParseValid(t *testing.T) {
	cases := []struct {
		in    string
		major int
		minor int
		patch int
	}{
		{"1.2.3", 1, 2, 3},
		{"0.0.0", 0, 0, 0},
		{"10.99.999", 10, 99, 999},
		{"1.0.0-alpha", 1, 0, 0},
		{"1.0.0-alpha.1", 1, 0, 0},
		{"1.0.0+build.5", 1, 0, 0},
		{"1.0.0-rc.1+build", 1, 0, 0},
	}
	for _, c := range cases {
		v, err := Parse(c.in)
		if err != nil {
			t.Fatalf("Parse(%q) error: %v", c.in, err)
		}
		if v.Major != c.major || v.Minor != c.minor || v.Patch != c.patch {
			t.Errorf("Parse(%q) = %d.%d.%d, want %d.%d.%d", c.in, v.Major, v.Minor, v.Patch, c.major, c.minor, c.patch)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	cases := []string{
		"", "1", "1.2", "1.2.3.4", "a.b.c", "1.2.a",
		"01.2.3", "1.02.3", "1.2.03", "1.2.3-", "1.2.3+",
		"1.2.3-01", "1.2.3-..", "1.2.3_foo",
	}
	for _, c := range cases {
		if _, err := Parse(c); err == nil {
			t.Errorf("Parse(%q) expected error, got none", c)
		}
	}
}

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.0.0", "1.0.1", -1},
		{"1.1.0", "1.0.0", 1},
		{"2.0.0", "1.9.9", 1},
		{"1.0.0-alpha", "1.0.0", -1},
		{"1.0.0", "1.0.0-alpha", 1},
		{"1.0.0-alpha", "1.0.0-beta", -1},
		{"1.0.0-alpha.1", "1.0.0-alpha", 1},
		{"1.0.0-alpha", "1.0.0-alpha.1", -1},
		{"1.0.0-alpha.2", "1.0.0-alpha.10", -1},
		{"1.0.0-alpha.beta", "1.0.0-alpha.2", 1},
		{"1.0.0-rc.1", "1.0.0-rc.1", 0},
		{"1.0.0+foo", "1.0.0+bar", 0},
	}
	for _, c := range cases {
		a, _ := Parse(c.a)
		b, _ := Parse(c.b)
		if got := Compare(a, b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestStringRoundtrip(t *testing.T) {
	for _, in := range []string{"1.2.3", "1.0.0-alpha.1+build.5"} {
		v, err := Parse(in)
		if err != nil {
			t.Fatal(err)
		}
		if v.String() != in {
			t.Errorf("String() = %q, want %q", v.String(), in)
		}
	}
}
