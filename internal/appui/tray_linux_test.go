//go:build linux

package appui

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestTrayColorSchemeDark(t *testing.T) {
	for _, tc := range []struct {
		name   string
		value  any
		dark   bool
		known  bool
		nested bool
	}{
		{"dark", uint32(1), true, true, false},
		{"light", uint32(2), false, true, false},
		{"no_preference", uint32(0), false, false, false},
		{"nested_dark", uint32(1), true, true, true},
		{"wrong_type", "dark", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := dbus.MakeVariant(tc.value)
			if tc.nested {
				v = dbus.MakeVariant(v)
			}
			dark, known := trayColorSchemeDark(v)
			if dark != tc.dark || known != tc.known {
				t.Fatalf("trayColorSchemeDark() = %t/%t, want %t/%t", dark, known, tc.dark, tc.known)
			}
		})
	}
}

func TestTrayDesktopAppearanceSignal(t *testing.T) {
	sig := &dbus.Signal{
		Name: "org.freedesktop.portal.Settings.SettingChanged",
		Body: []any{"org.freedesktop.appearance", "color-scheme", dbus.MakeVariant(uint32(1))},
	}
	if dark, ok := trayDesktopAppearanceSignal(sig); !ok || !dark {
		t.Fatalf("深色信号 = %t/%t, want true/true", dark, ok)
	}
	sig.Body[1] = "other"
	if _, ok := trayDesktopAppearanceSignal(sig); ok {
		t.Fatal("无关设置不应触发托盘外观更新")
	}
}
