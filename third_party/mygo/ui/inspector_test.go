//go:build !mygo_noinspector

package ui

import (
	"image/color"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/style"
)

// inspected returns a tester of view whose window has an inspector, as a
// window whose developer tools are on does.
func inspected(view func()) (*Tester, *inspector) {
	tt := NewTester(view, 1000, 600)
	in := newInspector(tt.e)
	in.untrackedFrom, in.disposedFrom = tt.from, tt.disposedFrom
	return tt, in
}

// openInspector opens the inspector of tt.
func openInspector(tt *Tester, in *inspector) {
	handle(in.toggle)
	tt.Frame()
}

// contentWidth returns the width the view was laid out at.
func contentWidth(tt *Tester) float32 { return tt.e.n(tt.e.root).w }

func TestInspectorOpensAndCloses(t *testing.T) {
	tt, in := inspected(func() {
		Column().Style(style.Padding(20)).Children(func() { Text("Hello") })
	})
	tt.Key(0, KeyF12)
	if !in.open {
		t.Fatal("F12 did not open the inspector")
	}
	if w := contentWidth(tt); w != 1000-inspectorWidth {
		t.Errorf("the content is %v wide beside the inspector", w)
	}
	// An element holding a text alone shows it inline.
	for _, s := range []string{"Elements", "Performance", "Issues", "<Root>", "<Column>Hello</Column>", "</Root>"} {
		if !tt.HasText(s) {
			t.Errorf("the inspector does not show %s: %q", s, shownTexts(tt))
		}
	}
	// The panel is beside the content, and takes the pointer there.
	if r, ok := tt.Find(pickLabel); !ok || r.X < 1000-inspectorWidth {
		t.Errorf("the picker is at %v", r)
	}
	tt.Key(0, KeyF12)
	if in.open || contentWidth(tt) != 1000 || tt.HasText("<Root>") {
		t.Error("F12 did not close the inspector")
	}
	// Alt+Cmd+I (Ctrl+Shift+I outside macOS) toggles it too, and
	// Shift+Cmd+C (Ctrl+Shift+C) opens it picking.
	mods, pick := Ctrl|Shift, Ctrl|Shift
	if Cmd == Super {
		mods, pick = Super|Alt, Super|Shift
	}
	tt.Key(mods, KeyI)
	if !in.open {
		t.Error("the shortcut did not open the inspector")
	}
	tt.Key(mods, KeyI)
	tt.Key(pick, KeyC)
	if !in.open || !in.picking.Peek() {
		t.Error("the pick shortcut did not open the inspector picking")
	}
	tt.Key(0, KeyEscape)
	if in.picking.Peek() {
		t.Error("Escape did not stop picking")
	}
	if err := tt.Click("Close"); err != nil || in.open {
		t.Errorf("Close did not close the inspector: %v", err)
	}
	if contentWidth(tt) != 1000 {
		t.Errorf("the content is %v wide once the inspector closed", contentWidth(tt))
	}

	// Without developer tools, the keys go to the view.
	tt.e.insp = nil
	tt.Key(0, KeyF12)
	if in.open {
		t.Error("the inspector opened without developer tools")
	}
}

func TestInspectorNarrowWindow(t *testing.T) {
	tt, in := inspected(func() { Text("Hello") })
	tt.Resize(400, 300)
	openInspector(tt, in)
	if w := contentWidth(tt); w != 200 {
		t.Errorf("in a narrow window, the content is %v wide", w)
	}
	tt.Resize(1000, 600)
	if w := contentWidth(tt); w != 1000-inspectorWidth {
		t.Errorf("after a resize, the content is %v wide", w)
	}
}

