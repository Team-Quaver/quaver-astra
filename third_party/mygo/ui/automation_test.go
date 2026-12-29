//go:build !mygo_noinspector

package ui

import (
	"fmt"
	"maps"
	"net/url"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
)

// automationFixture is a view with what plugins/automation drives: a
// keyed button, keyed rows, a text input, a slider and a checkbox.
func automationFixture() (view func(), count *Signal[int], name *Signal[string], level *Signal[float64], dark *Signal[bool]) {
	count, name, level, dark = NewSignal(0), NewSignal(""), NewSignal(0.5), NewSignal(false)
	items := NewSignalFunc([]string{"one", "two"}, nil)
	view = func() {
		Column().Children(func() {
			Button("Add").Key("add").OnClick(func() { count.Update(func(n int) int { return n + 1 }) })
			For(items, func(s string) string { return s }, func(s string) {
				Row().Children(func() { Button("Row " + s) })
			})
			TextInput(name).Label("Name")
			Slider(level, 0, 1).Label("Level")
			Checkbox(dark, "Dark mode")
		})
	}
	return
}

// TestAutomationKeys: the keys an app gives elements, and those of the
// rows of a For, name elements assistive technology sees.
func TestAutomationKeys(t *testing.T) {
	view, _, _, _, _ := automationFixture()
	tt := NewTester(view, 400, 300)
	tree := tt.accessTree()
	keys := tt.e.automationKeys(tree)
	byKey := map[any]string{}
	for _, n := range tree.Nodes {
		if k, ok := keys[n.ID]; ok {
			byKey[k] = n.Label
		}
	}
	for k, label := range map[any]string{"add": "Add", "one": "Row one", "two": "Row two"} {
		if byKey[k] != label {
			t.Errorf("key %v names %q, not %q (keys %v)", k, byKey[k], label, byKey)
		}
	}
}

// TestAutomationKeysVirtualList: rows of a virtual List expose their keys
// through automationKeys without populating engine.keys, while explicit
// Element.Key overrides on a row still win.
func TestAutomationKeysVirtualList(t *testing.T) {
	items := NewSignalFunc([]string{"alpha", "beta"}, nil)
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, func(s string, r ListRow) {
			if s == "beta" {
				r.Element().Key("custom-beta")
			}
			Text("Item " + s)
		}).RowHeight(24).RowLabel(func(s string) string { return "Item " + s }).
			Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 300, 120)
	if len(tt.e.keys) != 1 {
		t.Errorf("engine.keys has %d entries, want 1 (only explicit override)", len(tt.e.keys))
	}
	tree := tt.accessTree()
	keys := tt.e.automationKeys(tree)
	byKey := map[any]string{}
	for _, n := range tree.Nodes {
		if k, ok := keys[n.ID]; ok {
			byKey[k] = n.Label
		}
	}
	for k, label := range map[any]string{"alpha": "Item alpha", "custom-beta": "Item beta"} {
		if byKey[k] != label {
			t.Errorf("key %v names %q, not %q (keys %v)", k, byKey[k], label, byKey)
		}
	}
	if _, ok := byKey["beta"]; ok {
		t.Errorf("overridden row key \"beta\" still reported in automationKeys: %v", byKey)
	}
}

// TestAutomationKeysOfPointers: a row keyed by a pointer has no key, as
// what it points to is the app's own and changes, and the row around it
// keeps its own.
func TestAutomationKeysOfPointers(t *testing.T) {
	type task struct {
		title string
		done  bool
	}
	days := NewSignalFunc([]string{"monday", "tuesday"}, nil)
	tasks := NewSignalFunc([]*task{{title: "Milk"}, {title: "Bread"}}, nil)
	link := &url.URL{Scheme: "https", Host: "mygo.dev"}
	tt := NewTester(func() {
		For(days, func(d string) string { return d }, func(d string) {
			For(tasks, func(k *task) *task { return k }, func(k *task) { Button(d + " " + k.title) })
		})
		Button("Open").Key(link)
	}, 400, 300)
	tree := tt.accessTree()
	keys := tt.e.automationKeys(tree)
	got := map[string]any{}
	for _, n := range tree.Nodes {
		if k, ok := keys[n.ID]; ok {
			got[n.Label] = k
		}
	}
	want := map[string]any{"monday Milk": "monday", "tuesday Milk": "tuesday", "Open": link}
	if !maps.Equal(got, want) {
		t.Errorf("keys by label: %v, want %v", got, want)
	}
}

