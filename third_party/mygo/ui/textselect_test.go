package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

// textAt returns the point of the window at rune at of the text s, half
// way down its line.
func textAt(t *testing.T, tt *Tester, s string, at int) Point {
	t.Helper()
	for id := range tt.e.texts {
		n := tt.e.n(nodeID(id))
		if n.kind != kindText || n.flags&flagRemoved != 0 || tt.e.texts[id] != s {
			continue
		}
		r := tt.e.absRect(nodeID(id))
		l, top, rr, _ := tt.e.style(nodeID(id)).edges()
		lay := tt.e.shape(nodeID(id), max(r.W-l-rr, 0))
		x, y, h := lay.Caret(at)
		return Point{r.X + l + x, r.Y + top + y + h/2}
	}
	t.Fatalf("no text %q", s)
	return Point{}
}

// selectBetween drags from rune a of text s to rune b of text z.
func selectBetween(t *testing.T, tt *Tester, s string, a int, z string, b int) {
	t.Helper()
	tt.Drag(textAt(t, tt, s, a), textAt(t, tt, z, b))
}

// copied copies with Cmd+C and returns what the clipboard has.
func copied(tt *Tester) string {
	tt.SetClipboard("")
	tt.Key(Cmd, KeyC)
	return tt.Clipboard()
}

func TestSelectableContainer(t *testing.T) {
	const first, middle, last = "First paragraph.", "A styled paragraph.", "Second paragraph."
	tt := NewTester(func() {
		Column().Selectable().Style(style.Padding(20), style.Gap(12)).Children(func() {
			Text(first)
			Box().Children(func() {
				Spans([]Span{{Text: "A styled ", Style: style.FontWeight(style.Bold)}, {Text: "paragraph."}})
			})
			Text(last)
		})
	}, 400, 200)
	for _, reverse := range []bool{false, true} {
		if reverse {
			selectBetween(t, tt, last, 6, first, 6)
		} else {
			selectBetween(t, tt, first, 6, last, 6)
		}
		if got, want := copied(tt), "paragraph.\nA styled paragraph.\nSecond"; got != want {
			t.Fatalf("reverse=%v: copied %q, want %q", reverse, got, want)
		}
		// Every text holding a part paints it.
		for _, s := range []string{first, middle, last} {
			tn, ok := tt.e.ext[tt.find(s)].widgetOf().(*textNode)
			if !ok {
				t.Fatalf("%q paints no selection", s)
			}
			if a, b, show := tn.selShown(); !show || a == b {
				t.Errorf("%q shows no selection", s)
			}
		}
	}
	tt.SetClipboard("menu command")
	if !tt.Command("copy") || tt.Clipboard() != "paragraph.\nA styled paragraph.\nSecond" {
		t.Errorf("the Edit menu's Copy copied %q", tt.Clipboard())
	}
	// The context menu on the selection keeps it.
	tt.RightClickAt(textAt(t, tt, middle, 4))
	if !slices.Equal(tt.Menu(), []string{"Copy", "-", "Select All"}) {
		t.Fatalf("selection menu: %q", tt.Menu())
	}
	tt.SetClipboard("")
	if err := tt.ChooseMenuItem("Copy"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "paragraph.\nA styled paragraph.\nSecond" {
		t.Errorf("right-clicking the middle paragraph lost the selection: %q", tt.Clipboard())
	}
	tt.Key(Cmd, KeyA)
	if copied(tt) != first+"\n"+middle+"\n"+last {
		t.Errorf("Select All copied %q", tt.Clipboard())
	}
	tt.Type("replacement")
	tt.Command("cut")
	tt.Command("paste")
	if !tt.HasText(first) || !tt.HasText(middle) || !tt.HasText(last) || tt.TextInputState().Active {
		t.Error("selectable text was edited, or turned the input method on")
	}
}

func TestSelectableContainerMultiClick(t *testing.T) {
	tt := NewTester(func() {
		Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
			Text("Alpha beta")
			Text("Gamma delta")
		})
	}, 300, 150)
	for _, unit := range []int{2, 3} {
		tt.PressButton(textAt(t, tt, "Alpha beta", 7), 0, unit)
		tt.MoveTo(textAt(t, tt, "Gamma delta", 2))
		tt.ReleaseButton(textAt(t, tt, "Gamma delta", 2), 0)
		want := "beta\nGamma"
		if unit == 3 {
			want = "Alpha beta\nGamma delta"
		}
		if got := copied(tt); got != want {
			t.Fatalf("%d-click drag copied %q, want %q", unit, got, want)
		}
	}
}

