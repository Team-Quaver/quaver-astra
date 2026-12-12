package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// diffScene is a window as a diff viewer's: a sidebar listing 200 commits
// beside a diff whose lines are rich texts of colored spans, both Lists.
type diffScene struct {
	commits []benchCommit
	lines   []benchLine
	diff    bool // whether the diff shows
	// overscan is how many rows the history makes beyond its view.
	overscan int
	history  *ListElement[int, int]
}

type benchCommit struct{ short, subject, author, ago, when string }

type benchLine struct {
	old, new string
	kind     int // 0 kept, 1 added, 2 deleted
	// spans are kept from frame to frame, as a diff viewer keeps them.
	spans []Span
}

func newDiffScene(diff bool) *diffScene {
	d := &diffScene{diff: diff}
	words := []string{"fix", "the", "list", "scroll", "when", "rows", "change", "height", "and", "keep", "focus", "on", "row"}
	for i := range 200 {
		subject := ""
		for j := range 4 + i%7 {
			subject += words[(i*3+j)%len(words)] + " "
		}
		d.commits = append(d.commits, benchCommit{
			short: fmt.Sprintf("%07x", i*7919), subject: subject, author: []string{"Ada Lovelace", "Alan Turing", "Grace Hopper"}[i%3],
			ago: fmt.Sprintf("%dd ago", i+1), when: fmt.Sprintf("Mon Jan %d 15:04:05 2026", i%28+1),
		})
	}
	palette := []style.Color{style.RGB(207, 34, 46), style.RGB(5, 80, 174), style.RGB(130, 80, 223), style.RGB(17, 99, 41), style.RGB(149, 56, 0), style.RGB(36, 41, 47)}
	tokens := []string{"func", " ", "(w", " *window)", " diffRow", "(c", " *ui.Context,", " pal", " *palette,", " i", " int)", " {", "\t", "return", " nil", "//", " comment"}
	for i := range 400 {
		var spans []Span
		for j := range 5 + i%16 {
			s := Span{Text: tokens[(i+j)%len(tokens)], Style: style.TextColor(palette[(i*5+j)%len(palette)])}
			if j == 3 && i%4 == 1 {
				s.Style = style.Of(s.Style, style.Background(style.RGBA(46, 160, 67, 0.4)))
			}
			spans = append(spans, s)
		}
		d.lines = append(d.lines, benchLine{old: fmt.Sprint(i + 1), new: fmt.Sprint(i + 3), kind: i % 3, spans: spans})
	}
	return d
}

const benchMono = "SF Mono, Menlo, monospace"

func (d *diffScene) view() {
	Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
		d.history = List(ints(len(d.commits)), self, func(i int, r ListRow) { d.commitRow(i) }).
			Overscan(d.overscan).Style(style.Width(300), style.NoShrink(true), style.Padding(2, 8), style.Gap(1)).Label("History")
		if !d.diff {
			return
		}
		List(ints(len(d.lines)), self, func(i int, r ListRow) { d.lineRow(i) }).
			Style(style.Grow(1), style.Padding(0, 12, 24), style.Background(style.RGB(246, 248, 250))).Label("Changes")
	})
}

func (d *diffScene) commitRow(i int) {
	cm := &d.commits[i]
	muted := style.RGB(110, 119, 129)
	ButtonBase().Label(cm.subject).Style(style.Direction(style.Horizontal), style.Gap(8), style.Padding(5, 8), style.Radius(6), style.Align(style.Start),
		style.Hover(style.Background(style.RGBA(127, 127, 127, 0.08)))).Children(func() {
		Text(cm.short).Style(style.Font(benchMono), style.FontSize(12), style.TextColor(style.RGB(5, 80, 174)), style.Width(56), style.NoShrink(true))
		Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			Text(cm.subject).Style(style.FontSize(12), style.MaxLines(1)).Tooltip(cm.subject)
			Row().Style(style.Gap(6)).Children(func() {
				Text(cm.author).Style(style.FontSize(10), style.MaxLines(1), style.TextColor(muted), style.Grow(1), style.MinWidth(0))
				Text(cm.ago).Style(style.FontSize(10), style.TextColor(muted), style.NoShrink(true)).Tooltip(cm.when)
			})
		})
	})
}

