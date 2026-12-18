package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestTooltipAnchored: a tip shows above the middle of its element
// wherever the pointer rests on it, and below an element at the window's
// top.
func TestTooltipAnchored(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Button("Top").Tooltip("At the top")
			Column().Style(style.Height(100))
			Button("A wide button, to rest on its ends").Tooltip("Wide")
		})
	}, 400, 300)
	w := box(t, tt, "A wide button, to rest on its ends")
	var at Rect
	for i, x := range []float32{w.X + 4, w.X + w.W - 4} {
		tt.MoveTo(Point{390, 290})
		tt.Advance(time.Second)
		tt.MoveTo(Point{x, w.Y + w.H - 2})
		tt.Advance(time.Second)
		r := box(t, tt, "Wide")
		if r.Y+r.H > w.Y || absf(r.X+r.W/2-(w.X+w.W/2)) > 12 {
			t.Errorf("with the pointer at %v, the tip is at %v, not above the middle of %v", x, r, w)
		}
		if i > 0 && r != at {
			t.Errorf("the tip moved with the pointer: %v, then %v", at, r)
		}
		at = r
	}
	// No room above: below it.
	tt.MoveTo(Point{390, 290})
	tt.Advance(time.Second)
	tt.Hover("Top")
	tt.Advance(time.Second)
	b := box(t, tt, "Top")
	if r := box(t, tt, "At the top"); r.Y < b.Y+b.H {
		t.Errorf("the tip of an element at the window's top is at %v, not below %v", r, b)
	}
}