func TestSelectableContainerKeyboard(t *testing.T) {
	tt := NewTester(func() {
		Column().Selectable().Style(style.Padding(20), style.Gap(10)).Children(func() {
			Text("Alpha")
			Text("Beta")
		})
	}, 300, 150)
	selectBetween(t, tt, "Alpha", 5, "Alpha", 5)
	tt.Key(Shift, KeyRight) // past the end of Alpha
	tt.Key(Shift, KeyRight) // B
	if got := copied(tt); got != "\nB" {
		t.Fatalf("extending right copied %q", got)
	}
	tt.Key(Shift, KeyLeft)
	if got := copied(tt); got != "\n" {
		t.Fatalf("extending left copied %q", got)
	}
	selectBetween(t, tt, "Beta", 0, "Beta", 0)
	tt.Key(Shift, KeyLeft)
	tt.Key(Shift, KeyLeft)
	if got := copied(tt); got != "a\n" {
		t.Fatalf("extending backwards copied %q", got)
	}
	selectBetween(t, tt, "Alpha", 2, "Alpha", 2)
	tt.HoldModifiers(Shift)
	tt.PressButton(textAt(t, tt, "Beta", 2), 0, 1)
	tt.ReleaseButton(textAt(t, tt, "Beta", 2), 0)
	tt.HoldModifiers(0)
	if got := copied(tt); got != "pha\nBe" {
		t.Fatalf("Shift-click copied %q", got)
	}
	selectBetween(t, tt, "Alpha", 0, "Alpha", 0)
	tt.Key(Shift, KeyDown)
	tt.Key(Shift, KeyEnd)
	if got := copied(tt); got != "Alpha\nBeta" {
		t.Fatalf("extending down copied %q", got)
	}
	selectBetween(t, tt, "Beta", 2, "Beta", 2)
	tt.Key(Shift|Ctrl, KeyHome)
	if got := copied(tt); got != "Alpha\nBe" {
		t.Fatalf("extending to the start copied %q", got)
	}
}

func TestSelectableContainerScopesAndControls(t *testing.T) {
	value, clicks := NewSignal("editable"), 0
	tt := NewTester(func() {
		Column().Children(func() {
			Column().Selectable().Style(style.Gap(8)).Children(func() {
				Text("Outer start")
				Button("Press me").OnClick(func() { clicks++ })
				TextInput(value).Label("Input")
				Column().Selectable().Children(func() {
					Text("Inner first")
					Text("Inner second")
				})
				Text("Hidden").Hidden(true)
				Box().Disabled(true).Children(func() { Text("Disabled") })
				Text("Excluded").Unselectable()
				Box().Unselectable().Children(func() { Text("Excluded child") })
				Text("Outer end")
			})
			Text("Outside").Selectable()
		})
	}, 400, 450)
	selectBetween(t, tt, "Outer start", 0, "Outer end", 9)
	tt.Key(Cmd, KeyA)
	if got := copied(tt); got != "Outer start\nOuter end" {
		t.Fatalf("outer container copied %q", got)
	}
	selectBetween(t, tt, "Inner first", 0, "Inner second", 12)
	tt.Key(Cmd, KeyA)
	if got := copied(tt); got != "Inner first\nInner second" {
		t.Fatalf("inner container copied %q", got)
	}
	if err := tt.Click("Press me"); err != nil || clicks != 1 {
		t.Fatalf("the button no longer clicks: err=%v, clicks=%d", err, clicks)
	}
	tt.SetClipboard("kept")
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "kept" {
		t.Error("copy after leaving the selection changed the clipboard")
	}
	tt.Focus("Input")
	tt.Key(Cmd, KeyA)
	tt.Type("changed")
	if value.Peek() != "changed" {
		t.Errorf("the input no longer edits its own text: %q", value.Peek())
	}
	selectBetween(t, tt, "Outside", 0, "Outside", 7)
	if got := copied(tt); got != "Outside" {
		t.Errorf("a text alone copied %q", got)
	}
	// The cursor shows text over texts that can be selected.
	tt.MoveTo(textAt(t, tt, "Outer start", 3))
	if tt.Cursor() != style.CursorText {
		t.Errorf("cursor %v over selectable text", tt.Cursor())
	}
}

