package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// popoverApp is a view with a button toggling a popover, and others
// around it.
func popoverApp(open *Signal[bool], clicks *[]string) func() {
	return func() {
		Column().Style(style.Padding(20), style.Gap(10), style.Align(style.Start)).Children(func() {
			Row().Style(style.Gap(200)).Children(func() {
				more := Button("More").OnClick(func() { open.Set(!open.Peek()) })
				Popover(more, open, func(panel Element) {
					Button("Rename").OnClick(func() { *clicks = append(*clicks, "rename"); open.Set(false) })
					Button("Duplicate").OnClick(func() { *clicks = append(*clicks, "duplicate") })
				})
				Button("Other").OnClick(func() { *clicks = append(*clicks, "other") })
			})
			for i := range 20 {
				Text("line " + string(rune('a'+i)))
			}
		})
	}
}

func TestPopover(t *testing.T) {
	open := NewSignal(false)
	var clicks []string
	tt := NewTester(popoverApp(open, &clicks), 400, 600)
	if tt.HasText("Rename") {
		t.Fatal("the popover shows before it opens")
	}
	tt.Click("More")
	if !open.Peek() || !tt.HasText("Rename") {
		t.Fatalf("the popover did not open: texts %q", tt.Texts())
	}
	more, rename := box(t, tt, "More"), box(t, tt, "Rename")
	if rename.Y < more.Y+more.H {
		t.Errorf("Rename at %v, not below More at %v", rename, more)
	}
	// A click in the popover is the popover's.
	tt.Click("Duplicate")
	if !slices.Equal(clicks, []string{"duplicate"}) || !open.Peek() {
		t.Errorf("clicks %q, open %v", clicks, open.Peek())
	}
	// The anchor toggles it.
	tt.Click("More")
	if open.Peek() || tt.HasText("Rename") {
		t.Error("a click on the anchor left the popover open")
	}
	// A press outside closes it and goes on.
	tt.Click("More")
	tt.Click("Other")
	if open.Peek() || !slices.Equal(clicks, []string{"duplicate", "other"}) {
		t.Errorf("a click outside: open %v, clicks %q", open.Peek(), clicks)
	}
	// Escape closes it.
	tt.Click("More")
	tt.Key(0, KeyEscape)
	if open.Peek() {
		t.Error("Escape left the popover open")
	}
}

func TestPopoverOnlyMakesItsNodes(t *testing.T) {
	open := NewSignal(false)
	var clicks []string
	tt := NewTester(popoverApp(open, &clicks), 400, 600)
	before := tt.Stats()
	open.Set(true)
	tt.Frame()
	d := diff(tt.Stats(), before)
	// The panel, two buttons and their texts.
	if d.Made != 5 {
		t.Errorf("opening the popover made %d nodes, want 5", d.Made)
	}
	// Its nodes measure at the room the window has, then at their width.
	if d.Measured > 2*d.Made+1 || d.Arranged > 3 {
		t.Errorf("opening the popover laid out the view: %+v", d)
	}
	if d.Painted > 5 {
		t.Errorf("opening the popover painted %d nodes, want its own", d.Painted)
	}
	tt.Advance(time.Second)
	before = tt.Stats()
	open.Set(false)
	tt.Frame()
	// It fades out, painting its own nodes and laying out none.
	if d := diff(tt.Stats(), before); d.Measured != 0 || d.Arranged != 0 || d.Painted > 5 {
		t.Errorf("closing the popover laid out or painted: %+v", d)
	}
	tt.Advance(time.Second)
	if d := diff(tt.Stats(), before); d.Measured != 0 || d.Arranged != 0 || d.Painted > 5*d.Frames {
		t.Errorf("the popover going laid out or painted: %+v", d)
	}
	if tt.Animating() || len(tt.e.layers) != 0 {
		t.Errorf("the popover's fade stays: animating %v, %d layers", tt.Animating(), len(tt.e.layers))
	}
}

