package editor

import (
	"slices"
	"strings"
	"testing"
)

// A growing first dirty span must not overwrite an unread match. Untouched
// matches beyond the original find cap must not enter an incremental search.
func TestFindFollowsBatchEdits(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines int
	}{
		{"uncapped", 1200},
		{"capped", maxMatches},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const line = "hit ....\n"
			src := strings.Repeat(line, tc.lines) + "hit tail\n"
			st := &State{Buffer: NewBuffer(src)}
			tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 800, 600)
			st.Find("hit")
			tt.Frame()

			f := &st.ed.find
			if n := len(f.matches); n != min(tc.lines+1, maxMatches) {
				t.Fatalf("initial matches = %d", n)
			}
			before := slices.Clone(f.matches)
			want := make([]diffRange, 0, len(before))
			edits := []Edit{{Start: 4, End: 8, Text: "hit!"}}
			for i, m := range before {
				switch {
				case i == 0:
					want = append(want, m, diffRange{4, 7})
				case i <= 60 && i%3 == 0:
					edits = append(edits, Edit{Start: m.start, End: m.end, Text: "---"})
				default:
					want = append(want, m)
				}
			}
			if !st.ed.apply(edits, editOther, nil) {
				t.Fatal("batch did not edit the buffer")
			}
			tt.Frame()
			f.search(&st.ed)
			if !slices.Equal(f.matches, want) {
				t.Fatalf("incremental matches differ from expected %d ordered ranges (got %d)", len(want), len(f.matches))
			}
			if !f.step(&st.ed, -1) || st.ed.primary().start() != want[len(want)-1].start {
				t.Fatal("previous did not wrap to the last cached match")
			}
			if !f.step(&st.ed, 1) || st.ed.primary().start() != want[0].start {
				t.Fatal("next did not wrap to the first cached match")
			}
			if !st.Buffer.Undo() || st.Buffer.String() != src {
				t.Fatal("one undo did not restore the original buffer")
			}
			tt.Frame()
			f.search(&st.ed)
			if !slices.Equal(f.matches, before) {
				t.Fatal("undo did not restore the original match ranges")
			}
		})
	}
}

func TestFindEditAtMatchEndpoints(t *testing.T) {
	st := &State{Buffer: NewBuffer("hit\nhit\nhit\n")}
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 800, 600)
	st.Find("hit")
	st.SetFindQuery(FindQuery{Text: "hit", WholeWord: true})
	tt.Frame()

	// Add a word character just after the first hit and just before the last.
	edits := []Edit{{Start: 3, End: 3, Text: "s"}, {Start: 8, End: 8, Text: "s"}}
	if !st.ed.apply(edits, editOther, nil) {
		t.Fatal("batch did not edit the buffer")
	}
	tt.Frame()
	f := &st.ed.find
	f.search(&st.ed)
	if want := []diffRange{{5, 8}}; !slices.Equal(f.matches, want) {
		t.Fatalf("matches = %v, want %v", f.matches, want)
	}
}
