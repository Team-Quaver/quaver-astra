package editor

import (
	"fmt"
	"image"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A diff's find bar takes clicks over the separator under it, which still
// takes them beside the bar, in both layouts.
func TestDiffFindBarOverSeparators(t *testing.T) {
	lines := make([]string, 60)
	for i := range lines {
		lines[i] = "name " + strconv.Itoa(i)
	}
	old := strings.Join(lines, "\n")
	lines[30] = "changed"
	nw := strings.Join(lines, "\n")
	for _, layout := range []DiffLayout{DiffUnified, DiffSplit} {
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: layout}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 900, 300)
		tt.Frame()
		tt.Frame()
		d.Find("name")
		tt.Frame()
		if err := tt.Click("Match case"); err != nil {
			t.Fatal(err)
		}
		if !d.eds[1].find.caseSens {
			t.Errorf("layout %v: a click on Match case did not reach the find bar", layout)
		}
		if err := tt.Click("Expand 27 unmodified lines"); err != nil {
			t.Fatal(err)
		}
		if tt.HasText("Expand 27 unmodified lines") {
			t.Errorf("layout %v: the separator under the bars' box did not expand", layout)
		}
	}
}

// TestDiffSeparatorsKeepRoomOnlyForScrollbars: a diff that fits its
// content shows no scroll bar, so its separators run to the viewer's right
// edge; one that scrolls keeps the room of the scroll bar's track.
func TestDiffSeparatorsKeepRoomOnlyForScrollbars(t *testing.T) {
	lines := make([]string, 60)
	for i := range lines {
		lines[i] = "line " + strconv.Itoa(i)
	}
	old := strings.Join(lines, "\n")
	lines[30] = "changed"
	nw := strings.Join(lines, "\n")

	for _, tc := range []struct {
		name string
		fit  bool
		want float32 // where the separators end, from the viewer's left edge
	}{
		{"fit content", true, 800},
		{"scrolling", false, 800 - scrollbarWidth},
	} {
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), FitContent: tc.fit}
		var sepEl ui.Element
		d.RenderSeparator = func(sep ui.Element, s *DiffSeparator) {
			sepEl = sep
			ui.Text("separator")
		}
		tt := newTester(func() { DiffView(d).Style(style.Width(style.Fill)) }, 800, 600)
		tt.Frame()
		tt.Frame()
		b := sepEl.Bounds()
		right := b.X + b.W
		if right != tc.want {
			t.Errorf("%s: separators end at %v, want %v", tc.name, right, tc.want)
		}
	}
}

// The sides of a split diff wrap their lines at the same width, whether
// or not it fits its content, though only the new side draws the scroll
// bar of a viewer that scrolls.
func TestDiffSplitSidesWrapAlike(t *testing.T) {
	long := strings.Repeat("word ", 80)
	old := "a\n" + long + "\nb\nc"
	nw := "a\n" + long + "\nB\nc"
	for _, fit := range []bool{false, true} {
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: DiffSplit, Wrap: true, FitContent: fit}
		tt := newTester(func() { DiffView(d).Style(style.Width(style.Fill)) }, 800, 600)
		tt.Frame()
		tt.Frame()
		if o, n := d.eds[0].view.wrapWidth, d.eds[1].view.wrapWidth; o != n || o <= 0 {
			t.Errorf("FitContent %v: the old side wraps at %v, the new one at %v", fit, o, n)
		}
	}
}

// A diff that fits its content is as high as its lines with the unchanged
// ones folded before it is first drawn: below the view of a scroll
// container, it would else stand as high as all its lines until scrolled
// to, then shrink, and the container's end with it, under the user.
func TestDiffFitContentFoldsBeforeDrawn(t *testing.T) {
	var lines []string
	for i := range 400 {
		lines = append(lines, "line "+strconv.Itoa(i))
	}
	old := strings.Join(lines, "\n")
	lines[200] = "changed"
	nw := strings.Join(lines, "\n")
	for _, layout := range []DiffLayout{DiffUnified, DiffSplit} {
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: layout, FitContent: true}
		var view ui.Element
		tt := newTester(func() {
			ui.ScrollView().Style(fillStyle).Children(func() {
				ui.Box().Style(style.Height(5000))
				view = DiffView(d).Style(style.Width(style.Fill))
			})
		}, 800, 600)
		tt.Frame()
		h := view.Bounds().H
		if max := float32(40 * d.eds[1].view.lineHeight); h <= 0 || h > max {
			t.Errorf("layout %v: the diff not yet drawn is %v high, want at most %v", layout, h, max)
		}
	}
}

