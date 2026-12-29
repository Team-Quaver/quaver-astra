package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Tab and Shift+Tab inside a Toolbar or Sidebar mounted in a modal
// Dialog must stay trapped within the dialog and never focus background
// controls behind the backdrop.
func TestTabOrderModalTrapsToolbarAndSidebar(t *testing.T) {
	t.Run("toolbar in dialog stays inside modal", func(t *testing.T) {
		open := NewSignal(true)
		bgClicks := 0
		tt := NewTester(func() {
			Column().Children(func() {
				Button("Background").OnClick(func() { bgClicks++ })
				Dialog(open, func(panel Element) {
					Column().Children(func() {
						Toolbar(func() {
							Button("Bold")
							Button("Italic")
						})
						Button("Save")
					})
				})
			})
		}, 400, 300)
		defer tt.Close()

		tt.Click("Bold")
		if !focused(tt, "Bold") {
			t.Fatal("Bold did not take focus")
		}
		tt.Key(0, KeyTab)
		if !focused(tt, "Save") {
			t.Fatalf("Tab from dialog toolbar did not reach Save (focused=%v, background=%v)", tt.e.focused, focused(tt, "Background"))
		}
		tt.Key(Shift, KeyTab)
		if !focused(tt, "Bold") {
			t.Fatal("Shift+Tab from Save did not return to toolbar")
		}
		tt.Key(Shift, KeyTab)
		if !focused(tt, "Save") {
			t.Fatalf("Shift+Tab from dialog toolbar escaped modal (focused=%v, background=%v)", tt.e.focused, focused(tt, "Background"))
		}
		tt.Key(0, KeySpace)
		if bgClicks != 0 {
			t.Fatalf("background button clicked %d times while modal was open", bgClicks)
		}
	})

	t.Run("toolbar alone in dialog never escapes to background", func(t *testing.T) {
		open := NewSignal(true)
		tt := NewTester(func() {
			Column().Children(func() {
				Button("Background")
				Dialog(open, func(panel Element) {
					Toolbar(func() {
						Button("Bold")
						Button("Italic")
					})
				})
			})
		}, 400, 300)
		defer tt.Close()

		tt.Click("Bold")
		tt.Key(0, KeyTab)
		if focused(tt, "Background") {
			t.Fatal("Tab escaped dialog to Background")
		}
		tt.Key(Shift, KeyTab)
		if focused(tt, "Background") {
			t.Fatal("Shift+Tab escaped dialog to Background")
		}
	})

	t.Run("sidebar in dialog stays inside modal", func(t *testing.T) {
		open := NewSignal(true)
		place := NewSignal("general")
		tt := NewTester(func() {
			Column().Children(func() {
				Button("Background")
				Dialog(open, func(panel Element) {
					Row().Children(func() {
						Sidebar(place, func() {
							SidebarItem("general", nil, "General")
							SidebarItem("privacy", nil, "Privacy")
						})
						Button("Close")
					})
				})
			})
		}, 500, 300)
		defer tt.Close()

		tt.Click("General")
		tt.Key(0, KeyTab)
		if !focused(tt, "Close") {
			t.Fatalf("Tab from dialog sidebar did not reach Close (background=%v)", focused(tt, "Background"))
		}
		tt.Key(Shift, KeyTab)
		tt.Key(Shift, KeyTab)
		if !focused(tt, "Close") {
			t.Fatalf("Shift+Tab from dialog sidebar escaped modal (background=%v)", focused(tt, "Background"))
		}
	})

	t.Run("router page in dialog stays inside modal", func(t *testing.T) {
		open := NewSignal(true)
		r := NewRouter("/home")
		var header, confirm Element
		tt := NewTester(func() {
			Column().Children(func() {
				Button("Background")
				Dialog(open, func(panel Element) {
					Column().Children(func() {
						header = Button("Header")
						r.View(func(rt *Route) {
							switch {
							case rt.Match("/home"):
								rt.Title("Home")
								Link("Details", "/details")
							case rt.Match("/details"):
								rt.Title("Details")
								confirm = Button("Confirm")
							}
						})
					})
				})
			})
		}, 500, 300)
		defer tt.Close()

		tt.Click("Details")
		// Page container holds focus on navigation; Tab enters page, Shift+Tab goes to Header.
		tt.Key(0, KeyTab)
		if tt.e.focused != confirm.id {
			t.Fatalf("Tab from dialog router page did not focus Confirm (focused=%v, want=%v, background=%v)", tt.e.focused, confirm.id, focused(tt, "Background"))
		}
		tt.Key(Shift, KeyTab)
		if tt.e.focused != header.id {
			t.Fatalf("Shift+Tab from Confirm did not focus Header (focused=%v, want=%v, background=%v)", tt.e.focused, header.id, focused(tt, "Background"))
		}
	})
}