// TestInspectorOnAPhone docks the panel along the bottom of a phone's
// narrow window, which leaves the content the top 45% of it, all its
// width, and beside a wide one as on a desktop.
func TestInspectorOnAPhone(t *testing.T) {
	inspectorOnPhone = true
	defer func() { inspectorOnPhone = false }()
	clicks := 0
	tt, in := inspected(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Button("Top").OnClick(func() { clicks++ })
		})
	})
	tt.Resize(390, 800)
	openInspector(tt, in)
	root := tt.e.n(tt.e.root)
	if root.w != 390 || root.h != 360 {
		t.Errorf("above the inspector, the content is %v × %v", root.w, root.h)
	}
	p := tt.e.absRect(in.panelEl.id)
	if p != (Rect{0, 360, 390, 440}) {
		t.Errorf("the panel is at %+v", p)
	}
	// The content takes the pointer above the panel, and the panel below.
	tt.Click("Top")
	if clicks != 1 {
		t.Error("the content's button took no click")
	}
	if r, ok := tt.Find("Elements"); !ok || r.Y < 360 {
		t.Errorf("the panel's tab is at %+v", r)
	}
	tt.Click("Performance")
	if in.tab.Peek() != inspPerformance {
		t.Error("a click on the panel did not change its tab")
	}
	// A phone held sideways is as wide as a desktop's narrow window.
	tt.Resize(844, 390)
	if root := tt.e.n(tt.e.root); root.w != 844-inspectorWidth || root.h != 390 {
		t.Errorf("in a wide window, the content is %v × %v", root.w, root.h)
	}
	handle(in.toggle)
	tt.Frame()
	if root := tt.e.n(tt.e.root); root.w != 844 || root.h != 390 {
		t.Errorf("with the inspector closed, the content is %v × %v", root.w, root.h)
	}
}

func TestInspectorFollowsTheContent(t *testing.T) {
	tt, in := inspected(func() {
		n := NewSignal(0)
		Column().Style(style.Padding(20), style.Gap(8)).Children(func() {
			Textf("Count %d", n)
			Button("Add").OnClick(func() { n.Update(func(v int) int { return v + 1 }) })
		})
	})
	openInspector(tt, in)
	if !tt.HasText("<Text>Count 0</Text>") {
		t.Fatalf("the tree shows %q", shownTexts(tt))
	}
	if err := tt.Click("Add"); err != nil {
		t.Fatal(err)
	}
	// The panel follows in the frame after the view's.
	tt.Frame()
	if !tt.HasText("<Text>Count 1</Text>") || tt.HasText("<Text>Count 0</Text>") {
		t.Errorf("the tree did not follow the content: %q", shownTexts(tt))
	}
}

func TestInspectorPicksAndDescribes(t *testing.T) {
	clicks := 0
	tt, in := inspected(func() {
		Column().Style(style.Padding(20)).Children(func() {
			Button("Press").Style(style.Width(120)).OnClick(func() { clicks++ })
		})
	})
	openInspector(tt, in)
	if !tt.HasText("Choose an element in the tree, or pick one in the window.") {
		t.Errorf("no hint before an element is chosen: %q", shownTexts(tt))
	}
	if err := tt.Click(pickLabel); err != nil {
		t.Fatal(err)
	}
	if !in.picking.Peek() {
		t.Fatal("the picker does not pick")
	}
	r, _ := tt.Find("Press")
	at := Point{r.X + 16, r.Y + r.H/2} // in its content, left of its text
	before := tt.Image().RGBAAt(int(at.X), int(at.Y))
	tt.MoveTo(at)
	if in.hovered == 0 {
		t.Fatal("picking does not follow the pointer")
	}
	// The element under the pointer is tinted blue over the content.
	bluer := func(c color.RGBA) int { return int(c.B) - int(c.R) }
	if after := tt.Image().RGBAAt(int(at.X), int(at.Y)); bluer(after) <= bluer(before) {
		t.Errorf("the element picked is not highlighted: %v, then %v", before, after)
	}
	tt.ClickAt(at)
	if clicks != 0 {
		t.Error("the click that picked reached the button")
	}
	if in.picking.Peek() || in.selected() == 0 {
		t.Fatal("the click did not pick")
	}
	// The element is chosen in the tree, and its style shows as Go.
	for _, s := range []string{"Style", "Width:", "120", "Padding:", "s.Pad(6, 14)", "s.Hover", "Inherited", "Box", "role: Button"} {
		if !tt.HasText(s) {
			t.Errorf("the Styles tab lacks %s: %q", s, shownTexts(tt))
		}
	}
	if err := tt.Click("Press"); err != nil || clicks != 1 {
		t.Errorf("after picking, the button took %d clicks: %v", clicks, err)
	}
}

