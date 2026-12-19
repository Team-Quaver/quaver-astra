package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Style, property, memo and control-flow bindings created inside a window run
// with that window's Context current (ui.Current()), even when a signal write
// re-evaluates them outside a frame or event handler.
func TestBindingsHaveWindowContextOnExternalWrite(t *testing.T) {
	active := NewSignal(false)
	var evalEl, whenEl, dynEl Element
	tt := NewTester(func() {
		Current().SetTheme(LightTheme())
		m := NewMemo(func() string {
			if active.Get() && Current().Theme().Background == LightTheme().Background {
				return "memo-on"
			}
			return "memo-off"
		})
		Column().Children(func() {
			evalEl = Text(func() string {
				if active.Get() && Current().Theme().Accent == LightTheme().Accent {
					return "text-on"
				}
				return "text-off"
			}).Style(style.TextColor(func() style.Color {
				if active.Get() {
					return Current().Theme().Accent
				}
				return Current().Theme().TextMuted
			}))
			whenEl = Box().Style(style.When(func() bool {
				return active.Get() && Current().Theme() != nil
			}, style.Background(style.Palette.Accent)))
			dynEl = Box().Style(style.Dynamic(func() style.Attr {
				if active.Get() {
					return style.Background(Current().Theme().Accent)
				}
				return style.Background(Current().Theme().Surface)
			}))
			Text(m)
			Show(func() bool {
				return active.Get() && Current().Theme() != nil
			}, func() {
				Text("shown-on")
			})
			DynamicOn(func() bool {
				return active.Get() && Current().Theme() != nil
			}, func(on bool) {
				if on {
					Text("dyn-on")
				}
			})
		})
	}, 400, 300)
	tt.Frame()
	if !tt.HasText("text-off") || !tt.HasText("memo-off") || tt.HasText("shown-on") || tt.HasText("dyn-on") {
		t.Fatalf("unexpected initial texts: %q", tt.Texts())
	}

	// Mutating the signal outside a window frame/event flushes bindings while
	// top == &outside; every binding must still see its owning window's Context.
	active.Set(true)
	tt.Frame()
	if !tt.HasText("text-on") || !tt.HasText("memo-on") || !tt.HasText("shown-on") || !tt.HasText("dyn-on") {
		t.Fatalf("unexpected texts after external signal write: %q", tt.Texts())
	}
	wantAccent := LightTheme().Accent
	if got := tt.e.style(evalEl.node()).TextColor; got != wantAccent {
		t.Fatalf("BindEval TextColor = %v, want %v", got, wantAccent)
	}
	if got := tt.e.style(whenEl.node()).Background; got != style.Palette.Accent {
		t.Fatalf("BindWhen Background = %v, want %v", got, style.Palette.Accent)
	}
	if got := tt.e.style(dynEl.node()).Background; got != wantAccent {
		t.Fatalf("BindDynamic Background = %v, want %v", got, wantAccent)
	}
}

// When a handler in window A updates a signal read by bindings in window B,
// window B's bindings see window B's own Context rather than window A's.
func TestBindingsSeeOwnWindowContextAcrossWindows(t *testing.T) {
	active := NewSignal(false)
	var bEl Element
	ttA := NewTester(func() {
		Current().SetTheme(LightTheme())
		Button("Flip").OnClick(func() { active.Set(true) })
	}, 200, 120)
	ttB := NewTester(func() {
		Current().SetTheme(DarkTheme())
		bEl = Text(func() string {
			if active.Get() && Current().Theme().Background == DarkTheme().Background {
				return "dark-ok"
			}
			return "dark-wait"
		}).Style(style.TextColor(func() style.Color {
			if active.Get() {
				return Current().Theme().Accent
			}
			return Current().Theme().TextMuted
		}))
	}, 200, 120)
	ttA.Frame()
	ttB.Frame()

	if err := ttA.Click("Flip"); err != nil {
		t.Fatal(err)
	}
	ttB.Frame()
	if !ttB.HasText("dark-ok") {
		t.Fatalf("window B binding saw wrong context: %q", ttB.Texts())
	}
	if got, want := ttB.e.style(bEl.node()).TextColor, DarkTheme().Accent; got != want {
		t.Fatalf("window B style binding TextColor = %v, want dark accent %v", got, want)
	}
}
