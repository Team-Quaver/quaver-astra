package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestThemeKeyCopies(t *testing.T) {
	a, b := NewThemeKey[int](), NewThemeKey[int]()
	original := LightTheme()
	one := a.With(original, 26)
	two := b.With(one, 6)
	p := Preferences{HighContrast: true, TextScale: 1.5}
	changed := a.With(two.WithPreferences(p), 3)
	for _, theme := range []*Theme{changed, changed.WithAccent(style.RGB(1, 2, 3)), changed.WithPreferences(p).WithPreferences(Preferences{})} {
		if v, ok := a.Lookup(theme); !ok || v != 3 {
			t.Errorf("lost override: %v %v", v, ok)
		}
		if v, ok := b.Lookup(theme); !ok || v != 6 {
			t.Errorf("lost other key: %v %v", v, ok)
		}
	}
	if v, ok := a.Lookup(two); !ok || v != 26 {
		t.Fatal("changed source value")
	}
	if _, ok := b.Lookup(one); ok {
		t.Fatal("same-type keys collide")
	}
	if _, ok := a.Lookup(original); ok {
		t.Fatal("changed original")
	}
	if v, ok := a.Lookup(nil); ok || v != 0 {
		t.Fatal("nil theme")
	}
	key := NewThemeKey[any]()
	if v, ok := key.Lookup(key.With(nil, nil)); !ok || v != nil {
		t.Fatal("lost present nil")
	}
	// A theme remains a comparable value even when an extension isn't.
	s := key.With(two, []string{"ok"})
	if *s == *two || *s != *s {
		t.Fatal("unexpected theme equality")
	}
}

func TestThemeKeyWindowAndScope(t *testing.T) {
	key := NewThemeKey[int]()
	base := LightTheme()
	base.InactiveAccent = style.RGB(33, 44, 55)
	local := NewSignal(key.With(base, 3))
	var painted [3]*Theme
	tt := NewTester(func() {
		Current().SetTheme(key.With(base, 26))
		observe := func(i int) {
			Box().Style(style.Width(16), style.Height(16)).Draw(func(p *Painter, _ Rect) { painted[i] = p.Theme() })
		}
		observe(0)
		Themed(local).Children(func() { observe(1) })
		Themed(key.With(base, 9)).Children(func() { observe(2) })
	}, 100, 120)
	defer tt.Close()
	check := func(active bool, radius int) {
		t.Helper()
		tt.Frame()
		for i, want := range []int{26, radius, 9} {
			if v, ok := key.Lookup(painted[i]); !ok || v != want {
				t.Fatalf("scope %d: got %d,%v want %d", i, v, ok, want)
			}
			if (painted[i].Accent == base.InactiveAccent) == active {
				t.Fatalf("scope %d: accent with active=%t", i, active)
			}
		}
	}
	check(true, 3)
	tt.SetWindowActive(false)
	check(false, 3)
	local.Set(key.With(base, 6))
	check(false, 6)
	tt.SetWindowActive(true)
	check(true, 6)
}
