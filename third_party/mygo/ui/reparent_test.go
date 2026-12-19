package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

func reparentOrder(e *engine, parent nodeID) []nodeID {
	var ids []nodeID
	for c := e.n(parent).first; c != 0; c = e.n(c).next {
		ids = append(ids, c)
	}
	return ids
}

func TestReparentBefore(t *testing.T) {
	var col, other, a, b, c Element
	tt := NewTester(func() {
		col = Column()
		col.Children(func() {
			a = Text("a")
			b = Text("b")
			c = Text("c")
		})
		other = Box()
	}, 400, 300)

	if got, want := reparentOrder(tt.e, col.id), []nodeID{a.id, b.id, c.id}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}

	if !c.ReparentBefore(col, a) {
		t.Fatal("c did not move before a")
	}
	if got, want := reparentOrder(tt.e, col.id), []nodeID{c.id, a.id, b.id}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}

	// Already there: no change, and no error.
	if !c.ReparentBefore(col, a) {
		t.Fatal("moving c before a again failed")
	}
	if got, want := reparentOrder(tt.e, col.id), []nodeID{c.id, a.id, b.id}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}

	if !a.ReparentTo(col) {
		t.Fatal("a did not move to the end")
	}
	if got, want := reparentOrder(tt.e, col.id), []nodeID{c.id, b.id, a.id}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}

	// Before must be a child of the new parent: b is not a child of other.
	if b.ReparentBefore(other, a) {
		t.Fatal("moved before a node outside the parent")
	}
	if got, want := reparentOrder(tt.e, col.id), []nodeID{c.id, b.id, a.id}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}

	if c.ReparentBefore(col, c) {
		t.Fatal("moved before itself")
	}
	if c.ReparentTo(a) {
		t.Fatal("moved into a Text")
	}
	if col.ReparentTo(c) {
		t.Fatal("moved a parent under its own child")
	}
	if tt.e.ctx.Root().ReparentTo(other) {
		t.Fatal("moved the root")
	}

	if !c.ReparentTo(other) {
		t.Fatal("c did not move into other")
	}
	if got := tt.e.n(c.id).parent; got != other.id {
		t.Fatalf("c parent = %d, want %d", got, other.id)
	}
	tt.Frame()
}

func TestReparentWindows(t *testing.T) {
	var a, col, b, bp Element
	tt := NewTester(func() {
		col = Column()
		col.Children(func() {
			a = Text("a")
		})
	}, 300, 200)
	other := NewTester(func() {
		b = Box()
		bp = Box()
	}, 300, 200)
	_ = other

	if a.ReparentTo(b) {
		t.Fatal("moved across windows")
	}
	if a.ReparentBefore(b, bp) {
		t.Fatal("moved before a node of another window")
	}
	if a.ReparentBefore(col, bp) {
		t.Fatal("moved before a node of another window")
	}
	tt.Frame()
}

func TestReparentRejectsRuns(t *testing.T) {
	var box, text, run Element
	tt := NewTester(func() {
		Column().Children(func() {
			box = Box()
			text = Text("text")
			RichText(func() {
				run = Text("run")
			})
		})
	}, 400, 300)

	if box.ReparentTo(text) {
		t.Fatal("moved a Box into a Text")
	}
	if run.ReparentTo(box) {
		t.Fatal("moved a RichText run out of its paragraph")
	}
	if box.ReparentTo(run) {
		t.Fatal("moved a Box into a run")
	}
	tt.Frame()
}

func TestReparentShowScope(t *testing.T) {
	var inside, outside Element
	tt := NewTester(func() {
		Column().Children(func() {
			Show(true, func() {
				inside = Box()
			})
			outside = Box()
		})
	}, 400, 300)

	if !inside.ReparentTo(outside) {
		t.Fatal("moved a Show branch to its own view")
	}
	if got := tt.e.n(inside.id).parent; got != outside.id {
		t.Fatalf("inside parent = %d, want %d", got, outside.id)
	}
	tt.Frame()
}

