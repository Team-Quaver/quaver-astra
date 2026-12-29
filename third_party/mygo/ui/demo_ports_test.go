package ui

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	sty "github.com/egoist/mygo/style"
)

// demo is a window of the usual controls: buttons counting, a check box,
// a switch, radio buttons, a text input, a select, a slider, a card and a
// list of a thousand rows.
type demo struct {
	count              *Signal[int]
	agree, dark        *Signal[bool]
	choice, name, size *Signal[string]
	volume             *Signal[float64]
	selected           *Signal[int]
}

func newDemo() *demo {
	return &demo{count: NewSignal(0), agree: NewSignal(false), dark: NewSignal(false), choice: NewSignal("a"),
		name: NewSignal(""), size: NewSignal("Medium"), volume: NewSignal(40.0), selected: NewSignal(-1)}
}

func (d *demo) view() {
	rows := make([]int, 1000)
	for i := range rows {
		rows[i] = i
	}
	Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Padding(20), sty.Gap(14)).Children(func() {
		Row().Style(sty.Gap(10)).Children(func() {
			Text("MyGo UI").Style(sty.FontSize(24), sty.FontWeight(700))
			Spacer()
			Text("GPU rendered, pure Go").Style(sty.TextColor(sty.Palette.TextMuted))
		})
		Row().Style(sty.Gap(8)).Children(func() {
			Button("Increment").OnClick(func() { d.count.Set(d.count.Peek() + 1) })
			PrimaryButton("Reset").OnClick(func() { d.count.Set(0) })
			Text(func() string { return fmt.Sprintf("Count: %d", d.count.Get()) })
		})
		Row().Style(sty.Gap(16)).Children(func() {
			Checkbox(d.agree, "I agree")
			Switch(d.dark, "Dark")
			Radio(d.choice, "a", "Alpha")
			Radio(d.choice, "b", "Beta")
		})
		Row().Style(sty.Gap(10)).Children(func() {
			TextInput(d.name).Placeholder("Your name").Label("name").Style(sty.Grow(1))
			Select(d.size, []string{"Small", "Medium", "Large"})
		})
		Slider(d.volume, 0, 100)
		ProgressBar(func() float64 { return d.volume.Get() / 100 })
		Box().Style(sty.Padding(12), sty.Radius(10), sty.Background(sty.Palette.Surface), sty.BorderWidth(1), sty.BorderColor(sty.Palette.Border)).Children(func() {
			Text("A card with a shadow and a long text that wraps across lines when the window is narrow enough to need it.")
		})
		List(rows, func(i int) int { return i }, func(i int, r ListRow) {
			Row().Style(sty.Height(28), sty.Padding(0, 8), sty.Gap(8)).Children(func() {
				Text(fmt.Sprint("Row ", i)).Style(sty.Grow(1))
				Text(fmt.Sprint(i * i)).Style(sty.TextColor(sty.Palette.TextMuted))
			})
		}).RowHeight(28).Select(d.selected).Style(sty.Grow(1), sty.BorderWidth(1), sty.BorderColor(sty.Palette.Border), sty.Radius(6))
	})
}

func TestDemoRenders(t *testing.T) {
	d := newDemo()
	tt := NewTester(d.view, 640, 600)
	for _, s := range []string{"MyGo UI", "Count: 0", "I agree", "Row 0", "Medium"} {
		if _, ok := tt.Find(s); !ok {
			t.Errorf("no %q in %q", s, tt.Texts())
		}
	}
	tt.SetScale(2)
	if img := tt.Image(); img.Bounds().Dx() != 1280 {
		t.Errorf("at scale 2, %d pixels wide", img.Bounds().Dx())
	}
	tt.SetDark(true)
	if c := tt.Image().RGBAAt(4, 4); c.R > 64 {
		t.Errorf("dark, the window paints %v", c)
	}
}

func TestClickCounts(t *testing.T) {
	d := newDemo()
	tt := NewTester(d.view, 640, 600)
	for range 3 {
		if err := tt.Click("Increment"); err != nil {
			t.Fatal(err)
		}
	}
	if d.count.Peek() != 3 || !tt.HasText("Count: 3") {
		t.Fatalf("count %d, texts %q", d.count.Peek(), tt.Texts())
	}
	tt.Click("I agree")
	if !d.agree.Peek() {
		t.Error("the check box did not toggle")
	}
	tt.Click("Beta")
	if d.choice.Peek() != "b" {
		t.Errorf("the radio buttons chose %q", d.choice.Peek())
	}
}