func TestInspectorTree(t *testing.T) {
	tt, in := inspected(func() {
		Column().Style(style.Padding(20)).Children(func() {
			Row().Key("toolbar").Children(func() {
				Row().Children(func() { Text("Deep"); Text("Deeper") })
			})
			Text("Inside")
		})
	})
	openInspector(tt, in)
	// Elements deeper than the root's grandchildren start closed; keys
	// show as attributes.
	if !tt.HasText(`<Row key="toolbar">`) || !tt.HasText("<Row>…</Row>") || tt.HasText("<Text>Deep</Text>") {
		t.Fatalf("the tree shows %q", shownTexts(tt))
	}
	if err := tt.Click("<Text>Inside</Text>"); err != nil {
		t.Fatal(err)
	}
	if id := in.selected(); id == 0 || tt.e.texts[id] != "Inside" {
		t.Fatalf("choosing the text in the tree chose %d", id)
	}
	// Inherited text styles show by the element setting them: the root.
	if !tt.HasText("from Root") {
		t.Errorf("the text's inherited styles: %q", shownTexts(tt))
	}
	// The arrow opens a row.
	var open Rect
	for _, r := range in.rows.Peek() {
		if r.tag == "<Row>…</Row>" {
			open, _ = tt.Find("<Row>…</Row>")
		}
	}
	tt.ClickAt(Point{open.X - 8, open.Y + open.H/2})
	if !tt.HasText("<Text>Deep</Text>") {
		t.Errorf("the arrow did not open the row: %q", shownTexts(tt))
	}
	// Breadcrumbs choose an element of the path.
	tt.Click("<Text>Deep</Text>")
	if !tt.HasText("Root") || !tt.HasText("›") {
		t.Errorf("no path to the element: %q", shownTexts(tt))
	}
}

func TestInspectorEditsStyles(t *testing.T) {
	var box Element
	tt, in := inspected(func() {
		Column().Style(style.Padding(20)).Children(func() {
			Box().Ref(&box).Key("box").Style(style.Width(120), style.Height(40), style.Radius(10), style.Background(style.Hex("#ffffff")))
		})
	})
	openInspector(tt, in)
	handle(func() { in.choose(box.id) })
	tt.Frame()
	if err := tt.Click("Width value"); err != nil {
		t.Fatal(err)
	}
	if !in.editing.Peek().on || in.editValue.Peek() != "120" {
		t.Fatalf("a click on the value does not edit it: %+v %q", in.editing.Peek(), in.editValue.Peek())
	}
	// The window follows as the value is typed.
	tt.Key(Cmd, KeyA)
	tt.Type("200")
	if w := box.Bounds().W; w != 200 {
		t.Errorf("the box is %v wide as 200 is typed", w)
	}
	// Up and Down step it.
	tt.Key(0, KeyUp)
	tt.Key(Shift, KeyUp)
	if w := box.Bounds().W; w != 211 {
		t.Errorf("the box is %v wide after Up and Shift+Up", w)
	}
	tt.Key(0, KeyEnter)
	if in.editing.Peek().on || !tt.HasText("211") {
		t.Errorf("Enter did not keep the value: %q", shownTexts(tt))
	}
	// Escape goes back to the value before the typing.
	tt.Click("Width value")
	tt.Key(Cmd, KeyA)
	tt.Type("s.Fill")
	if w := box.Bounds().W; w != 1000-inspectorWidth-40 {
		t.Errorf("s.Fill made the box %v wide", w)
	}
	tt.Key(0, KeyEscape)
	if w := box.Bounds().W; w != 211 {
		t.Errorf("Escape left the box %v wide", w)
	}
	// The panel follows in the frame after the view's.
	tt.Frame()
	// What does not parse shows as such, and the field is the view's.
	tt.Click("Width value")
	tt.Key(Cmd, KeyA)
	tt.Type("wide")
	tt.Key(0, KeyEnter)
	tt.Frame()
	if w := box.Bounds().W; w != 120 || !tt.HasText("⚠ not a value of Width") {
		t.Errorf("a value that does not parse: %v wide, %q", box.Bounds().W, shownTexts(tt))
	}
	tt.Click("Width value")
	tt.Key(Cmd, KeyA)
	tt.Type("180")
	tt.Key(0, KeyEnter)
	tt.Frame()
	// Turning a field off.
	if err := tt.Click("Turn off Radius"); err != nil {
		t.Fatal(err)
	}
	if r := tt.e.style(box.id).Radius; r != 0 {
		t.Errorf("Radius is %v turned off", r)
	}
	// Adding one.
	tt.Click("Add a field to Style")
	tt.Type("Opacity: 0.5")
	tt.Key(0, KeyEnter)
	if o := tt.e.style(box.id).Opacity; o != style.Frac(0.5) {
		t.Errorf("Opacity added is %v", o)
	}
	// A state's style.
	tt.Click("Add a field to Style")
	tt.Type("Background: s.Palette.Accent")
	tt.Key(0, KeyEnter)
	if bg := tt.e.style(box.id).Background; bg != style.Palette.Accent {
		t.Errorf("Background is %v", bg)
	}
	// The changes as Go.
	if err := tt.Click("Copy as Go"); err != nil {
		t.Fatal(err)
	}
	want := []string{
		`// Column key="box"`,
		`.Style(s.Width(180), s.Background(s.Palette.Accent), s.Opacity(0.5))`,
		`// Remove Radius (10)`,
	}
	for _, w := range want {
		if !strings.Contains(tt.Clipboard(), w) {
			t.Errorf("Copy as Go lacks %s:\n%s", w, tt.Clipboard())
		}
	}
	// Reset goes back to what the view made, and so does closing.
	tt.Click("Reset")
	tt.Frame()
	if w := box.Bounds().W; w != 120 || tt.e.style(box.id).Radius != 10 {
		t.Errorf("Reset left the box %v wide", w)
	}
	tt.Click("Width value")
	tt.Key(Cmd, KeyA)
	tt.Type("300")
	tt.Key(0, KeyEnter)
	tt.Click("Close")
	if w := box.Bounds().W; w != 120 {
		t.Errorf("closing the inspector left the box %v wide", w)
	}
}