// Tab from a Toolbar inside a non-modal Popover moves to the popover's
// following control instead of jumping back to the root window.
func TestTabOrderToolbarInPopover(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Column().Children(func() {
			anchor := Button("Open")
			Popover(anchor, open, func(panel Element) {
				Column().Children(func() {
					Toolbar(func() {
						Button("Bold")
						Button("Italic")
					})
					Button("Apply")
				})
			})
			Button("After")
		})
	}, 400, 300)
	defer tt.Close()

	tt.Click("Bold")
	tt.Key(0, KeyTab)
	if !focused(tt, "Apply") {
		t.Fatalf("Tab from popover toolbar did not reach Apply (open=%v, after=%v)", focused(tt, "Open"), focused(tt, "After"))
	}
	tt.Click("Bold")
	tt.Key(Shift, KeyTab)
	if !focused(tt, "Open") {
		t.Fatalf("Shift+Tab from popover toolbar did not reach anchor Open (apply=%v, after=%v)", focused(tt, "Apply"), focused(tt, "After"))
	}
}

// Tab past a Toolbar, Sidebar, or Router page skips disabled,
// IgnoreInput, and Invisible subtrees instead of stalling, and runs
// onTabIn (such as selecting all text when entering a TextInput).
func TestTabOrderSkipsDisabledInertAndRunsOnTabIn(t *testing.T) {
	t.Run("toolbar skips disabled, inert, and invisible subtrees and selects TextInput", func(t *testing.T) {
		val := NewSignal("hello")
		tt := NewTester(func() {
			Column().Children(func() {
				Toolbar(func() {
					Button("Bold")
					Button("Italic")
				})
				Column().Disabled(true).Children(func() {
					Button("DisabledChild")
				})
				Column().IgnoreInput(true).Children(func() {
					Button("InertChild")
				})
				Column().Style(style.Invisible(true)).Children(func() {
					Button("InvisibleChild")
				})
				TextInput(val).Label("Name")
			})
		}, 400, 300)
		defer tt.Close()

		tt.Click("Bold")
		tt.Key(0, KeyTab)
		if !focused(tt, "Name") {
			t.Fatalf("Tab from toolbar stalled instead of reaching Name (focused=%v)", tt.e.focused)
		}
		// onTabIn selects all text in TextInput, so typing replaces "hello".
		tt.Type("world")
		if got := val.Peek(); got != "world" {
			t.Fatalf("TextInput after Tab from toolbar = %q, want %q (onTabIn did not select all)", got, "world")
		}
	})

	t.Run("sidebar skips disabled subtree and selects TextInput", func(t *testing.T) {
		place := NewSignal("a")
		val := NewSignal("hello")
		tt := NewTester(func() {
			Row().Children(func() {
				Sidebar(place, func() {
					SidebarItem("a", nil, "Alpha")
					SidebarItem("b", nil, "Bravo")
				})
				Column().Disabled(true).Children(func() {
					Button("DisabledChild")
				})
				TextInput(val).Label("Name")
			})
		}, 500, 300)
		defer tt.Close()

		tt.Click("Alpha")
		tt.Key(0, KeyTab)
		if !focused(tt, "Name") {
			t.Fatalf("Tab from sidebar stalled instead of reaching Name (focused=%v)", tt.e.focused)
		}
		tt.Type("world")
		if got := val.Peek(); got != "world" {
			t.Fatalf("TextInput after Tab from sidebar = %q, want %q (onTabIn did not select all)", got, "world")
		}
	})

	t.Run("router page skips disabled subtree and selects TextInput", func(t *testing.T) {
		r := NewRouter("/home")
		val := NewSignal("hello")
		var name Element
		tt := NewTester(func() {
			Column().Children(func() {
				r.View(func(rt *Route) {
					switch {
					case rt.Match("/home"):
						rt.Title("Home")
						Link("Next", "/next")
					case rt.Match("/next"):
						rt.Title("Next")
						Column().Disabled(true).Children(func() {
							Button("DisabledChild")
						})
						name = TextInput(val).Label("Name")
					}
				})
			})
		}, 500, 300)
		defer tt.Close()

		tt.Click("Next")
		tt.Key(0, KeyTab)
		if tt.e.focused != name.id {
			t.Fatalf("Tab from router page stalled instead of focusing Name (focused=%v, want=%v)", tt.e.focused, name.id)
		}
		tt.Type("world")
		if got := val.Peek(); got != "world" {
			t.Fatalf("TextInput after Tab from router page = %q, want %q (onTabIn did not select all)", got, "world")
		}
	})
}
