package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestComboboxInlineChoice(t *testing.T) {
	for _, action := range []string{"first", "arrows", "click"} {
		t.Run(action, func(t *testing.T) {
			query := NewSignal("")
			var picked []string
			tt := NewTester(func() {
				cb := ComboboxBase(query)
				cb.Input.Label("Search").AutoFocus()
				cb.Inline(func(panel Element) {
					for _, v := range []string{"Alpha", "Beta"} {
						cb.Item(v).OnClick(func() { picked = append(picked, v) }).
							Children(func() { Text(v) })
					}
				})
			}, 300, 200)
			defer tt.Close()
			want := "Beta"
			switch action {
			case "first":
				tt.Key(0, KeyEnter)
				want = "Alpha"
			case "arrows":
				tt.Key(0, KeyDown)
				tt.Key(0, KeyUp)
				tt.Key(0, KeyDown)
				tt.Key(0, KeyEnter)
			case "click":
				if err := tt.Click("Beta"); err != nil {
					t.Fatal(err)
				}
			}
			if !slices.Equal(picked, []string{want}) || query.Peek() != want {
				t.Fatalf("picked %q, text %q, want %q", picked, query.Peek(), want)
			}
			wantFocus(t, tt, "Search")
			if !tt.HasText("Alpha") || !tt.HasText("Beta") {
				t.Fatal("choosing an option closed the panel")
			}
		})
	}
}

func TestComboboxInlineFilter(t *testing.T) {
	for _, empty := range []bool{false, true} {
		t.Run(fmt.Sprintf("Empty=%v", empty), func(t *testing.T) {
			query := NewSignal("")
			var cb *ComboboxParts
			tt := NewTester(func() {
				cb = ComboboxBase(query)
				cb.Input.Label("Search").AutoFocus()
				cb.Inline(func(panel Element) {
					matches := func() []string { return matching([]string{"Alpha", "Beta"}, cb.Filter()) }
					For(matches, func(v string) string { return v }, func(v string) {
						cb.Item(v).Children(func() { Text(v) })
					})
					if empty {
						cb.Empty(func() { Text("No matches") })
					}
				})
			}, 300, 200)
			defer tt.Close()
			tt.Type("zz")
			tt.Key(0, KeyDown)
			tt.Key(0, KeyEnter)
			if cb.Filter() != "zz" || tt.HasText("Alpha") || tt.HasText("No matches") != empty {
				t.Fatalf("no matches, filter %q, showing %q", cb.Filter(), tt.Texts())
			}
			if empty {
				if err := tt.Click("No matches"); err != nil {
					t.Fatal(err)
				}
				wantFocus(t, tt, "Search")
			}
			tt.Key(Cmd, KeyA)
			tt.Type("be")
			tt.Key(0, KeyEnter)
			if query.Peek() != "Beta" || cb.Filtering() || !cb.Open() {
				t.Fatalf("filtered choice %q, filtering %v, open %v", query.Peek(), cb.Filtering(), cb.Open())
			}
		})
	}
}

func TestComboboxInlineRemount(t *testing.T) {
	visible := NewSignal(true)
	query := NewSignal("")
	var cb *ComboboxParts
	tt := NewTester(func() {
		cb = ComboboxBase(query)
		cb.Input.Label("Search").AutoFocus()
		Show(visible, func() {
			cb.Inline(func(panel Element) {
				panel.Label("Results").Style(style.Width(200), style.Height(100))
				For(func() []string { return matching([]string{"Alpha"}, cb.Filter()) },
					func(v string) string { return v }, func(v string) {
						cb.Item(v).Label(v).Style(style.Height(24)).Children(func() { Text(v) })
					})
			})
		})
	}, 300, 200)
	defer tt.Close()
	tt.UseScreenReader()
	// Clicking empty space inside the inline panel leaves the focus in the input.
	r, ok := tt.Find("Results")
	if !ok {
		t.Fatal("inline panel missing")
	}
	tt.ClickAt(Point{r.X + r.W/2, r.Y + r.H - 10})
	wantFocus(t, tt, "Search")
	tt.Type("a")
	visible.Set(false)
	tt.Frame()
	if _, ok := cb.Highlighted(); ok || cb.Open() || cb.Filtering() {
		t.Fatal("removed panel kept its highlight, open state or filter")
	}
	if in, _ := accessNodeOf(tt, "Search"); in.States&platform.AccessExpanded != 0 || len(in.Controls) != 0 {
		t.Fatalf("removed panel left input expanded=%v controls=%v", in.States&platform.AccessExpanded != 0, in.Controls)
	}
	// Typing while unmounted opens nothing visible; remounting with no matches
	// still marks the input expanded and controlling the inline list.
	tt.Type("zz")
	visible.Set(true)
	tt.Frame()
	in, _ := accessNodeOf(tt, "Search")
	list, ok := accessNodeOf(tt, "Results")
	if !ok || in.States&platform.AccessExpanded == 0 || !slices.Contains(in.Controls, list.ID) {
		t.Fatalf("remounted empty panel: expanded=%v controls=%v want %d", in.States&platform.AccessExpanded != 0, in.Controls, list.ID)
	}
	visible.Set(false)
	tt.Frame()
	visible.Set(true)
	tt.Frame()
	if v, ok := cb.Highlighted(); !ok || v != "Alpha" || !cb.Open() {
		t.Fatalf("remounted panel highlighted %q, open %v", v, cb.Open())
	}
	if len(tt.Untracked()) != 0 || len(tt.OwnedWrites()) != 0 {
		t.Fatalf("untracked %v, writes %v", tt.Untracked(), tt.OwnedWrites())
	}
}

