package ui

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// An Element names the element it was made for and no other that takes
// its id later: its generation is part of what it names.
func TestReferenceNamesOneElement(t *testing.T) {
	show := NewSignal(true)
	var made []Element
	tt := NewTester(func() {
		Show(show.Get, func() {
			made = append(made, Text("Target").Key("target"))
		})
	}, 200, 150)
	ref := made[0]
	if ref.node() == 0 || !ref.Valid() {
		t.Fatal("the reference does not name the element it was made for")
	}
	// The element goes, and its id is free for another.
	show.Set(false)
	tt.Frame()
	if ref.Valid() {
		t.Fatal("the reference kept its element after it went")
	}
	show.Set(true)
	tt.Frame()
	again := made[len(made)-1]
	if !again.Valid() {
		t.Fatal("the new element's own reference does not name it")
	}
	if ref.Valid() {
		t.Fatal("the reference followed its id to another element")
	}
	if ref.id == again.id && ref.gen == again.gen {
		t.Fatal("the two elements were one generation")
	}
}

// A handle keeps naming the element it was made for after a key and a
// label are given to it, frame after frame.
func TestHandleSurvivesALateKey(t *testing.T) {
	var b Element
	tt := NewTester(func() {
		b = Box()
		b.Key("x")
		b.Label("kept")
	}, 100, 50)
	tt.Frame()
	tt.Frame()
	if !b.Valid() || tt.find("kept") != b.node() {
		t.Fatal("the handle does not name the element any more")
	}
}

// An element that goes with an exit transition comes back as an element
// of its own: the one leaving plays its exit out, apart from the new one.
func TestElementComesBackAsItsExitEnds(t *testing.T) {
	show := NewSignal(true)
	gone := style.Opacity(0)
	var made []Element
	tt := NewTester(func() {
		Show(show.Get, func() {
			made = append(made, Box().Key("row").Label("row").Style(style.Height(1), style.Exit(gone),
				Animate(&Transition{Animation: lin100, Opacity: true})))
		})
	}, 100, 50)
	live := made[0]
	show.Set(false)
	tt.Frame()
	if !live.Valid() || tt.e.n(live.node()).flags&flagExiting == 0 {
		t.Fatal("the element that went plays no exit")
	}
	show.Set(true)
	tt.Frame()
	back := made[len(made)-1]
	if len(made) != 2 || !back.Valid() || back.node() == live.node() {
		t.Fatal("the element came back to the one leaving")
	}
	if tt.e.n(back.node()).flags&flagExiting != 0 {
		t.Fatal("the element that came back is exiting")
	}
	rest(tt)
	if live.Valid() {
		t.Error("the element that left stays once its exit ended")
	}
}

// A closed window keeps no node: its nodes, side tables and layers go,
// those of an element on its way out too.
func TestClosedWindowHoldsNoNode(t *testing.T) {
	show := NewSignal(true)
	gone := style.Opacity(0)
	tt := NewTester(func() {
		Show(show.Get, func() {
			Box().Key("row").Style(style.Height(1), style.Exit(gone), Animate(&Transition{Animation: lin100, Opacity: true}))
		})
		Overlay(func() { Text("over") })
	}, 100, 50)
	show.Set(false)
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("the element leaves without an exit")
	}
	tt.e.close()
	if tt.e.nodes != nil || tt.e.ext != nil || tt.e.texts != nil || tt.e.layers != nil {
		t.Fatalf("a closed window keeps %d nodes, %d side records, %d layers", len(tt.e.nodes), len(tt.e.ext), len(tt.e.layers))
	}
}

// Two elements under one parent with the same key are two elements, each
// with its own node, the tree whole around them, and the second key is
// logged.
func TestDuplicateKeyKeepsTheTreeWhole(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	var first, second Element
	tt := NewTester(func() {
		Column().Label("col").Children(func() {
			first = Box().Key("same").Style(style.Height(1))
			second = Box().Key("same").Style(style.Height(2))
			Box().Style(style.Height(3))
		})
	}, 100, 50)
	if !first.Valid() || !second.Valid() || first.node() == second.node() {
		t.Fatal("the second element took the node of the first")
	}
	var heights []float32
	col := tt.find("col")
	for c := tt.e.firstKid(col); c != 0; c = tt.e.nextKid(c, col) {
		heights = append(heights, tt.e.n(c).h)
	}
	if fmt.Sprint(heights) != "[1 2 3]" {
		t.Errorf("the column holds %v, want heights 1, 2 and 3", heights)
	}
	if !strings.Contains(out.String(), "given twice") {
		t.Errorf("the key given twice was not logged: %q", out.String())
	}
}