func TestPopoverFlips(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill), style.Justify(style.End), style.Align(style.End)).Children(func() {
			b := Button("Anchor")
			Popover(b, open, func(panel Element) {
				panel.Style(style.Width(200), style.Height(100)).Label("Panel")
				Text("In the panel")
			})
		})
	}, 300, 300)
	a, p := box(t, tt, "Anchor"), box(t, tt, "Panel")
	if p.Y > a.Y {
		t.Errorf("panel at %v, below the anchor at %v at the window's bottom", p, a)
	}
	if p.X+200 > 300-layerMargin+0.5 {
		t.Errorf("panel at %v leaves the window", p)
	}
}

func TestPopoverTabAndFocusReturn(t *testing.T) {
	open := NewSignal(false)
	var clicks []string
	tt := NewTester(popoverApp(open, &clicks), 400, 600)
	tt.Key(0, KeyTab)
	if !tt.Focused("More") {
		t.Fatal("Tab did not focus More")
	}
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyTab)
	if !tt.Focused("Rename") {
		t.Fatal("Tab after the anchor did not go into the popover")
	}
	tt.Key(0, KeyEscape)
	if !tt.Focused("More") {
		t.Error("the focus did not go back to the anchor")
	}
}

// TestPopoverOnARichTextLinkTab: Tab reaches a popover anchored on a link
// of a RichText, after the paragraph's links, as one anchored on a button
// after the button, and goes on inside it, though every run is a hidden
// node.
func TestPopoverOnARichTextLinkTab(t *testing.T) {
	labels := []string{"Before", "the guide", "undo", "Rename", "Duplicate", "After"}
	tt := NewTester(func() {
		Column().Children(func() {
			Button("Before")
			var guide Element
			RichText(func() {
				Text("Read ")
				guide = Link("the guide", "https://example.com/guide")
				Text(" or ")
				Text("undo").OnClick(func() {})
			})
			Popover(guide, NewSignal(true), func(panel Element) {
				Button("Rename")
				Button("Duplicate")
			})
			Button("After")
		})
	}, 400, 300)
	tt.Focus("Before")
	if got := tabs(tt, 0, 5, labels...); !slices.Equal(got, labels[1:]) {
		t.Fatalf("Tab went %q", got)
	}
	if got := tabs(tt, Shift, 5, labels...); !slices.Equal(got, []string{"Duplicate", "Rename", "undo", "the guide", "Before"}) {
		t.Errorf("Shift+Tab went %q", got)
	}
}

// TestPopoverOnANestedRichTextLinkTab: Tab reaches a popover anchored on a
// link of a RichText inside another too, and an element in that one, which
// takes no focus as it is in a run, does not hold Tab where it is.
func TestPopoverOnANestedRichTextLinkTab(t *testing.T) {
	labels := []string{"Before", "Inline", "the notes", "Copy", "After"}
	tt := NewTester(func() {
		Column().Children(func() {
			Button("Before")
			var notes Element
			RichText(func() {
				Text("See ")
				RichText(func() {
					Button("Inline")
					notes = Link("the notes", "https://example.com/notes")
				})
			})
			Popover(notes, NewSignal(true), func(panel Element) {
				Button("Copy")
			})
			Button("After")
		})
	}, 400, 300)
	tt.Focus("Before")
	if got := tabs(tt, 0, 3, labels...); !slices.Equal(got, []string{"the notes", "Copy", "After"}) {
		t.Fatalf("Tab went %q", got)
	}
	if got := tabs(tt, Shift, 3, labels...); !slices.Equal(got, []string{"Copy", "the notes", "Before"}) {
		t.Errorf("Shift+Tab went %q", got)
	}
}