func absf(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// TestTooltipBase: TooltipBase's tip, made by its function, shows after
// the delay above its anchor, at once moving along from another tip, not
// long after the last went, and Escape hides it until the pointer leaves.
func TestTooltipBase(t *testing.T) {
	made := 0
	tt := NewTester(func() {
		Column().Style(style.Padding(80, 40), style.Gap(20), style.Align(style.Start)).Children(func() {
			save := Button("Save")
			TooltipBase(save, "Saves the file (base)", func(tip Element) {
				made++
				tip.Style(style.Padding(4))
				Text("Saves the file")
			})
			Button("Open").Tooltip("Opens a file")
		})
	}, 400, 300)
	tt.Hover("Save")
	tt.Advance(500 * time.Millisecond)
	if tt.HasText("Saves the file") || made != 0 {
		t.Fatal("the tip shows before the pointer rested 0.6 seconds")
	}
	tt.Advance(150 * time.Millisecond)
	if !tt.HasText("Saves the file") || made == 0 {
		t.Fatal("no tip once the pointer rested")
	}
	s, tip := box(t, tt, "Save"), box(t, tt, "Saves the file")
	if tip.Y+tip.H > s.Y || absf(tip.X+tip.W/2-(s.X+s.W/2)) > 0.5 {
		t.Errorf("the tip is at %v, not above the anchor %v", tip, s)
	}
	// Moving to the next one shows its tip at once.
	tt.Hover("Open")
	tt.Advance(16 * time.Millisecond)
	if !tt.HasText("Opens a file") || tt.HasText("Saves the file") {
		t.Errorf("moving along: texts %q", tt.Texts())
	}
	// Not once the tips have been gone a while.
	tt.MoveTo(Point{390, 290})
	tt.Advance(time.Second)
	tt.Hover("Save")
	tt.Advance(16 * time.Millisecond)
	if tt.HasText("Saves the file") {
		t.Error("the tip shows at once, long after the last one went")
	}
	// Escape hides it until the pointer leaves.
	tt.Advance(time.Second)
	tt.Key(0, KeyEscape)
	tt.Advance(time.Second)
	if tt.HasText("Saves the file") {
		t.Error("the tip shows after Escape")
	}
	tt.MoveTo(Point{390, 290})
	tt.Hover("Save")
	tt.Advance(time.Second)
	if !tt.HasText("Saves the file") {
		t.Error("no tip as the pointer comes back after Escape")
	}
}

// TestTooltipDelay: a Themed's TooltipDelay holds inside it, the default
// outside; the time within which the next tip shows at once is two thirds
// of the delay; a negative delay shows a tip at once.
func TestTooltipDelay(t *testing.T) {
	delay := NewSignal(200 * time.Millisecond)
	tt := NewTester(func() {
		base := *cur().Theme()
		th := NewMemo(func() *Theme {
			th := base
			th.TooltipDelay = delay.Get()
			return &th
		})
		Column().Style(style.Padding(80, 40), style.Gap(20), style.Align(style.Start)).Children(func() {
			Button("Default").Tooltip("The default delay")
			Themed(th).Style(style.Gap(20), style.Align(style.Start)).Children(func() {
				Button("Save").Tooltip("Saves the file")
				Button("Open").Tooltip("Opens a file")
			})
		})
	}, 400, 400)
	away := func() {
		tt.MoveTo(Point{390, 390})
		tt.Advance(10 * time.Second)
	}
	// A shorter delay.
	tt.Hover("Save")
	tt.Advance(150 * time.Millisecond)
	if tt.HasText("Saves the file") {
		t.Fatal("the tip shows before the pointer rested 0.2 seconds")
	}
	tt.Advance(60 * time.Millisecond)
	if !tt.HasText("Saves the file") {
		t.Fatalf("no tip once the pointer rested 0.2 seconds; texts %q", tt.Texts())
	}
	// Outside the Themed, the default 0.6 seconds.
	away()
	tt.Hover("Default")
	tt.Advance(300 * time.Millisecond)
	if tt.HasText("The default delay") {
		t.Fatal("an element outside the Themed shows its tip after 0.3 seconds")
	}
	tt.Advance(310 * time.Millisecond)
	if !tt.HasText("The default delay") {
		t.Fatalf("no tip after the default delay; texts %q", tt.Texts())
	}

	// A longer delay, and the warm time scaling with it: two thirds.
	away()
	delay.Set(1500 * time.Millisecond)
	tt.Frame()
	tt.Hover("Save")
	tt.Advance(time.Second)
	if tt.HasText("Saves the file") {
		t.Fatal("the tip shows before the pointer rested 1.5 seconds")
	}
	tt.Advance(510 * time.Millisecond)
	if !tt.HasText("Saves the file") {
		t.Fatalf("no tip once the pointer rested 1.5 seconds; texts %q", tt.Texts())
	}
	// Gone for 0.9 seconds, more than the default 0.4 but less than 1:
	// the next one shows at once.
	tt.MoveTo(Point{390, 390})
	tt.Advance(16 * time.Millisecond)
	tt.Advance(900 * time.Millisecond)
	tt.Hover("Open")
	tt.Advance(16 * time.Millisecond)
	if !tt.HasText("Opens a file") {
		t.Errorf("the next tip waits 0.9 seconds after one went; texts %q", tt.Texts())
	}
	// Gone for longer than that, it waits again.
	tt.MoveTo(Point{390, 390})
	tt.Advance(16 * time.Millisecond)
	tt.Advance(1100 * time.Millisecond)
	tt.Hover("Save")
	tt.Advance(16 * time.Millisecond)
	if tt.HasText("Saves the file") {
		t.Error("the tip shows at once 1.1 seconds after the last one went")
	}

	// A negative delay shows it at once.
	away()
	delay.Set(-1)
	tt.Frame()
	tt.Hover("Save")
	if !tt.HasText("Saves the file") {
		t.Errorf("a negative delay does not show the tip at once; texts %q", tt.Texts())
	}
}

// TestTooltipDisabled: a disabled button shows its tip and takes no click
// or focus, in a disabled Fieldset too; the keys pass it; one disabled
// with the focus shows no tip for it; AccessDisabled keeps it in the Tab
// order with its tip.
func TestTooltipDisabled(t *testing.T) {
	disabled, off, reach := NewSignal(true), NewSignal(false), NewSignal(false)
	clicks := 0
	tt := NewTester(func() {
		Column().Style(style.Padding(40), style.Gap(20), style.Align(style.Start)).Children(func() {
			Button("Open").Tooltip("Opens a file").Disabled(off.Get)
			Button("Commit").Tooltip("Stage changes to commit").
				Disabled(func() bool { return disabled.Get() && !reach.Get() }).
				AccessDisabled(reach.Get).
				OnClick(func() { clicks++ })
			Fieldset("Remote", func() {
				Button("Push").Tooltip("Nothing to push")
			}).Disabled(disabled.Get)
			Row().Style(style.Padding(8)).Tooltip("Ask for access").Children(func() {
				Button("Delete").Tooltip("Delete the branch").Disabled(true)
			})
		})
	}, 400, 400)
	tt.Hover("Commit")
	tt.Advance(500 * time.Millisecond)
	if tt.HasText("Stage changes to commit") {
		t.Fatal("the tip shows before the pointer rested")
	}
	tt.Advance(150 * time.Millisecond)
	if !tt.HasText("Stage changes to commit") {
		t.Fatalf("no tip on the disabled button; texts %q", tt.Texts())
	}
	// A press takes no click and hides the tip, as on an enabled one.
	tt.ClickAt(box(t, tt, "Commit").Center())
	tt.Advance(time.Second)
	if clicks != 0 || tt.Focused("Commit") {
		t.Fatalf("the disabled button took the click (%d) or the focus", clicks)
	}
	if tt.HasText("Stage changes to commit") {
		t.Error("the tip shows after a press")
	}
	// Inside a disabled Fieldset too.
	tt.Hover("Push")
	tt.Advance(time.Second)
	if !tt.HasText("Nothing to push") {
		t.Errorf("no tip in a disabled fieldset; texts %q", tt.Texts())
	}
	// Over elements inside one another, the innermost one's tip shows,
	// disabled or not.
	tt.Hover("Delete")
	tt.Advance(time.Second)
	if !tt.HasText("Delete the branch") || tt.HasText("Ask for access") {
		t.Errorf("a disabled element inside one with a tip; texts %q", tt.Texts())
	}
	// The keyboard passes it.
	tt.MoveTo(Point{390, 390})
	tt.Advance(time.Second)
	for i := range 3 {
		tt.Key(0, KeyTab)
		tt.Advance(time.Second)
		if tt.Focused("Commit") || tt.HasText("Stage changes to commit") {
			t.Fatalf("Tab %d reached the disabled button; texts %q", i+1, tt.Texts())
		}
	}
	if !tt.Focused("Open") {
		t.Error("Tab left the focus off Open, the one element it can reach")
	}
	// An element disabled with the focus shows no tip for it.
	off.Set(true)
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	if tt.HasText("Opens a file") {
		t.Error("an element disabled with the focus shows its tip for it")
	}
	// AccessDisabled keeps it in the Tab order, its tip showing for the
	// focus. Disabling Open took the focus from it (561f6cfed): Tab starts
	// over.
	off.Set(false)
	reach.Set(true)
	tt.Advance(time.Second)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyTab)
	tt.Advance(time.Second)
	if !tt.Focused("Commit") || !tt.HasText("Stage changes to commit") {
		t.Errorf("AccessDisabled: focus on Commit %v; texts %q", tt.Focused("Commit"), tt.Texts())
	}
	reach.Set(false)
	tt.Advance(time.Second)
	// Assistive technology reads the tip as its description, disabled.
	if n, ok := accessNodeOf(tt, "Commit"); !ok || n.Description != "Stage changes to commit" || n.States&platform.AccessDisabled == 0 {
		t.Errorf("the disabled button for assistive technology: %+v", n)
	}
}

