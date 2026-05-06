package duck

import "testing"

func TestParseVersion(t *testing.T) {
	cases := []struct {
		in   string
		want Version
	}{
		{"v1.0.0\n", Version{1, 0, 0}},
		{"0.10.2", Version{0, 10, 2}},
		{"DuckDB v1.1.3 (build ...)", Version{1, 1, 3}},
		{"v0.10.0-rc1", Version{0, 10, 0}},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParseVersion(tc.in)
			if err != nil {
				t.Fatalf("ParseVersion(%q): %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseVersionInvalid(t *testing.T) {
	if _, err := ParseVersion("not a version"); err == nil {
		t.Errorf("expected error for non-version string")
	}
}

func TestVersionLessThan(t *testing.T) {
	cases := []struct {
		a, b Version
		less bool
	}{
		{Version{0, 9, 9}, Version{0, 10, 0}, true},
		{Version{0, 10, 0}, Version{0, 10, 0}, false},
		{Version{1, 0, 0}, Version{0, 99, 99}, false},
		{Version{0, 10, 0}, Version{0, 10, 1}, true},
	}
	for _, tc := range cases {
		if got := tc.a.LessThan(tc.b); got != tc.less {
			t.Errorf("%v.LessThan(%v) = %v, want %v", tc.a, tc.b, got, tc.less)
		}
	}
}