// An absent element, the zero Element or one whose element went, is
// inert: it takes no focus, has no box, reports no input, and what it is
// asked to do changes nothing.
func TestOptionalElementInput(t *testing.T) {
	show := NewSignal(true)
	var removed Element
	keys := 0
	tt := NewTester(func() {
		Text("Keep the window alive")
		Show(show.Get, func() {
			removed = Button("Temporary").AutoFocus()
			Shortcut(Cmd, KeyK, func() { keys++ })
		})
	}, 200, 100)
	if !tt.Focused("Temporary") {
		t.Fatal("the button did not take the focus")
	}
	show.Set(false)
	tt.Frame()
	if removed.Valid() {
		t.Fatal("the removed element is still valid")
	}
	if tt.e.focused != 0 {
		t.Fatal("the focus stayed on the element that went")
	}
	for name, el := range map[string]Element{"zero": {}, "removed": removed} {
		t.Run(name, func(t *testing.T) {
			el.Focus()
			el.AutoFocus()
			el.Repaint()
			el.Reveal(Rect{0, 0, 10, 10})
			if el.Focused() || el.FocusWithin() || el.FocusVisible() || el.Shown() != (Rect{}) || el.Valid() {
				t.Fatal("an absent element reported input")
			}
			if el.Bounds() != (Rect{}) {
				t.Fatal("an absent element returned a box")
			}
			if got := el.Style(style.Width(10)).Label("x").Key("x"); got.node() != 0 {
				t.Fatal("an absent element's methods gave an element")
			}
		})
	}
	tt.Frame()
	if tt.e.focused != 0 {
		t.Fatal("an absent element took the focus")
	}
	tt.Key(Cmd, KeyK)
	if keys != 0 {
		t.Error("the shortcut of the branch that went still runs")
	}
}

// A list's focus and shortcuts go with it: hidden, it takes neither, and
// the window's own shortcuts run; shown again, it takes the focus as it
// comes and its shortcuts run again.
func TestListStateFocusAndShortcutsFollowCurrentBuild(t *testing.T) {
	show := NewSignal(true)
	listKeys, windowKeys := 0, 0
	var list *ListElement[int, int]
	tt := NewTester(func() {
		Show(show.Get, func() {
			list = List([]int{1}, self, func(i int, _ ListRow) { Text("File") }).Label("Files")
			list.AutoFocus()
			Shortcut(Cmd, KeyK, func() { listKeys++ })
			Button("Hide").OnClick(func() { show.Set(false) })
		})
		Show(func() bool { return !show.Get() }, func() { Button("Other").AutoFocus() })
		Shortcut(Cmd, KeyJ, func() { windowKeys++ })
	}, 200, 150)
	if !tt.Focused("Files") {
		t.Fatal("the list did not take the focus")
	}
	tt.Key(Cmd, KeyK)
	if listKeys != 1 {
		t.Fatalf("the list's shortcut ran %d times", listKeys)
	}
	if err := tt.Click("Hide"); err != nil {
		t.Fatal(err)
	}
	first := list
	tt.Key(Cmd, KeyK)
	tt.Key(Cmd, KeyJ)
	if !tt.Focused("Other") || first.Valid() || listKeys != 1 || windowKeys != 1 {
		t.Fatalf("the hidden list took input or focus: list %d, window %d", listKeys, windowKeys)
	}
	first.Focus()
	if !tt.Focused("Other") {
		t.Fatal("the list that went took the focus")
	}
	show.Set(true)
	tt.Frame()
	tt.Key(Cmd, KeyK)
	if !tt.Focused("Files") || listKeys != 2 || windowKeys != 1 {
		t.Fatalf("the returning list did not take the focus and its shortcut: list %d, window %d", listKeys, windowKeys)
	}
}

