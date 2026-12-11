package ui

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// box returns the box of the element labeled s.
func box(t *testing.T, tt *Tester, s string) Rect {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no element labeled %q", s)
	}
	return r
}

func TestLayoutRowGrowAndGap(t *testing.T) {
	tt := NewTester(func() {
		Row().Style(style.Width(style.Fill), style.Padding(10), style.Gap(5)).Children(func() {
			Box().Label("a").Style(style.Width(50), style.Height(20))
			Box().Label("b").Style(style.Grow(1), style.Height(20))
			Box().Label("c").Style(style.Width(30), style.Height(40))
		})
	}, 300, 200)
	a, b, cc := box(t, tt, "a"), box(t, tt, "b"), box(t, tt, "c")
	if a != (Rect{10, 20, 50, 20}) {
		t.Errorf("a = %v", a)
	}
	// 300 - 20 padding - 50 - 30 - 10 gaps = 190.
	if b.X != 65 || b.W != 190 {
		t.Errorf("b = %v, want x 65, width 190", b)
	}
	if cc.X != 260 || cc.Y != 10 || cc.H != 40 {
		t.Errorf("c = %v", cc)
	}
}

func TestLayoutColumnStretchAndJustify(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Width(200), style.Height(100), style.Justify(style.End)).Children(func() {
			Box().Label("a").Style(style.Height(20))
			Box().Label("b").Style(style.Height(30), style.Width(50), style.AlignSelf(style.Center))
		})
	}, 300, 200)
	a, b := box(t, tt, "a"), box(t, tt, "b")
	if a != (Rect{0, 50, 200, 20}) {
		t.Errorf("a = %v, want stretched across, at the end", a)
	}
	if b != (Rect{75, 70, 50, 30}) {
		t.Errorf("b = %v, want centered", b)
	}
}

func TestLayoutAbsoluteAndPercent(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100)).Children(func() {
			Box().Label("half").Style(style.Width(style.Percent(50)), style.Height(10))
			Box().Label("corner").Style(style.Position(style.Absolute), style.Right(5), style.Bottom(5), style.Width(10), style.Height(10))
			Box().Label("spread").Style(style.Position(style.Absolute), style.Left(10), style.Right(10), style.Top(40), style.Height(5))
		})
	}, 300, 200)
	if r := box(t, tt, "half"); r.W != 100 {
		t.Errorf("half = %v", r)
	}
	if r := box(t, tt, "corner"); r != (Rect{185, 85, 10, 10}) {
		t.Errorf("corner = %v", r)
	}
	if r := box(t, tt, "spread"); r != (Rect{10, 40, 180, 5}) {
		t.Errorf("spread = %v", r)
	}
}

// Absolute children are placed inside their parent's border, past its
// padding, as CSS places them in the padding box.
func TestLayoutAbsoluteInsideTheBorder(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100), style.BorderWidth(2), style.Padding(8)).Children(func() {
			Box().Label("corner").Style(style.Position(style.Absolute), style.Left(5), style.Top(5), style.Width(10), style.Height(10))
			Box().Label("far").Style(style.Position(style.Absolute), style.Right(0), style.Bottom(0), style.Width(10), style.Height(10))
			Box().Label("fill").Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(style.Percent(50)), style.Height(4))
		})
	}, 300, 200)
	if r := box(t, tt, "corner"); r != (Rect{7, 7, 10, 10}) {
		t.Errorf("corner = %v", r)
	}
	if r := box(t, tt, "far"); r != (Rect{188, 88, 10, 10}) {
		t.Errorf("far = %v", r)
	}
	if r := box(t, tt, "fill"); r != (Rect{2, 50, 196, 4}) {
		t.Errorf("fill = %v", r)
	}
}

func TestShrinkWrapsText(t *testing.T) {
	long := "the quick brown fox jumps over the lazy dog again and again"
	tt := NewTester(func() {
		Row().Style(style.Width(150), style.Align(style.Start)).Children(func() {
			Text(long).Label("long")
		})
	}, 300, 200)
	r := box(t, tt, "long")
	if r.W > 150 || r.H < 30 {
		t.Errorf("text in 150 DIPs = %v, want it wrapped on several lines", r)
	}
}

func TestBoundText(t *testing.T) {
	name := NewSignal("world")
	tt := NewTester(func() {
		Text(func() string { return "hello " + name.Get() })
		Textf("%s!", name)
	}, 200, 100)
	name.Set("there")
	tt.Frame()
	if got := tt.Texts(); !slices.Equal(got, []string{"hello there", "there!"}) {
		t.Errorf("texts %q", got)
	}
}