// TestAutomationActions: plugins/automation's actions, which come as
// assistive technology's, press, type into, step and check elements.
func TestAutomationActions(t *testing.T) {
	view, count, name, level, dark := automationFixture()
	tt := NewTester(view, 400, 300)
	id := func(label string) uint64 {
		for _, n := range tt.accessTree().Nodes {
			if n.Label == label {
				return n.ID
			}
		}
		t.Fatalf("no element %q", label)
		return 0
	}
	act := func(label string, a platform.AccessActionKind, text string, from, to int) {
		tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: id(label), Action: a, Text: text, From: from, To: to})
	}
	act("Add", platform.AccessPress, "", 0, 0)
	act("Add", platform.AccessPress, "", 0, 0)
	if count.Peek() != 2 {
		t.Errorf("two presses counted %d", count.Peek())
	}
	act("Name", platform.AccessSetValue, "Ada", 0, 0)
	if name.Peek() != "Ada" || !tt.Focused("Name") {
		t.Errorf("set to Ada, the input holds %q, focused %v", name.Peek(), tt.Focused("Name"))
	}
	act("Name", platform.AccessSelectText, "", 1, 3)
	act("Name", platform.AccessInsertText, "l", 0, 0)
	if name.Peek() != "Al" {
		t.Errorf("da replaced by l: %q", name.Peek())
	}
	act("Name", platform.AccessSetValue, "Grace", 0, 0)
	if name.Peek() != "Grace" {
		t.Errorf("set again: %q", name.Peek())
	}
	before := level.Peek()
	act("Level", platform.AccessIncrement, "", 0, 0)
	if level.Peek() <= before {
		t.Errorf("incremented, the slider went from %v to %v", before, level.Peek())
	}
	act("Level", platform.AccessDecrement, "", 0, 0)
	if level.Peek() != before {
		t.Errorf("decremented, the slider is at %v, not %v", level.Peek(), before)
	}
	act("Dark mode", platform.AccessPress, "", 0, 0)
	if !dark.Peek() || !tt.Checked("Dark mode") {
		t.Error("pressed, the checkbox is not checked")
	}
	act("Add", platform.AccessFocus, "", 0, 0)
	if !tt.Focused("Add") {
		t.Error("focus did not move to Add")
	}
}

// automatedSurface is a surface of a size that tells whether any of it
// shows and draws what it is given nowhere.
type automatedSurface struct{ occludableSurface }

func (s *automatedSurface) Size() (float64, float64, float64)   { return 200, 100, 1 }
func (s *automatedSurface) PresentPixels([]byte, int, int, int) {}

