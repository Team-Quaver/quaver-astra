package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// shifted moves an element 150 DIPs to the right of where the layout puts
// it.
var shifted = style.Transform{X: 150}

// A posed text input's context menu, opened over its first letter where
// its pose shows it, puts the caret before it: the press's point goes
// into the box the layout gave the input, not its distance from that box.
func TestTransformedTextInputMenuAt(t *testing.T) {
	value := NewSignal("hi")
	var in *TextInputElement
	tt := NewTester(func() {
		in = TextInput(value)
		in.Style(style.Width(200), style.Pose(shifted))
	}, 400, 100)
	tt.e.handle(func() { in.SetTextSelection(2, 2) })
	r := tt.e.shownBox(in.node())
	l, top, _, _ := tt.e.style(in.node()).edges()
	tt.RightClickAt(Point{r.X + l + 0.5, r.Y + top + 4})
	tt.CloseMenu()
	if a, b := in.TextSelection(); a != 0 || b != 0 {
		t.Errorf("opened over its first letter, the menu put the caret at %d…%d", a, b)
	}
}

// So does a Text that can be selected.
func TestTransformedTextMenuAt(t *testing.T) {
	var el Element
	tt := NewTester(func() {
		el = Text("hi").Selectable().Style(style.Pose(shifted))
	}, 400, 100)
	tn := tt.e.textNode(el.node())
	tn.caret, tn.anchor = 2, 2
	r := tt.e.shownBox(el.node())
	tt.RightClickAt(Point{r.X + 0.5, r.Y + r.H/2})
	tt.CloseMenu()
	if tn.caret != 0 || tn.anchor != 0 {
		t.Errorf("opened over its first letter, the menu put the caret at %d…%d", tn.anchor, tn.caret)
	}
}

// In a posed RichText, and in a run posed in one, a run's context menu
// opens over its words where they show, assistive technology finds its
// link there, and its tooltip comes from there.
func TestTransformedRichTextLinkBoxes(t *testing.T) {
	for _, own := range []bool{false, true} {
		paragraph, run := style.Of(style.Position(style.Absolute), style.Left(10), style.Top(10), style.Pose(shifted)), style.Attr{}
		if own {
			paragraph, run = style.Of(paragraph, style.Pose(style.Transform{})), style.Of(run, style.Translate(150, 20))
		}
		tt := NewTester(func() {
			Box().Style(style.Width(400), style.Height(100)).ContextMenu(func(m *Menu) { m.Item("Around") }).Children(func() {
				RichText(func() {
					Text("aa ")
					Text("menu").OnClick(func() {}).Tooltip("Tip").Style(run).ContextMenu(func(m *Menu) { m.Item("Of the run") })
				}).Style(paragraph)
			})
		}, 400, 100)
		shown, _ := tt.Find("menu")
		laid := tt.e.absRect(tt.find("menu"))
		if shown.X < laid.X+140 {
			t.Fatalf("own pose %v: the run shows at %v, laid out at %v", own, shown, laid)
		}
		tt.RightClickAt(shown.Center())
		if got := tt.Menu(); !slices.Contains(got, "Of the run") {
			t.Errorf("own pose %v: over the run where it shows, the menu has %q", own, got)
		}
		tt.CloseMenu()
		link, ok := tt.AccessByRole(RoleLink, "menu")
		if !ok || !nearRect(link.Bounds, shown) {
			t.Errorf("own pose %v: assistive technology finds the link at %v, not %v", own, link.Bounds, shown)
		}
		id := tt.find("menu")
		tn := tt.e.textNode(tt.e.paraOf(tt.e.n(id).parent))
		if _, _, at := tn.linkTip(1); !nearRect(at, shown) {
			t.Errorf("own pose %v: the tooltip comes from %v, not %v", own, at, shown)
		}
	}
}