func TestShow(t *testing.T) {
	on := NewSignal(true)
	made := 0
	tt := NewTester(func() {
		Show(on, func() {
			made++
			Text("on")
		}, func() { Text("off") })
		Text("after")
	}, 200, 100)
	if got := tt.Texts(); !slices.Equal(got, []string{"on", "after"}) {
		t.Errorf("texts %q", got)
	}
	on.Set(false)
	tt.Frame()
	if got := tt.Texts(); !slices.Equal(got, []string{"off", "after"}) {
		t.Errorf("texts %q after turning it off", got)
	}
	on.Set(true)
	tt.Frame()
	if made != 2 {
		t.Errorf("branch made %d times, want 2", made)
	}
}

func TestShowDisposesBranch(t *testing.T) {
	on := NewSignal(true)
	count := NewSignal(0)
	runs := 0
	tt := NewTester(func() {
		Show(on, func() {
			Text(func() string { runs++; return strconv.Itoa(count.Get()) })
		})
	}, 200, 100)
	on.Set(false)
	tt.Frame()
	runs = 0
	count.Set(5)
	if runs != 0 {
		t.Errorf("a binding of a branch gone ran %d times", runs)
	}
}

type todo struct {
	id    int
	title string
}

func TestForKeepsRows(t *testing.T) {
	items := NewSignalFunc([]todo{{1, "a"}, {2, "b"}, {3, "c"}}, nil)
	made := map[int]int{}
	tt := NewTester(func() {
		For(items, func(t todo) int { return t.id }, func(t todo) {
			made[t.id]++
			Text(t.title)
		})
	}, 200, 200)
	items.Set([]todo{{3, "c"}, {1, "a"}, {4, "d"}})
	tt.Frame()
	if got := tt.Texts(); !slices.Equal(got, []string{"c", "a", "d"}) {
		t.Errorf("texts %q", got)
	}
	if made[1] != 1 || made[3] != 1 || made[4] != 1 {
		t.Errorf("rows made %v: kept rows were made again", made)
	}
	// An item changed under its key: its row is made anew.
	items.Set([]todo{{3, "C"}, {1, "a"}, {4, "d"}})
	tt.Frame()
	if got := tt.Texts(); !slices.Equal(got, []string{"C", "a", "d"}) || made[3] != 2 || made[1] != 1 {
		t.Errorf("texts %q, made %v", got, made)
	}
	items.Set(nil)
	tt.Frame()
	if got := tt.Texts(); len(got) != 0 {
		t.Errorf("texts %q after the items went", got)
	}
}

func TestDynamic(t *testing.T) {
	n := NewSignal(2)
	tt := NewTester(func() {
		Dynamic(func() {
			for i := range n.Get() {
				Textf("%d", i)
			}
		})
	}, 200, 200)
	n.Set(3)
	tt.Frame()
	if got := tt.Texts(); !slices.Equal(got, []string{"0", "1", "2"}) {
		t.Errorf("texts %q", got)
	}
}

// A Dynamic making its keyed elements anew logs no key given twice: the
// elements it replaces stayed beside the new ones as they were made, and
// were taken for their siblings.
func TestDynamicKeysOnce(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	n := NewSignal(2)
	tt := NewTester(func() {
		Dynamic(func() {
			for i := range n.Get() {
				Textf("%d", i).Key(i)
			}
		})
	}, 200, 200)
	n.Set(3)
	tt.Frame()
	if got := tt.Texts(); !slices.Equal(got, []string{"0", "1", "2"}) {
		t.Errorf("texts %q", got)
	}
	if strings.Contains(out.String(), "given twice") {
		t.Errorf("logged %s", out.String())
	}
}

func TestForRowDuplicateKeysReported(t *testing.T) {
	var out bytes.Buffer
	log.SetOutput(&out)
	defer log.SetOutput(os.Stderr)
	items := []int{1, 2}
	NewTester(func() {
		For(items, func(v int) int { return v }, func(v int) {
			Text("a").Key("dup")
			Text("b").Key("dup")
		})
	}, 200, 200)
	if !strings.Contains(out.String(), "given twice") {
		t.Errorf("expected duplicate key warning inside For row, got %q", out.String())
	}
}