func TestSelectableContainerTextChanges(t *testing.T) {
	first, other, shown := NewSignal("café 日本語 🎉"), NewSignal("Unselected"), NewSignal(true)
	tt := NewTester(func() {
		Column().Selectable().Style(style.Padding(12), style.Gap(8)).Children(func() {
			Show(shown.Get, func() { Text(first.Get) })
			Text(other.Get)
			RichText(func() {
				Text("Read ")
				Link("the guide", "https://example.com")
				Text(" and more.")
			})
		})
	}, 300, 180)
	const rich = "Read the guide and more."
	selectBetween(t, tt, first.Peek(), 5, rich, 14)
	if got := copied(tt); got != "日本語 🎉\nUnselected\nRead the guide" {
		t.Fatalf("copied %q", got)
	}
	// Text added at the end, as a reply being written, keeps it; so does a
	// resize, which lays the texts out again.
	first.Set(first.Peek() + "!")
	tt.Resize(260, 250)
	if got := copied(tt); got != "日本語 🎉!\nUnselected\nRead the guide" {
		t.Fatalf("growing or resizing lost the selection: %q", got)
	}
	first.Set("different text")
	tt.Frame()
	tt.SetClipboard("kept")
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "kept" {
		t.Fatal("a selection survived a change to its text")
	}
	selectBetween(t, tt, first.Peek(), 0, rich, 14)
	shown.Set(false)
	tt.Frame()
	tt.SetClipboard("kept")
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "kept" {
		t.Fatal("a selection survived the removal of its end")
	}
	// A press on a link opens it, and selects nothing.
	tt.ClickAt(textAt(t, tt, rich, 7))
	if !slices.Equal(tt.OpenedURLs(), []string{"https://example.com"}) {
		t.Fatalf("opened %q", tt.OpenedURLs())
	}
}

func TestSelectableContainerInactiveWindowAndDisable(t *testing.T) {
	disabled := NewSignal(false)
	tt := NewTester(func() {
		Column().Selectable().Style(style.Gap(8)).Children(func() {
			Text("First").Disabled(disabled)
			Text("Last")
		})
	}, 200, 100)
	shows := func() bool {
		tn, ok := tt.e.ext[tt.find("Last")].widgetOf().(*textNode)
		if !ok {
			return false
		}
		a, b, show := tn.selShown()
		return show && a != b
	}
	selectBetween(t, tt, "First", 0, "Last", 4)
	if !shows() {
		t.Fatal("the selection does not show")
	}
	tt.SetFocused(false)
	if shows() {
		t.Fatal("the selection shows while the window is in the background")
	}
	tt.SetFocused(true)
	if !shows() {
		t.Fatal("the selection did not come back with the window")
	}
	disabled.Set(true)
	tt.Frame()
	tt.Frame()
	if shows() {
		t.Fatal("disabling an end left the selection")
	}
	tt.SetClipboard("kept")
	tt.Key(Cmd, KeyA)
	tt.Key(Cmd, KeyC)
	if tt.Clipboard() != "Last" {
		t.Fatalf("select all with a text disabled copied %q", tt.Clipboard())
	}
}

func TestSelectableContainerScroll(t *testing.T) {
	var paragraphs []string
	for i := range 12 {
		paragraphs = append(paragraphs, fmt.Sprintf("Paragraph %02d", i))
	}
	tt := NewTester(func() {
		Column().Selectable().Label("scroll").Style(style.Width(300), style.Height(120), style.Gap(8), style.Overflow(style.Scroll)).Children(func() {
			for _, p := range paragraphs {
				Text(p)
			}
		})
	}, 400, 200)
	tt.Drag(textAt(t, tt, paragraphs[0], 0), Point{150, 190})
	got := copied(tt)
	if !strings.HasPrefix(got, "Paragraph 00\n") || strings.Contains(got, paragraphs[11]) {
		t.Fatalf("a drag past the scroll view copied %q, want the paragraphs in view", got)
	}
}

func TestSelectableSelectedTextsAndCopyData(t *testing.T) {
	var doc Element
	var seen [][]SelectedText
	var selecting []bool
	tt := NewTester(func() {
		doc = Column().Selectable().CopyData(func(parts []SelectedText) transfer.Data {
			var b strings.Builder
			for i, p := range parts {
				if i > 0 {
					b.WriteString("\n\n")
				}
				b.WriteString(string([]rune(p.Text)[p.Start:p.End]))
			}
			return transfer.TextData(b.String())
		}).Style(style.Gap(8)).Children(func() {
			Text("One two")
			Text("Three four")
		})
		Effect(func() {
			seen = append(seen, doc.SelectedTexts())
			selecting = append(selecting, doc.Selecting())
		})
	}, 300, 120)
	tt.PressButton(textAt(t, tt, "One two", 4), 0, 1)
	tt.MoveTo(textAt(t, tt, "Three four", 5))
	if !doc.Selecting() {
		t.Fatal("not selecting while the button is down")
	}
	tt.ReleaseButton(textAt(t, tt, "Three four", 5), 0)
	parts := seen[len(seen)-1]
	if doc.Selecting() || selecting[len(selecting)-1] || len(parts) != 2 ||
		parts[0].Text != "One two" || parts[0].Start != 4 || parts[0].End != 7 ||
		parts[1].Text != "Three four" || parts[1].Start != 0 || parts[1].End != 5 {
		t.Fatalf("selected %+v, selecting %v", parts, doc.Selecting())
	}
	if !slices.Contains(selecting, true) {
		t.Fatal("the effect never saw the pointer selecting")
	}
	if got := copied(tt); got != "two\n\nThree" {
		t.Fatalf("CopyData copied %q", got)
	}
}