func TestReparentOwner(t *testing.T) {
	var inside, sameRow, elsewhere Element
	tt := NewTester(func() {
		Column().Children(func() {
			For([]string{"a", "b"}, func(s string) string { return s }, func(s string) {
				row := Box()
				row.Children(func() {
					if s == "a" {
						inside = Box()
						sameRow = Box()
					}
				})
			})
			elsewhere = Box()
		})
	}, 400, 300)

	if !inside.ReparentTo(sameRow) {
		t.Fatal("a move within one For row failed")
	}
	if inside.ReparentTo(elsewhere) {
		t.Fatal("moved a node out of its For row")
	}
	tt.Frame()
}

func TestReparentManaged(t *testing.T) {
	var form, box Element
	var field *FieldElement
	tt := NewTester(func() {
		Column().Children(func() {
			form = Form(func() {
				field = Field("Name", func() { Text("x") })
			})
			box = Box()
		})
	}, 400, 300)

	if field.Element.ReparentTo(box) {
		t.Fatal("moved a Form's field out")
	}
	if box.ReparentTo(form) {
		t.Fatal("moved a node into a Form")
	}
	tt.Frame()
}

func TestReparentAtRuntime(t *testing.T) {
	var text, target Element
	tt := NewTester(func() {
		Column().Children(func() {
			target = Box()
			text = Text("move")
			Button("Move").OnClick(func() {
				text.ReparentTo(target)
			})
		})
	}, 400, 300)

	if got := tt.e.n(text.id).parent; got == target.id {
		t.Fatal("text starts inside the target")
	}
	if err := tt.Click("Move"); err != nil {
		t.Fatal(err)
	}
	if got := tt.e.n(text.id).parent; got != target.id {
		t.Fatalf("text parent = %d, want %d", got, target.id)
	}
}

// TestReparentToolbarShown: a control in a Show or For inside a toolbar
// gets the toolbar's look as it comes in, and loses it as it goes out.
func TestReparentToolbarShown(t *testing.T) {
	var tb1, tb2, btn, host, outside Element
	tt := NewTester(func() {
		Row().Children(func() {
			tb1 = Toolbar(func() {
				Show(true, func() {
					btn = Button("Move")
				})
			})
			tb2 = Toolbar(func() {
				Show(true, func() {
					host = Box()
				})
			})
			outside = Box()
		})
	}, 600, 200)

	tb1w := tt.e.x(tb1.id).widget.(*toolbar)
	tb2w := tt.e.x(tb2.id).widget.(*toolbar)
	if _, ok := tb1w.flats[btn.id]; !ok {
		t.Fatal("the toolbar did not give a shown button its look")
	}

	if !btn.ReparentTo(host) {
		t.Fatal("moved the button into the other toolbar's Show")
	}
	if _, ok := tb2w.flats[btn.id]; !ok {
		t.Fatal("the other toolbar did not give the button its look")
	}
	if _, ok := tb1w.flats[btn.id]; ok {
		t.Fatal("the first toolbar kept the button's look")
	}

	if !btn.ReparentTo(outside) {
		t.Fatal("moved the button out")
	}
	if _, ok := tb2w.flats[btn.id]; ok {
		t.Fatal("the toolbar kept the look of a button that left")
	}
	tt.Frame()
}

// TestReparentDirection: logical sides follow the direction of the new
// parent, not the one the element was made in.
func TestReparentDirection(t *testing.T) {
	var b, rtl Element
	tt := NewTester(func() {
		Column().Children(func() {
			b = Box().Style(style.PaddingStart(10), style.Width(40), style.Height(20))
			rtl = Column().Direction(RightToLeft)
		})
	}, 400, 300)

	if p := tt.e.style(b.id).Padding; p.Left != 10 || p.Right != 0 {
		t.Fatalf("left to right, padding is %v", p)
	}
	if !b.ReparentTo(rtl) {
		t.Fatal("moved the box into a right to left column")
	}
	tt.Frame()
	if p := tt.e.style(b.id).Padding; p.Left != 0 || p.Right != 10 {
		t.Fatalf("right to left, padding is %v", p)
	}
}

