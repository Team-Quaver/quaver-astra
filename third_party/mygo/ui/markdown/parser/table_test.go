package parser

import (
	"strings"
	"testing"
)

// GFM removes one backslash from an escaped pipe, even in a code span, so
// every pipe immediately after a backslash stays in its cell.
func TestSplitRowPipeAfterBackslashes(t *testing.T) {
	for n := 1; n <= 5; n++ {
		slashes := strings.Repeat(`\`, n)
		line := "a" + slashes + "|b|c"
		cells := splitRow(line)
		if len(cells) != 2 {
			t.Errorf("%d backslashes: split into %d cells, want 2", n, len(cells))
			continue
		}
		for k, want := range []string{"a" + slashes + "|b", "c"} {
			if got := line[cells[k][0]:cells[k][1]]; got != want {
				t.Errorf("%d backslashes: cell %d = %q, want %q", n, k, got, want)
			}
		}
	}
}

func TestRowHasCellsMatchesSplitRow(t *testing.T) {
	for _, line := range []string{"", "|", "| \t", " \t", "plain", "| cell", "||", "| |", `|\|`} {
		if got, want := rowHasCells(line), len(splitRow(line)) > 0; got != want {
			t.Errorf("rowHasCells(%q) = %t, want %t", line, got, want)
		}
	}
}