// DynamicOn makes its elements anew only when its key changes: a signal
// read to make them (as a window's size for an Enter pose) remakes
// nothing, and is reported as read untracked.
func TestDynamicOn(t *testing.T) {
	page := NewSignal("a")
	width := NewSignal(100)
	runs := 0
	tt := NewTester(func() {
		DynamicOn(page.Get, func(p string) {
			runs++
			Textf("%s %d", p, width.Get())
		})
	}, 200, 200)
	if runs != 1 || !tt.HasText("a 100") {
		t.Fatalf("%d runs, texts %q", runs, tt.Texts())
	}
	if len(tt.Untracked()) == 0 {
		t.Error("the read of width in fn was not reported as untracked")
	}
	width.Set(200)
	tt.Frame()
	if runs != 1 {
		t.Errorf("%d runs after a signal fn read changed, want 1", runs)
	}
	page.Set("a")
	tt.Frame()
	if runs != 1 {
		t.Errorf("%d runs after the key was set to what it was, want 1", runs)
	}
	page.Set("b")
	tt.Frame()
	if runs != 2 || !slices.Equal(tt.Texts(), []string{"b 200"}) {
		t.Errorf("%d runs, texts %q after the key changed", runs, tt.Texts())
	}
}

func TestClickAndDisabled(t *testing.T) {
	clicks := 0
	off := NewSignal(false)
	tt := NewTester(func() {
		Button("Go").Disabled(off).OnClick(func() { clicks++ })
	}, 200, 100)
	tt.Click("Go")
	off.Set(true)
	tt.Frame()
	tt.Click("Go")
	if clicks != 1 {
		t.Errorf("%d clicks, want 1: a disabled button clicked", clicks)
	}
}

func TestKeyboard(t *testing.T) {
	var got []string
	tt := NewTester(func() {
		Button("One").OnClick(func() { got = append(got, "one") })
		Button("Two").OnClick(func() { got = append(got, "two") })
	}, 200, 100)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyTab)
	tt.Key(0, KeySpace)
	tt.Key(Shift, KeyTab)
	tt.Key(0, KeyEnter)
	if !slices.Equal(got, []string{"two", "one"}) {
		t.Errorf("activated %v", got)
	}
}

func TestCheckboxAndSwitch(t *testing.T) {
	a, b := NewSignal(false), NewSignal(true)
	tt := NewTester(func() {
		Checkbox(a, "Agree")
		Switch(b, "Wi-Fi")
	}, 300, 100)
	tt.Click("Agree")
	tt.Click("Wi-Fi")
	if !a.Peek() || b.Peek() || !tt.Checked("Agree") || tt.Checked("Wi-Fi") {
		t.Errorf("agree %v, wifi %v", a.Peek(), b.Peek())
	}
}

func TestTextInput(t *testing.T) {
	s := NewSignal("")
	submitted := ""
	tt := NewTester(func() {
		TextInput(s).Placeholder("Name").OnSubmit(func() { submitted = s.Peek() })
	}, 300, 100)
	if err := tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("helo")
	tt.Key(0, KeyLeft)
	tt.Type("l")
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyBackspace)
	tt.Type("o!")
	if s.Peek() != "hello!" {
		t.Errorf("value %q", s.Peek())
	}
	tt.Key(Cmd, KeyA)
	tt.Key(Cmd, KeyX)
	tt.Key(Cmd, KeyV)
	tt.Key(Cmd, KeyV)
	tt.Key(0, KeyEnter)
	if submitted != "hello!hello!" {
		t.Errorf("submitted %q", submitted)
	}
}

func TestSlider(t *testing.T) {
	v := NewSignal(0.0)
	tt := NewTester(func() {
		Slider(v, 0, 100).Label("Volume").Style(style.Width(200))
	}, 300, 100)
	r := box(t, tt, "Volume")
	// The knob's middle goes across the slider but half a knob at each
	// end.
	tt.ClickAt(Point{r.X + knobW/2 + (r.W-knobW)*0.25, r.Y + r.H/2})
	if v.Peek() != 25 {
		t.Errorf("value %v after a click a quarter along, want 25", v.Peek())
	}
	tt.Key(0, KeyRight)
	if v.Peek() != 30 {
		t.Errorf("value %v after Right, want 30", v.Peek())
	}
}

func TestScroll(t *testing.T) {
	tt := NewTester(func() {
		ScrollView().Label("list").Style(style.Height(100)).Children(func() {
			for i := range 20 {
				Box().Label(fmt.Sprint("row ", i)).Style(style.Height(20))
			}
		})
	}, 200, 100)
	tt.Scroll(Point{50, 50}, 0, 60)
	if r := box(t, tt, "row 3"); r.Y != 0 {
		t.Errorf("row 3 at %v after scrolling 60, want at the top", r)
	}
	tt.Scroll(Point{50, 50}, 0, 1000)
	if r := box(t, tt, "row 19"); r.Y != 80 {
		t.Errorf("row 19 at %v after scrolling to the end, want at the bottom", r)
	}
}

