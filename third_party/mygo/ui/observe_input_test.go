package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// keyNames names the keys the tests press.
var keyNames = map[Key]string{KeyA: "A", KeyB: "B", KeyS: "S", KeyX: "X", KeyLeft: "Left", KeyTab: "Tab"}

// observed formats what an ObserveInput saw, as "down A", "text a".
func observed(log *[]string, name string) func(InputEvent) {
	return func(ev InputEvent) {
		var s string
		switch ev.Kind {
		case InputKeyDown:
			s = "down " + keyNames[ev.Key]
			if ev.Repeat {
				s += " repeat"
			}
		case InputKeyUp:
			s = "up " + keyNames[ev.Key]
		case InputText:
			s = "text " + ev.Text
		case InputCompose:
			s = "compose " + ev.Text
		case InputCommand:
			s = "command " + ev.Text
		case InputPointerDown:
			s = fmt.Sprintf("press %.0f,%.0f", ev.X, ev.Y)
		case InputPointerUp:
			s = fmt.Sprintf("release %.0f,%.0f", ev.X, ev.Y)
		default:
			s = fmt.Sprint("kind ", ev.Kind)
		}
		if name != "" {
			s = name + " " + s
		}
		*log = append(*log, s)
	}
}

// typeKeyText presses key, types s and lets go of key, as a key typing text
// comes.
func typeKeyText(tt *Tester, key Key, s string) {
	tt.KeyPress(0, key)
	tt.Type(s)
	tt.KeyRelease(0, key)
}

func TestObserveInputSeesKeysTypedInADescendant(t *testing.T) {
	text := NewSignal("")
	var region, sibling []string
	saves := 0
	tt := NewTester(func() {
		Column().Style(style.Grow(1)).Children(func() {
			Column().ObserveInput(observed(&region, "")).Children(func() {
				TextInput(text).Label("Field")
			})
			Shortcut(Cmd, KeyS, func() { saves++ })
			Column().ObserveInput(observed(&sibling, "")).Children(func() {
				Button("Other")
			})
		})
	}, 300, 200)

	// Nothing has the focus: nothing is observed.
	typeKeyText(tt, KeyA, "a")
	if len(region) != 0 || len(sibling) != 0 {
		t.Fatalf("without the focus inside: region %q, sibling %q", region, sibling)
	}
	if err := tt.Click("Field"); err != nil {
		t.Fatal(err)
	}
	region = region[:0] // the click on the field
	typeKeyText(tt, KeyB, "b")
	if text.Peek() != "b" {
		t.Fatalf("text = %q, want the key typed into the field", text.Peek())
	}
	if want := []string{"down B", "text b", "up B"}; !slices.Equal(region, want) {
		t.Fatalf("region saw %q, want %q", region, want)
	}

	// A key a Shortcut takes is seen, and still taken.
	region = region[:0]
	tt.KeyPress(Cmd, KeyS)
	tt.KeyRelease(Cmd, KeyS)
	if saves != 1 {
		t.Fatalf("shortcut ran %d times, want 1", saves)
	}
	if want := []string{"down S", "up S"}; !slices.Equal(region, want) {
		t.Fatalf("region saw %q around the shortcut, want %q", region, want)
	}

	// Repeats, compositions and edit commands come as they are.
	region = region[:0]
	tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyLeft, PhysicalKey: platform.KeyLeft, Repeat: true})
	tt.Compose("ni", 2)
	tt.Compose("", 0)
	tt.Command("selectAll")
	if want := []string{"down Left repeat", "compose ni", "compose ", "command selectAll"}; !slices.Equal(region, want) {
		t.Fatalf("region saw %q, want %q", region, want)
	}
	if len(sibling) != 0 {
		t.Fatalf("the sibling region saw %q", sibling)
	}

	// Tab is seen as it leaves; its release comes where the focus went, as
	// with UI Events.
	region = region[:0]
	tt.KeyPress(0, KeyTab)
	tt.KeyRelease(0, KeyTab)
	if want := []string{"down Tab"}; !slices.Equal(region, want) {
		t.Fatalf("region saw %q, want %q", region, want)
	}
	if want := []string{"up Tab"}; !slices.Equal(sibling, want) {
		t.Fatalf("sibling saw %q once the focus moved to it, want %q", sibling, want)
	}
}

