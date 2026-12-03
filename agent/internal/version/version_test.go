package version

import "testing"

func TestCleanAndNumeric(t *testing.T) {
	cases := []struct {
		in      string
		clean   string
		numeric string
	}{
		{"v1.2.0", "1.2.0", "1.2.0.0"},
		{"1.2.3-beta.1", "1.2.3-beta.1", "1.2.3.0"},
		{"0.0.0-dev", "0.0.0-dev", "0.0.0.0"},
		{"", "0.0.0-dev", "0.0.0.0"},
		{"v2.5", "2.5", "2.5.0.0"},
	}
	for _, tc := range cases {
		if got := Clean(tc.in); got != tc.clean {
			t.Errorf("Clean(%q)=%q, want %q", tc.in, got, tc.clean)
		}
		if got := Numeric(tc.in); got != tc.numeric {
			t.Errorf("Numeric(%q)=%q, want %q", tc.in, got, tc.numeric)
		}
	}
}