// TestReparentThemedSpacing: a widget moved into a Themed of another
// Spacing takes its metrics, as it would have been made in it.
func TestReparentThemedSpacing(t *testing.T) {
	var b, inside Element
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			b = Button("Move").Label("moved")
			Themed(func() *Theme {
				th := *LightTheme()
				th.Spacing = 3
				return &th
			}).Children(func() {
				inside = Column()
			})
		})
	}, 400, 300)

	before := box(t, tt, "moved")
	if !b.ReparentTo(inside) {
		t.Fatal("moved the button into the Themed")
	}
	tt.Frame()
	after := box(t, tt, "moved")
	if !(after.W < before.W && after.H < before.H) {
		t.Errorf("the button is %v in the Themed, %v outside it", after, before)
	}
}

// TestReparentFont: texts take the font they inherit where they move.
func TestReparentFont(t *testing.T) {
	var text, big Element
	tt := NewTester(func() {
		Column().Children(func() {
			text = Text("hello")
			big = Column().Style(style.FontSize(30))
		})
	}, 400, 300)

	before := tt.e.n(text.id).h
	if !text.ReparentTo(big) {
		t.Fatal("moved the text into the big font")
	}
	tt.Frame()
	if after := tt.e.n(text.id).h; after <= before {
		t.Errorf("the text is %v high at FontSize 30, %v before", after, before)
	}
}

func TestReparentToolbar(t *testing.T) {
	var tb1, tb2, btn, outside Element
	tt := NewTester(func() {
		Row().Children(func() {
			tb1 = Toolbar(func() {
				btn = Button("Move")
			})
			tb2 = Toolbar(func() {
				Button("Other")
			})
			outside = Box()
		})
	}, 600, 200)

	tb2w := tt.e.x(tb2.id).widget.(*toolbar)
	more := tb2w.more.node()

	if !btn.ReparentTo(tb2) {
		t.Fatal("moved the button into the toolbar")
	}
	if got := tt.e.n(btn.id).parent; got != tb2.id {
		t.Fatalf("button parent = %d, want toolbar %d", got, tb2.id)
	}
	if got := tt.e.n(btn.id).next; got != more {
		t.Fatalf("button next = %d, want the overflow button %d", got, more)
	}
	if _, ok := tb2w.flats[btn.id]; !ok {
		t.Fatal("the toolbar did not give the button its look")
	}

	if tb2w.more.ReparentTo(tb1) {
		t.Fatal("moved the toolbar's overflow button")
	}

	if !btn.ReparentTo(outside) {
		t.Fatal("moved the button out of the toolbar")
	}
	if got := tt.e.n(btn.id).parent; got != outside.id {
		t.Fatalf("button parent = %d, want %d", got, outside.id)
	}
	if _, ok := tb2w.flats[btn.id]; ok {
		t.Fatal("the button kept the toolbar's look")
	}
	tt.Frame()
}

func TestReparentReactiveShow(t *testing.T) {
	visible := NewSignal(true)
	var inside, sibling, outside Element
	tt := NewTester(func() {
		outside = Box()
		Show(visible, func() { inside = Box(); sibling = Box() })
	}, 300, 200)
	if inside.ReparentTo(outside) || outside.ReparentTo(sibling) {
		t.Fatal("crossed a reactive Show branch")
	}
	if !inside.ReparentTo(sibling) {
		t.Fatal("move within a branch failed")
	}
	visible.Set(false)
	tt.Frame()
	if inside.Valid() || !outside.Valid() {
		t.Fatal("wrong elements survived hiding the branch")
	}
}

func TestReparentDynamicRuns(t *testing.T) {
	tick := NewSignal(0)
	var old, current, target Element
	var crossed bool
	tt := NewTester(func() {
		Dynamic(func() {
			if tick.Get() == 0 {
				old = Box()
				return
			}
			current = Box()
			target = Box()
			crossed = old.ReparentTo(target) || current.ReparentTo(old)
		})
	}, 300, 200)
	tick.Set(1)
	tt.Frame()
	if crossed || old.Valid() || !current.ReparentTo(target) {
		t.Fatal("Dynamic did not isolate consecutive runs")
	}
}