// TestTooltipHistoryButtons: the history buttons, disabled at the
// history's ends, show their tips.
func TestTooltipHistoryButtons(t *testing.T) {
	r := NewRouter("/")
	tt := NewTester(func() {
		Row().Style(style.Padding(40), style.Align(style.Start)).Children(func() {
			BackButton(r)
			ForwardButton(r)
		})
	}, 400, 300)
	for _, label := range []string{"Back", "Forward"} {
		tt.MoveTo(Point{390, 290})
		tt.Advance(time.Second)
		if slices.Contains(shownTexts(tt), label) {
			t.Fatalf("the %s tip shows away from it; texts %q", label, tt.Texts())
		}
		tt.MoveTo(box(t, tt, label).Center())
		tt.Advance(time.Second)
		if !slices.Contains(shownTexts(tt), label) {
			t.Errorf("no tip on the disabled %s button; texts %q", label, tt.Texts())
		}
	}
}

// TestTooltipFocus: the keyboard focus shows its tip at once, above the
// element; the pointer coming later takes the tip; Escape hides the
// focus's tip until the focus leaves; a disabled element under the
// pointer shows its tip.
func TestTooltipFocus(t *testing.T) {
	disabled := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(40), style.Gap(20), style.Align(style.Start)).Children(func() {
			Button("Save").Tooltip("Saves the file").Disabled(disabled.Get)
			Button("Open").Tooltip("Opens a file")
		})
	}, 400, 300)
	tt.Key(0, KeyTab)
	if !tt.HasText("Saves the file") {
		t.Fatalf("no tip for the focus; texts %q", tt.Texts())
	}
	b := box(t, tt, "Save")
	if r := box(t, tt, "Saves the file"); r.Y+r.H > b.Y {
		t.Errorf("the tip of the focus is at %v, not above %v", r, b)
	}
	tt.Key(0, KeyTab)
	if tt.HasText("Saves the file") || !tt.HasText("Opens a file") {
		t.Errorf("after Tab: texts %q", tt.Texts())
	}
	// The pointer coming to another element later takes the tip.
	tt.Advance(time.Second)
	tt.MoveTo(b.Center())
	tt.Advance(time.Second)
	if !tt.HasText("Saves the file") || tt.HasText("Opens a file") {
		t.Errorf("the pointer after the focus: texts %q", tt.Texts())
	}
	// Escape hides the tip of the focus until the focus leaves.
	tt.MoveTo(Point{390, 290})
	tt.Advance(time.Second)
	if !tt.HasText("Opens a file") {
		t.Fatalf("the tip of the focus does not come back; texts %q", tt.Texts())
	}
	tt.Key(0, KeyEscape)
	if tt.HasText("Opens a file") {
		t.Error("the tip of the focus shows after Escape")
	}
	tt.Key(Shift, KeyTab)
	tt.Key(0, KeyTab)
	if !tt.HasText("Opens a file") {
		t.Error("no tip as the focus comes back after Escape")
	}
	// A disabled element under the pointer still shows its tip, the
	// pointer coming to it after the focus came to Open.
	disabled.Set(true)
	tt.Advance(time.Second)
	tt.MoveTo(b.Center())
	tt.Advance(time.Second)
	if !tt.HasText("Saves the file") {
		t.Errorf("a disabled element under the pointer shows no tip; texts %q", tt.Texts())
	}
}