func TestInspectorEditsOutlastBindings(t *testing.T) {
	var box Element
	dark := NewSignal(false)
	tt, in := inspected(func() {
		Box().Ref(&box).Style(style.Dynamic(func() style.Attr {
			if dark.Get() {
				return style.Of(style.Width(100), style.Height(20), style.Background(style.Hex("#000000")))
			}
			return style.Of(style.Width(100), style.Height(20), style.Background(style.Hex("#ffffff")))
		}))
	})
	openInspector(tt, in)
	handle(func() {
		in.choose(box.id)
		in.edit(box.id, inspOwn, fieldIndex("Width"), "60", false)
	})
	tt.Frame()
	handle(func() { dark.Set(true) })
	tt.Frame()
	st := tt.e.style(box.id)
	if st.Width != 60 || st.Background != style.Hex("#000000") {
		t.Errorf("after the binding ran, the style is %v wide, %v", st.Width, st.Background)
	}
}

func TestInspectorForcesStates(t *testing.T) {
	var b Element
	tt, in := inspected(func() {
		Row().Children(func() {
			b = Button("Hover me").Style(style.Hover(style.Background(style.Hex("#ff0000"))))
		})
	})
	openInspector(tt, in)
	handle(func() { in.choose(b.id) })
	tt.Frame()
	if err := tt.Click("Force :hover"); err != nil {
		t.Fatal(err)
	}
	if bg := tt.e.style(b.id).Background; bg != style.Hex("#ff0000") {
		t.Errorf("forced hover shows %v", bg)
	}
	if !tt.HasText("s.Hover  (applies)") || !tt.HasText(`<Button :hover>Hover me</Button>`) {
		t.Errorf("the forced state does not show: %q", shownTexts(tt))
	}
	tt.Click("Close")
	if bg := tt.e.style(b.id).Background; bg == style.Hex("#ff0000") {
		t.Error("the state stays forced once the inspector closed")
	}
}