func TestDialog(t *testing.T) {
	open := NewSignal(false)
	var got []string
	tt := NewTester(func() {
		Shortcut(0, KeyN, func() { got = append(got, "n") })
		Column().Children(func() {
			Button("Open").OnClick(func() { open.Set(true) })
			Button("Behind").OnClick(func() { got = append(got, "behind") })
		})
		Dialog(open, func(panel Element) {
			Text("Rename")
			Button("One")
			Button("Two")
		})
	}, 400, 400)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyEnter)
	if !open.Peek() || !tt.Focused("One") {
		t.Fatalf("the dialog did not open with the focus in it: open %v", open.Peek())
	}
	tt.Key(0, KeyTab)
	tt.Key(0, KeyTab)
	if !tt.Focused("One") {
		t.Error("Tab left the dialog")
	}
	tt.Key(0, KeyN)
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "Behind" {
			t.Error("assistive technology sees behind the dialog")
		}
	}
	// A click behind is the backdrop's, which closes the dialog: Click
	// says the backdrop covers it.
	if err := tt.Click("Behind"); err == nil {
		t.Error("Click clicked a button the dialog's backdrop covers")
	}
	tt.ClickAt(box(t, tt, "Behind").Center())
	if len(got) != 0 || open.Peek() {
		t.Errorf("behind the dialog: %q, open %v", got, open.Peek())
	}
	if !tt.Focused("Open") {
		t.Error("the focus did not go back to Open")
	}
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyEscape)
	if open.Peek() {
		t.Error("Escape left the dialog open")
	}
	tt.Key(0, KeyN)
	if !slices.Equal(got, []string{"n"}) {
		t.Errorf("got %q after the dialog closed", got)
	}
}

// A Dialog's panel is at most 560 DIPs wide, but for a width the app
// gives it that is not one of its content, and a maximum the app gives
// it holds over that width.
func TestDialogPanelTakesTheAppsWidth(t *testing.T) {
	long := "A long line of text that would take the whole window, were the panel not bounded by its maximum width."
	for _, c := range []struct {
		name  string
		attrs []style.Attr
		want  float32
	}{
		{"default", nil, 560},
		{"wider", []style.Attr{style.Width(960), style.Height(600)}, 960},
		{"narrower", []style.Attr{style.Width(400)}, 400},
		{"auto", []style.Attr{style.Width(style.Auto)}, 560},
		{"max-content", []style.Attr{style.Width(style.MaxContent)}, 560},
		{"app's maximum", []style.Attr{style.Width(960), style.MaxWidth(700)}, 700},
	} {
		t.Run(c.name, func(t *testing.T) {
			open := NewSignal(true)
			tt := NewTester(func() {
				Dialog(open, func(panel Element) {
					panel.Label("panel").Style(c.attrs...)
					Text(long)
				})
			}, 1120, 760)
			if w := box(t, tt, "panel").W; w != c.want {
				t.Errorf("the panel is %v wide, want %v", w, c.want)
			}
		})
	}
}

// A Dialog's panel stays inside a narrow window, whatever the theme's
// Spacing, which scales its least width, and follows both as they change;
// a MinWidth the app gives it holds.
func TestDialogPanelFitsNarrowWindow(t *testing.T) {
	var c *Context
	open, least := NewSignal(true), NewSignal(false)
	tt := NewTester(func() {
		c = Current()
		Dialog(open, func(panel Element) {
			panel.Label("panel").Style(style.When(least.Get, style.MinWidth(120)))
			Text("Hello")
		})
	}, 1000, 600)
	defer tt.Close()
	for _, tc := range []struct{ spacing, window, want float32 }{
		{4, 1000, 280}, {4, 328, 280}, {4, 300, 252},
		{5, 1000, 350}, {5, 320, 260},
		{8, 1000, 560}, {8, 400, 304}, {4, 400, 280},
	} {
		theme := *LightTheme()
		theme.Spacing = tc.spacing
		c.SetTheme(&theme)
		tt.Resize(tc.window, 600)
		tt.Frame()
		if b := box(t, tt, "panel"); b.W != tc.want || b.X != (tc.window-tc.want)/2 {
			t.Errorf("Spacing %v, a window %v wide: the panel is %v wide at %v, want %v, centered", tc.spacing, tc.window, b.W, b.X, tc.want)
		}
	}
	least.Set(true)
	tt.Frame()
	if b := box(t, tt, "panel"); b.W != 120 {
		t.Errorf("the panel is %v wide, want the app's least width, 120", b.W)
	}
}

