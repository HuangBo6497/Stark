package version

import "testing"

func TestSatisfies(t *testing.T) {
	cases := []struct {
		v    string
		c    string
		want bool
	}{
		{"1.2.3", ">=1.0.0,<2.0.0", true},
		{"2.0.0", ">=1.0.0,<2.0.0", false},
		{"1.5.0", "^1.2.0", true},
		{"2.1.0", "^1.2.0", false},
		{"1.2.3", "1.2.3", true},
	}

	for _, tc := range cases {
		got, err := Satisfies(tc.v, tc.c)
		if err != nil {
			t.Fatalf("Satisfies(%q,%q) error=%v", tc.v, tc.c, err)
		}
		if got != tc.want {
			t.Fatalf("Satisfies(%q,%q)=%v want=%v", tc.v, tc.c, got, tc.want)
		}
	}
}
