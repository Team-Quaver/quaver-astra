package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

func TestSetFocusReentrancy(t *testing.T) {
	t.Run("OnFocus(true) redirecting to another control keeps FocusWithin, FocusBind, and OnFocusLeave consistent", func(t *testing.T) {
		bound := NewSignal("")
		var groupA, groupB, groupC, a, b, c Element
		var events []string
		leftA := 0
		var aFocused, cFocused, inA, inB, inC bool

		tt := NewTester(func() {
			Column().Children(func() {
				groupA = Box().OnFocusLeave(func() { leftA++ }).Children(func() {
					a = Button("A").FocusBind(bound, "A").OnFocus(func(in bool) {
						if in {
							events = append(events, "A:in")
						} else {
							events = append(events, "A:out")
						}
					})
				})
				groupB = Box().Children(func() {
					b = Button("B").FocusBind(bound, "B").OnFocus(func(in bool) {
						if in {
							events = append(events, "B:in")
							c.Focus()
						} else {
							events = append(events, "B:out")
						}
					})
				})
				groupC = Box().Children(func() {
					c = Button("C").FocusBind(bound, "C").OnFocus(func(in bool) {
						if in {
							events = append(events, "C:in")
						} else {
							events = append(events, "C:out")
						}
					})
				})
				Effect(func() {
					aFocused, cFocused = a.Focused(), c.Focused()
					inA, inB, inC = groupA.FocusWithin(), groupB.FocusWithin(), groupC.FocusWithin()
				})
			})
		}, 300, 200)
		defer tt.Close()

		a.Focus()
		tt.Frame()
		events = nil

		tt.Key(0, KeyTab)
		tt.Frame()

		if tt.e.focused != c.id {
			t.Fatalf("focused = %d, want C (%d)", tt.e.focused, c.id)
		}
		if tt.e.n(b.id).state&stateFocused != 0 {
			t.Fatalf("B still has stateFocused set after redirecting to C")
		}
		if tt.e.n(c.id).state&stateFocused == 0 {
			t.Fatalf("C missing stateFocused")
		}
		if tt.e.n(groupB.id).state&stateFocusWithin != 0 || tt.e.n(groupC.id).state&stateFocusWithin == 0 {
			t.Fatalf("stateFocusWithin: groupA=%v groupB=%v groupC=%v, want false false true",
				tt.e.n(groupA.id).state&stateFocusWithin != 0,
				tt.e.n(groupB.id).state&stateFocusWithin != 0,
				tt.e.n(groupC.id).state&stateFocusWithin != 0)
		}
		if got := bound.Peek(); got != "C" {
			t.Fatalf("FocusBind = %q, want %q", got, "C")
		}
		if leftA != 1 {
			t.Fatalf("groupA OnFocusLeave count = %d, want 1", leftA)
		}
		if aFocused || !cFocused || inA || inB || !inC {
			t.Fatalf("reactive focus state: aFocused=%v cFocused=%v inA=%v inB=%v inC=%v, want false true false false true",
				aFocused, cFocused, inA, inB, inC)
		}
		wantEvents := []string{"A:out", "B:in", "B:out", "C:in"}
		if !slices.Equal(events, wantEvents) {
			t.Fatalf("events = %v, want %v", events, wantEvents)
		}
	})

	t.Run("OnFocus(false) redirecting to another control does not leave dual focus rings or trigger target OnFocus/onTabIn", func(t *testing.T) {
		bound := NewSignal("")
		bVal := NewSignal("keep")
		var groupA, groupB, groupC, a, c Element
		var b *TextInputElement
		var events []string
		leftA := 0
		redirect := false

		tt := NewTester(func() {
			Column().Children(func() {
				groupA = Box().OnFocusLeave(func() { leftA++ }).Children(func() {
					a = Button("A").FocusBind(bound, "A").OnFocus(func(in bool) {
						if in {
							events = append(events, "A:in")
						} else {
							events = append(events, "A:out")
							if redirect {
								redirect = false
								c.Focus()
							}
						}
					})
				})
				groupB = Box().Children(func() {
					b = TextInput(bVal)
					b.Label("B").Style(style.Width(120)).FocusBind(bound, "B").OnFocus(func(in bool) {
						if in {
							events = append(events, "B:in")
						} else {
							events = append(events, "B:out")
						}
					})
				})
				groupC = Box().Children(func() {
					c = Button("C").FocusBind(bound, "C").OnFocus(func(in bool) {
						if in {
							events = append(events, "C:in")
						} else {
							events = append(events, "C:out")
						}
					})
				})
			})
		}, 300, 200)
		defer tt.Close()

		a.Focus()
		tt.Frame()
		// Put B's caret collapsed at end; Tab redirected away from B must not run B's onTabIn selectAll.
		b.ed.anchor, b.ed.caret = b.ed.n(), b.ed.n()
		events = nil
		redirect = true

		tt.Key(0, KeyTab)
		tt.Frame()

		if tt.e.focused != c.id {
			t.Fatalf("focused = %d, want C (%d)", tt.e.focused, c.id)
		}
		if tt.e.n(b.id).state&stateFocused != 0 {
			t.Fatalf("B has stuck stateFocused (dual focus ring) while C is focused")
		}
		if tt.e.n(c.id).state&stateFocused == 0 {
			t.Fatalf("C missing stateFocused")
		}
		if tt.e.n(groupA.id).state&stateFocusWithin != 0 || tt.e.n(groupB.id).state&stateFocusWithin != 0 || tt.e.n(groupC.id).state&stateFocusWithin == 0 {
			t.Fatalf("stateFocusWithin: groupA=%v groupB=%v groupC=%v, want false false true",
				tt.e.n(groupA.id).state&stateFocusWithin != 0,
				tt.e.n(groupB.id).state&stateFocusWithin != 0,
				tt.e.n(groupC.id).state&stateFocusWithin != 0)
		}
		if got := bound.Peek(); got != "C" {
			t.Fatalf("FocusBind = %q, want %q", got, "C")
		}
		if leftA != 1 {
			t.Fatalf("groupA OnFocusLeave count = %d, want 1", leftA)
		}
		wantEvents := []string{"A:out", "C:in"}
		if !slices.Equal(events, wantEvents) {
			t.Fatalf("events = %v, want %v", events, wantEvents)
		}
		if b.ed.anchor != b.ed.caret {
			t.Fatalf("unfocused B had onTabIn selectAll run: anchor=%d caret=%d", b.ed.anchor, b.ed.caret)
		}

		// Clearing focus leaves no node with stateFocused.
		tt.e.setFocus(0, false)
		tt.Frame()
		if tt.e.n(a.id).state&stateFocused != 0 || tt.e.n(b.id).state&stateFocused != 0 || tt.e.n(c.id).state&stateFocused != 0 {
			t.Fatalf("stale stateFocused after blur: A=%v B=%v C=%v",
				tt.e.n(a.id).state&stateFocused != 0,
				tt.e.n(b.id).state&stateFocused != 0,
				tt.e.n(c.id).state&stateFocused != 0)
		}
	})

	t.Run("OnFocus(false) refocusing old control keeps focus on old control cleanly", func(t *testing.T) {
		bound := NewSignal("")
		var groupA, groupB, a, b Element
		var events []string
		leftA := 0
		keepA := false

		tt := NewTester(func() {
			Column().Children(func() {
				groupA = Box().OnFocusLeave(func() { leftA++ }).Children(func() {
					a = Button("A").FocusBind(bound, "A").OnFocus(func(in bool) {
						if in {
							events = append(events, "A:in")
						} else {
							events = append(events, "A:out")
							if keepA {
								keepA = false
								a.Focus()
							}
						}
					})
				})
				groupB = Box().Children(func() {
					b = Button("B").FocusBind(bound, "B").OnFocus(func(in bool) {
						if in {
							events = append(events, "B:in")
						} else {
							events = append(events, "B:out")
						}
					})
				})
			})
		}, 300, 200)
		defer tt.Close()

		a.Focus()
		tt.Frame()
		events = nil
		keepA = true

		tt.Key(0, KeyTab)
		tt.Frame()

		if tt.e.focused != a.id {
			t.Fatalf("focused = %d, want A (%d)", tt.e.focused, a.id)
		}
		if tt.e.n(a.id).state&stateFocused == 0 || tt.e.n(b.id).state&stateFocused != 0 {
			t.Fatalf("stateFocused: A=%v B=%v, want true false",
				tt.e.n(a.id).state&stateFocused != 0,
				tt.e.n(b.id).state&stateFocused != 0)
		}
		if tt.e.n(groupA.id).state&stateFocusWithin == 0 || tt.e.n(groupB.id).state&stateFocusWithin != 0 {
			t.Fatalf("stateFocusWithin: groupA=%v groupB=%v, want true false",
				tt.e.n(groupA.id).state&stateFocusWithin != 0,
				tt.e.n(groupB.id).state&stateFocusWithin != 0)
		}
		if got := bound.Peek(); got != "A" {
			t.Fatalf("FocusBind = %q, want %q", got, "A")
		}
		if leftA != 0 {
			t.Fatalf("groupA OnFocusLeave count = %d, want 0", leftA)
		}
		wantEvents := []string{"A:out", "A:in"}
		if !slices.Equal(events, wantEvents) {
			t.Fatalf("events = %v, want %v", events, wantEvents)
		}
	})

	for _, mode := range []string{"disable", "hide", "remove"} {
		t.Run("OnFocus(false) "+mode+"s target before it enters focus", func(t *testing.T) {
			bound := NewSignal("")
			dis := NewSignal(false)
			hid := NewSignal(false)
			showB := NewSignal(true)
			var groupA, a, b Element
			var bEvents []bool
			leftA := 0
			armed := false

			tt := NewTester(func() {
				Column().Children(func() {
					groupA = Box().OnFocusLeave(func() { leftA++ }).Children(func() {
						a = Button("A").FocusBind(bound, "A").OnFocus(func(in bool) {
							if !in && armed {
								armed = false
								switch mode {
								case "disable":
									dis.Set(true)
								case "hide":
									hid.Set(true)
								case "remove":
									showB.Set(false)
								}
							}
						})
					})
					Show(showB.Get, func() {
						b = Button("B").Disabled(dis).Hidden(hid).FocusBind(bound, "B").OnFocus(func(in bool) {
							bEvents = append(bEvents, in)
						})
					})
				})
			}, 300, 200)
			defer tt.Close()

			a.Focus()
			tt.Frame()
			bEvents = nil
			armed = true

			tt.Key(0, KeyTab)
			tt.Frame()

			if tt.e.focused != 0 {
				t.Fatalf("%s: focused = %d, want 0", mode, tt.e.focused)
			}
			if len(bEvents) != 0 {
				t.Fatalf("%s: target B received OnFocus events %v, want none", mode, bEvents)
			}
			if mode != "remove" && tt.e.n(b.id).state&stateFocused != 0 {
				t.Fatalf("%s: target B has stateFocused set while %sd", mode, mode)
			}
			if tt.e.n(groupA.id).state&stateFocusWithin != 0 {
				t.Fatalf("%s: groupA still has stateFocusWithin", mode)
			}
			if got := bound.Peek(); got != "" {
				t.Fatalf("%s: FocusBind = %q, want empty", mode, got)
			}
			if leftA != 1 {
				t.Fatalf("%s: groupA OnFocusLeave count = %d, want 1", mode, leftA)
			}
		})
	}

	t.Run("OnFocus(true) removing itself clears focus and updates FocusWithin, FocusBind, and OnFocusLeave immediately", func(t *testing.T) {
		bound := NewSignal("")
		showB := NewSignal(true)
		var groupA, groupB, a, b Element
		leftA := 0

		tt := NewTester(func() {
			Column().Children(func() {
				groupA = Box().OnFocusLeave(func() { leftA++ }).Children(func() {
					a = Button("A").FocusBind(bound, "A")
				})
				groupB = Box().Children(func() {
					Show(showB.Get, func() {
						b = Button("B").FocusBind(bound, "B").OnFocus(func(in bool) {
							if in {
								showB.Set(false)
							}
						})
					})
				})
			})
		}, 300, 200)
		defer tt.Close()

		a.Focus()
		tt.Frame()

		b.Focus()
		if tt.e.focused != 0 {
			t.Fatalf("focused immediately after self-remove = %d, want 0", tt.e.focused)
		}
		if tt.e.n(groupA.id).state&stateFocusWithin != 0 || tt.e.n(groupB.id).state&stateFocusWithin != 0 {
			t.Fatalf("stateFocusWithin immediately after self-remove: groupA=%v groupB=%v, want false false",
				tt.e.n(groupA.id).state&stateFocusWithin != 0,
				tt.e.n(groupB.id).state&stateFocusWithin != 0)
		}
		if got := bound.Peek(); got != "" {
			t.Fatalf("FocusBind immediately after self-remove = %q, want empty", got)
		}
		if leftA != 1 {
			t.Fatalf("groupA OnFocusLeave immediately after self-remove = %d, want 1", leftA)
		}
		tt.Frame()
		if tt.e.focused != 0 || bound.Peek() != "" || leftA != 1 {
			t.Fatalf("after frame: focused=%d FocusBind=%q leftA=%d", tt.e.focused, bound.Peek(), leftA)
		}
	})

	t.Run("OnFocusLeave redirecting to another control does not recurse or clobber FocusBind", func(t *testing.T) {
		bound := NewSignal("")
		var a, b, c Element
		leftA := 0
		redirect := false

		tt := NewTester(func() {
			Column().Children(func() {
				Box().OnFocusLeave(func() {
					leftA++
					if redirect {
						redirect = false
						c.Focus()
					}
				}).Children(func() {
					a = Button("A").FocusBind(bound, "A")
				})
				b = Button("B").FocusBind(bound, "B")
				c = Button("C").FocusBind(bound, "C")
			})
		}, 300, 200)
		defer tt.Close()

		a.Focus()
		tt.Frame()
		redirect = true

		tt.Key(0, KeyTab)
		tt.Frame()

		if tt.e.focused != c.id {
			t.Fatalf("focused = %d, want C (%d)", tt.e.focused, c.id)
		}
		if tt.e.n(b.id).state&stateFocused != 0 || tt.e.n(c.id).state&stateFocused == 0 {
			t.Fatalf("stateFocused: B=%v C=%v, want false true",
				tt.e.n(b.id).state&stateFocused != 0,
				tt.e.n(c.id).state&stateFocused != 0)
		}
		if got := bound.Peek(); got != "C" {
			t.Fatalf("FocusBind = %q, want %q", got, "C")
		}
		if leftA != 1 {
			t.Fatalf("OnFocusLeave count = %d, want 1", leftA)
		}
	})

	t.Run("text input blur IME commit OnChange redirecting focus keeps state clean", func(t *testing.T) {
		val := NewSignal("")
		bound := NewSignal("")
		var a *TextInputElement
		var b, c Element
		var aBlurs, bEvents int
		redirect := false

		tt := NewTester(func() {
			Column().Children(func() {
				a = TextInput(val).OnChange(func() {
					if redirect {
						redirect = false
						c.Focus()
					}
				})
				a.Label("A").Style(style.Width(120)).FocusBind(bound, "A").OnFocus(func(in bool) {
					if !in {
						aBlurs++
					}
				})
				b = Button("B").FocusBind(bound, "B").OnFocus(func(bool) { bEvents++ })
				c = Button("C").FocusBind(bound, "C")
			})
		}, 300, 200)
		defer tt.Close()

		a.Focus()
		tt.Frame()
		tt.Compose("中", 1)
		tt.Frame()
		redirect = true

		b.Focus()
		tt.Frame()

		if val.Peek() != "中" {
			t.Fatalf("committed value = %q, want %q", val.Peek(), "中")
		}
		if tt.e.focused != c.id {
			t.Fatalf("focused = %d, want C (%d)", tt.e.focused, c.id)
		}
		if tt.e.n(a.id).state&stateFocused != 0 || tt.e.n(b.id).state&stateFocused != 0 || tt.e.n(c.id).state&stateFocused == 0 {
			t.Fatalf("stateFocused: A=%v B=%v C=%v, want false false true",
				tt.e.n(a.id).state&stateFocused != 0,
				tt.e.n(b.id).state&stateFocused != 0,
				tt.e.n(c.id).state&stateFocused != 0)
		}
		if aBlurs != 1 {
			t.Fatalf("A OnFocus(false) count = %d, want 1", aBlurs)
		}
		if bEvents != 0 {
			t.Fatalf("B OnFocus count = %d, want 0", bEvents)
		}
		if got := bound.Peek(); got != "C" {
			t.Fatalf("FocusBind = %q, want %q", got, "C")
		}
	})
}