// A long diff that fits its content measures the wraps of the lines it
// shows, not of those it folds away, which it measures once they show:
// a window resized through widths would else measure every line at each.
func TestDiffFitContentMeasuresLinesShown(t *testing.T) {
	var lines []string
	for i := range 20000 {
		lines = append(lines, "line "+strconv.Itoa(i)+" "+strings.Repeat("word ", i%40))
	}
	old := strings.Join(lines, "\n")
	lines[10000] = "changed"
	nw := strings.Join(lines, "\n")
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Wrap: true, FitContent: true}
	// Compared before a window shows them, so that the first frame folds:
	// while a comparison off the main thread runs, every line shows.
	d.Hunks()
	tt := newTester(func() {
		ui.ScrollView().Style(fillStyle).Children(func() { DiffView(d).Style(style.Width(style.Fill)) })
	}, 800, 600)
	tt.Frame()
	tt.Frame()
	if d.Comparing() {
		t.Fatal("compared again off the main thread")
	}
	v := &d.eds[1].view
	if known := v.heights.wraps.known; known == 0 || known > 1000 {
		t.Errorf("%d of the %d lines' wraps measured, those shown being a few", known, v.text.LineCount())
	}
	d.ExpandUnchanged = true
	tt.Frame()
	tt.Frame()
	if known := v.heights.wraps.known; known < v.text.LineCount() {
		t.Errorf("all lines shown, %d of their %d wraps measured", known, v.text.LineCount())
	}
}

// HoverDelay sets how long the pointer rests before the hover is asked.
func TestCodeEditorHoverDelay(t *testing.T) {
	st := &State{Buffer: NewBuffer("SELECT 1\n"), HoverDelay: 2 * time.Second}
	asked := 0
	st.OnHover = func(r HoverRequest) { asked++ }
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 300)
	tt.Frame()
	ed := &st.ed
	tt.Move(ed.textX+ed.view.charWidth*2, float32(-ed.scrollY)+ed.view.lineHeight/2)
	tt.Advance(time.Second)
	tt.Frame()
	if asked != 0 {
		t.Fatal("asked before the delay")
	}
	tt.Advance(1500 * time.Millisecond)
	tt.Frame()
	if asked != 1 {
		t.Fatalf("asked %d times after the delay", asked)
	}
}

// The pointer's first rest asks for a hover at the text's very start too.
func TestCodeEditorHoverAtStart(t *testing.T) {
	st := &State{Buffer: NewBuffer("SELECT 1\n")}
	var asked []int
	st.OnHover = func(r HoverRequest) { asked = append(asked, r.Offset) }
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 300)
	tt.Frame()
	ed := &st.ed
	tt.Move(ed.textX+ed.view.charWidth/4, float32(-ed.scrollY)+ed.view.lineHeight/2)
	tt.Advance(time.Hour)
	tt.Frame()
	if len(asked) != 1 || asked[0] != 0 {
		t.Fatalf("resting on the first character asked for %v", asked)
	}
}

// TestCodeEditorDefinitionLink checks that, with Cmd held over a word of
// an editor that goes to definitions, the word shows as a link under a
// pointing hand, and that letting go of Cmd takes it away.
func TestCodeEditorDefinitionLink(t *testing.T) {
	st := &State{Buffer: NewBuffer("first line\nsecond line\n")}
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 300)
	tt.Frame()
	tt.Move(st.ed.textX+st.ed.view.charWidth*2, 5)
	tt.HoldModifiers(ui.Cmd)
	tt.Frame()
	if st.ed.link != ([2]int{}) || tt.Cursor() == style.CursorPointer {
		t.Fatalf("a link %v with no OnDefinition", st.ed.link)
	}
	st.OnDefinition = func(int) {}
	// The options are read as the pointer moves: retained, the editor
	// reads them as its handlers run.
	tt.Move(st.ed.textX+st.ed.view.charWidth*2+1, 5)
	if st.ed.link != [2]int{0, 5} || tt.Cursor() != style.CursorPointer {
		t.Fatalf("link %v, cursor %v over \"first\" with Cmd held", st.ed.link, tt.Cursor())
	}
	tt.Move(st.ed.textX+st.ed.view.charWidth*8, 5)
	if st.ed.link != [2]int{6, 10} {
		t.Fatalf("link %v over \"line\"", st.ed.link)
	}
	tt.HoldModifiers(0)
	tt.Frame()
	if st.ed.link != ([2]int{}) || tt.Cursor() != style.CursorText {
		t.Fatalf("link %v, cursor %v after Cmd was let go", st.ed.link, tt.Cursor())
	}
}

