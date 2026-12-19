package mygo

import (
	"slices"
	"testing"
)

func TestCompareUpdateVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0},
		{"v1.2.3", "1.2.3+build.4", 0},
		{"1.2.3", "1.2.10", -1},
		{"1.10.0", "1.9.9", 1},
		{"1.3.0-beta.2", "1.3.0-beta.10", -1},
		{"1.3.0-beta.10", "1.3.0", -1},
		{"99999999999999999999.0.0", "100000000000000000000.0.0", -1},
	} {
		if got := CompareUpdateVersions(c.a, c.b); got != c.want {
			t.Errorf("CompareUpdateVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
		if got := CompareUpdateVersions(c.b, c.a); got != -c.want {
			t.Errorf("CompareUpdateVersions(%q, %q) = %d, want %d", c.b, c.a, got, -c.want)
		}
	}

	got := []string{"1.3.0", "1.3.0-beta.10", "v1.2.9", "1.3.0-beta.2"}
	slices.SortFunc(got, CompareUpdateVersions)
	want := []string{"v1.2.9", "1.3.0-beta.2", "1.3.0-beta.10", "1.3.0"}
	if !slices.Equal(got, want) {
		t.Errorf("sorted versions = %v, want %v", got, want)
	}
}
