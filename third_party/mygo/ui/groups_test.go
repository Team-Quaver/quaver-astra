package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Shown and hidden, as a row's actions.
var (
	groupShown  = style.Frac(1)
	groupHidden = style.Frac(0)
	groupAction = style.Of(style.Width(20), style.Height(20), style.Opacity(0),
		style.GroupHover(style.Opacity(1)))
	groupRow = style.Of(style.Direction(style.Horizontal), style.Height(30), style.Gap(8))
)

// groupOpacity returns the opacity of the element labeled s as resolved.
func groupOpacity(t *testing.T, tt *Tester, s string) style.Fraction {
	t.Helper()
	id := tt.find(s)
	if id == 0 {
		t.Fatalf("no element %q", s)
	}
	return tt.e.style(id).Opacity
}

// A group's hover shows what follows it, with no binding, while the
// pointer is over the group's room or what is inside it.
func TestGroupHover(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Row().Label("row").Group().Style(groupRow).Children(func() {
				Text("Name").Style(style.Width(100))
				Box().Label("act").Style(groupAction)
			})
			Box().Label("below").Style(style.Height(30))
		})
	}, 400, 200)
	if o := groupOpacity(t, tt, "act"); o != groupHidden {
		t.Fatalf("opacity %v before hovering, want hidden", o)
	}
	before := tt.Stats()
	tt.MoveTo(Point{300, 15}) // the row's room, past its children
	if o := groupOpacity(t, tt, "act"); o != groupShown {
		t.Fatalf("opacity %v over the row's room, want shown", o)
	}
	if d := diff(tt.Stats(), before); d.Bindings != 0 {
		t.Errorf("%d bindings ran on hover, want 0", d.Bindings)
	}
	tt.MoveTo(Point{20, 15}) // over its text
	if o := groupOpacity(t, tt, "act"); o != groupShown {
		t.Fatalf("opacity %v over the row's text, want shown", o)
	}
	tt.MoveTo(Point{20, 45})
	if o := groupOpacity(t, tt, "act"); o != groupHidden {
		t.Fatalf("opacity %v below the row, want hidden", o)
	}
	if id := tt.find("act"); tt.e.n(id).flags&flagHovers != 0 {
		t.Error("a group style made its element follow the pointer")
	}
}

// Groups nest: an element follows the nearest group around it.
func TestGroupNested(t *testing.T) {
	tt := NewTester(func() {
		Column().Label("card").Group().Style(style.Padding(20), style.Width(300)).Children(func() {
			Box().Label("cardAct").Style(groupAction)
			Row().Label("row").Group().Style(groupRow).Children(func() {
				Box().Label("rowAct").Style(groupAction)
			})
		})
	}, 400, 200)
	tt.MoveTo(Point{5, 5}) // the card, outside its row
	if o := groupOpacity(t, tt, "cardAct"); o != groupShown {
		t.Errorf("the card's action %v over the card, want shown", o)
	}
	if o := groupOpacity(t, tt, "rowAct"); o != groupHidden {
		t.Errorf("the row's action %v over the card, outside the row, want hidden", o)
	}
	r, _ := tt.Find("row")
	tt.MoveTo(Point{r.X + r.W - 5, r.Y + 5})
	if o := groupOpacity(t, tt, "rowAct"); o != groupShown {
		t.Errorf("the row's action %v over the row, want shown", o)
	}
}

// FocusWithin and GroupFocusWithin follow the focus, given by a click or
// by Tab.
func TestGroupFocusWithin(t *testing.T) {
	lit := style.RGB(0, 0, 255)
	field := style.Of(style.Padding(4), style.FocusWithin(style.BorderColor(lit)))
	label := style.GroupFocusWithin(style.TextColor(lit))
	a, b := NewSignal(""), NewSignal("")
	tt := NewTester(func() {
		Column().Children(func() {
			Column().Label("field").Group().Style(field).Children(func() {
				Text("Name").Label("caption").Style(label)
				TextInput(a).Label("name")
			})
			TextInput(b).Label("other")
		})
	}, 400, 300)
	lit1 := func() (bool, bool) {
		f, c := tt.find("field"), tt.find("caption")
		return tt.e.style(f).BorderColor == lit, tt.e.style(c).TextColor == lit
	}
	if f, c := lit1(); f || c {
		t.Fatal("lit before the focus came in")
	}
	if err := tt.Click("name"); err != nil {
		t.Fatal(err)
	}
	if f, c := lit1(); !f || !c {
		t.Fatalf("field lit %v, caption lit %v after a click in the input, want both", f, c)
	}
	tt.Key(0, KeyTab) // to the other input
	if !tt.Focused("other") {
		t.Fatal("Tab did not move the focus to the other input")
	}
	if f, c := lit1(); f || c {
		t.Fatalf("field lit %v, caption lit %v with the focus out, want neither", f, c)
	}
	tt.Key(Shift, KeyTab) // back in, from the keyboard
	if !tt.Focused("name") {
		t.Fatal("Shift+Tab did not move the focus back")
	}
	if f, c := lit1(); !f || !c {
		t.Fatalf("field lit %v, caption lit %v after Shift+Tab in, want both", f, c)
	}
	// The input goes: the focus with it, and what was around it is not
	// within the focus any more.
	if id := tt.find("name"); id != 0 {
		tt.e.remove(id)
	}
	tt.Frame()
	if f, c := lit1(); f || c {
		t.Fatalf("field lit %v, caption lit %v once the input went, want neither", f, c)
	}
}