// The find bar over the text shows the arrow, its buttons too, not the
// text's I-beam, while its query input keeps the I-beam.
func TestCodeEditorFindBarCursor(t *testing.T) {
	st := &State{Buffer: NewBuffer("first line\nsecond line\n")}
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 300)
	tt.Frame()
	st.Find("line")
	tt.Frame()
	for _, label := range []string{st.ed.texts.NextMatch(), st.ed.texts.Close()} {
		if err := tt.Hover(label); err != nil {
			t.Fatal(err)
		}
		if tt.Cursor() != style.CursorDefault {
			t.Errorf("cursor %v over %q, want the arrow", tt.Cursor(), label)
		}
	}
	qr := st.ed.parts.queryIn.Element.Bounds()
	if tt.Move(qr.X+qr.W/2, qr.Y+qr.H/2); tt.Cursor() != style.CursorText {
		t.Errorf("cursor %v over the find input, want the I-beam", tt.Cursor())
	}
}

// A fold's placeholder, which unfolds when clicked, shows the pointing
// hand, and only on its own row.
func TestCodeEditorFoldPlaceholderCursor(t *testing.T) {
	ct := newEditorTest(t, "", "func a() {\n\tone()\n}\ntail")
	ct.st.Fold(0)
	ct.tt.Frame()
	r, _ := ct.st.Rect(len("func a() {"))
	x, y := r.X+12, r.Y+r.H/2
	if ct.tt.Move(x, y); ct.tt.Cursor() != style.CursorPointer {
		t.Errorf("cursor %v over the placeholder, want the pointing hand", ct.tt.Cursor())
	}
	if ct.tt.Move(r.X-12, y); ct.tt.Cursor() != style.CursorText {
		t.Errorf("cursor %v over the folded line's text, want the I-beam", ct.tt.Cursor())
	}
	if ct.tt.ClickAt(x, y); len(ct.st.Folded()) != 0 {
		t.Fatalf("clicking where the hand showed left folds %v", ct.st.Folded())
	}

	// Below an end-of-file fold, empty space is not the placeholder.
	eof := newEditorTest(t, "", "a:\n\tb\n\tc")
	eof.st.Fold(0)
	eof.tt.Frame()
	er, _ := eof.st.Rect(len("a:"))
	ex, belowY := er.X+12, er.Y+er.H*3
	if eof.tt.Move(ex, belowY); eof.tt.Cursor() != style.CursorText {
		t.Errorf("cursor %v below an end-of-file fold placeholder, want the I-beam", eof.tt.Cursor())
	}
	if eof.tt.ClickAt(ex, belowY); len(eof.st.Folded()) != 1 {
		t.Fatalf("clicking below an end-of-file fold placeholder left folds %v, want [0]", eof.st.Folded())
	}
}

// TestCodeEditorNoDefinitionClick checks that NoDefinitionClick leaves
// Cmd+click to the other clicks, with no link, while F12 still goes to
// the definition, and that NoDefinitionLink keeps the click but not the
// link.
func TestCodeEditorNoDefinitionClick(t *testing.T) {
	var asked []int
	st := &State{Buffer: NewBuffer("first line\nsecond line\n"), NoDefinitionClick: true,
		OnDefinition: func(off int) { asked = append(asked, off) }}
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 300)
	tt.Frame()
	x := st.ed.textX + st.ed.view.charWidth*2
	tt.Move(x, 5)
	tt.HoldModifiers(ui.Cmd)
	tt.Frame()
	if st.ed.link != ([2]int{}) || tt.Cursor() == style.CursorPointer {
		t.Fatalf("link %v, cursor %v with NoDefinitionClick", st.ed.link, tt.Cursor())
	}
	tt.ClickAtWith(ui.Cmd, x, 5)
	tt.Frame()
	if len(asked) != 0 {
		t.Fatalf("Cmd+click went to the definitions at %v", asked)
	}
	tt.Key(0, ui.KeyF12)
	tt.Frame()
	if len(asked) != 1 || asked[0] != 2 {
		t.Fatalf("F12 went to the definitions at %v, not at 2", asked)
	}

	asked = nil
	st.NoDefinitionClick, st.NoDefinitionLink = false, true
	// Long enough after the first click not to be its double click.
	tt.Advance(time.Second)
	tt.Move(x, 5)
	tt.HoldModifiers(ui.Cmd)
	tt.Frame()
	if st.ed.link != ([2]int{}) || tt.Cursor() == style.CursorPointer {
		t.Fatalf("link %v, cursor %v with NoDefinitionLink", st.ed.link, tt.Cursor())
	}
	tt.ClickAtWith(ui.Cmd, x, 5)
	tt.Frame()
	if len(asked) != 1 || asked[0] != 2 {
		t.Fatalf("Cmd+click went to the definitions at %v, not at 2", asked)
	}
}

