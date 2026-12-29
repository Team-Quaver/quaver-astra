package editor

import (
	"slices"
	"testing"
)

func TestDuplicateLinesAcrossSpans(t *testing.T) {
	for _, tc := range []struct {
		name, source, want string
		sels, up, down     []Selection
	}{
		{"adjacent and EOF", "a\r\nb\rc\n\n", "a\r\nb\rc\nb\nc\n\n\n",
			[]Selection{{Anchor: 4, Head: 2}, {Anchor: 5, Head: 5}, {Anchor: 7, Head: 7}},
			[]Selection{{Anchor: 4, Head: 2}, {Anchor: 5, Head: 5}, {Anchor: 11, Head: 11}},
			[]Selection{{Anchor: 8, Head: 6}, {Anchor: 9, Head: 9}, {Anchor: 12, Head: 12}}},
		{"disjoint empty lines", "a\nx\n\nu\n", "a\na\nx\n\n\nu\n\n",
			[]Selection{{Anchor: 2, Head: 0}, {Anchor: 4, Head: 4}, {Anchor: 7, Head: 7}},
			[]Selection{{Anchor: 2, Head: 0}, {Anchor: 6, Head: 6}, {Anchor: 10, Head: 10}},
			[]Selection{{Anchor: 4, Head: 2}, {Anchor: 7, Head: 7}, {Anchor: 11, Head: 11}}},
		{"multibyte and shared span", "λ😀\nnext\n界!\nend", "λ😀\nλ😀\nnext\n界!\n界!\nend",
			[]Selection{{Anchor: 2, Head: 0}, {Anchor: 6, Head: 6}, {Anchor: 16, Head: 12}},
			[]Selection{{Anchor: 2, Head: 0}, {Anchor: 6, Head: 6}, {Anchor: 23, Head: 19}},
			[]Selection{{Anchor: 9, Head: 7}, {Anchor: 13, Head: 13}, {Anchor: 28, Head: 24}}},
		{"empty", "", "\n",
			[]Selection{{Anchor: 0, Head: 0}},
			[]Selection{{Anchor: 0, Head: 0}},
			[]Selection{{Anchor: 1, Head: 1}}},
		{"last line", "one\ntwo\nlast", "one\ntwo\nlast\nlast",
			[]Selection{{Anchor: 12, Head: 8}},
			[]Selection{{Anchor: 12, Head: 8}},
			[]Selection{{Anchor: 17, Head: 13}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, cmd := range []Command{DuplicateLinesUp, DuplicateLinesDown} {
				t.Run(cmd.String(), func(t *testing.T) {
					st := &State{Buffer: NewBuffer(tc.source)}
					st.SetSelections(tc.sels...)
					check := func(cmd Command, want string, sels []Selection) {
						t.Helper()
						if !st.Run(cmd) {
							t.Fatalf("%s did nothing", cmd)
						}
						if got := st.Buffer.String(); got != lf(want) {
							t.Fatalf("%s: text %q, want %q", cmd, got, lf(want))
						}
						checkEnds(t, st.Buffer)
						if got := written(t, st.Buffer); got != want {
							t.Fatalf("%s: file %q, want %q", cmd, got, want)
						}
						if got := st.Selections(); !slices.Equal(got, sels) {
							t.Fatalf("%s: selections %v, want %v", cmd, got, sels)
						}
						if got := st.Selection(); got != sels[len(sels)-1] {
							t.Fatalf("%s: primary selection %v, want %v", cmd, got, sels[len(sels)-1])
						}
					}
					wantSels := tc.up
					if cmd == DuplicateLinesDown {
						wantSels = tc.down
					}
					check(cmd, tc.want, wantSels)
					check(Undo, tc.source, tc.sels)
					check(Redo, tc.want, wantSels)
				})
			}
		})
	}
}
