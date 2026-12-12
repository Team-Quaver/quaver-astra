package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Click clicks the button a user means, not a toast above it showing the
// same words, which Find, looking at the layers on top first, finds.
func TestTesterClickPrefersWhatTakesClicks(t *testing.T) {
	var ctx *Context
	saved := 0
	tt := NewTester(func() {
		ctx = cur()
		Button("Save").OnClick(func() { saved++ })
	}, 400, 300)
	ctx.Toast("Save")
	tt.Frame()
	toast, _ := tt.Find("Save")
	if toast.Y < 200 {
		t.Fatalf("Find found %v, not the toast near the bottom", toast)
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	if saved != 1 {
		t.Error("Click clicked the toast, not the button")
	}
	// A text that takes no clicks is clicked when nothing covers it.
	if err := tt.Click("Save"); err != nil || saved != 2 {
		t.Errorf("clicked %d times: %v", saved, err)
	}
}

// Click returns an error, clicking nothing, when what shows s is covered.
func TestTesterClickCovered(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).Children(func() {
			Button("Under").Style(style.Position(style.Absolute), style.Left(10), style.Top(10)).OnClick(func() { clicks++ })
			Box().Style(style.Position(style.Absolute), style.Width(200), style.Height(200)).OnClick(func() {})
		})
	}, 300, 300)
	if err := tt.Click("Under"); err == nil || clicks != 0 {
		t.Errorf("clicked a covered button: %v, %d clicks", err, clicks)
	}
}

// Find gives the box an element shows in, posed: moved by its Pose, by a
// Draggable's offset, and on its way in, by its Enter. Click clicks
// there.
func TestTesterFindPosed(t *testing.T) {
	offset := NewSignal(Point{})
	in := NewSignal(false)
	clicks := 0
	tt := NewTester(func() {
		Box().Label("posed").Style(style.Width(40), style.Height(40), style.Translate(100, 50))
		Box().Label("card").Style(style.Width(40), style.Height(40)).Draggable(offset, DraggableOptions{}).OnClick(func() { clicks++ })
		Show(in.Get, func() {
			Box().Label("entering").Style(style.Width(40), style.Height(40), style.Enter(style.X(200)),
				Animate(&Transition{Animation: Animation{Duration: 100 * time.Millisecond, Ease: Linear}}))
		})
	}, 400, 400)
	if r := box(t, tt, "posed"); r.X != 100 || r.Y != 50 {
		t.Errorf("the posed box at %v, not moved by its Pose", r)
	}
	in.Set(true)
	tt.Frame()
	r := box(t, tt, "entering")
	if r.X <= 0 {
		t.Errorf("the box on its way in at %v, not where its Enter shows it", r)
	}
	tt.Advance(time.Second)
	if r := box(t, tt, "entering"); r.X != 0 {
		t.Errorf("the box in at %v, not where it rests", r)
	}
	offset.Set(Point{150, 200})
	tt.Advance(time.Second)
	if r := box(t, tt, "card"); abs32(r.X-150) > 0.5 || abs32(r.Y-240) > 0.5 {
		t.Errorf("the dragged card at %v, not moved by its offset", r)
	}
	if err := tt.Click("card"); err != nil || clicks != 1 {
		t.Errorf("Click on the dragged card: %v, %d clicks", err, clicks)
	}
}

// HasText matches part of a text or a label, as before 1.0, and not a
// placeholder; HasExactText a whole one.
func TestTesterHasText(t *testing.T) {
	q := NewSignal("")
	tt := NewTester(func() {
		Text("Deleted 3 items")
		Text("page /a/b")
		TextInput(q).Placeholder("Search mail")
		TextInput(q).Label("Subject")
		Box().Label("Drop zone").Style(style.Width(20), style.Height(20))
		Button("Send")
	}, 300, 200)
	if !tt.HasText("3 items") || !tt.HasText("page /a") || tt.HasText("4 items") {
		t.Error("HasText missed part of a text, or matched none")
	}
	if !tt.HasText("Subject") || !tt.HasText("Drop") || tt.HasText("Search mail") {
		t.Errorf("HasText missed a label, or matched a placeholder: %q", tt.Texts())
	}
	if !tt.HasExactText("Deleted 3 items") || tt.HasExactText("3 items") || tt.HasExactText("page /a") {
		t.Error("HasExactText matched part of a text, or missed a whole one")
	}
	want := []string{"Deleted 3 items", "page /a/b", "Subject", "Drop zone", "Send"}
	if got := tt.Texts(); !slices.Equal(got, want) {
		t.Errorf("Texts %q, want %q", got, want)
	}
}

// An input the app labels as its placeholder reads is named by the app,
// whichever it was given first: Texts lists its label, as before 1.0,
// and a placeholder that changes leaves it.
func TestLabelLikeThePlaceholder(t *testing.T) {
	hint := NewSignal("Search")
	tt := NewTester(func() {
		TextInput(NewSignal("")).Placeholder("Name").Label("Name")
		mail := TextInput(NewSignal(""))
		mail.Label("Mail")
		mail.Placeholder("Mail")
		search := TextInput(NewSignal(""))
		search.Label("Search")
		search.Placeholder(hint.Get)
		TextInput(NewSignal("")).Placeholder("Phone")
	}, 300, 200)
	if got, want := tt.Texts(), []string{"Name", "Mail", "Search"}; !slices.Equal(got, want) {
		t.Errorf("Texts %q, want %q", got, want)
	}
	hint.Set("Search 3 items")
	tt.Frame()
	if _, ok := tt.AccessByRole(RoleTextField, "Search"); !ok {
		t.Errorf("a changed placeholder renamed the input the app labeled: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(RoleTextField, "Phone"); !ok {
		t.Error("an input without a label is not named by its placeholder")
	}
}

// A timer asks for no frame until it is due: FrameRequested is false
// while one waits, which NextTimer tells of. Every step moves the clock
// on by a frame of 16 ms.
func TestTesterTimers(t *testing.T) {
	var ctx *Context
	ran := false
	tt := NewTester(func() { ctx = cur() }, 100, 100)
	if _, ok := tt.NextTimer(); ok {
		t.Fatal("a timer before any was set")
	}
	ctx.After(time.Second, func() { ran = true })
	tt.Frame()
	if tt.FrameRequested() {
		t.Error("a timer waiting asked for a frame")
	}
	d, ok := tt.NextTimer()
	if !ok || d != time.Second-16*time.Millisecond {
		t.Fatalf("NextTimer = %v, %v; want a second less the frame", d, ok)
	}
	// Advance(x) moves the clock on by x and a frame: 16 ms short of
	// the timer, then the frame after reaches it.
	tt.Advance(d - 32*time.Millisecond)
	if ran {
		t.Fatal("the timer ran early")
	}
	tt.Frame()
	if !ran || tt.Timers() != 0 {
		t.Errorf("the timer due did not run: ran %v, %d timers", ran, tt.Timers())
	}
}

// shownTexts returns the texts the window shows, in tree order, without
// the labels Texts lists with them.
func shownTexts(tt *Tester) []string {
	var out []string
	e := tt.e
	var walk func(nodeID)
	walk = func(id nodeID) {
		n := e.n(id)
		if n.flags&(flagHidden|flagExiting) != 0 {
			return
		}
		if n.kind == kindText {
			out = append(out, e.texts[id])
		}
		for c := n.first; c != 0; c = e.n(c).next {
			walk(c)
		}
	}
	walk(e.root)
	for _, l := range e.layers {
		walk(l.root)
	}
	return out
}