// TestTooltipHidesWithMenu: a button's tip goes as its menu or popover
// opens, does not show while it does, nor as it closes with the pointer
// on the button, and shows again once the pointer comes back.
func TestTooltipHidesWithMenu(t *testing.T) {
	open := NewSignal(false)
	buttons := map[string]func(){
		"MenuButton": func() {
			MenuButton("More", func(m *Menu) { m.Item("Duplicate") }).Tooltip("More actions")
		},
		"PopoverMenuButton": func() {
			PopoverMenuButton("More", func(m *Menu) { m.Item("Duplicate") }).Tooltip("More actions")
		},
		"MenuBase": func() {
			m := MenuBase(open)
			m.Trigger.Label("More").Children(func() { Text("More") }).Tooltip("More actions")
			m.Popup(func(Element) { m.Item().Children(func() { Text("Duplicate") }) })
		},
		"Popover": func() {
			b := Button("More").Tooltip("More actions").OnClick(func() { open.Set(!open.Peek()) })
			Popover(b, open, func(Element) { Text("Duplicate") })
		},
		"ContextMenu": func() {
			Button("More").Tooltip("More actions").ContextMenu(func(m *Menu) { m.Item("Duplicate") })
		},
	}
	for name, button := range buttons {
		t.Run(name, func(t *testing.T) {
			open.Set(false)
			tt := NewTester(func() {
				Column().Style(style.Padding(60), style.Gap(20), style.Align(style.Start)).Children(func() {
					Button("First")
					button()
				})
			}, 400, 400)
			shows := func() bool { return tt.SystemMenu() != nil || tt.HasText("Duplicate") }
			p := box(t, tt, "More").Center()
			tt.MoveTo(p)
			tt.Advance(time.Second)
			if !tt.HasText("More actions") {
				t.Fatal("no tip over the button")
			}
			if name == "ContextMenu" {
				tt.RightClickAt(p)
			} else {
				tt.ClickAt(p)
			}
			tt.Advance(16 * time.Millisecond)
			if !shows() || tt.HasText("More actions") {
				t.Fatalf("menu shows %v; the tip shows with it %v", shows(), tt.HasText("More actions"))
			}
			// The pointer goes onto the menu, and back to the button.
			if tt.HasText("Duplicate") {
				tt.MoveTo(box(t, tt, "Duplicate").Center())
				tt.Advance(100 * time.Millisecond)
			}
			tt.MoveTo(Point{p.X + 2, p.Y})
			tt.Advance(time.Second)
			if tt.HasText("More actions") {
				t.Error("the tip shows while the menu does")
			}
			if tt.SystemMenu() != nil {
				tt.CloseMenu()
			} else {
				tt.Key(0, KeyEscape)
			}
			open.Set(false)
			tt.Advance(time.Second)
			if tt.HasText("More actions") {
				t.Error("the tip shows as the menu closes, the pointer on the button")
			}
			tt.MoveTo(Point{390, 390})
			tt.Advance(time.Second)
			tt.MoveTo(p)
			tt.Advance(time.Second)
			if !tt.HasText("More actions") {
				t.Error("no tip as the pointer comes back once the menu closed")
			}
		})
	}
}