func TestInspectorLayoutOverlay(t *testing.T) {
	var row Element
	tt, in := inspected(func() {
		Column().Style(style.Padding(20)).Children(func() {
			row = Row().Style(style.Gap(40), style.Height(40)).Children(func() {
				Box().Style(style.Width(40), style.Height(40))
				Box().Style(style.Width(40), style.Height(40))
			})
		})
	})
	openInspector(tt, in)
	gap := Point{20 + 40 + 20, 40}
	before := tt.Image().RGBAAt(int(gap.X), int(gap.Y))
	if err := tt.Click("Show the layout of Row"); err != nil {
		t.Fatal(err)
	}
	if !in.layoutOn[row.id] {
		t.Fatal("the badge did not show the layout")
	}
	purple := func(c color.RGBA) int { return int(c.R) + int(c.B) - 2*int(c.G) }
	if after := tt.Image().RGBAAt(int(gap.X), int(gap.Y)); purple(after) <= purple(before) {
		t.Errorf("the gap is not hatched: %v, then %v", before, after)
	}
	during := tt.Image().RGBAAt(int(gap.X), int(gap.Y))
	tt.Click("Show the layout of Row")
	if after := tt.Image().RGBAAt(int(gap.X), int(gap.Y)); purple(after) >= purple(during) {
		t.Errorf("the layout stays: %v, then %v", during, after)
	}
}

// A grid's overlay shows its tracks: the gap between its columns is
// hatched, and the inspector knows where its tracks went.
func TestInspectorGridOverlay(t *testing.T) {
	var grid Element
	tt, in := inspected(func() {
		Column().Style(style.Padding(20)).Children(func() {
			grid = Box().Style(style.Columns(style.Tracks(style.Fixed(40), style.Fr(1))), style.Gap(30), style.Width(200), style.Height(80)).Children(func() {
				Box().Style(style.Height(20))
				Box().Style(style.Height(20))
			})
		})
	})
	openInspector(tt, in)
	gap := Point{20 + 40 + 15, 60}
	before := tt.Image().RGBAAt(int(gap.X), int(gap.Y))
	if err := tt.Click("Show the layout of Column"); err != nil {
		t.Fatal(err)
	}
	tr := in.tracks[grid.id]
	if tr == nil || len(tr.cols) != 2 || tr.cols[1][0] != 70 || tr.cols[1][1] != 130 {
		t.Fatalf("the grid's tracks: %+v", tr)
	}
	purple := func(c color.RGBA) int { return int(c.R) + int(c.B) - 2*int(c.G) }
	if after := tt.Image().RGBAAt(int(gap.X), int(gap.Y)); purple(after) <= purple(before) {
		t.Errorf("the gap between the columns is not hatched: %v, then %v", before, after)
	}
	if !tt.HasText("grid") {
		t.Error("the grid's badge does not say grid")
	}
}

func TestInspectorPerformance(t *testing.T) {
	tt, in := inspected(func() {
		n := NewSignal(0)
		Column().Children(func() {
			Textf("Count %d", n)
			Button("Add").OnClick(func() { n.Update(func(v int) int { return v + 1 }) })
			for range 50 {
				Text("Row")
			}
		})
	})
	openInspector(tt, in)
	from := in.frames
	// The inspector's own frames are not the view's.
	tt.Click("<Text>Count 0</Text>")
	tt.Frame()
	tt.Frame()
	if in.frames != from {
		t.Errorf("the inspector's own frames counted: %d", in.frames-from)
	}
	tt.Click("Add")
	if in.frames != from+1 {
		t.Fatalf("a change of the view counted %d frames", in.frames-from)
	}
	last := in.history[(in.frames-1)%inspHistory]
	if last.Bindings < 1 || last.Shaped != 1 || last.Painted < 1 || last.Painted > 10 {
		t.Errorf("the frame's counts: %+v", last)
	}
	if err := tt.Click("Performance"); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"Bindings run", "Texts shaped", "Painted", "Last", "Average", "Most"} {
		if !tt.HasText(s) {
			t.Errorf("the Performance tab lacks %s: %q", s, shownTexts(tt))
		}
	}
}