// TestAutomationSettlesOutOfSight presses a button of a window out of
// sight whose surface draws no frame, as macOS's of a hidden window or
// behind the locked screen: the frame the press asks for, which Settle
// builds, then reads as pending no more, and the tree shows the outcome.
// Settling again builds nothing.
func TestAutomationSettlesOutOfSight(t *testing.T) {
	t.Setenv("MYGO_GPU", "0")
	s := &automatedSurface{}
	h := &windowHost{conn: &surface.Conn{Surface: s, Post: func(f func()) { f() }}}
	h.e = newEngine(h)
	count, builds := NewSignal(0), 0
	h.view = func() {
		Column().Children(func() {
			Text(func() string { builds++; return fmt.Sprintf("Count: %d", count.Get()) })
			Button("Add").OnClick(func() { count.Update(func(n int) int { return n + 1 }) })
		})
	}
	a := automated{h}
	find := func(label string) uint64 {
		tree, _ := a.AutomationTree()
		for _, n := range tree.Nodes {
			if n.Label == label {
				return n.ID
			}
		}
		return 0
	}
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	add := find("Add")
	if add == 0 || !h.shown {
		t.Fatalf("no button, or the window never showed (%v)", h.shown)
	}

	s.occluded = true
	h.event(platform.SurfaceEvent{Kind: platform.AccessAction, ID: add, Action: platform.AccessPress})
	if !a.FramePending() {
		t.Fatal("no frame pending after the press")
	}
	a.Settle()
	if count.Peek() != 1 || a.FramePending() || find("Count: 1") == 0 {
		t.Fatalf("settled: count %d, pending %v", count.Peek(), a.FramePending())
	}
	built := builds
	a.Settle()
	if builds != built {
		t.Errorf("settling again built %d more", builds-built)
	}

	// A window that shows waits for the surface to draw what it built.
	s.occluded = false
	h.event(platform.SurfaceEvent{Kind: platform.AccessAction, ID: add, Action: platform.AccessPress})
	a.Settle()
	if count.Peek() != 2 || !a.FramePending() {
		t.Fatalf("a press in a window that shows, settled: count %d, pending %v", count.Peek(), a.FramePending())
	}
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if a.FramePending() || find("Count: 2") == 0 {
		t.Errorf("after its frame: pending %v", a.FramePending())
	}
}

// TestAutomationSettlesAnimationOutOfSight starts an animation in a window
// out of sight with a press (#3696): what moves after the frame Settle
// built reads as pending, and each Settle moves it on to where the time
// puts it, so that reading the tree after it ended shows its end. Once
// it ended, nothing is pending and settling builds nothing.
func TestAutomationSettlesAnimationOutOfSight(t *testing.T) {
	t.Setenv("MYGO_GPU", "0")
	s := &automatedSurface{}
	now := time.Now()
	h := &windowHost{conn: &surface.Conn{Surface: s, Post: func(f func()) { f() }}, clock: func() time.Time { return now }}
	h.e = newEngine(h)
	open := NewSignal(false)
	var w *Animated
	builds := 0
	h.view = func() {
		w = AnimateTo(func() float32 {
			if open.Get() {
				return 200
			}
			return 0
		}, Animation{Duration: 20 * time.Millisecond})
		Column().Children(func() {
			Button("Toggle").OnClick(func() { open.Set(!open.Peek()) })
			Text(func() string { builds++; return fmt.Sprintf("Width: %.0f", w.Get()) })
		})
	}
	a := automated{h}
	find := func(label string) uint64 {
		tree, _ := a.AutomationTree()
		for _, n := range tree.Nodes {
			if n.Label == label {
				return n.ID
			}
		}
		return 0
	}
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	toggle := find("Toggle")
	if toggle == 0 {
		t.Fatal("no button")
	}
	s.occluded = true

	for i, want := range []string{"Width: 200", "Width: 0", "Width: 200"} {
		h.event(platform.SurfaceEvent{Kind: platform.AccessAction, ID: toggle, Action: platform.AccessPress})
		a.Settle()
		if !a.FramePending() {
			t.Fatalf("toggle %d: the animation it started is not pending", i)
		}
		// As plugins/automation's idle does, until it has settled, the
		// clock moving on between frames.
		wait.Until(t, "the animation to settle", func() bool {
			now = now.Add(5 * time.Millisecond)
			a.Settle()
			return !a.FramePending()
		})
		if find(want) == 0 {
			t.Fatalf("toggle %d: the tree shows width %v, want %q", i, w.Peek(), want)
		}
		built := builds
		a.Settle()
		if builds != built || a.FramePending() {
			t.Errorf("toggle %d: settled, settling again built %d more, pending %v", i, builds-built, a.FramePending())
		}
	}
}