func TestCodeEditorMultiCursorModifier(t *testing.T) {
	for _, tc := range []struct {
		name     string
		opt      ui.Modifiers
		multiMod ui.Modifiers
		defMod   ui.Modifiers
	}{
		{name: "default-alt", opt: 0, multiMod: ui.Alt, defMod: ui.Cmd},
		{name: "explicit-alt", opt: ui.Alt, multiMod: ui.Alt, defMod: ui.Cmd},
		{name: "cmd", opt: ui.Cmd, multiMod: ui.Cmd, defMod: ui.Alt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asked []int
			st := &State{
				Buffer:              NewBuffer("abcd\nefgh\nijkl"),
				MultiCursorModifier: tc.opt,
				OnDefinition:        func(off int) { asked = append(asked, off) },
			}
			tt := newTester(func() { View(st).Style(fillStyle) }, 600, 300)
			tt.Frame()
			pointOf := func(off int) (float32, float32) {
				r, ok := st.Rect(off)
				if !ok {
					t.Fatalf("Rect(%d) not visible", off)
				}
				return r.X, r.Y + r.H/2
			}

			// Add caret at line 1 col 0, then remove it with the same modifier.
			st.Select(0, 0)
			tt.Frame()
			x1, y1 := pointOf(5) // "e"
			tt.ClickAtWith(tc.multiMod, x1, y1)
			tt.Frame()
			if sels := st.Selections(); len(sels) != 2 || sels[0].Head != 0 || sels[1].Head != 5 {
				t.Fatalf("add caret sels = %+v, want carets at 0 and 5", sels)
			}
			tt.Advance(time.Second)
			tt.ClickAtWith(tc.multiMod, x1, y1)
			tt.Frame()
			if sels := st.Selections(); len(sels) != 1 || sels[0].Head != 0 {
				t.Fatalf("remove caret sels = %+v, want caret at 0", sels)
			}

			// Column drag with multiMod|Shift via full pointer dispatch.
			tt.Advance(time.Second)
			xs, ys := pointOf(1)  // line 0 col 1
			xe, ye := pointOf(12) // line 2 col 2
			tt.HoldModifiers(tc.multiMod | ui.Shift)
			tt.Press(xs, ys)
			tt.Move(xe, ye)
			tt.Release(xe, ye)
			tt.HoldModifiers(0)
			if sels := st.Selections(); len(sels) != 3 || sels[0] != (Selection{1, 2}) || sels[1] != (Selection{6, 7}) || sels[2] != (Selection{11, 12}) {
				t.Fatalf("column drag sels = %+v, want [1..2, 6..7, 11..12]", sels)
			}

			// Definition link and click follow defMod, not multiMod.
			x0, y0 := pointOf(1)
			tt.Move(x0, y0)
			tt.HoldModifiers(tc.multiMod)
			tt.Frame()
			if st.ed.link != ([2]int{}) {
				t.Fatalf("link %v shown while holding multiMod", st.ed.link)
			}
			tt.HoldModifiers(tc.defMod)
			tt.Frame()
			if st.ed.link != [2]int{0, 4} || tt.Cursor() != style.CursorPointer {
				t.Fatalf("link %v cursor %v while holding defMod", st.ed.link, tt.Cursor())
			}
			tt.Advance(time.Second)
			tt.ClickAtWith(tc.defMod, x0, y0)
			tt.Frame()
			if len(asked) != 1 || asked[0] != 1 {
				t.Fatalf("definition click asked = %v, want [1]", asked)
			}

			// NoDefinitionClick disables defMod click without affecting multiMod.
			st.NoDefinitionClick = true
			tt.Frame()
			asked = nil
			tt.Advance(time.Second)
			tt.ClickAtWith(tc.defMod, x0, y0)
			tt.Frame()
			if len(asked) != 0 {
				t.Fatalf("NoDefinitionClick still called OnDefinition: %v", asked)
			}
		})
	}

	// DiffState forwards MultiCursorModifier to both sides.
	d := &DiffState{
		Old:                 NewBuffer("abcd\nefgh"),
		New:                 NewBuffer("abcd\nefgh"),
		Layout:              DiffSplit,
		MultiCursorModifier: ui.Cmd,
	}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 300)
	tt.Frame()
	for i := range d.eds {
		if got := d.eds[i].multiCursorMod(); got != ui.Cmd {
			t.Fatalf("diff side %d multiCursorMod = %v, want ui.Cmd", i, got)
		}
	}
}