func TestObserveInputRunsOutermostFirstBeforeTheFocus(t *testing.T) {
	var log []string
	tt := NewTester(func() {
		Column().Style(style.Grow(1)).ObserveInput(observed(&log, "outer")).Children(func() {
			Column().Style(style.Padding(10)).ObserveInput(observed(&log, "inner")).Children(func() {
				Box().Style(style.Width(50), style.Height(50)).Focusable().Label("Pad").OnKey(func(k KeyEvent) bool {
					log = append(log, "handler down "+keyNames[k.Key])
					return true
				})
			})
		})
	}, 300, 200)
	tt.Key(0, KeyTab)
	log = log[:0]
	tt.KeyPress(0, KeyX)
	if want := []string{"outer down X", "inner down X", "handler down X"}; !slices.Equal(log, want) {
		t.Fatalf("saw %q, want %q", log, want)
	}
}

func TestObserveInputSeesNativeCompositionAndCommit(t *testing.T) {
	value := NewSignal("")
	readOnly, disabled := NewSignal(false), NewSignal(false)
	var log []string
	tt := NewTester(func() {
		Column().Disabled(disabled).ObserveInput(observed(&log, "outer")).Children(func() {
			see := observed(&log, "")
			TextInput(value).ReadOnly(readOnly).AutoFocus().ObserveInput(func(ev InputEvent) {
				if ev.Kind == InputText && ev.Text == "主题" && value.Peek() != "" {
					t.Error("the observer ran after the commit")
				}
				see(ev)
			})
		})
	}, 300, 100)
	c := tt.TextInputState().Client
	if c == nil {
		t.Fatal("no text input client")
	}
	c.SetMarkedText(nil, "zhu'ti", TextInputRange{Start: 6, End: 6})
	c.ReplaceText(nil, "主题")
	c.UnmarkText()
	if want := []string{"outer compose zhu'ti", "compose zhu'ti", "outer compose ", "compose ", "outer text 主题", "text 主题"}; !slices.Equal(log, want) {
		t.Errorf("native input = %q, want %q", log, want)
	}
	if got := value.Peek(); got != "主题" {
		t.Errorf("committed text = %q, want 主题", got)
	}
	log = nil
	tt.Type("x")
	if want := []string{"outer text x", "text x"}; !slices.Equal(log, want) {
		t.Errorf("typed input = %q, want %q", log, want)
	}
	log = nil
	readOnly.Set(true)
	tt.Frame()
	c.ReplaceText(nil, "y")
	readOnly.Set(false)
	disabled.Set(true)
	tt.Frame()
	c.ReplaceText(nil, "z")
	if got := value.Peek(); got != "主题x" || len(log) != 0 {
		t.Errorf("read-only or disabled input made %q and was seen as %q", got, log)
	}
}

func TestObserveInputSeesNativeUnmark(t *testing.T) {
	var log []string
	var carets []int
	tt := NewTester(func() {
		see := observed(&log, "")
		TextArea(NewSignal("")).AutoFocus().ObserveInput(func(ev InputEvent) {
			see(ev)
			carets = append(carets, ev.Caret)
		})
	}, 300, 100)
	c := tt.TextInputState().Client
	if c == nil {
		t.Fatal("no text input client")
	}
	c.SetMarkedText(nil, "zhu", TextInputRange{Start: 3, End: 3})
	c.SetMarkedText(nil, "😀a", TextInputRange{Start: 2, End: 2})
	c.UnmarkText()
	c.UnmarkText()
	if want := []string{"compose zhu", "compose 😀a", "compose "}; !slices.Equal(log, want) {
		t.Errorf("native composition = %q, want %q", log, want)
	}
	if want := []int{3, 1, 0}; !slices.Equal(carets, want) {
		t.Errorf("composition carets = %v, want %v", carets, want)
	}
}