// TestTooltipHidesWithMenuByKeys: the tip of a menu button with the focus
// goes as the keys open its menu, and stays hidden as it closes.
func TestTooltipHidesWithMenuByKeys(t *testing.T) {
	for _, drawn := range []bool{false, true} {
		tt := NewTester(func() {
			if drawn {
				Current().SetMenuPresentation(PopoverMenus)
			}
			Column().Style(style.Padding(60), style.Gap(20), style.Align(style.Start)).Children(func() {
				Button("First")
				MenuButton("More", func(m *Menu) { m.Item("Duplicate") }).Tooltip("More actions")
			})
		}, 400, 400)
		tt.Key(0, KeyTab)
		tt.Key(0, KeyTab)
		tt.Advance(16 * time.Millisecond)
		if !tt.HasText("More actions") {
			t.Fatalf("drawn %v: no tip as the focus comes to the button", drawn)
		}
		tt.Key(0, KeyDown)
		tt.Advance(16 * time.Millisecond)
		shows := tt.SystemMenu() != nil || tt.HasText("Duplicate")
		if !shows || tt.HasText("More actions") {
			t.Errorf("drawn %v: menu shows %v; the tip shows with it %v", drawn, shows, tt.HasText("More actions"))
		}
		if drawn {
			tt.Key(0, KeyEscape)
		} else {
			tt.CloseMenu()
		}
		tt.Advance(time.Second)
		if tt.HasText("More actions") {
			t.Errorf("drawn %v: the tip shows again as the menu closes", drawn)
		}
	}
}