// GroupPressed follows a press inside the group, by the pointer or by
// Space on its button.
func TestGroupPressed(t *testing.T) {
	mark := style.Of(style.Width(10), style.Height(10), style.GroupPressed(style.Opacity(0.5)))
	tt := NewTester(func() {
		Row().Label("row").Group().Style(groupRow).Children(func() {
			Box().Label("mark").Style(mark)
			Button("Go").OnClick(func() {})
		})
		Button("Elsewhere").OnClick(func() {})
	}, 400, 200)
	pressed := func() bool { return groupOpacity(t, tt, "mark") == style.Frac(0.5) }
	r, _ := tt.Find("Go")
	tt.Press(r.Center(), 0)
	if !pressed() {
		t.Fatal("not pressed as its button was")
	}
	tt.Release(r.Center())
	if pressed() {
		t.Fatal("still pressed after the release")
	}
	if err := tt.Focus("Go"); err != nil {
		t.Fatal(err)
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeySpace})
	tt.Frame()
	if !pressed() {
		t.Fatal("not pressed as Space held its button down")
	}
	tt.KeyUp(0, KeySpace)
	if pressed() {
		t.Fatal("still pressed after Space went up")
	}
	e, _ := tt.Find("Elsewhere")
	tt.Press(e.Center(), 0)
	if pressed() {
		t.Fatal("pressed as a button outside it was")
	}
	tt.Release(e.Center())
}

// A group's state animates what follows it with its Transition, as the
// element's own states do.
func TestGroupTransition(t *testing.T) {
	act := style.Of(groupAction, Animate(&Transition{Opacity: true,
		Animation: Animation{Duration: 100 * time.Millisecond, Ease: Linear}}))
	tt := NewTester(func() {
		Row().Group().Style(groupRow).Children(func() {
			Box().Label("act").Style(act)
		})
	}, 400, 200)
	id := tt.find("act")
	shows := func() float32 { o, _ := tt.e.paintStyle(id).Opacity.Value(); return o }
	tt.MoveTo(Point{300, 15})
	if o := shows(); o <= 0 || o >= 1 {
		t.Fatalf("opacity %v as the hover began, want on its way", o)
	}
	tt.Advance(200 * time.Millisecond)
	if o := shows(); o != 1 {
		t.Fatalf("opacity %v once the transition ended, want 1", o)
	}
}

// deps returns how many dependents group g has.
func deps(tt *Tester, g nodeID) int {
	t, _ := tt.e.groups.(*groupTracker)
	if t == nil || t.recs[g] == nil {
		return -1
	}
	return len(t.recs[g].deps)
}