func TestTabFocus(t *testing.T) {
	d := newDemo()
	tt := NewTester(d.view, 640, 600)
	tt.Key(0, KeyTab)
	if !tt.Focused("Increment") {
		t.Fatal("Tab did not focus the first button")
	}
	tt.Key(0, KeyEnter)
	if d.count.Peek() != 1 {
		t.Errorf("Enter on the focused button: count %d", d.count.Peek())
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("Reset") {
		t.Error("Tab did not move to the second button")
	}
}

func TestTyping(t *testing.T) {
	d := newDemo()
	tt := NewTester(d.view, 640, 600)
	tt.Click("name")
	tt.Type("Héllo wörld")
	if d.name.Peek() != "Héllo wörld" {
		t.Fatalf("typed %q", d.name.Peek())
	}
	tt.Key(0, KeyBackspace)
	word := Ctrl // the modifier that moves by words
	if runtime.GOOS == "darwin" {
		word = Alt
	}
	tt.Key(word, KeyLeft)
	tt.Type("big ")
	if d.name.Peek() != "Héllo big wörl" {
		t.Fatalf("edited to %q", d.name.Peek())
	}
	tt.Key(Cmd, KeyA)
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "Héllo big wörl" {
		t.Errorf("copied %q", tt.Clipboard())
	}
	tt.Key(Cmd, KeyZ)
	if d.name.Peek() != "Héllo wörl" {
		t.Errorf("undid to %q", d.name.Peek())
	}
}

// Text input turns on as a press focuses a text input, and off as Tab
// leaves it, with no frame between the events, as between two of the
// display's refreshes.
func TestTextInputFollowsTheFocusAtOnce(t *testing.T) {
	d := newDemo()
	tt := NewTester(d.view, 640, 600)
	p := box(t, tt, "name").Center()
	x, y := float64(p.X), float64(p.Y)
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: x, Y: y})
	if !tt.TextInputState().Active {
		t.Fatal("pressing the text input turned text input on only at the next frame")
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: x, Y: y})
	tt.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: "Ada"})
	tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyTab})
	if tt.TextInputState().Active {
		t.Error("Tab out of the text input turned text input off only at the next frame")
	}
	tt.Frame()
	if d.name.Peek() != "Ada" {
		t.Errorf("typed %q", d.name.Peek())
	}
}

// The list makes the rows in view as it scrolls, and a click chooses one.
func TestListScrollsAndSelects(t *testing.T) {
	d := newDemo()
	tt := NewTester(d.view, 640, 600)
	r, ok := tt.Find("Row 0")
	if !ok {
		t.Fatal("no first row")
	}
	tt.Scroll(Point{r.X + 10, r.Y + 10}, 0, 28*50)
	if _, ok := tt.Find("Row 0"); ok {
		t.Error("row 0 still made after scrolling")
	}
	if !tt.HasText("Row 52") {
		t.Errorf("row 52 not in view: %q", tt.Texts())
	}
	tt.Click("Row 52")
	if d.selected.Peek() != 52 {
		t.Errorf("selected %d", d.selected.Peek())
	}
}

// An input with AutoFocus in a dialog takes the focus each time the
// dialog opens.
func TestAutoFocus(t *testing.T) {
	open, name := NewSignal(false), NewSignal("")
	tt := NewTester(func() {
		Button("Rename").OnClick(func() { open.Set(true) })
		Dialog(open, func(Element) {
			TextInput(name).Label("Name").AutoFocus()
			Button("Done").OnClick(func() { open.Set(false) })
		})
	}, 400, 300)
	tt.Click("Rename")
	if !tt.Focused("Name") {
		t.Fatal("the input of the opened dialog has no focus")
	}
	tt.Type("Ada")
	tt.Key(0, KeyTab)
	if !tt.Focused("Done") {
		t.Fatal("Tab did not move the focus away from the input")
	}
	tt.Key(0, KeyEnter)
	if open.Peek() || name.Peek() != "Ada" {
		t.Fatalf("open %v, name %q", open.Peek(), name.Peek())
	}
	tt.Click("Rename")
	if !tt.Focused("Name") {
		t.Error("the input of the dialog opened again has no focus")
	}
}

// An input with AutoFocus that goes and comes back takes the focus again.
func TestElementsGoneInARebuild(t *testing.T) {
	text, open := NewSignal(""), NewSignal(true)
	tt := NewTester(func() {
		Column().Style(sty.Gap(8)).Children(func() {
			opener := Button("Open").OnClick(func() { open.Set(true) })
			Show(open, func() {
				TextInput(text).AutoFocus().Label("Field")
				Button("Close").OnClick(func() {
					open.Set(false)
					opener.Focus()
				})
			})
		})
	}, 300, 200)
	if !tt.Focused("Field") {
		t.Fatal("the field does not take the focus at first")
	}
	tt.Click("Close")
	tt.Key(0, KeyEnter) // on Open
	if !open.Peek() || !tt.Focused("Field") {
		t.Errorf("the field that came back does not take the focus (open %v)", open.Peek())
	}
}

// A scroll container that comes in place of one that went starts at the
// top, with no state of the one before.
func TestRecycledStateIsFresh(t *testing.T) {
	key := NewSignal("a")
	var made []Element
	tt := NewTester(func() {
		DynamicOn(key.Get, func(k string) {
			if k == "" {
				return
			}
			made = append(made, ScrollView().Label(k).Style(sty.Width(100), sty.Height(50)).Children(func() {
				Box().Style(sty.Height(200), sty.NoShrink(true))
			}))
		})
	}, 200, 200)
	tt.Scroll(Point{10, 10}, 0, 30)
	a := made[0]
	if x := tt.e.ext[a.node()]; x == nil || x.scroll.scrollY == 0 {
		t.Fatal("a kept no scroll offset")
	}
	key.Set("")
	tt.Frame()
	tt.MoveTo(Point{150, 150})
	key.Set("b")
	tt.Frame()
	b := made[len(made)-1]
	if x := tt.e.ext[b.node()]; x != nil && x.scroll.scrollY != 0 {
		t.Errorf("b took a's scroll offset %v", x.scroll.scrollY)
	}
}
