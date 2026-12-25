package editor

import (
	"bytes"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/rope"
	"github.com/egoist/mygo/style"
)

func TestDiffWrapHints(t *testing.T) {
	var v view
	v.setStyle(Font{}, 0, 1, 4)
	v.widths.mono = 8.25
	for i := 32; i < 127; i++ {
		v.widths.ascii[i] = v.widths.mono
	}
	v.text = rope.New(strings.Repeat("a\tb\n", 200))
	var c diffWrapBounds
	for _, mode := range []WrapIndent{WrapIndentNone, WrapIndentDeeper, WrapIndentSame} {
		v.setWrapIndent(mode)
		for _, s := range []string{"", "    a b  (foo) == x", strings.Repeat("a", 63) + " " + strings.Repeat("b", 63) + "!", strings.Repeat("a b ", 32), strings.Repeat("x", 128)} {
			var h wrapHint
			h.init(s, true)
			for i := 1; i <= 129; i++ {
				v.setWrap(true, float32(i)*v.widths.mono)
				if v.wrapWidth <= 0 {
					continue
				}
				if got, want := h.rows(&v, v.diffColumns(0)), len(v.wrapBreaks(s, nil, false))+1; got != want {
					t.Fatalf("%q width %v: %d != %d", s, v.wrapWidth, got, want)
				}
			}
		}
	}
	for _, s := range []string{"中文", strings.Repeat("x", 129), "a\r"} {
		var h wrapHint
		h.init(s, true)
		if h.size != 0 {
			t.Fatal("unsafe hint")
		}
	}
	v.setWrap(true, 500)
	a := c.scratch(&v, 200, 1)
	if len(a.hints) == 0 {
		t.Fatal("no hints")
	}
	v.wrapLineNow(0, &a)
	if a.hints[0].size != 6 {
		t.Fatal("tab expansion")
	}
	if c.scratch(&v, 200, 2).hints[0].size != 0 {
		t.Fatal("stale hunk order")
	}
	a = c.scratch(&v, 200, 1)
	a.hints[0].size = 6
	v.tabSize = 8
	if c.scratch(&v, 200, 1).hints[0].size != 0 {
		t.Fatal("stale tab")
	}
	a.hints[0].size = 8
	v.text = rope.New(strings.Repeat("other\n", 200))
	if c.scratch(&v, 200, 1).hints[0].size != 0 {
		t.Fatal("stale text")
	}
	v.inlays = []inlay{{}}
	if c.scratch(&v, 200, 1).hints != nil {
		t.Fatal("inlay")
	}
}

func TestDiffPaletteUpdates(t *testing.T) {
	var s diffSide
	ed := editor{theme: &Theme{}}
	for _, p := range []*style.Color{&ed.theme.Added, &ed.theme.Deleted, &ed.theme.Modified, &ed.theme.Background} {
		*p = style.RGB(170, 190, 80)
		if s.colors(&ed) != ed.theme.diff(isDark(ed.theme.Background)) {
			t.Fatal("stale colors")
		}
	}
}

func TestDiffWrapCacheLifetime(t *testing.T) {
	d := &DiffState{Old: NewBuffer(""), New: NewBuffer(strings.Repeat("a\tb\n", 2000)), Layout: DiffSplit, Wrap: true, FitContent: true}
	tt := newTester(func() { DiffView(d) }, 800, 500)
	defer tt.Close()
	for range 3 {
		tt.Frame()
	}
	cache := &d.wrapBounds[1]
	if len(cache.lines) != 2000 {
		t.Fatalf("cached %d lines", len(cache.lines))
	}
	d.New.Set(strings.Repeat("next\n", 200))
	for range 3 {
		tt.Frame()
	}
	if len(cache.lines) != 200 || cap(cache.lines) > 400 {
		t.Fatalf("old cache retained: %d/%d", len(cache.lines), cap(cache.lines))
	}
	d.Wrap = false
	d.prepared = diffPrepared{}
	d.prepare()
	if cache.lines != nil || !cache.text.Same(rope.Text{}) {
		t.Fatal("cache retained when wrap disabled")
	}
}

