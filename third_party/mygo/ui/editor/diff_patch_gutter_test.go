package editor

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func patchGutterInkUnderBar(layout DiffLayout, hunks []PatchHunk) (n int) {
	d := &DiffState{Layout: layout, Indicators: DiffBars}
	d.SetPatch(FilePatch{OldName: "f", NewName: "f", Hunks: hunks})
	tt := newTester(func() { DiffView(d).Style(style.Width(style.Fill), style.Height(200)) }, 600, 200)
	tt.Frame()
	img := tt.Image()
	for y := range 200 {
		for x := range 4 {
			if c := img.RGBAAt(x, y); c.R < 200 && c.G < 200 {
				n++
			}
		}
	}
	return n
}

func TestPatchGutterFitsLineNumbers(t *testing.T) {
	cases := []struct {
		name   string
		layout DiffLayout
		hunks  []PatchHunk
		digits int
	}{
		{
			name:   "split two-digit hunk",
			layout: DiffSplit,
			hunks: []PatchHunk{
				{OldStart: 11, OldLines: 2, NewStart: 11, NewLines: 2, Lines: []string{" a", " b"}},
			},
			digits: 3,
		},
		{
			name:   "split five-digit hunk",
			layout: DiffSplit,
			hunks: []PatchHunk{
				{OldStart: 11998, OldLines: 2, NewStart: 11998, NewLines: 2, Lines: []string{" a", " b"}},
			},
			digits: 5,
		},
		{
			name:   "split six-digit hunk",
			layout: DiffSplit,
			hunks: []PatchHunk{
				{OldStart: 100001, OldLines: 2, NewStart: 100001, NewLines: 2, Lines: []string{" a", " b"}},
			},
			digits: 6,
		},
		{
			name:   "unified five-digit deletion hunk",
			layout: DiffUnified,
			hunks: []PatchHunk{
				{OldStart: 11998, OldLines: 2, NewStart: 10, NewLines: 1, Lines: []string{"-old1", "-old2", "+new1"}},
			},
			digits: 5,
		},
		{
			name:   "split multi-hunk uses largest line number",
			layout: DiffSplit,
			hunks: []PatchHunk{
				{OldStart: 10, OldLines: 1, NewStart: 10, NewLines: 1, Lines: []string{" a"}},
				{OldStart: 99999, OldLines: 2, NewStart: 99999, NewLines: 2, Lines: []string{" b", " c"}},
			},
			digits: 6,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &DiffState{Layout: tc.layout, Indicators: DiffBars}
			d.SetPatch(FilePatch{OldName: "f", NewName: "f", Hunks: tc.hunks})
			if got := d.sideOptions(true).minDigits; got != tc.digits {
				t.Fatalf("old side minDigits = %d, want %d", got, tc.digits)
			}
			if got := d.sideOptions(false).minDigits; got != tc.digits {
				t.Fatalf("new side minDigits = %d, want %d", got, tc.digits)
			}
			if tc.layout == DiffSplit {
				if n := patchGutterInkUnderBar(tc.layout, tc.hunks); n != 0 {
					t.Errorf("%d dark pixels under the change bar, want 0", n)
				}
			}
		})
	}
}

func TestPatchGutterClearedWhenBuffersReplaced(t *testing.T) {
	d := &DiffState{}
	d.SetPatch(FilePatch{OldName: "f", NewName: "f", Hunks: []PatchHunk{
		{OldStart: 100001, OldLines: 2, NewStart: 100001, NewLines: 2, Lines: []string{" a", " b"}},
	}})
	if got := d.sideOptions(false).minDigits; got != 6 {
		t.Fatalf("patch minDigits = %d, want 6", got)
	}
	d.Old = NewBuffer("a\nb\n")
	d.New = NewBuffer("a\nb\n")
	if got := d.sideOptions(false).minDigits; got != 3 {
		t.Fatalf("after replacing buffers minDigits = %d, want 3", got)
	}
}
