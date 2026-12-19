package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestTruncateMiddleAndStart: a path cut in the middle keeps its start
// and its end, cut at the start keeps its end, and cut as by default
// keeps its start.
func TestTruncateMiddleAndStart(t *testing.T) {
	const path = "src/components/settings/appearance/theme/picker.go"
	cut := style.Of(style.MaxLines(1), style.Width(160))
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Text(path).Style(cut).Label("end")
			Text(path).Style(cut).TruncateMiddle().Label("middle")
			Text(path).Style(cut).TruncateStart().Label("start")
		})
	}, 400, 200)
	shows := func(label string) (first, last bool) {
		l := layoutOf(t, tt, label)
		if !l.Truncated || len(l.Lines) != 1 {
			t.Fatalf("%s: truncated %v, %d lines", label, l.Truncated, len(l.Lines))
		}
		for _, g := range l.Lines[0].Glyphs {
			if g.Runes == 0 {
				continue // the ellipsis
			}
			first = first || g.Cluster == 0
			last = last || g.Cluster+g.Runes == len(l.Runes)
		}
		return first, last
	}
	if first, last := shows("end"); !first || last {
		t.Errorf("cut at the end: shows its start %v, its end %v", first, last)
	}
	if first, last := shows("middle"); !first || !last {
		t.Errorf("cut in the middle: shows its start %v, its end %v", first, last)
	}
	if first, last := shows("start"); first || !last {
		t.Errorf("cut at the start: shows its start %v, its end %v", first, last)
	}
}

// TestPreserveSpaces: spaces ending a text take room with PreserveSpaces
// only.
func TestPreserveSpaces(t *testing.T) {
	tt := NewTester(func() {
		Row().Style(style.Align(style.Start)).Children(func() {
			Text("ab    ").Label("normal")
			Text("ab    ").PreserveSpaces().Label("kept")
		})
	}, 400, 100)
	normal, kept := box(t, tt, "normal"), box(t, tt, "kept")
	if kept.W <= normal.W {
		t.Errorf("with its spaces %v wide, without %v", kept.W, normal.W)
	}
}