// TestCodeEditorParts builds the find bar, the go to line bar, the
// completions and the hover with the app's render functions, which
// replace the editor's own and use their handles.
func TestCodeEditorParts(t *testing.T) {
	ct := newEditorTest(t, "", "|cat dog cat\ncat")
	st := ct.st
	st.RenderFindBar = func(bar ui.Element, f *FindBar) {
		bar.Style(style.Direction(style.Horizontal))
		f.QueryInput(ui.TextInput(f.Query())).Label("Search")
		ui.Text(func() string { return "found " + f.Status().Get() })
		ui.Button("Onward").OnClick(f.Next)
		ui.Button("Every").OnClick(f.SelectAll)
	}
	ct.tt.Frame()
	st.Find("cat")
	ct.tt.Frame()
	if !ct.tt.HasText("found 1 of 3") || shows(ct.tt, "Match case") {
		t.Fatalf("custom find bar not built in place of the default: %q", ct.tt.Texts())
	}
	if err := ct.tt.Click("Onward"); err != nil {
		t.Fatal(err)
	}
	if _, cur := st.FindMatches(); cur != 1 {
		t.Fatalf("current match %d after Onward", cur)
	}
	if err := ct.tt.Click("Every"); err != nil {
		t.Fatal(err)
	}
	ct.want("[cat] dog [cat]\n[cat]")

	// Going to a line with a bar of the app's.
	ct = newEditorTest(t, "", "|a\nb\nc\nd")
	ct.st.RenderGoToLine = func(bar ui.Element, g *GoToLineBar) {
		g.Input(ui.TextInput(g.Text())).Label("Line")
		ui.Text("of " + strconv.Itoa(g.LineCount()))
	}
	ct.tt.Frame()
	ct.run(GoToLine)
	if !ct.tt.HasText("of 4") {
		t.Fatalf("custom go to line bar not built: %q", ct.tt.Texts())
	}
	ct.tt.Type("3")
	ct.key(0, ui.KeyEnter)
	ct.want("a\nb\n|c\nd")

	// Completions in a list of the app's, chosen by a click.
	ct = newEditorTest(t, "go", "|")
	ct.st.OnCompletion = func(r CompletionRequest) {
		ct.st.ShowCompletions(r.Offset-len(r.Prefix), []Completion{{Label: "alpha"}, {Label: "alpine"}, {Label: "beta"}})
	}
	ct.st.RenderCompletions = func(panel ui.Element, m *CompletionMenu) {
		for i, it := range m.Items() {
			m.Item(i).Children(func() { ui.Text("→ " + it.Label) })
		}
	}
	ct.tt.Frame()
	ct.typ("al")
	if !ct.tt.HasText("→ alpine") || ct.tt.HasText("→ beta") {
		t.Fatalf("custom completions: %q", ct.tt.Texts())
	}
	if err := ct.tt.Click("→ alpine"); err != nil {
		t.Fatal(err)
	}
	ct.want("alpine|")

	// A hover of the app's, wrapping the default.
	ct = newEditorTest(t, "go", "|x := 1")
	ct.st.RenderHover = func(panel ui.Element, h *HoverCard) {
		DefaultHover(panel, h)
		panel.Style(style.Background(style.RGB(255, 255, 200)))
	}
	ct.tt.Frame()
	ct.st.ShowHover(0, 1, "x is an int", nil)
	ct.tt.Frame()
	if !ct.tt.HasText("x is an int") {
		t.Fatalf("hover not built: %q", ct.tt.Texts())
	}
}

// The default find bar stays within an editor beside a sidebar as the
// window narrows, while replacing, leaving out the count of matches, then
// all but the fields and the ⇄ and close buttons, as the editor passes
// widths; replacing still turns off in the narrowest.
func TestCodeEditorFindBarFitsNarrowEditor(t *testing.T) {
	st := &State{Buffer: NewBuffer("cat dog cat\ncat\n")}
	tt := newTester(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			ui.Box().Style(style.Width(200))
			View(st).Style(style.Grow(1))
		})
	}, 900, 400)
	tt.Frame()
	st.Find("cat")
	st.ed.find.replacing = true
	tt.Frame()
	for _, tc := range []struct {
		w                 int
		count, toggles, x bool
	}{
		{900, true, true, true},
		{680, false, true, true},
		{500, false, false, true},
		{330, false, false, true},
	} {
		tt.SetSize(tc.w, 400)
		tt.Frame()
		got := [3]bool{shows(tt, "1 of 3"), shows(tt, "Match case") && shows(tt, "Next match") && shows(tt, "Replace All"), shows(tt, "Replace") && shows(tt, "Close")}
		if want := [3]bool{tc.count, tc.toggles, tc.x}; got != want {
			t.Errorf("width %d: count, toggles and buttons, replace and close shown %v, want %v: %q", tc.w, got, want, tt.Texts())
		}
		b := st.ed.parts.findBar.Bounds()
		if b.W <= 0 || b.X < 200 || b.X+b.W > float32(tc.w) {
			t.Errorf("width %d: the find bar spans %v to %v, outside the editor's 200 to %d", tc.w, b.X, b.X+b.W, tc.w)
		}
	}
	if err := tt.Click("Replace"); err != nil {
		t.Fatal(err)
	}
	if st.ed.find.replacing {
		t.Error("replacing stayed on after ⇄ in the narrowest bar")
	}
}