func TestComboboxInlineEscape(t *testing.T) {
	for _, focus := range []string{"Search", "Other"} {
		t.Run(focus, func(t *testing.T) {
			open := NewSignal(true)
			tt := NewTester(func() {
				Dialog(open, func(Element) {
					cb := ComboboxBase(NewSignal(""))
					cb.Input.Label("Search").AutoFocus()
					cb.Inline(func(panel Element) {
						cb.Item("Alpha").Children(func() { Text("Alpha") })
					})
					Button("Other")
				})
			}, 400, 300)
			defer tt.Close()
			tt.Type("al")
			if focus == "Other" {
				tt.Key(0, KeyTab)
			}
			wantFocus(t, tt, focus)
			if !tt.HasText("Alpha") {
				t.Fatal("inline options closed")
			}
			tt.Key(0, KeyEscape)
			if open.Peek() || tt.HasText("Alpha") {
				t.Fatal("Escape did not close the containing dialog")
			}
			if len(tt.Untracked()) != 0 || len(tt.OwnedWrites()) != 0 {
				t.Fatalf("untracked %v, writes %v", tt.Untracked(), tt.OwnedWrites())
			}
		})
	}
}

func TestComboboxInlineScrollAndAccessibility(t *testing.T) {
	tt := NewTester(func() {
		cb := ComboboxBase(NewSignal(""))
		cb.Input.Label("Search").AutoFocus()
		cb.Inline(func(panel Element) {
			panel.Label("Results").Style(style.Height(120), style.Overflow(style.Scroll))
			for i := range 40 {
				v := fmt.Sprintf("Option %02d", i)
				cb.Item(v).Label(v).Style(style.Height(24)).Children(func() { Text(v) })
			}
		})
	}, 300, 220)
	defer tt.Close()
	tt.UseScreenReader()
	in, _ := accessNodeOf(tt, "Search")
	list, ok := accessNodeOf(tt, "Results")
	if !ok || in.States&platform.AccessExpanded == 0 || !slices.Contains(in.Controls, list.ID) {
		t.Fatalf("the field controls %v, want the inline list %d", in.Controls, list.ID)
	}
	f, ok := accessNodeOf(tt, "Option 00")
	if !ok || tt.accessTree().Focus != f.ID || f.PosInSet != 1 || f.SetSize != 40 {
		t.Fatalf("initial accessible choice %+v", f)
	}
	first, _ := tt.Find("Option 00")
	p := Point{first.X + first.W/2, first.Y + first.H/2}
	tt.MoveTo(p)
	for range 15 {
		tt.Scroll(p, 0, 120)
	}
	last, ok := tt.Find("Option 39")
	if !ok || last.Y > first.Y+120 {
		t.Fatalf("wheel pulled back to highlight: %v", last)
	}
	tt.MoveTo(Point{295, 215})
	for range 30 {
		tt.Key(0, KeyUp)
	}
	top, ok := tt.Find("Option 05")
	if !ok || top.Y < first.Y || top.Y+top.H > first.Y+120 {
		t.Fatalf("arrow did not reveal earlier option: %v", top)
	}
}