func (d *diffScene) lineRow(i int) {
	l := &d.lines[i]
	const lh, gutter = 20, 44
	bg, gutterBg, bar := style.RGB(255, 255, 255), style.RGB(255, 255, 255), style.Transparent
	switch l.kind {
	case 1:
		bg, gutterBg, bar = style.RGB(230, 255, 236), style.RGB(204, 255, 216), style.RGB(46, 160, 67)
	case 2:
		bg, gutterBg, bar = style.RGB(255, 235, 233), style.RGB(255, 215, 213), style.RGB(207, 34, 46)
	}
	num := style.Of(style.Font(benchMono), style.FontSize(12), style.FixedLineHeight(lh), style.TextColor(style.RGB(110, 119, 129)),
		style.Width(gutter-4), style.TextAlign(style.End), style.Padding(0, 8, 0, 0), style.NoShrink(true))
	Row().Style(style.BorderColor(style.RGB(208, 215, 222)), style.BorderWidth(style.Edges{Right: 1, Left: 1})).Children(func() {
		ButtonBase().Style(style.Direction(style.Horizontal), style.Grow(1), style.MinWidth(0), style.Align(style.Stretch), style.Background(bg),
			style.Hover(style.Background(style.RGB(240, 240, 240)))).Children(func() {
			Row().Style(style.NoShrink(true), style.Align(style.Start), style.Background(gutterBg)).Children(func() {
				Box().Style(style.Width(4), style.AlignSelf(style.Stretch), style.Background(bar))
				Text(l.old).Style(num)
				Text(l.new).Style(num)
			})
			Box().Style(style.Grow(1), style.Width(0), style.MinWidth(0), style.Overflow(style.Clip), style.Margin(0, 10)).Children(func() {
				RichText(func() { Spans(l.spans) }).Style(style.Font(benchMono), style.FontSize(13), style.FixedLineHeight(lh),
					style.TextColor(style.RGB(36, 41, 47)), style.NoWrap(true), style.AlignSelf(style.Start))
			})
		})
	})
}

// diffSceneTester shows a diffScene in a 1280×800 window at twice the
// density, its history scrolled through once, so that what comes into
// view has been laid out before, as in a window used for a while. The
// Tester's clock moves only as frames do: nothing waits on it here.
func diffSceneTester(diff bool, overscan ...int) (*Tester, *diffScene) {
	d := newDiffScene(diff)
	d.overscan = virtualOverscan
	if len(overscan) > 0 {
		d.overscan = overscan[0]
	}
	tt := NewTester(d.view, 1280, 800)
	tt.SetScale(2)
	tt.MoveTo(Point{sidebarX, sidebarY})
	s := &sidebarScroller{tt: tt, d: d}
	for range 600 {
		s.step()
	}
	return tt, d
}

// The pointer scrolls the history over the rows' hashes, which have no
// tooltip.
const sidebarX, sidebarY = 40, 400

// sidebarScroller scrolls the history by 40 DIPs a frame, down to its end
// and back up again, or within the rows of lo to hi.
type sidebarScroller struct {
	tt     *Tester
	d      *diffScene
	down   bool
	lo, hi int
	turns  int // how many times the scrolling has changed direction
}

// warm steps until the history has scrolled at least 100 times and
// through its range both ways, so every row it shows has been made.
func (s *sidebarScroller) warm() {
	for i := 0; i < 100 || s.turns < 3; i++ {
		if i == 100000 {
			panic("the history never scrolled through its range")
		}
		s.step()
	}
}

func (s *sidebarScroller) step() {
	first, last := s.d.history.Visible()
	lo, hi := s.lo, s.hi
	if hi == 0 {
		lo, hi = 0, len(s.d.commits)-1
	}
	down := s.down
	switch {
	case last >= hi:
		down = false
	case first <= lo:
		down = true
	}
	if down != s.down {
		s.turns++
	}
	s.down = down
	dy := float32(-40)
	if s.down {
		dy = 40
	}
	s.tt.Scroll(Point{sidebarX, sidebarY}, 0, dy)
}

// BenchmarkDiffSteady renders a frame of the diff scene where nothing
// changed.
func BenchmarkDiffSteady(b *testing.B) {
	tt, _ := diffSceneTester(true)
	b.ReportAllocs()
	for b.Loop() {
		tt.Frame()
	}
}

// BenchmarkDiffScroll scrolls the diff scene's sidebar a step a frame.
func BenchmarkDiffScroll(b *testing.B) {
	tt, d := diffSceneTester(true)
	s := &sidebarScroller{tt: tt, d: d}
	b.ReportAllocs()
	for b.Loop() {
		s.step()
	}
}

// TestDiffFrameAllocs: a frame that changes nothing allocates next to
// nothing, and so does one scrolling within rows made before. (A List
// makes the rows that come into view and lets go of those far from it,
// which allocates; the rows made before are those its Overscan keeps.)
func TestDiffFrameAllocs(t *testing.T) {
	if testing.Short() {
		t.Skip("measures")
	}
	tt, _ := diffSceneTester(true)
	steady := testing.AllocsPerRun(100, tt.Frame)
	tt, d := diffSceneTester(false)
	s := &sidebarScroller{tt: tt, d: d}
	sidebar := testing.AllocsPerRun(100, s.step)
	tt, d = diffSceneTester(true)
	s = &sidebarScroller{tt: tt, d: d}
	both := testing.AllocsPerRun(100, s.step)
	tt, d = diffSceneTester(false, 200)
	s = &sidebarScroller{tt: tt, d: d, lo: 80, hi: 120}
	s.warm()
	warm := testing.AllocsPerRun(100, s.step)
	t.Logf("allocations a frame: steady %.0f, scrolling the sidebar %.0f, with the diff %.0f, within rows made %.0f", steady, sidebar, both, warm)
	if steady > 2 || warm > 2 {
		t.Errorf("a steady frame allocates %.0f times, and one scrolling within rows made %.0f, not 2", steady, warm)
	}
}