// TestCodeDiffParts builds the separators, the actions on changes and
// the gutter's button with the app's render functions, and checks the
// default separators expand from their buttons.
func TestCodeDiffParts(t *testing.T) {
	lines := make([]string, 60)
	for i := range lines {
		lines[i] = "line " + strconv.Itoa(i)
	}
	old := strings.Join(lines, "\n")
	lines[30] = "changed"
	nw := strings.Join(lines, "\n")

	// The default separators: before the change, and after it.
	d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw)}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
	tt.Frame()
	tt.Frame()
	if !shows(tt, "Expand 27 unmodified lines") || !shows(tt, "Expand 26 unmodified lines") {
		t.Fatalf("default separators: %q", tt.Texts())
	}
	if err := tt.Click("Expand 27 unmodified lines"); err != nil {
		t.Fatal(err)
	}
	// Gone with the frames the click brings, not a frame later.
	if shows(tt, "Expand 27 unmodified lines") {
		t.Fatal("the separator stayed after expanding its lines")
	}

	// The app's.
	var commented []DiffLineRange
	d = &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), HunkActions: true, Editable: true,
		OnGutterButton: func(r DiffLineRange) { commented = append(commented, r) }}
	d.RenderSeparator = func(sep ui.Element, s *DiffSeparator) {
		ui.Button("Show " + strconv.Itoa(s.Lines)).OnClick(s.ExpandAll)
	}
	d.RenderHunkActions = func(bar ui.Element, a *DiffHunkActions) {
		ui.Button("Undo change " + strconv.Itoa(a.Index)).OnClick(a.Revert)
	}
	d.RenderGutterButton = func(btn ui.Element, line DiffLineRange) {
		btn.Label("Comment")
	}
	tt = newTester(func() { DiffView(d).Style(fillStyle) }, 800, 600)
	tt.Frame()
	tt.Frame()
	if !shows(tt, "Show 26") || shows(tt, "Expand 26 unmodified lines") {
		t.Fatalf("custom separators: %q", tt.Texts())
	}
	// The actions show on the change under the pointer.
	ed := &d.eds[1]
	tt.Move(600, float32(ed.view.heights.geometry(30).rows-ed.scrollY)+ed.view.lineHeight/2)
	tt.Frame()
	if err := tt.Click("Undo change 0"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()
	if d.New.String() != old || len(d.Hunks()) != 0 {
		t.Fatal("the custom action did not revert the change")
	}
	// The gutter's button, on the line under the pointer, of the old side
	// on the left.
	y := float32(ed.view.heights.geometry(28).rows-ed.scrollY) + ed.view.lineHeight/2
	tt.Move(ed.gutterW/2, y)
	tt.Frame()
	if err := tt.Click("Comment"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	if len(commented) != 1 || commented[0] != (DiffLineRange{Side: DiffOld, Start: 28, End: 28}) {
		t.Fatalf("gutter button reported %+v", commented)
	}
}

// TestCodeEditorHoverLeave checks that the pointer passing over words on
// its way out of the editor asks for no hover, and that leaving closes
// the hover it asked for, as in examples/code-editor with its sidebar.
func TestCodeEditorHoverLeave(t *testing.T) {
	st := &State{Buffer: NewBuffer("// Package server serves greetings.\nfunc main() {}\n")}
	var asked []int
	st.OnHover = func(r HoverRequest) {
		asked = append(asked, r.Offset)
		st.ShowHover(r.Offset, r.Offset+1, "word", nil)
	}
	tt := newTester(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
			ui.Box().Style(style.Width(200)).Label("Sidebar")
			View(st).Style(style.Grow(1))
		})
	}, 800, 400)
	tt.Frame()
	rest := func() { tt.Advance(time.Hour) }
	// Over a word, then out to the sidebar before resting: no hover.
	tt.Move(400, 10)
	tt.Move(100, 10)
	rest()
	if len(asked) != 0 || st.ed.hover.shown {
		t.Fatalf("hover asked for %v after the pointer left", asked)
	}
	// Resting on a word asks; leaving closes the hover.
	tt.Move(400, 10)
	rest()
	if len(asked) != 1 || !st.ed.hover.shown {
		t.Fatalf("no hover after resting: asked %v", asked)
	}
	tt.Move(100, 10)
	tt.Frame()
	if !st.ed.hover.shown {
		t.Fatal("the hover went at once as the pointer left the editor, not after a grace")
	}
	tt.Advance(hoverHideDelay)
	if st.ed.hover.shown {
		t.Fatal("the hover stayed after the pointer left the editor")
	}
	// A hover asked for from the keyboard stays.
	st.Run(ShowHover)
	tt.Frame()
	if !st.ed.hover.shown {
		t.Fatal("the keyboard's hover closed with the pointer outside")
	}
}