func TestInspectorIssues(t *testing.T) {
	tt, in := inspected(func() {
		n := NewSignal(3)
		Column().Children(func() {
			Textf("%d", n.Get()) // read once, untracked
			Box().Key("a")
			Box().Key("a")
		})
	})
	openInspector(tt, in)
	issues := in.issues.Peek()
	if len(issues) != 2 {
		t.Fatalf("issues: %q", issues)
	}
	if !strings.Contains(issues[0], "inspector_test.go") || !strings.Contains(issues[1], "the key a") {
		t.Errorf("issues: %q", issues)
	}
	if !tt.HasText("2 ⚠") {
		t.Errorf("the toolbar does not count the issues: %q", shownTexts(tt))
	}
	tt.Click("Issues")
	if !tt.HasText(issues[0]) {
		t.Errorf("the Issues tab: %q", shownTexts(tt))
	}
}

// Issues lists a memo used after the component that made it went.
func TestInspectorIssuesDisposedMemo(t *testing.T) {
	sh := &sharedView{rows: NewSignal(1)}
	focus := NewSignal(false)
	tt := NewTester(func() {
		DynamicOn(focus.Get, func(bool) {
			if sh.items == nil {
				sh.items = NewMemo(func() int { return sh.rows.Get() * 10 })
			}
			Textf("items %d", sh.items)
		})
	}, 1000, 600)
	defer tt.Close()
	saved := inspDisposed
	inspDisposed.seen, inspDisposed.order = nil, nil
	read, depended := reactive.DisposedRead, reactive.DisposedDepended
	reactive.DisposedRead, reactive.DisposedDepended = nil, nil
	t.Cleanup(func() {
		reactive.DisposedRead, reactive.DisposedDepended = read, depended
		inspDisposed = saved
	})
	attachInspector(&windowHost{e: tt.e, conn: &surface.Conn{DevTools: true}})
	in := tt.e.insp.(*inspector)
	focus.Set(true)
	tt.Frame()
	sh.items.Peek()
	openInspector(tt, in)
	var found []string
	for _, s := range in.issues.Peek() {
		if strings.Contains(s, "A memo was used after the component that made it went") && strings.Contains(s, "inspector_test.go") {
			found = append(found, s)
		}
	}
	if len(found) != 2 || !strings.Contains(found[0], "still depended on") || !strings.Contains(found[1], "Peek at") {
		t.Fatalf("want one live dependent and one stale Peek, got %q", in.issues.Peek())
	}
	tt.Click("Issues")
	for _, issue := range found {
		if !tt.HasText(issue) {
			t.Errorf("the Issues tab is missing %q: %q", issue, shownTexts(tt))
		}
	}
}

// The inspector costs a window nothing while it is closed: a change does
// the same work as in a window without it.
func TestInspectorClosedCostsNothing(t *testing.T) {
	view := func() {
		n := NewSignal(0)
		Column().Children(func() {
			Textf("Count %d", n)
			Button("Add").OnClick(func() { n.Update(func(v int) int { return v + 1 }) })
		})
	}
	work := func(tt *Tester) Stats {
		a := tt.Stats()
		tt.Click("Add")
		b := tt.Stats()
		return Stats{Frames: b.Frames - a.Frames, Measured: b.Measured - a.Measured, Painted: b.Painted - a.Painted,
			Shaped: b.Shaped - a.Shaped, Bindings: b.Bindings - a.Bindings}
	}
	plain := work(NewTester(view, 400, 300))
	tt, in := inspected(view)
	_ = in
	tt.Resize(400, 300)
	if w := work(tt); w != plain {
		t.Errorf("with the inspector closed, a change does %+v, without it %+v", w, plain)
	}
}