// The dependents of groups stay true as elements mount and unmount, move,
// are restyled, and as a group is made around elements made already.
func TestGroupDependents(t *testing.T) {
	shown := NewSignal(false)
	grouped := NewSignal(true)
	var a, b Element
	tt := NewTester(func() {
		Column().Children(func() {
			a = Row().Label("a").Style(groupRow).Children(func() {
				Box().Label("x").Style(style.Dynamic(func() style.Attr {
					if grouped.Get() {
						return groupAction
					}
					return style.Of(style.Width(20), style.Height(20))
				}))
				Show(shown, func() { Box().Label("y").Style(groupAction) })
			}).Group() // after its children: they join it
			b = Row().Label("b").Group().Style(groupRow)
		})
	}, 400, 200)
	ga, gb := tt.find("a"), tt.find("b")
	if n := deps(tt, ga); n != 1 {
		t.Fatalf("a has %d dependents, want 1 (x, made before it was a group)", n)
	}
	tt.MoveTo(Point{300, 15}) // over a
	if o := groupOpacity(t, tt, "x"); o != groupShown {
		t.Fatalf("x %v over a, want shown", o)
	}
	// Mounted inside a hovered group, it shows its state at once.
	shown.Set(true)
	tt.Frame()
	if n := deps(tt, ga); n != 2 {
		t.Fatalf("a has %d dependents with y shown, want 2", n)
	}
	if o := groupOpacity(t, tt, "y"); o != groupShown {
		t.Fatalf("y %v as it mounted in a hovered group, want shown", o)
	}
	shown.Set(false)
	tt.Frame()
	if n := deps(tt, ga); n != 1 {
		t.Fatalf("a has %d dependents with y gone, want 1", n)
	}
	// Restyled without group styles, x leaves a, and a's hover touches it
	// no more.
	grouped.Set(false)
	tt.Frame()
	if n := deps(tt, ga); n != 0 {
		t.Fatalf("a has %d dependents with x plain, want 0", n)
	}
	before := tt.Stats()
	tt.MoveTo(Point{20, 100})
	tt.MoveTo(Point{300, 15})
	if d := diff(tt.Stats(), before); d.Restyled != 0 {
		t.Fatalf("hovering a restyled %d elements with no dependents, want 0", d.Restyled)
	}
	grouped.Set(true)
	tt.Frame()
	if o := groupOpacity(t, tt, "x"); o != groupShown {
		t.Fatalf("x %v styled again over a, want shown", o)
	}
	// Moved into b, x follows b.
	x := tt.find("x")
	tt.e.unlink(x)
	tt.e.insert(gb, x, 0)
	tt.Frame()
	if da, db := deps(tt, ga), deps(tt, gb); da != 0 || db != 1 {
		t.Fatalf("a has %d dependents and b %d with x moved into b, want 0 and 1", da, db)
	}
	if o := groupOpacity(t, tt, "x"); o != groupHidden {
		t.Fatalf("x %v moved into b, which is not hovered, want hidden", o)
	}
	r, _ := tt.Find("b")
	tt.MoveTo(Point{r.X + r.W - 5, r.Y + 5})
	if o := groupOpacity(t, tt, "x"); o != groupShown {
		t.Fatalf("x %v over b, want shown", o)
	}
	// Removed, a group leaves no dependents behind.
	tt.e.remove(gb)
	tt.Frame()
	if g := tt.e.groups.(*groupTracker); len(g.recs) != 1 {
		t.Fatalf("%d groups kept, want 1", len(g.recs))
	}
	_, _ = a, b
}

// Hovering a row of 3,000 groups runs no binding and restyles only the
// dependents of the rows the pointer leaves and enters, however many
// rows there are.
func TestGroupHoverBudget(t *testing.T) {
	const n = 3000
	tt := NewTester(func() {
		ScrollView().Children(func() {
			for i := range n {
				Row().Group().Style(groupRow).Children(func() {
					Text(fmt.Sprint("Row ", i)).Style(style.Width(200))
					Box().Style(groupAction)
				})
			}
		})
	}, 800, 600)
	tt.MoveTo(Point{20, 15}) // row 0's text
	before := tt.Stats()
	const moves = 10
	for i := 1; i <= moves; i++ {
		tt.MoveTo(Point{20, float32(15 + 30*(i%5+1))}) // another row's text
	}
	d := diff(tt.Stats(), before)
	if d.Bindings != 0 {
		t.Errorf("%d bindings ran on hover, want 0", d.Bindings)
	}
	// Each move: the action of the row left hides, the one entered shows.
	if d.Restyled != 2*moves {
		t.Errorf("%d restyled over %d moves, want %d", d.Restyled, moves, 2*moves)
	}
	if d.Measured != 0 {
		t.Errorf("%d measured on hover, want 0", d.Measured)
	}
	if d.Painted > 8*moves {
		t.Errorf("%d painted over %d moves, want at most %d", d.Painted, moves, 8*moves)
	}
}

// The group's states merge first, the element's own over them, in the
// documented order.
func TestGroupStateOrder(t *testing.T) {
	tb := newStyleTable()
	f := func(v float32) style.Fraction { return style.Frac(v) }
	id := tb.styleID(style.Of(
		style.GroupFocusWithin(style.Opacity(0.1), style.Width(1)),
		style.GroupHover(style.Opacity(0.2)),
		style.GroupPressed(style.Opacity(0.3)),
		style.FocusWithin(style.Opacity(0.4)),
		style.Hover(style.Opacity(0.5)),
		style.Disabled(style.Opacity(0.6)),
	))
	for _, c := range []struct {
		states uint16
		want   style.Fraction
	}{
		{stateGroupFocusWithin, f(0.1)},
		{stateGroupFocusWithin | stateGroupHover, f(0.2)},
		{stateGroupHover | stateGroupPressed, f(0.3)},
		{stateGroupPressed | uint16(stateFocusWithin), f(0.4)},
		{stateGroupPressed | uint16(stateHover|stateFocusWithin), f(0.5)},
		{stateGroupHover | uint16(stateHover|stateDisabled), f(0.6)},
	} {
		r := tb.get(tb.resolve(id, c.states, false))
		if r.Opacity != c.want {
			t.Errorf("states %#x: opacity %v, want %v", c.states, r.Opacity, c.want)
		}
		if r.GroupHover != nil || r.FocusWithin != nil {
			t.Errorf("states %#x: the resolved style keeps the states' styles", c.states)
		}
	}
	if w := tb.get(tb.resolve(id, stateGroupFocusWithin|stateGroupPressed, false)).Width; w != 1 {
		t.Errorf("width %v: a later state took away a field it does not set", w)
	}
}