func TestSelectableTextMenuAndCommands(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Padding(10)).Children(func() {
			Text("Hello world").Selectable()
		})
	}, 300, 100)
	tt.RightClickAt(textAt(t, tt, "Hello world", 2))
	if !slices.Equal(tt.Menu(), []string{"Copy", "-", "Select All"}) {
		t.Fatalf("menu %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem("Copy"); err == nil {
		t.Fatal("Copy enabled without a selection")
	}
	if err := tt.ChooseMenuItem("Select All"); err != nil {
		t.Fatal(err)
	}
	if !commandEnabled(tt, "copy") || commandEnabled(tt, "paste") || commandEnabled(tt, "cut") {
		t.Fatal("the Edit menu's commands of a selected text")
	}
	tt.SetClipboard("")
	tt.Command("copy")
	if tt.Clipboard() != "Hello world" {
		t.Fatalf("copied %q", tt.Clipboard())
	}
}

// TestSelectableContainerPastLineEnd drags to the right of a short line,
// within its text's box: the selection ends at that text's end, not in a
// longer line nearer the pointer.
func TestSelectableContainerPastLineEnd(t *testing.T) {
	const long, short = "A much longer first paragraph here.", "Short."
	tt := NewTester(func() {
		Column().Selectable().Style(style.Padding(10), style.Gap(4)).Children(func() {
			Text(long)
			Text(short)
		})
	}, 400, 120)
	end := textAt(t, tt, short, len(short))
	tt.Drag(textAt(t, tt, long, 2), Point{380, end.Y})
	if got, want := copied(tt), "much longer first paragraph here.\nShort."; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
}

// TestSelectableContainerOwnMenuAndKeys gives a container a context menu
// and keys of its own before Selectable: they stay, beside the
// selection's Copy, Select All and keys.
func TestSelectableContainerOwnMenuAndKeys(t *testing.T) {
	var keys, extra int
	tt := NewTester(func() {
		Column().OnKey(func(k KeyEvent) bool {
			if k.Mods == Cmd|Shift && k.Key == KeyC {
				keys++
				return true
			}
			return false
		}).ContextMenu(func(m *Menu) {
			m.EditItems()
			m.Item("Extra").OnClick(func() { extra++ })
		}).Selectable().Style(style.Padding(10), style.Gap(8)).Children(func() {
			Text("One two")
			Text("Three four")
		})
	}, 300, 120)
	selectBetween(t, tt, "One two", 4, "Three four", 5)
	// The context menu on the selection keeps it.
	tt.RightClickAt(textAt(t, tt, "Three four", 2))
	if !slices.Equal(tt.Menu(), []string{"Copy", "-", "Select All", "Extra"}) {
		t.Fatalf("menu %q", tt.Menu())
	}
	tt.SetClipboard("")
	if err := tt.ChooseMenuItem("Copy"); err != nil || tt.Clipboard() != "two\nThree" {
		t.Fatalf("the menu's Copy copied %q (%v)", tt.Clipboard(), err)
	}
	tt.RightClickAt(textAt(t, tt, "One two", 1))
	if err := tt.ChooseMenuItem("Extra"); err != nil || extra != 1 {
		t.Fatalf("Extra chosen %d times (%v)", extra, err)
	}
	selectBetween(t, tt, "One two", 4, "Three four", 5)
	tt.Key(Cmd|Shift, KeyC)
	if keys != 1 {
		t.Errorf("the container's own key ran %d times", keys)
	}
	if got := copied(tt); got != "two\nThree" {
		t.Errorf("Cmd+C copied %q", got)
	}
}