// TestCodeEditorHoverInteractive checks that the pointer can go from the
// text into its hover, which stays, and select and copy its text, and
// that Escape closes it and gives the keyboard back to the editor.
func TestCodeEditorHoverInteractive(t *testing.T) {
	st := &State{Buffer: NewBuffer("first line\nsecond line\nfoo := bar()\n")}
	st.OnHover = func(r HoverRequest) {
		st.ShowHover(r.Offset, r.Offset+3, "func bar() int", nil)
	}
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 600, 400)
	tt.Frame()
	ed := &st.ed
	y := float32(ed.view.heights.geometry(2).rows-ed.scrollY) + ed.view.lineHeight/2
	tt.Move(ed.textX+80, y)
	tt.Advance(time.Hour)
	// Where it rests, its Enter over.
	tt.Advance(time.Second)
	r, ok := tt.Find("func bar() int")
	if !ok {
		t.Fatalf("no hover: %q", tt.Texts())
	}
	// On the way up, the pointer crosses the line above, then rests in
	// the hover past the grace.
	tt.Move(ed.textX+80, y-ed.view.lineHeight)
	tt.Move(r.X+4, r.Y+r.H/2)
	tt.Advance(hoverHideDelay)
	if !ed.hover.shown {
		t.Fatal("the hover went as the pointer went into it")
	}
	// Its text selects and copies.
	tt.Press(r.X+1, r.Y+r.H/2)
	tt.Move(r.X+r.W-1, r.Y+r.H/2)
	tt.Release(r.X+r.W-1, r.Y+r.H/2)
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != "func bar() int" {
		t.Fatalf("copied %q from the hover", got)
	}
	// Escape closes it, and the editor has the keyboard again.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if ed.hover.shown || !st.Focused() {
		t.Fatalf("after Escape: hover shown %v, editor focused %v", ed.hover.shown, st.Focused())
	}
}

// With NoPointerHover the resting pointer asks for no hover, nor shows a
// diagnostic's; ShowHover, from the keys, still asks.
func TestCodeEditorNoPointerHover(t *testing.T) {
	st := &State{Buffer: NewBuffer("SELECT 1\n"), NoPointerHover: true}
	asked := 0
	st.OnHover = func(r HoverRequest) { asked++ }
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 600, 300)
	tt.Frame()
	st.SetDiagnostics(st.Buffer.Version(), []Diagnostic{{Start: 0, End: 6, Message: "a problem"}})
	tt.Frame()
	ed := &st.ed
	tt.Move(ed.textX+ed.view.charWidth*2, float32(-ed.scrollY)+ed.view.lineHeight/2)
	tt.Advance(time.Hour)
	tt.Frame()
	if asked != 0 || tt.HasText("a problem") {
		t.Fatalf("the resting pointer asked %d times, problem shown %v", asked, tt.HasText("a problem"))
	}
	st.Run(ShowHover)
	tt.Frame()
	if asked != 1 {
		t.Fatalf("ShowHover asked %d times", asked)
	}
}

// A bar of an editor that scrolls itself is an absolute box, as it has
// always been: the insets an app's render function sets place it against
// the editor, rather than moving it within a row.
func TestCodeEditorFindBarAbsolute(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("line\n", 50))}
	st.RenderFindBar = func(bar ui.Element, f *FindBar) {
		DefaultFindBar(bar, f)
		bar.Style(style.Position(style.Absolute), style.Left(30), style.Top(20), style.Background(style.Palette.Surface))
	}
	tt := newTester(func() { View(st).Style(fillStyle) }, 600, 400)
	tt.Frame()
	st.Find("line")
	tt.Frame()
	tt.Frame()
	r := st.ed.parts.findBar.Bounds()
	// The insets place the bar against the editor, within its padding's
	// reach; a bar in a row would sit where the row put it instead.
	if r.X < 30 || r.X > 42 || r.Y < 20 || r.Y > 32 {
		t.Fatalf("the bar's insets place it at %v, %v, want 30, 20, up to its padding", r.X, r.Y)
	}
}

// shows reports whether the window shows an element labeled or showing s.
func shows(tt *tester, s string) bool {
	_, ok := tt.Find(s)
	return ok
}