// A widget's own MaxHeight gives way to a height the app sets, as its
// MaxWidth does to a width.
func TestWidgetMaxHeightGivesWayToTheAppsHeight(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Box().Label("bounded").BaseStyle(style.MaxHeight(100)).Style(style.Width(50), style.Height(200))
		})
	}, 400, 400)
	if h := box(t, tt, "bounded").H; h != 200 {
		t.Errorf("the box is %v high, want the app's 200 over its own MaxHeight(100)", h)
	}
}

func TestAlertDialog(t *testing.T) {
	open := NewSignal(true)
	var got []string
	tt := NewTester(func() {
		AlertDialog(open, "Delete?", "You can't undo this.",
			AlertButton{Label: "Cancel", OnClick: func() { got = append(got, "cancel") }},
			AlertButton{Label: "Delete", Destructive: true, OnClick: func() { got = append(got, "delete") }})
	}, 500, 400)
	if !tt.Focused("Cancel") {
		t.Error("the default button has no focus")
	}
	tt.ClickAt(Point{5, 5})
	if !open.Peek() {
		t.Fatal("a click outside closed the alert")
	}
	tt.Click("Delete")
	if open.Peek() || !slices.Equal(got, []string{"delete"}) {
		t.Errorf("open %v, got %q", open.Peek(), got)
	}
	open.Set(true)
	tt.Frame()
	tt.Key(0, KeyEnter)
	if open.Peek() || !slices.Equal(got, []string{"delete", "cancel"}) {
		t.Errorf("Enter: open %v, got %q", open.Peek(), got)
	}
}

func TestTooltip(t *testing.T) {
	tt := NewTester(func() {
		Row().Style(style.Padding(60, 20), style.Align(style.Start)).Children(func() {
			Button("Save").Tooltip("Saves the file")
			Button("Open").Tooltip("Opens a file")
			Button("Plain")
		})
	}, 400, 300)
	tt.Hover("Save")
	tt.Advance(300 * time.Millisecond)
	if tt.HasText("Saves the file") {
		t.Fatal("the tip shows before the delay")
	}
	tt.Advance(300 * time.Millisecond)
	if !tt.HasText("Saves the file") {
		t.Fatalf("no tip after the delay: %q", tt.Texts())
	}
	s, tip := box(t, tt, "Save"), box(t, tt, "Saves the file")
	if tip.Y+tip.H > s.Y {
		t.Errorf("tip at %v, not above the button at %v", tip, s)
	}
	// Along the row, the next shows at once.
	tt.Hover("Open")
	if tt.HasText("Saves the file") || !tt.HasText("Opens a file") {
		t.Errorf("moving along: %q", tt.Texts())
	}
	// A press hides it until the pointer leaves.
	tt.Click("Open")
	tt.Advance(time.Second)
	if tt.HasText("Opens a file") {
		t.Error("the tip shows after a click")
	}
	tt.Hover("Plain")
	tt.Advance(time.Second)
	tt.Hover("Open")
	tt.Advance(100 * time.Millisecond)
	if tt.HasText("Opens a file") {
		t.Error("the tip shows at once long after the last went")
	}
	tt.Advance(600 * time.Millisecond)
	if !tt.HasText("Opens a file") {
		t.Error("no tip after leaving and coming back")
	}
	tt.Key(0, KeyEscape)
	if tt.HasText("Opens a file") {
		t.Error("Escape left the tip")
	}
	// The keyboard shows it at once.
	tt.Hover("Plain")
	tt.Focus("Save")
	if !tt.HasText("Saves the file") {
		t.Error("the keyboard focus shows no tip")
	}
}

