package parser

import "testing"

// TestExtensionValues pins the published values of the extensions: callers
// may store them as numbers, so a new one is appended, never inserted.
func TestExtensionValues(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  Extensions
		want Extensions
	}{
		// As in v0.10.0.
		{"ExtTables", ExtTables, 1},
		{"ExtTaskLists", ExtTaskLists, 2},
		{"ExtStrikethrough", ExtStrikethrough, 4},
		{"ExtAutolinks", ExtAutolinks, 8},
		{"ExtFootnotes", ExtFootnotes, 16},
		{"ExtMath", ExtMath, 32},
		{"ExtDollarMath", ExtDollarMath, 64},
		{"ExtAlerts", ExtAlerts, 128},
		{"ExtMentions", ExtMentions, 256},
		{"ExtReferences", ExtReferences, 512},
		// Added in v0.11.0.
		{"ExtTagFilter", ExtTagFilter, 1024},
		{"ExtFrontmatter", ExtFrontmatter, 2048},
		// v0.10.0's sets (15 and 959), with the tag filter added in v0.11.0.
		{"GFM", GFM, 15 | 1024},
		{"Default", Default, 959 | 1024},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}