// manyChanges returns texts of 20,000 lines, every 50th changed.
func manyChanges() (old, nw string) {
	var lines []string
	for i := range 20000 {
		lines = append(lines, "line "+strconv.Itoa(i))
	}
	old = strings.Join(lines, "\n")
	for i := 0; i < len(lines); i += 50 {
		lines[i] = "changed " + strconv.Itoa(i)
	}
	return old, strings.Join(lines, "\n")
}

// A long diff that fits its content makes the separators of the folded
// lines in view of the scroll container it is in, not all of its own.
func TestDiffFitContentBuildsSeparatorsInView(t *testing.T) {
	old, nw := manyChanges()
	for _, layout := range []DiffLayout{DiffUnified, DiffSplit} {
		built := 0
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: layout, FitContent: true}
		d.RenderSeparator = func(sep ui.Element, s *DiffSeparator) {
			built++
			DefaultSeparator(sep, s)
		}
		tt := newTester(func() {
			ui.ScrollView().Style(fillStyle).Children(func() { DiffView(d).Style(style.Width(style.Fill)) })
		}, 800, 600)
		waitCompared(t, tt, d)
		tt.Frame()
		tt.Frame()
		if built == 0 || built > 100 {
			t.Errorf("layout %v: the first frames made %d of the diff's 400 separators", layout, built)
		}
		built = 0
		tt.Scroll(400, 300, 0, 200)
		if built > 20 {
			t.Errorf("layout %v: scrolling 200 made %d separators", layout, built)
		}
		if n := len(d.elems); n == 0 || n > 100 {
			t.Errorf("layout %v: %d of the diff's 400 separators are elements", layout, n)
		}
	}
}

// A long diff that fits its content shows the separators that come into
// view as its scroll container jumps far, in one wheel's turn or a scroll
// bar's drag, with the frames the scroll asks for.
func TestDiffFitContentBuildsSeparatorsScrolledTo(t *testing.T) {
	old, nw := manyChanges()
	for _, layout := range []DiffLayout{DiffUnified, DiffSplit} {
		d := &DiffState{Old: NewBuffer(old), New: NewBuffer(nw), Layout: layout, FitContent: true}
		var labels []string
		d.RenderSeparator = func(sep ui.Element, s *DiffSeparator) {
			l := "separator " + strconv.Itoa(s.a)
			labels = append(labels, l)
			ui.Text(l)
		}
		tt := newTester(func() {
			ui.ScrollView().Style(fillStyle).Children(func() { DiffView(d).Style(style.Width(style.Fill)) })
		}, 800, 600)
		waitCompared(t, tt, d)
		tt.Frame()
		tt.Frame()
		tt.Scroll(400, 300, 0, 3000)
		shown := 0
		for _, l := range labels {
			if r, ok := tt.Find(l); ok && r.Y+r.H > 0 && r.Y < 600 {
				shown++
			}
		}
		if shown == 0 {
			t.Errorf("layout %v: no separator shown in view after scrolling 3000", layout)
		}
	}
}

// The completions and the hover open as the theme changes show in the new
// one's colors, as if they had opened in it: the window's theme, or a
// Themed's around the editor.
func TestCodeEditorPopoversFollowTheTheme(t *testing.T) {
	open := map[string]func(st *State){
		"completions": func(st *State) {
			st.ShowCompletions(0, []Completion{{Label: "alpha", Kind: CompletionFunction, Detail: "func()"}, {Label: "alpine"}})
		},
		"hover": func(st *State) { st.ShowHover(0, 2, "al is an int", nil) },
	}
	for name, show := range open {
		for _, themed := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s themed=%v", name, themed), func(t *testing.T) {
				shot := func(switched bool) *image.RGBA {
					st := &State{Buffer: NewBuffer("al")}
					theme := ui.NewSignal(ui.LightTheme())
					view := func() { focus(View(st).Style(fillStyle)) }
					tt := newTester(func() {
						if themed {
							ui.Themed(theme.Get).Style(fillStyle).Children(view)
							return
						}
						view()
					}, 600, 400)
					dark := func() {
						if themed {
							theme.Set(ui.DarkTheme())
						} else {
							tt.SetDark(true)
						}
						tt.Tester.Frame()
						tt.Tester.Frame()
					}
					tt.Frame()
					st.SetSelections(Selection{Anchor: 2, Head: 2})
					if !switched {
						dark()
					}
					show(st)
					tt.Frame()
					if switched {
						dark()
					}
					tt.Advance(2 * time.Second)
					if !tt.HasText("al") || len(tt.Texts()) < 2 {
						t.Fatalf("nothing is open: %q", tt.Texts())
					}
					return tt.Image()
				}
				if !imagesEqual(shot(true), shot(false)) {
					t.Fatal("what was open kept the colors of the theme before")
				}
			})
		}
	}
}