// A tip whose element the pointer left before the delay was over does
// not show.
func TestTooltipLeftBeforeDelay(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Padding(40), style.Align(style.Start)).Children(func() {
			Button("Drawn menus").Tooltip("Draw every menu in the window")
		})
	}, 400, 200)
	if err := tt.Hover("Drawn menus"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(tooltipDelay / 3)
	tt.MoveTo(Point{5, 190})
	tt.Advance(tooltipDelay * 3)
	if tt.HasText("Draw every menu in the window") {
		t.Error("the tip showed after the pointer left its button")
	}
}

func TestTooltipInnermostAndDisabled(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Padding(60, 20), style.Align(style.Start)).Tooltip("Outer tip").Children(func() {
			Button("Commit").Disabled(true).Tooltip("Stage changes to commit them")
			Text("plain text")
		})
	}, 400, 300)
	tt.Hover("Commit")
	tt.Advance(time.Second)
	if !tt.HasText("Stage changes to commit them") || tt.HasText("Outer tip") {
		t.Errorf("over a disabled button in an element with a tip: %q", tt.Texts())
	}
	tt.Click("Commit")
	if tt.HasText("Stage changes to commit them") {
		t.Error("a press left the tip")
	}
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "Commit" && n.Role == RoleButton && n.Description != "Stage changes to commit them" {
			t.Errorf("Commit's description is %q", n.Description)
		}
	}
}

func TestTooltipThemeDelayAndBudget(t *testing.T) {
	tt := NewTester(func() {
		c := cur()
		th := *c.Theme()
		th.TooltipDelay = 200 * time.Millisecond
		c.SetTheme(&th)
		Column().Style(style.Padding(60, 20), style.Align(style.Start)).Children(func() {
			for i := range 100 {
				Button("b" + string(rune('a'+i%26)) + string(rune('a'+i/26)))
			}
			Button("Save").Tooltip("Saves the file")
		})
	}, 400, 4000)
	tt.Hover("Save")
	tt.Advance(150 * time.Millisecond)
	if tt.HasText("Saves the file") {
		t.Fatal("the tip shows before the theme's delay")
	}
	before := tt.Stats()
	tt.Advance(60 * time.Millisecond)
	if !tt.HasText("Saves the file") {
		t.Fatal("no tip after the theme's delay")
	}
	d := diff(tt.Stats(), before)
	if d.Made != 2 || d.Arranged > 1 || d.Painted > 2*d.Frames {
		t.Errorf("showing a tip: %+v, want its two nodes alone made, laid out and painted, a frame each refresh as it fades in", d)
	}
}

func TestDialogClosesOnEscapeOverAShownTooltip(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(40)).Children(func() {
			Button("row").Tooltip("A row's tooltip")
		})
		Dialog(open, func(panel Element) {
			Text("A dialog")
			TextInput(NewSignal("")).Placeholder("Field")
		})
	}, 640, 480)
	tt.Hover("row")
	tt.Advance(2 * time.Second)
	if !tt.HasText("A row's tooltip") {
		t.Fatal("no tooltip before the dialog")
	}
	open.Set(true)
	tt.Frame()
	tt.Frame()
	if tt.HasText("A row's tooltip") {
		t.Error("the tip of what the dialog covers stays")
	}
	wantFocus(t, tt, "Field")
	tt.Key(0, KeyEscape)
	if open.Peek() {
		t.Error("Escape left the dialog open")
	}
}