// TestTooltipInnermost: over a button in a toolbar with a tip, the
// button's shows; beside it, the toolbar's.
func TestTooltipInnermost(t *testing.T) {
	tt := NewTester(func() {
		Row().Style(style.Padding(20)).Tooltip("The toolbar").Children(func() {
			Button("Cut").Tooltip("Cut the selection")
		})
	}, 300, 200)
	b := box(t, tt, "Cut")
	tt.MoveTo(b.Center())
	tt.Advance(time.Second)
	if !tt.HasText("Cut the selection") || tt.HasText("The toolbar") {
		t.Errorf("over the button: texts %q", tt.Texts())
	}
	tt.MoveTo(Point{b.X + b.W + 10, b.Y + b.H/2})
	tt.Advance(time.Second)
	if tt.HasText("Cut the selection") || !tt.HasText("The toolbar") {
		t.Errorf("over the toolbar: texts %q", tt.Texts())
	}
}

// TestTooltipTakesNoWheel: the wheel over a tip scrolls what is under it.
func TestTooltipTakesNoWheel(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).TrackScroll(s).Children(func() {
			Column().Style(style.Height(80), style.NoShrink(true))
			Button("Save").Tooltip("Saves the file")
			Column().Style(style.Height(1000), style.NoShrink(true))
		})
	}, 300, 300)
	// The keyboard focus shows the tip, which stays as the pointer comes
	// to it.
	tt.Key(0, KeyTab)
	if !tt.HasText("Saves the file") {
		t.Fatalf("no tip for the focus; texts %q", tt.Texts())
	}
	p := box(t, tt, "Saves the file").Center()
	tt.MoveTo(p)
	if !tt.HasText("Saves the file") {
		t.Fatalf("the tip went as the pointer came to it; texts %q", tt.Texts())
	}
	tt.Scroll(p, 0, 100)
	tt.Advance(time.Second)
	if s.Y() == 0 {
		t.Error("the wheel over the tip did not scroll the content under it")
	}
}

// TestTooltipHidesWithContextMenuBase: the tip of ContextMenuBase's
// target does not show while its menu does, as a drawn context menu's
// target's does not, though the pointer went onto the menu and came back
// to the target beside it.
func TestTooltipHidesWithContextMenuBase(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(60), style.Align(style.Start)).Children(func() {
			m := ContextMenuBase(Box().Label("Target").Tooltip("Target's tip").Style(style.Width(200), style.Height(40)), open)
			m.Popup(func(Element) { m.Item().Children(func() { Text("Duplicate") }) })
		})
	}, 400, 400)
	target := box(t, tt, "Target")
	at := Point{target.X + 100, target.Y + 20}
	tt.MoveTo(at)
	tt.Advance(time.Second)
	if !tt.HasText("Target's tip") {
		t.Fatal("no tip over the target")
	}
	tt.RightClickAt(at)
	tt.Advance(16 * time.Millisecond)
	if !tt.HasText("Duplicate") || tt.HasText("Target's tip") {
		t.Fatalf("the menu shows %v; the tip shows with it %v", tt.HasText("Duplicate"), tt.HasText("Target's tip"))
	}
	tt.MoveTo(box(t, tt, "Duplicate").Center())
	tt.Advance(100 * time.Millisecond)
	tt.MoveTo(Point{target.X + 20, target.Y + 20}) // on the target, left of the menu
	tt.Advance(time.Second)
	if !tt.HasText("Duplicate") || tt.HasText("Target's tip") {
		t.Errorf("back on the target: the menu shows %v, the target's tip %v; want the menu alone", tt.HasText("Duplicate"),
			tt.HasText("Target's tip"))
	}
}

// TestContextMenuBaseOpenedByTheAppAfterARightClickIsNotItsTargets: once
// a right-click's menu closed, the app opening the menu itself opens it
// as before, though its target has gone out of view meanwhile.
func TestContextMenuBaseOpenedByTheAppAfterARightClickIsNotItsTargets(t *testing.T) {
	open, hide := NewSignal(false), NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(60), style.Align(style.Start)).Children(func() {
			m := ContextMenuBase(Box().Label("Target").Hidden(hide.Get).Style(style.Width(200), style.Height(40)), open)
			m.Popup(func(Element) { m.Item().Children(func() { Text("Duplicate") }) })
		})
	}, 400, 400)
	target := box(t, tt, "Target")
	tt.RightClickAt(Point{target.X + 100, target.Y + 20})
	tt.Advance(16 * time.Millisecond)
	if !tt.HasText("Duplicate") {
		t.Fatal("no menu at the right-click")
	}
	tt.Key(0, KeyEscape)
	tt.Advance(time.Second)
	hide.Set(true)
	tt.Advance(16 * time.Millisecond)
	open.Set(true)
	tt.Advance(time.Second)
	if !tt.HasText("Duplicate") {
		t.Error("the menu the app opened does not show")
	}
}