// Lines wrapped on the new side leave the old one room beside them, which
// goes as wrapping is turned off: the sides line up again.
func TestDiffSidesLineUpAsWrapIsTurnedOff(t *testing.T) {
	long := "// add returns the sum of a and b, which the callers print to the terminal."
	view := func(wrap bool) (*DiffState, *tester) {
		d := &DiffState{Old: NewBuffer("a\n// short\nc\n"), New: NewBuffer("a\n" + long + "\nc\n"), Layout: DiffSplit, Wrap: wrap}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 200)
		tt.Frame()
		return d, tt
	}
	d, tt := view(true)
	top := d.LineTop(DiffNew, 2)
	d.Wrap = false
	d.Refresh()
	tt.Frame()
	if got := d.LineTop(DiffNew, 2); got >= top {
		t.Fatalf("the line under the long one is at %v, was at %v: the long one is to have wrapped", got, top)
	}
	if a, b := d.LineTop(DiffOld, 2), d.LineTop(DiffNew, 2); a != b {
		t.Errorf("the old line is at %v, the new one at %v", a, b)
	}
	if _, fresh := view(false); !bytes.Equal(tt.Image().Pix, fresh.Image().Pix) {
		t.Error("does not look as a viewer opened without wrapping")
	}
}

// A visible line takes its slot even when the view already measured it.
// Otherwise resizing would apply the next changed line's breaks to it.
func TestDiffSparseWrapSlots(t *testing.T) {
	var v view
	v.setStyle(Font{}, 0, 1, 4)
	v.widths.mono = 8
	for i := 32; i < 127; i++ {
		v.widths.ascii[i] = 8
	}
	v.text = rope.New(strings.Repeat("x\n", 20000) + "abcdefghijklmno\n")
	v.setWrap(true, 80)
	var c diffWrapBounds
	a := c.scratch(&v, 128, 1)
	if len(a.hints) != 128 {
		t.Fatalf("got %d slots for 128 changes", len(a.hints))
	}
	v.heights.wraps.set(400, 1)
	v.wrapLineNow(400, &a)
	v.wrapLineNow(20000, &a)
	if a.hints[0].size != 0 || a.hints[1].size != 16 {
		t.Fatal("sparse hints shifted")
	}
	v.setWrap(true, 40)
	a = c.scratch(&v, 128, 1)
	v.wrapLineNow(400, &a)
	v.wrapLineNow(20000, &a)
	if v.heights.wraps.rows(400) != 1 || v.heights.wraps.rows(20000) != 3 {
		t.Fatal("wrong row counts after resize")
	}
}

// A line that fills the width exactly takes the rows wrapBreaks gives it,
// though adding up a cell like 8.4 one at a time overshoots the width.
func TestDiffWrapHintExactFit(t *testing.T) {
	var v view
	v.setStyle(Font{}, 0, 1, 4)
	v.widths.mono = 8.4
	for i := 32; i < 127; i++ {
		v.widths.ascii[i] = v.widths.mono
	}
	v.text = rope.New(strings.Repeat("abcdefghij\n", 200))
	var c diffWrapBounds
	for _, width := range []float32{84, 85, 84} {
		v.setWrap(true, width)
		a := c.scratch(&v, 200, 1)
		v.wrapLineNow(0, &a)
		if got := v.heights.wraps.rows(0); got != 1 {
			t.Fatalf("width %v: %d rows", width, got)
		}
	}
	s := "abcdefghij"
	faces := []faceRun{{end: len(s)}}
	var h wrapHint
	h.init(s, false)
	if got, want := h.rows(&v, v.diffColumns(0)), len(v.wrapBreaks(s, faces, false))+1; got != want {
		t.Fatalf("with faces: %d rows, wrapBreaks %d", got, want)
	}
	// Changing theme faces or highlighter invalidates cached plain flags.
	v.faces[TokenKeyword] = 1
	v.faceTable = []tokenFace{{}, {bold: true}}
	v.faceWidths = make([]charWidths, 2)
	v.faceWidths[1] = v.widths
	v.faceWidths[1].style = v.faceStyle(1)
	v.faceWidths[1].other = map[rune]float32{}
	if c.scratch(&v, 200, 1).hints[0].size != 0 {
		t.Fatal("stale faces")
	}
	a := c.scratch(&v, 200, 1)
	a.hints[0].init(s, true)
	v.hlGen++
	if c.scratch(&v, 200, 1).hints[0].size != 0 {
		t.Fatal("stale highlighter")
	}
}
