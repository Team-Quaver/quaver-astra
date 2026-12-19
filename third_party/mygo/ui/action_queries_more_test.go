package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestActionQueriesFollowTheShownInput: text typed while an input could
// be edited is its value as the app turns it read-only, or a search field
// disabled; what is typed after does not change it.
func TestActionQueriesFollowTheShownInput(t *testing.T) {
	for _, search := range []bool{false, true} {
		name := "ReadOnly"
		if search {
			name = "DisabledSearchField"
		}
		t.Run(name, func(t *testing.T) {
			value, blocked := NewSignal("old"), NewSignal(false)
			saved := ""
			tt := NewTester(func() {
				Column().Style(style.Align(style.Start)).Children(func() {
					if search {
						SearchField(value).Label("Input").Disabled(blocked)
					} else {
						TextInput(value).ReadOnly(blocked).Label("Input")
					}
					Button("Save").OnClick(func() { saved = value.Peek() })
				})
			}, 300, 120)
			if err := tt.Click("Input"); err != nil {
				t.Fatal(err)
			}
			tt.Key(Cmd, KeyA)
			tt.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: "new"})
			blocked.Set(true)
			if err := tt.Click("Save"); err != nil {
				t.Fatal(err)
			}
			if saved != "new" || value.Peek() != "new" {
				t.Fatalf("saved %q, bound value %q: the text typed while the input was editable is lost", saved, value.Peek())
			}
			tt.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: "more"})
			tt.Frame()
			if value.Peek() != "new" {
				t.Fatalf("bound value %q: an input shown %s took typing", value.Peek(), name)
			}
		})
	}
}

// TestActionQueriesReadPendingBoundEdit: what is typed into an input is
// its value for a click, a double click, a press of the secondary button
// and a shortcut that come with it, before a frame; each acts once.
func TestActionQueriesReadPendingBoundEdit(t *testing.T) {
	for _, name := range []string{"OnClick", "DoubleClick", "SecondaryButton", "OnKey", "Shortcut"} {
		t.Run(name, func(t *testing.T) {
			value := NewSignal("old")
			saved, actions := "", 0
			save := func() {
				saved = value.Peek()
				actions++
			}
			tt := NewTester(func() {
				scope := Column().Style(style.Align(style.Start))
				scope.Children(func() {
					TextInput(value).Label("Input")
					button := Button("Save")
					switch name {
					case "OnClick":
						button.OnClick(save)
					case "DoubleClick", "SecondaryButton":
						button.OnPointer(func(ev PointerEvent) {
							if ev.Kind == PointerPress && (name == "DoubleClick" && ev.Clicks == 2 || name == "SecondaryButton" && ev.Button == 1) {
								save()
							}
						})
					case "OnKey":
						scope.OnKey(func(k KeyEvent) bool {
							if k.Mods == Cmd && k.Key == KeyS {
								save()
								return true
							}
							return false
						})
					case "Shortcut":
						Shortcut(Cmd, KeyS, save)
					}
				})
			}, 300, 120)
			if err := tt.Click("Input"); err != nil {
				t.Fatal(err)
			}
			tt.Key(Cmd, KeyA)
			// Native events can arrive together before the next frame.
			tt.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: "new"})
			if name == "OnKey" || name == "Shortcut" {
				tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Mods: platform.Modifiers(Cmd), Key: platform.Key(KeyS)})
			} else {
				r := box(t, tt, "Save")
				button, presses := 0, 1
				if name == "SecondaryButton" {
					button = 1
				}
				if name == "DoubleClick" {
					presses = 2
				}
				for i := range presses {
					ev := platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(r.X + r.W/2), Y: float64(r.Y + r.H/2), Button: button, Clicks: i + 1}
					tt.pev(ev)
					ev.Kind = platform.PointerUp
					tt.pev(ev)
				}
			}
			tt.Frame()
			if saved != "new" || value.Peek() != "new" || actions != 1 {
				t.Fatalf("saved %q, bound value %q, actions %d", saved, value.Peek(), actions)
			}
			tt.Frame()
			if actions != 1 {
				t.Fatal("another frame repeated the action")
			}
		})
	}
}

// TestScopedShortcutQueriesReadPendingBoundEdit: what is typed into an
// input is its value for the keys of a list's row and of an overlay that
// come with it, before a frame.
func TestScopedShortcutQueriesReadPendingBoundEdit(t *testing.T) {
	for _, name := range []string{"list", "overlay"} {
		t.Run(name, func(t *testing.T) {
			value := NewSignal("old")
			saved, actions := "", 0
			save := func() {
				saved = value.Peek()
				actions++
			}
			tt := NewTester(func() {
				if name == "list" {
					List(ints(1), self, func(int, ListRow) {
						row := Box()
						row.Children(func() { TextInput(value).Label("Input") })
						row.OnKey(func(k KeyEvent) bool {
							if k.Mods == Cmd && k.Key == KeyS {
								save()
								return true
							}
							return false
						})
					}).Style(style.Width(300), style.Height(100))
				} else {
					TextInput(value).Label("Input")
					Overlay(func() { Box().OverlayShortcut(Cmd, KeyS, save) })
				}
			}, 300, 120)
			if err := tt.Click("Input"); err != nil {
				t.Fatal(err)
			}
			tt.Key(Cmd, KeyA)
			tt.e.event(platform.SurfaceEvent{Kind: platform.TextInput, Text: "new"})
			tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Mods: platform.Modifiers(Cmd), Key: platform.Key(KeyS)})
			tt.Frame()
			if saved != "new" || value.Peek() != "new" || actions != 1 {
				t.Fatalf("saved %q, bound value %q, actions %d", saved, value.Peek(), actions)
			}
			tt.Frame()
			if actions != 1 {
				t.Fatal("another frame repeated the action")
			}
		})
	}
}