func TestInspectorValues(t *testing.T) {
	for _, tc := range []struct{ field, typed, want string }{
		{"Width", "120", "120"},
		{"Width", "120px", "120"},
		{"Width", "50%", "s.Percent(50)"},
		{"Width", "s.Percent(50)", "s.Percent(50)"},
		{"Width", "s.Px(0)", "s.Px(0)"},
		{"Width", "0", "s.Px(0)"},
		{"Width", "style.Fill", "s.Fill"},
		{"Height", "auto", "s.Auto"},
		{"Padding", "8", "s.Pad(8)"},
		{"Padding", "8 16", "s.Pad(8, 16)"},
		{"Padding", "s.Pad(1, 2, 3, 4)", "s.Pad(1, 2, 3, 4)"},
		{"Gap", "4.5", "4.5"},
		{"Background", "#fde68a", `s.Hex("#fde68a")`},
		{"Background", `s.Hex("#fde68a80")`, `s.Hex("#fde68a80")`},
		{"Background", "s.RGB(255, 0, 0)", `s.Hex("#ff0000")`},
		{"Background", "s.Palette.Accent", "s.Palette.Accent"},
		{"Background", "s.Palette.Accent.Alpha(0.5)", "s.Palette.Accent.Alpha(0.5)"},
		{"Background", "s.Transparent", "s.Transparent"},
		{"TextColor", `s.LightDark(s.Hex("#000000"), s.Hex("#ffffff"))`, `s.LightDark(s.Hex("#000000"), s.Hex("#ffffff"))`},
		{"Direction", "s.Horizontal", "s.Horizontal"},
		{"Align", "center", "s.Center"},
		{"Justify", "s.SpaceBetween", "s.SpaceBetween"},
		{"Overflow", "Scroll", "s.Scroll"},
		{"Opacity", "0.5", "s.Frac(0.5)"},
		{"Opacity", "s.Frac(0)", "s.Frac(0)"},
		{"FontWeight", "s.Bold", "s.Bold"},
		{"FontWeight", "450", "s.Weight(450)"},
		{"Font", `"Menlo"`, `"Menlo"`},
		{"Font", `Menlo`, `"Menlo"`},
		{"NoWrap", "true", "true"},
		{"Cursor", "s.CursorPointer", "s.CursorPointer"},
		{"TextAlign", "s.Center", "s.Center"},
		{"MaxLines", "2", "2"},
		{"Columns", "s.Repeat(3, s.Fr(1))", "s.Repeat(3, s.Fr(1))"},
		{"Columns", "s.Tracks(s.Fixed(220), s.Fr(1).Min(120), s.FitContent())", "s.Tracks(s.Fixed(220), s.Fr(1).Min(120), s.FitContent())"},
		{"Rows", "s.Tracks(s.Fr(2).MinContent())", "s.Tracks(s.Fr(2).MinContent())"},
		{"ColumnSpan", "-1", "-1"},
		{"Wrap", "true", "true"},
		{"GapY", "6", "6"},
		{"JustifyItems", "s.Center", "s.Center"},
		{"Shadow", "s.BoxShadow{Y: 2, Blur: 8, Color: s.Hex(\"#00000040\")}", `s.BoxShadow{Y: 2, Blur: 8, Color: s.Hex("#00000040")}`},
		{"Shadow", "BoxShadow{Blur: 4}", "s.BoxShadow{Blur: 4}"},
		{"Pose", "s.Transform{Y: -2, Scale: 1.05}", "s.Transform{Y: -2, Scale: 1.05}"},
		{"Pose", "s.Transform{Rotate: 45, OriginX: s.Frac(0), OriginY: 50%}", "s.Transform{Rotate: 45, OriginX: s.Frac(0), OriginY: s.Frac(0.5)}"},
	} {
		i := fieldIndex(tc.field)
		s, bad := applyEdits(cstyle{}, []inspEdit{{field: i, value: tc.typed}})
		got, ok := styleFields[i].get(&s)
		if bad[0] || !ok || got != tc.want {
			t.Errorf("%s: %s reads as %s (%v, %v), want %s", tc.field, tc.typed, got, bad[0], ok, tc.want)
		}
		// What is written reads back the same.
		s2, bad := applyEdits(cstyle{}, []inspEdit{{field: i, value: got}})
		s.canon()
		s2.canon()
		if bad[0] || !s2.equal(&s) {
			t.Errorf("%s: %s does not read back", tc.field, got)
		}
	}
	// Transitions, which are pointers: they read back as the same.
	for _, tc := range []struct{ typed, want string }{
		{"&ui.Transition{Colors: true}", "&ui.Transition{Colors: true}"},
		{"&ui.Transition{Animation: ui.Snappy, Pose: true, Opacity: true}", "&ui.Transition{Animation: ui.Snappy, Opacity: true, Pose: true}"},
		{"&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseInOut}, Size: true}",
			"&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseInOut}, Size: true}"},
		{"&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 1 * time.Second, Bounce: 0.2}}, Colors: true}",
			"&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 1 * time.Second, Bounce: 0.2}}, Colors: true}"},
	} {
		i := fieldIndex("Transition")
		s, bad := applyEdits(cstyle{}, []inspEdit{{field: i, value: tc.typed}})
		got, ok := styleFields[i].get(&s)
		if bad[0] || !ok || got != tc.want {
			t.Errorf("Transition: %s reads as %s (%v, %v), want %s", tc.typed, got, bad[0], ok, tc.want)
		}
		s2, bad := applyEdits(cstyle{}, []inspEdit{{field: i, value: got}})
		if got2, _ := styleFields[i].get(&s2); bad[0] || got2 != got {
			t.Errorf("Transition: %s does not read back", got)
		}
	}
	for _, tc := range []struct{ field, typed string }{
		{"Width", "wide"}, {"Padding", "1 2 3"}, {"Background", "#zz"}, {"Align", "s.Bold"}, {"Gap", "50%"},
		{"Shadow", "s.BoxShadow{Depth: 2}"}, {"Shadow", "s.Transform{Y: 2}"}, {"Pose", "s.Transform{Y: wide}"}, {"Shadow", "s.BoxShadow{Y: 2, Y: 3}"},
		{"Transition", "&ui.Transition{Colors: 1}"}, {"Transition", "&ui.Transition{Animation: ui.Animation{Duration: 200}}"},
		{"Transition", "&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Bounce: 0.2, Stiffness: 100}}}"},
	} {
		i := fieldIndex(tc.field)
		if _, bad := applyEdits(cstyle{}, []inspEdit{{field: i, value: tc.typed}}); !bad[0] {
			t.Errorf("%s: %s reads", tc.field, tc.typed)
		}
	}
	lit := styleAttrs(ptr(resolved(style.Width(style.Fill), style.Gap(8), style.Hover(style.Background(style.Palette.SurfaceHover)))))
	if want := "s.Width(s.Fill), s.Gap(8), s.Hover(s.Background(s.Palette.SurfaceHover))"; lit != want {
		t.Errorf("styleAttrs: %s", lit)
	}
	// Explicit zeros are attributes too.
	if lit := styleAttrs(ptr(resolved(style.Width(0), style.Italic(false), style.Opacity(0)))); lit != "s.Width(s.Px(0)), s.Opacity(0), s.Italic(false)" {
		t.Errorf("styleAttrs of zeros: %s", lit)
	}
	if v, ok := stepNumber("s.Pad(8, 16)", 1); !ok || v != "s.Pad(9, 16)" {
		t.Errorf("stepNumber: %s", v)
	}
	if !slices.Contains(paletteNames[:], "Scrollbar") {
		t.Error("paletteNames")
	}
}