func TestObserveInputSeesNativeInputOfCustomClient(t *testing.T) {
	client := &primitiveClient{}
	var log []string
	tt := NewTester(func() {
		Box().TextInputClient(client).AutoFocus().ObserveInput(observed(&log, ""))
	}, 300, 100)
	c := tt.TextInputState().Client
	if c == nil {
		t.Fatal("no text input client")
	}
	c.SetMarkedText(nil, "ni", TextInputRange{Start: 2, End: 2})
	var composition platform.InputComposition
	composition.Cancel(c)
	composition.Replace(c, nil, "你")
	tt.Type("x")
	if want := []string{"compose ni", "compose ", "text 你", "text x"}; !slices.Equal(log, want) {
		t.Errorf("client input = %q, want %q", log, want)
	}
	if client.text != "你x" {
		t.Errorf("client text = %q, want 你x", client.text)
	}
}

func TestObserveInputSeesPressesInside(t *testing.T) {
	var region []string
	tt := NewTester(func() {
		Row().Style(style.Grow(1), style.Align(style.Start)).Children(func() {
			Box().Style(style.Width(100), style.Height(100)).ObserveInput(observed(&region, "")).Children(func() {
				Button("Inside")
			})
			Button("Outside")
		})
	}, 300, 200)
	tt.Press(Point{20, 30}, 0)
	tt.Release(Point{20, 30})
	if want := []string{"press 20,30", "release 20,30"}; !slices.Equal(region, want) {
		t.Fatalf("region saw %q, want %q", region, want)
	}
	region = region[:0]
	if err := tt.Click("Outside"); err != nil {
		t.Fatal(err)
	}
	if len(region) != 0 {
		t.Fatalf("a press outside was seen: %q", region)
	}
}

// A release is seen by the elements under the pointer, as the press is,
// not by those around the element pressed: a child observing inside a
// row that takes the press sees its release, and a region the pointer
// left before the release doesn't. The release went to the row pressed
// and its ancestors only.
func TestObserveInputSeesReleasesUnderThePointer(t *testing.T) {
	var child, region []string
	tt := NewTester(func() {
		Row().Style(style.Grow(1), style.Align(style.Start)).Children(func() {
			Box().Style(style.Width(100), style.Height(100)).ObserveInput(observed(&region, "")).Children(func() {
				Row().Style(style.Width(100), style.Height(40)).OnClick(func() {}).Children(func() {
					Box().Style(style.Width(40), style.Height(40)).ObserveInput(observed(&child, ""))
				})
			})
		})
	}, 300, 200)
	tt.Press(Point{20, 30}, 0)
	tt.Release(Point{20, 30})
	if want := []string{"press 20,30", "release 20,30"}; !slices.Equal(child, want) {
		t.Fatalf("the child in the row pressed saw %q, want %q", child, want)
	}
	if want := []string{"press 20,30", "release 20,30"}; !slices.Equal(region, want) {
		t.Fatalf("the region saw %q, want %q", region, want)
	}
	child, region = child[:0], region[:0]
	tt.Press(Point{20, 30}, 0)
	tt.MoveTo(Point{200, 30})
	tt.Release(Point{200, 30})
	if want := []string{"press 20,30"}; !slices.Equal(region, want) || !slices.Equal(child, want) {
		t.Fatalf("released outside: the region saw %q, the child %q, want %q", region, child, want)
	}
}

func TestObserveInputUnusedKeepsNoChain(t *testing.T) {
	tt := NewTester(func() {
		TextInput(NewSignal("")).Label("Field")
	}, 300, 100)
	if err := tt.Click("Field"); err != nil {
		t.Fatal(err)
	}
	typeKeyText(tt, KeyA, "a")
	if st, _ := tt.e.inputs.(*inputState); st != nil && (st.observing != 0 || st.observeText != nil) {
		t.Fatalf("no element observes, yet %d observe, watched %v", st.observing, st.observeText != nil)
	}
}