func TestReparentLoading(t *testing.T) {
	var inside, outside Element
	tt := NewTester(func() {
		outside = Box()
		Loading(func() {}, func() { inside = Box() })
	}, 300, 200)
	if inside.ReparentTo(outside) || outside.ReparentTo(inside) {
		t.Fatal("crossed a Loading boundary")
	}
	tt.Frame()
}

func TestReparentForRows(t *testing.T) {
	var rows [2]Element
	tt := NewTester(func() {
		For([]int{0, 1}, func(i int) int { return i }, func(i int) { rows[i] = Box() })
	}, 300, 200)
	if rows[0].ReparentTo(rows[1]) {
		t.Fatal("moved between rows")
	}
	for _, row := range rows {
		group := tt.e.n(row.id).parent
		if tt.e.ext[group] != nil {
			t.Fatal("a plain For row allocated a nodeExt")
		}
	}
}

func TestReparentFocusedSubtree(t *testing.T) {
	var left, right, panel, button Element
	var a, b bool
	var changes, runs int
	tt := NewTester(func() {
		left = Column().Children(func() {
			panel = Box().Children(func() { button = Button("Move").OnFocus(func(bool) { changes++ }) })
		})
		right = Column()
		Effect(func() { a, b = left.FocusWithin(), right.FocusWithin(); runs++ })
	}, 400, 300)
	button.Focus()
	tt.Frame()
	if !a || b || !button.Focused() {
		t.Fatal("button did not start focused on the left")
	}
	before, prev := changes, runs
	if !panel.ReparentTo(right) {
		t.Fatal("move failed")
	}
	tt.Frame()
	if !button.Focused() || changes != before {
		t.Fatal("move changed the focused control")
	}
	if a || !b || runs != prev+1 {
		t.Fatalf("FocusWithin: left %v, right %v, effect ran %d times", a, b, runs-prev)
	}
	if tt.e.n(left.id).state&stateFocusWithin != 0 || tt.e.n(right.id).state&stateFocusWithin == 0 {
		t.Fatal("FocusWithin styles stayed on the old ancestor chain")
	}
	prev = runs
	if !button.ReparentTo(right) || runs != prev || panel.FocusWithin() {
		t.Fatal("moving up a level woke a shared ancestor or left focus in the panel")
	}
}

// TestReparentHovered moves what the pointer is over, which stays where
// it is: what held it is left, and what holds it now is entered.
func TestReparentHovered(t *testing.T) {
	var left, right, card Element
	var in []string
	tt := NewTester(func() {
		over := func(name string) func(bool) {
			return func(on bool) { in = append(in, fmt.Sprint(name, " ", on)) }
		}
		Column().Children(func() {
			left = Column().OnHover(over("left")).Children(func() {
				card = Button("Card").Style(style.Height(30))
			})
			right = Column().OnHover(over("right"))
		})
	}, 200, 200)
	tt.MoveTo(Point{50, 15})
	tt.Frame()
	in = nil
	if !card.ReparentTo(right) {
		t.Fatal("move failed")
	}
	tt.Frame()
	if got := strings.Join(in, ", "); got != "left false, right true" {
		t.Errorf("moved under the pointer: %q", got)
	}
	if tt.e.n(left.id).state&stateHover != 0 || tt.e.n(right.id).state&stateHover == 0 || tt.e.n(card.id).state&stateHover == 0 {
		t.Error("the Hover styles stayed on the old parent")
	}
}

// TestReparentFocusedIntoOff moves an input with the focus where nothing
// takes it: the focus goes, as when its new parent turns so around it.
func TestReparentFocusedIntoOff(t *testing.T) {
	for name, off := range map[string]func(el Element){
		"disabled":  func(el Element) { el.Disabled(true) },
		"hidden":    func(el Element) { el.Hidden(true) },
		"inert":     func(el Element) { el.IgnoreInput(true) },
		"invisible": func(el Element) { el.Style(style.Invisible(true)) },
	} {
		t.Run(name, func(t *testing.T) {
			text := NewSignal("a")
			var left, right Element
			var input Element
			within := false
			rightSaw := false
			tt := NewTester(func() {
				left = Column().Children(func() { input = TextInput(text).Element })
				right = Column()
				off(right)
				Effect(func() { within = left.FocusWithin() || right.FocusWithin() })
				Effect(func() {
					if right.FocusWithin() {
						rightSaw = true
					}
				})
			}, 200, 200)
			input.Focus()
			tt.Frame()
			if !input.Focused() || !within {
				t.Fatal("the input did not start focused")
			}
			if !input.ReparentTo(right) {
				t.Fatal("move failed")
			}
			tt.Frame()
			tt.Type("b")
			if input.Focused() || within || rightSaw || text.Peek() != "a" {
				t.Errorf("focused %v, within %v, rightSaw %v, text %q", input.Focused(), within, rightSaw, text.Peek())
			}
		})
	}
}

