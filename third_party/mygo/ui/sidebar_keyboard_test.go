package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestSidebarKeyboardScrollsAndSkipsDisabled(t *testing.T) {
	t.Run("keyboard navigation reveals off-screen items", func(t *testing.T) {
		selected := NewSignal("item-00")
		scroll := NewScrollState()
		var sb Element
		var items [30]Element

		tt := NewTester(func() {
			sb = Sidebar(selected, func() {
				for i := range len(items) {
					label := fmt.Sprintf("Item %02d", i)
					if i == 22 {
						label = "Zebra"
					}
					items[i] = SidebarItem(fmt.Sprintf("item-%02d", i), nil, label)
				}
			}).Style(style.Width(200), style.Height(150)).TrackScroll(scroll)
		}, 400, 300)
		defer tt.Close()

		tt.Click("Item 00")
		tt.Frame()
		if scroll.MaxY() <= 0 {
			t.Fatalf("setup: expected scrollable sidebar, maxY=%v", scroll.MaxY())
		}
		if scroll.Y() != 0 {
			t.Fatalf("setup: expected initial scrollY=0, got %v", scroll.Y())
		}

		inView := func(el Element) bool {
			box := tt.e.shownBox(sb.id)
			r := tt.e.shownBox(el.id)
			return r.Y >= box.Y-1 && r.Y+r.H <= box.Y+box.H+1
		}

		// End jumps to the bottom item and scrolls it into view.
		tt.Key(0, KeyEnd)
		tt.Frame()
		if selected.Peek() != "item-29" {
			t.Fatalf("End selected %q, want item-29", selected.Peek())
		}
		if scroll.Y() <= 0 || !inView(items[29]) {
			t.Fatalf("End did not reveal bottom item: scrollY=%v item=%+v box=%+v",
				scroll.Y(), tt.e.shownBox(items[29].id), tt.e.shownBox(sb.id))
		}

		endScroll := scroll.Y()

		// Home jumps back to the first item and scrolls back to top.
		tt.Key(0, KeyHome)
		tt.Frame()
		if selected.Peek() != "item-00" {
			t.Fatalf("Home selected %q, want item-00", selected.Peek())
		}
		if scroll.Y() >= endScroll || !inView(items[0]) {
			t.Fatalf("Home did not reveal top item: scrollY=%v endScroll=%v item=%+v box=%+v",
				scroll.Y(), endScroll, tt.e.shownBox(items[0].id), tt.e.shownBox(sb.id))
		}

		// Type-ahead jumps to off-screen "Zebra" and scrolls it into view.
		tt.Key(0, KeyZ)
		tt.Frame()
		if selected.Peek() != "item-22" {
			t.Fatalf("typing z selected %q, want item-22", selected.Peek())
		}
		if scroll.Y() <= 0 || !inView(items[22]) {
			t.Fatalf("type-ahead did not reveal Zebra: scrollY=%v item=%+v box=%+v",
				scroll.Y(), tt.e.shownBox(items[22].id), tt.e.shownBox(sb.id))
		}

		// Stepping Down from the top past the bottom edge keeps the chosen item visible.
		tt.Key(0, KeyHome)
		tt.Frame()
		for i := 1; i <= 12; i++ {
			tt.Key(0, KeyDown)
			tt.Frame()
			if !inView(items[i]) {
				t.Fatalf("KeyDown #%d did not keep item-%02d in view: scrollY=%v item=%+v box=%+v",
					i, i, scroll.Y(), tt.e.shownBox(items[i].id), tt.e.shownBox(sb.id))
			}
		}

		// Stepping Up back toward the top scrolls back up to keep the chosen item visible.
		for i := 11; i >= 0; i-- {
			tt.Key(0, KeyUp)
			tt.Frame()
			if !inView(items[i]) {
				t.Fatalf("KeyUp to item-%02d did not keep it in view: scrollY=%v item=%+v box=%+v",
					i, scroll.Y(), tt.e.shownBox(items[i].id), tt.e.shownBox(sb.id))
			}
		}

		// Pressing Up at the first item after scrolling it off-screen still reveals it.
		scroll.ScrollTo(0, scroll.MaxY())
		tt.Frame()
		if inView(items[0]) {
			t.Fatalf("setup: expected item-00 off-screen after ScrollTo maxY, scrollY=%v", scroll.Y())
		}
		tt.Key(0, KeyUp)
		tt.Frame()
		if selected.Peek() != "item-00" || !inView(items[0]) {
			t.Fatalf("KeyUp at top edge did not reveal item-00: selected=%q scrollY=%v item=%+v box=%+v",
				selected.Peek(), scroll.Y(), tt.e.shownBox(items[0].id), tt.e.shownBox(sb.id))
		}
	})

	t.Run("keyboard and AccessFocus skip disabled items and disabled sections", func(t *testing.T) {
		selected := NewSignal("b")
		changes := 0
		tt := NewTester(func() {
			Sidebar(selected, func() {
				SidebarSection("Primary", nil, func() {
					SidebarItem("a", nil, "Alpha").Disabled(true)
					SidebarItem("b", nil, "Bravo")
					SidebarItem("c", nil, "Charlie").Disabled(true)
					SidebarItem("d", nil, "Delta")
				})
				SidebarSection("Locked", nil, func() {
					SidebarItem("e", nil, "Echo")
				}).Disabled(true)
				SidebarSection("More", nil, func() {
					SidebarItem("f", nil, "Foxtrot")
					SidebarItem("g", nil, "Golf").Disabled(true)
				})
			}).Style(style.Width(200), style.Height(300)).OnChange(func() { changes++ })
		}, 400, 360)
		defer tt.Close()

		tt.Click("Bravo")
		tt.Frame()
		changes = 0

		// Down skips disabled Charlie -> Delta.
		tt.Key(0, KeyDown)
		if selected.Peek() != "d" || changes != 1 {
			t.Fatalf("Down from Bravo chose %q (changes=%d), want d (1)", selected.Peek(), changes)
		}

		// Down skips Echo inside disabled Locked section -> Foxtrot.
		tt.Key(0, KeyDown)
		if selected.Peek() != "f" || changes != 2 {
			t.Fatalf("Down from Delta chose %q (changes=%d), want f (2)", selected.Peek(), changes)
		}

		// Down at last enabled item (Golf is disabled) stays on Foxtrot without firing OnChange.
		tt.Key(0, KeyDown)
		if selected.Peek() != "f" || changes != 2 {
			t.Fatalf("Down past last enabled item chose %q (changes=%d), want f (2)", selected.Peek(), changes)
		}

		// Up skips disabled Locked section -> Delta.
		tt.Key(0, KeyUp)
		if selected.Peek() != "d" || changes != 3 {
			t.Fatalf("Up from Foxtrot chose %q (changes=%d), want d (3)", selected.Peek(), changes)
		}

		// Home lands on first enabled item (Bravo, skipping disabled Alpha).
		tt.Key(0, KeyHome)
		if selected.Peek() != "b" || changes != 4 {
			t.Fatalf("Home chose %q (changes=%d), want b (4)", selected.Peek(), changes)
		}

		// End lands on last enabled item (Foxtrot, skipping disabled Golf).
		tt.Key(0, KeyEnd)
		if selected.Peek() != "f" || changes != 5 {
			t.Fatalf("End chose %q (changes=%d), want f (5)", selected.Peek(), changes)
		}

		// Type-ahead ignores disabled Charlie and Echo.
		tt.Key(0, KeyC)
		if selected.Peek() != "f" || changes != 5 {
			t.Fatalf("typing c selected disabled Charlie: %q (changes=%d)", selected.Peek(), changes)
		}
		tt.Key(0, KeyE)
		if selected.Peek() != "f" || changes != 5 {
			t.Fatalf("typing e selected Echo in disabled section: %q (changes=%d)", selected.Peek(), changes)
		}

		// Assistive technology AccessFocus on a disabled item does not select it.
		charlie := accessNode(t, tt.accessTree(), platform.RoleTreeItem, "Charlie")
		tt.e.accessAction(platform.SurfaceEvent{Kind: platform.AccessAction, ID: charlie.ID, Action: platform.AccessFocus})
		tt.Frame()
		if selected.Peek() != "f" || changes != 5 {
			t.Fatalf("AccessFocus on disabled Charlie selected %q (changes=%d), want f (5)", selected.Peek(), changes)
		}
	})

	t.Run("stepping from a disabled selected item moves in requested direction", func(t *testing.T) {
		selected := NewSignal("b")
		tt := NewTester(func() {
			Sidebar(selected, func() {
				SidebarItem("a", nil, "Alpha")
				SidebarItem("b", nil, "Bravo").Disabled(true)
				SidebarItem("c", nil, "Charlie")
			}).Style(style.Width(200), style.Height(200))
		}, 400, 300)
		defer tt.Close()

		// Focus the sidebar via Tab while disabled item "b" is programmatically selected.
		tt.Key(0, KeyTab)
		tt.Key(0, KeyDown)
		if selected.Peek() != "c" {
			t.Fatalf("Down from disabled b chose %q, want c", selected.Peek())
		}

		selected.Set("b")
		tt.Frame()
		tt.Key(0, KeyUp)
		if selected.Peek() != "a" {
			t.Fatalf("Up from disabled b chose %q, want a", selected.Peek())
		}
	})

	t.Run("all disabled items are safe no-ops", func(t *testing.T) {
		selected := NewSignal("")
		changes := 0
		tt := NewTester(func() {
			Sidebar(selected, func() {
				SidebarItem("a", nil, "Alpha").Disabled(true)
				SidebarItem("b", nil, "Bravo").Disabled(true)
			}).Style(style.Width(200), style.Height(200)).OnChange(func() { changes++ })
		}, 400, 300)
		defer tt.Close()

		tt.Key(0, KeyTab)
		for _, k := range []Key{KeyDown, KeyUp, KeyHome, KeyEnd, KeyA} {
			tt.Key(0, k)
		}
		if selected.Peek() != "" || changes != 0 {
			t.Fatalf("all disabled sidebar changed selection to %q (changes=%d)", selected.Peek(), changes)
		}
	})

	t.Run("AccessFocus respects disabled ancestor above Sidebar", func(t *testing.T) {
		selected := NewSignal("a")
		changes := 0
		tt := NewTester(func() {
			Box().Disabled(true).Children(func() {
				Sidebar(selected, func() {
					SidebarItem("a", nil, "Alpha")
					SidebarItem("b", nil, "Bravo")
				}).Style(style.Width(200), style.Height(200)).OnChange(func() { changes++ })
			})
		}, 400, 300)
		defer tt.Close()

		bravo := accessNode(t, tt.accessTree(), platform.RoleTreeItem, "Bravo")
		tt.e.accessAction(platform.SurfaceEvent{Kind: platform.AccessAction, ID: bravo.ID, Action: platform.AccessFocus})
		tt.Frame()
		if selected.Peek() != "a" || changes != 0 {
			t.Fatalf("AccessFocus inside disabled ancestor selected %q (changes=%d), want a (0)", selected.Peek(), changes)
		}
	})

	t.Run("keyboard navigation skips items inside exiting subtrees", func(t *testing.T) {
		selected := NewSignal("a")
		showMid := NewSignal(true)
		leaving := style.Of(
			Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}),
			style.Exit(style.Opacity(0)),
		)
		tt := NewTester(func() {
			Sidebar(selected, func() {
				SidebarItem("a", nil, "Alpha")
				Show(showMid, func() {
					Box().Style(leaving).Children(func() {
						SidebarItem("b", nil, "Bravo")
					})
				})
				SidebarItem("c", nil, "Charlie")
			}).Style(style.Width(200), style.Height(200))
		}, 400, 300)
		defer tt.Close()

		tt.Click("Alpha")
		tt.Frame()

		showMid.Set(false)
		tt.Frame()
		// Mid subtree is exiting now; Down should skip Bravo and land on Charlie.
		tt.Key(0, KeyDown)
		if selected.Peek() != "c" {
			t.Fatalf("Down while mid subtree exiting chose %q, want c", selected.Peek())
		}
	})
}