// A list, a table or a tree takes the focus itself, not the scroll
// container inside it, and a text input focused in one of its rows is
// focus within it.
func TestListStateFocusDuringRowBuild(t *testing.T) {
	for _, name := range []string{"list", "table", "tree"} {
		t.Run(name, func(t *testing.T) {
			nested := NewSignal(false)
			text := NewSignal("")
			var owner Element
			row := func() {
				Dynamic(func() {
					if nested.Get() {
						TextInput(text).Label("Field").AutoFocus()
					} else {
						Text("Row")
					}
				})
			}
			tt := NewTester(func() {
				switch name {
				case "list":
					owner = List([]int{1}, self, func(int, ListRow) { row() }).Element
				case "table":
					owner = Table([]int{1}, self, []TableColumn{{Title: "Name"}}, func(int, int) { row() }).Element
				case "tree":
					owner = Tree([]string{"file"}, func(s string) string { return s }, func(string) []string { return nil },
						func(string, TreeRow) { row() }).Element
				}
				owner.AutoFocus()
			}, 200, 150)
			if tt.e.focused != owner.node() || !owner.Focused() {
				t.Fatalf("the focus went to %v, not the widget's element %v", tt.e.focused, owner.node())
			}
			nested.Set(true)
			tt.Frame()
			if !tt.Focused("Field") || owner.Focused() || !owner.FocusWithin() {
				t.Fatal("a focused descendant is not focus within the widget")
			}
		})
	}
}

// A list of a window closed, or the zero list, takes no input.
func TestListStateInputRequiresItsActiveContext(t *testing.T) {
	var list *ListElement[int, int]
	owner := NewTester(func() {
		list = List([]int{1}, self, func(int, ListRow) { Text("File") })
		list.AutoFocus()
	}, 200, 100)
	check := func(el Element) {
		t.Helper()
		el.Focus()
		if el.Focused() || el.FocusWithin() {
			t.Fatal("an absent list or one of a closed window took the focus")
		}
	}
	check((&ListElement[int, int]{}).Element)
	if !list.Focused() {
		t.Fatal("the list did not take the focus")
	}
	owner.e.close()
	check(list.Element)
}

// A nil drawing or handler is no handler: the element paints and takes
// the pointer as one given none.
func TestPlainCallbackNil(t *testing.T) {
	for _, tc := range []struct {
		name    string
		install func(Element)
	}{
		{"Draw", func(e Element) { e.Draw(nil) }},
		{"DrawOver", func(e Element) { e.DrawOver(nil) }},
		{"OnPointer", func(e Element) { e.OnPointer(nil) }},
		{"OnKey", func(e Element) { e.OnKey(nil) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var el Element
			tt := NewTester(func() {
				el = Box().Label("box").Style(style.Width(10), style.Height(10)).Focusable()
				tc.install(el)
			}, 20, 20)
			if x := tt.e.ext[el.node()]; x != nil && (x.more.draw != nil || x.more.drawOver != nil || x.more.onPointer != nil || x.more.onKey != nil) {
				t.Error("a nil callback became a handler")
			}
			tt.MoveTo(Point{5, 5})
			tt.Press(Point{5, 5}, 0)
			tt.Release(Point{5, 5})
			tt.Key(0, KeyA)
		})
	}
}

// Giving an element its drawings again, as a component does once,
// allocates nothing.
func TestPlainCallbackRegistrationAllocs(t *testing.T) {
	draw := func(*Painter, Rect) {}
	var el Element
	NewTester(func() {
		el = Box().Style(style.Width(10), style.Height(10))
		el.Draw(draw).DrawOver(draw)
		if allocs := testing.AllocsPerRun(100, func() { el.Draw(draw).DrawOver(draw) }); allocs != 0 && !raceEnabled {
			t.Errorf("registering drawings allocated %g times", allocs)
		}
	}, 20, 20)
}

// TestValueFrameRetainedHeap logs the Go heap a window of a thousand
// labels keeps, mounted and drawn.
func TestValueFrameRetainedHeap(t *testing.T) {
	labels := make([]string, 1000)
	for i := range labels {
		labels[i] = fmt.Sprintf("Item %d", i)
	}
	view := func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			for _, label := range labels {
				Text(label).Style(style.FontSize(12), style.Padding(1, 2))
			}
		})
	}
	warm := NewTester(view, 300, 600)
	for range 10 {
		warm.Frame()
	}
	runtime.KeepAlive(warm)
	warm = nil
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	tt := NewTester(view, 300, 600)
	for range 10 {
		tt.Frame()
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	t.Logf("retained Go heap for the warmed 1000-label view: %d bytes", int64(after.HeapAlloc)-int64(before.HeapAlloc))
	runtime.KeepAlive(tt)
}