func TestHoverStyleRepaintsOnly(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			for i := range 50 {
				Button(fmt.Sprint("b", i))
			}
		})
	}, 300, 2000)
	before := tt.Stats()
	tt.Hover("b10")
	tt.Hover("b11")
	d := diff(tt.Stats(), before)
	if d.Measured != 0 || d.Arranged != 0 || d.Shaped != 0 {
		t.Errorf("hover laid out: %+v", d)
	}
	if d.Painted > 10 {
		t.Errorf("hover painted %d nodes, want the buttons left and entered and their ancestors", d.Painted)
	}
}

func TestUntrackedRead(t *testing.T) {
	n := NewSignal(1)
	tt := NewTester(func() {
		Textf("%d", n.Get()) // read once: reported
		Textf("%d", n)       // bound
	}, 200, 100)
	if u := tt.Untracked(); len(u) != 1 {
		t.Errorf("untracked reads %v, want 1", u)
	}
}

// diff returns the counts of a minus b.
func diff(a, b Stats) Stats {
	return Stats{
		Frames: a.Frames - b.Frames, Made: a.Made - b.Made, Measured: a.Measured - b.Measured,
		Arranged: a.Arranged - b.Arranged, Shaped: a.Shaped - b.Shaped, Painted: a.Painted - b.Painted,
		Reused: a.Reused - b.Reused, Bindings: a.Bindings - b.Bindings, Restyled: a.Restyled - b.Restyled,
	}
}

// TestRelayoutInsideShow: what a Show made lays out again as it changes,
// however many times: the group around it keeps no stale marks that stop
// the next change's from reaching the root.
func TestRelayoutInsideShow(t *testing.T) {
	shown, on := NewSignal(false), NewSignal(false)
	var knob Element
	tt := NewTester(func() {
		Show(shown, func() {
			Box().Style(style.Width(40), style.Height(20)).Children(func() {
				knob = Box().Style(style.Dynamic(func() style.Attr {
					if on.Get() {
						return style.Of(style.Position(style.Absolute), style.Left(20), style.Width(10), style.Height(10))
					}
					return style.Of(style.Position(style.Absolute), style.Left(2), style.Width(10), style.Height(10))
				}))
			})
		})
	}, 200, 100)
	shown.Set(true)
	tt.Frame()
	for i, want := range []float32{20, 2, 20} {
		on.Set(i%2 == 0)
		tt.Frame()
		if x := knob.Bounds().X; x != want {
			t.Fatalf("change %d: the knob is at %v, not %v", i, x, want)
		}
	}
}

// A widget's own Grow, as a Spacer's, gives way to a height the app sets,
// along its parent's direction only; the app's own Grow does not.
func TestWidgetGrowYieldsToTheAppsSize(t *testing.T) {
	tt := NewTester(func() {
		Row().Style(style.Height(300), style.Align(style.Start)).Children(func() {
			Column().Style(style.Height(style.Fill), style.Width(100)).Children(func() {
				Spacer().Label("sized").Style(style.Height(120))
			})
			Column().Style(style.Height(style.Fill), style.Width(100)).Children(func() {
				Spacer().Label("grown").Style(style.Height(120), style.Grow(1))
			})
			Column().Style(style.Height(style.Fill), style.Width(100)).Children(func() {
				Spacer().Label("wide").Style(style.Width(80))
			})
		})
	}, 400, 300)
	if r := box(t, tt, "sized"); r.H != 120 {
		t.Errorf("a spacer given a height is %v high", r.H)
	}
	if r := box(t, tt, "grown"); r.H != 300 {
		t.Errorf("a spacer given a height and Grow is %v high, not the column's 300", r.H)
	}
	if r := box(t, tt, "wide"); r.H != 300 || r.W != 80 {
		t.Errorf("a spacer given a width is %v: it grows down still", r)
	}
}

// TestCloseInFrame closes the engine from a Draw function, as a close
// button closing its window does where the window closes at once (GTK):
// the frame stops, and the engine closes as it ends, not under the nodes
// it paints.
func TestCloseInFrame(t *testing.T) {
	var tt *Tester
	var closes, after int
	var armed bool
	tt = NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Width(20), style.Height(20)).Draw(func(p *Painter, r Rect) {
				if armed {
					closes++
					tt.e.close()
				}
				p.AnimationFrame()
			})
			Box().Style(style.Width(20), style.Height(20)).Draw(func(p *Painter, r Rect) {
				after++
				p.AnimationFrame()
			})
		})
	}, 100, 100)
	armed = true
	tt.Frame()
	if !tt.e.closed || tt.e.nodes != nil {
		t.Fatalf("closed %v with %d nodes, want closed without nodes", tt.e.closed, len(tt.e.nodes))
	}
	tt.Frame()
	if closes != 1 {
		t.Errorf("the closing Draw ran %d times, want 1", closes)
	}
}