// Dragging a selection near the bottom of the scroll container it is in
// scrolls it, a step every frame while the pointer stays, the selection
// following the text coming in; letting go stops it.
func TestSelectionDragScrolls(t *testing.T) {
	var lines []string
	for i := range 40 {
		lines = append(lines, fmt.Sprintf("Line %d of the text.", i))
	}
	tt := NewTester(func() {
		ScrollView().Label("scroller").Style(style.Height(200)).Children(func() {
			Column().Selectable().Style(style.Gap(4)).Children(func() {
				for _, l := range lines {
					Text(l)
				}
			})
		})
	}, 300, 200)
	scroller := tt.find("scroller")
	from := textAt(t, tt, lines[0], 2)
	tt.PressButton(from, 0, 1)
	tt.MoveTo(Point{X: 100, Y: 195})
	first := tt.e.x(scroller).scroll.scrollY
	if first <= 0 {
		t.Fatalf("near the bottom, the container did not scroll: %v", first)
	}
	for range 10 {
		tt.Advance(16 * time.Millisecond)
	}
	later := tt.e.x(scroller).scroll.scrollY
	if later <= first {
		t.Fatalf("held near the bottom, it stopped at %v", later)
	}
	tt.ReleaseButton(Point{X: 100, Y: 195}, 0)
	text := copied(tt)
	if !strings.HasPrefix(text, "ne 0 of the text.\nLine 1") || strings.Count(text, "\n") < 8 {
		t.Errorf("the selection did not follow the scroll: %q", text)
	}
	stopped := tt.e.x(scroller).scroll.scrollY
	tt.Advance(100 * time.Millisecond)
	if tt.e.x(scroller).scroll.scrollY != stopped {
		t.Error("let go, it goes on scrolling")
	}
}

// A selectable text alone in a scroll container scrolls it too.
func TestSelectableTextDragScrolls(t *testing.T) {
	var b strings.Builder
	for i := range 40 {
		fmt.Fprintf(&b, "Line %d of the text.\n", i)
	}
	long := strings.TrimSuffix(b.String(), "\n")
	tt := NewTester(func() {
		ScrollView().Label("scroller").Style(style.Height(200)).Children(func() {
			Text(long).Selectable()
		})
	}, 300, 200)
	scroller := tt.find("scroller")
	tt.PressButton(textAt(t, tt, long, 0), 0, 1)
	tt.MoveTo(Point{X: 100, Y: 198})
	for range 10 {
		tt.Advance(16 * time.Millisecond)
	}
	if tt.e.x(scroller).scroll.scrollY <= 0 {
		t.Fatal("near the bottom, the container did not scroll")
	}
	tn := tt.e.ext[tt.find(long)].widgetOf().(*textNode)
	before := tn.caret
	tt.Advance(16 * time.Millisecond)
	if tn.caret <= before {
		t.Errorf("the selection stays at %d as the text scrolls", tn.caret)
	}
	tt.ReleaseButton(Point{X: 100, Y: 198}, 0)
	stopped := tt.e.x(scroller).scroll.scrollY
	tt.Advance(100 * time.Millisecond)
	if tt.e.x(scroller).scroll.scrollY != stopped {
		t.Error("let go, it goes on scrolling")
	}
}

// What CopyData copies follows the texts selected as they grow, by Cmd+C,
// the copy command and the context menu.
func TestSelectableCopyDataAsTheTextsGrow(t *testing.T) {
	a, b := NewSignal("Alpha beta"), NewSignal("Gamma")
	var parts []SelectedText
	tt := NewTester(func() {
		Column().Selectable().Style(style.Padding(12), style.Gap(8)).CopyData(func(p []SelectedText) transfer.Data {
			parts = p
			s := ""
			for _, x := range p {
				s += string([]rune(x.Text)[x.Start:x.End]) + "|"
			}
			return transfer.TextData(s)
		}).Children(func() {
			Text(a)
			Text(b)
		})
	}, 300, 150)
	selectBetween(t, tt, a.Peek(), 6, b.Peek(), 3)
	b.Set("Gamma delta")
	tt.Frame()
	if got := copied(tt); got != "beta|Gam|" {
		t.Errorf("the last grew: copied %q (%+v)", got, parts)
	}
	a.Set("Alpha beta and more")
	tt.Frame()
	tt.SetClipboard("")
	tt.Command("copy")
	if got := tt.Clipboard(); got != "beta and more|Gam|" {
		t.Errorf("the first grew: copied %q", got)
	}
	tt.RightClickAt(textAt(t, tt, b.Peek(), 1))
	tt.SetClipboard("")
	if err := tt.ChooseMenuItem("Copy"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "beta and more|Gam|" {
		t.Errorf("the menu copied %q", got)
	}
}