// TestTooltipWarm: with a negative TooltipWarm, a Themed's around a list,
// the pointer rests on each row for the whole delay, coming from a row
// whose tip shows too, while the toolbar outside chains its tips; a
// positive one is how long after a tip the next shows at once; and the
// keyboard focus shows a tip at once whatever it is (#3780).
func TestTooltipWarm(t *testing.T) {
	warm := NewSignal(time.Duration(-1))
	tt := NewTester(func() {
		c := cur()
		Column().Style(style.Padding(80, 40), style.Gap(20), style.Align(style.Start)).Children(func() {
			Button("Back").Tooltip("Goes back")
			Button("Next").Tooltip("Goes on")
			Themed(func() *Theme {
				th := *c.Theme()
				th.TooltipWarm = warm.Get()
				return &th
			}).Style(style.Gap(20), style.Align(style.Start)).Children(func() {
				Button("One").Tooltip("Tip one")
				Button("Two").Tooltip("Tip two")
			})
		})
	}, 400, 400)
	tt.Frame()
	hover := func(name string) {
		t.Helper()
		if err := tt.Hover(name); err != nil {
			t.Fatal(err)
		}
		tt.Advance(16 * time.Millisecond)
	}
	shows := func(tip string, want bool, when string) {
		t.Helper()
		if tt.HasText(tip) != want {
			t.Errorf("%s: %q shows: %v, want %v; texts %q", when, tip, !want, want, tt.Texts())
		}
	}
	away := func(d time.Duration) {
		tt.MoveTo(Point{390, 390})
		tt.Advance(16 * time.Millisecond)
		tt.Advance(d)
	}

	// From row to row, each waits for the whole delay.
	hover("One")
	tt.Advance(600 * time.Millisecond)
	shows("Tip one", true, "One, after the delay")
	hover("Two")
	shows("Tip one", false, "from One to Two")
	shows("Tip two", false, "from One to Two")
	tt.Advance(500 * time.Millisecond)
	shows("Tip two", false, "Two, before the delay")
	tt.Advance(100 * time.Millisecond)
	shows("Tip two", true, "Two, after the delay")
	// The same right after a tip went, and coming from the toolbar.
	away(50 * time.Millisecond)
	hover("One")
	shows("Tip one", false, "One, just after a tip went")
	away(time.Second)
	hover("Back")
	tt.Advance(600 * time.Millisecond)
	shows("Goes back", true, "Back, after the delay")
	// The toolbar keeps its chain.
	hover("Next")
	shows("Goes on", true, "from Back to Next")
	hover("One")
	shows("Tip one", false, "from the toolbar to One")
	// A positive one is the time itself.
	away(10 * time.Second)
	warm.Set(2 * time.Second)
	tt.Frame()
	hover("One")
	tt.Advance(600 * time.Millisecond)
	away(1900 * time.Millisecond)
	hover("Two")
	shows("Tip two", true, "Two, 1.9 seconds after a tip went")
	away(2100 * time.Millisecond)
	hover("One")
	shows("Tip one", false, "One, 2.1 seconds after a tip went")

	// The keyboard focus shows a tip at once.
	away(10 * time.Second)
	warm.Set(-1)
	tt.Frame()
	for range 3 {
		tt.Key(0, KeyTab)
	}
	shows("Tip one", true, "One, focused")
	tt.Key(0, KeyTab)
	shows("Tip two", true, "Two, focused")
}