// TestReparentUnderPointer moves an unhovered element into a fixed-size
// parent under the pointer at the same local coordinates: the next frame
// rehovers before painting so the Hover style applies on that first frame.
func TestReparentUnderPointer(t *testing.T) {
	var right, card Element
	tt := NewTester(func() {
		Column().Children(func() {
			right = Column().Style(style.Width(200), style.Height(100))
			Column().Style(style.Width(200), style.Height(100)).Children(func() {
				card = Button("Card").Style(style.Width(200), style.Height(30))
			})
		})
	}, 200, 200)
	tt.MoveTo(Point{50, 15})
	tt.Frame()
	if !card.ReparentTo(right) {
		t.Fatal("move failed")
	}
	if tt.e.moved == tt.e.hoverMoved {
		t.Error("reparent did not mark geometry moved for pre-paint rehover")
	}
	tt.Frame()
	if tt.e.n(card.id).state&stateHover == 0 {
		t.Error("card moved under the pointer did not hover")
	}
}

// TestReparentPressedIntoDisabled moves a button pressed into a disabled
// element: the press ends without a click.
func TestReparentPressedIntoDisabled(t *testing.T) {
	var button, right Element
	var got []PointerEventKind
	tt := NewTester(func() {
		Column().Children(func() {
			button = Button("Go").OnPointer(func(ev PointerEvent) { got = append(got, ev.Kind) })
		})
		right = Column().Disabled(true)
	}, 200, 200)
	tt.Press(Point{50, 10}, 0)
	if !button.ReparentTo(right) {
		t.Fatal("move failed")
	}
	if len(got) != 2 || got[1] != PointerCancel || tt.e.pressed != 0 {
		t.Errorf("the press went on: %v", got)
	}
}

func TestReparentFormGroups(t *testing.T) {
	var form, wrapper, outside, sibling Element
	var direct, nested *FieldElement
	tt := NewTester(func() {
		outside = Box()
		form = Form(func() {
			Show(true, func() { direct = Field("Name", func() { Text("A") }) })
			wrapper = Column().Children(func() { nested = Field("Age", func() { Text("42") }) })
			sibling = Box()
		})
	}, 400, 300)
	if direct.Element.ReparentTo(sibling) {
		t.Fatal("static Show hid the managed parent")
	}
	if nested.Element.ReparentTo(outside) || wrapper.ReparentTo(outside) || outside.ReparentTo(wrapper) {
		t.Fatal("crossed the form through a wrapper")
	}
	if !form.ReparentTo(outside) {
		t.Fatal("could not move the whole form")
	}
	tt.Frame()
}

func TestReparentSplitButton(t *testing.T) {
	var parts SplitButtonParts
	var toolbar, outside Element
	tt := NewTester(func() {
		outside = Column().Children(func() { parts = SplitButton("Move") })
		toolbar = Toolbar(func() {})
	}, 400, 300)
	line := tt.e.n(parts.Button.id).next
	if tt.e.ext[line] != nil {
		t.Fatal("unexpected split button divider state")
	}
	base := tt.e.n(line).base
	if !parts.Group.ReparentTo(toolbar) || tt.e.ext[line] != nil {
		t.Fatal("moving a split button allocated divider state or failed")
	}
	if !parts.Group.ReparentTo(outside) || tt.e.n(line).base != base {
		t.Fatal("split button lost its divider style")
	}
	tt.Frame()
}