// A window whose developer tools are on sweeps its styles too, and keeps
// those the inspector's edits hold.
func TestStyleTableBoundedWithInspector(t *testing.T) {
	w := NewSignal(float32(0))
	var box Element
	tt, in := inspected(func() {
		Box().Ref(&box).Style(style.Width(100), style.Height(20), style.Background(style.Hex("#336699")))
		Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(w.Get()), style.Height(10), style.Hover(style.Opacity(0.5)))
		}))
	})
	handle(func() { in.edit(box.id, inspOwn, fieldIndex("Width"), "60", false) })
	tt.Frame()
	for i := range 3 * styleSweepAt {
		w.Set(float32(i) / 4)
		tt.Frame()
	}
	if n, most := len(tt.e.styles.list), 2*styleSweepAt+64; n > most {
		t.Fatalf("the style table holds %d styles, more than %d", n, most)
	}
	// The edit holds the style under it, which a change of the edit
	// applies to again.
	handle(func() { in.edit(box.id, inspOwn, fieldIndex("Height"), "30", false) })
	tt.Frame()
	if st := tt.e.style(box.id); st.Width != 60 || st.Height != 30 || st.Background != style.Hex("#336699") {
		t.Errorf("after sweeps, the edited style is %v×%v, %v", st.Width, st.Height, st.Background)
	}
}