// TestListInDialogFollowsItems changes the items of a list of a fixed
// height in a dialog, from an effect: the rows of the new items show.
func TestListInDialogFollowsItems(t *testing.T) {
	q := NewSignal("")
	open := NewSignal(true)
	tt := NewTester(func() {
		Dialog(open, func(panel Element) {
			shown := NewSignalFunc([]string{"a", "b", "c"}, nil)
			List(shown, func(s string) string { return s }, func(s string, r ListRow) {
				Text("row " + s)
			}).Style(style.Height(200))
			Watch(q.Get, func(x, _ string) {
				if x != "" {
					shown.Set([]string{"x", "y"})
				}
			})
		})
	}, 400, 400)
	q.Set("z")
	tt.Frame()
	if !tt.HasText("row x") || tt.HasText("row a") {
		t.Errorf("the list shows %v", tt.Texts())
	}
}

// DialogFor shows a dialog for each value its signal holds but the zero
// value, made from that value, and dismissing it clears the signal.
func TestDialogFor(t *testing.T) {
	type contact struct{ name string }
	ada, bob := &contact{"Ada"}, &contact{"Bob"}
	editing := NewSignal[*contact](nil)
	var made []string
	tt := NewTester(func() {
		Column().Children(func() {
			Button("Edit Ada").OnClick(func() { editing.Set(ada) })
			Button("Behind")
		})
		DialogFor(editing, func(c *contact, panel Element) {
			made = append(made, c.name)
			Text("Editing " + c.name)
			Button("Done").OnClick(func() { editing.Set(nil) })
		})
	}, 400, 400)
	if tt.HasText("Editing") || len(made) != 0 {
		t.Fatalf("a dialog shows for nil: made %q", made)
	}
	if err := tt.Click("Edit Ada"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Editing Ada") || !tt.Focused("Done") {
		t.Fatalf("no dialog for Ada with the focus: %q", tt.Texts())
	}
	tt.Key(0, KeyEscape)
	if editing.Peek() != nil || tt.HasText("Editing Ada") {
		t.Fatalf("Escape left %v editing", editing.Peek())
	}
	if !tt.Focused("Edit Ada") {
		t.Error("the focus did not go back to Edit Ada")
	}
	// Another value while it shows: a dialog for it.
	handle(func() { editing.Set(ada) })
	tt.Frame()
	handle(func() { editing.Set(bob) })
	tt.Frame()
	if !tt.HasText("Editing Bob") || tt.HasText("Editing Ada") || !tt.Focused("Done") {
		t.Fatalf("after Bob replaced Ada: %q", tt.Texts())
	}
	if !slices.Equal(made, []string{"Ada", "Ada", "Bob"}) {
		t.Errorf("made %q", made)
	}
	// The same value again makes nothing anew.
	handle(func() { editing.Set(bob) })
	tt.Frame()
	if len(made) != 3 {
		t.Errorf("the same value made the dialog anew: %q", made)
	}
	// A button inside clears it; a press outside does too.
	tt.Click("Done")
	if editing.Peek() != nil || tt.HasText("Editing Bob") {
		t.Fatalf("Done left %v editing", editing.Peek())
	}
	if !tt.Focused("Edit Ada") {
		t.Error("the focus did not go back to Edit Ada after the dialogs")
	}
	handle(func() { editing.Set(ada) })
	tt.Frame()
	tt.ClickAt(box(t, tt, "Behind").Center())
	if editing.Peek() != nil || tt.HasText("Editing Ada") {
		t.Fatalf("a press outside left %v editing", editing.Peek())
	}

	// An ID is "" while nothing shows.
	id := NewSignal("")
	tt = NewTester(func() {
		DialogFor(id, func(v string, panel Element) { Text("Row " + v) })
	}, 300, 300)
	if tt.HasText("Row") {
		t.Fatal("a dialog shows for \"\"")
	}
	handle(func() { id.Set("7") })
	tt.Frame()
	if !tt.HasText("Row 7") {
		t.Fatalf("no dialog for 7: %q", tt.Texts())
	}
	handle(func() { id.Set("") })
	tt.Frame()
	if tt.HasText("Row") {
		t.Fatal("clearing the ID left the dialog")
	}
}
