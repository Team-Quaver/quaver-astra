//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "testing"

// TestVariantStringNotUTF8 checks that text cut inside a character still
// makes a D-Bus string: GLib gives NULL for it, and the notification or the
// tray's menu it goes into crashes on that.
func TestVariantStringNotUTF8(t *testing.T) {
	if err := load(); err != nil {
		t.Skip(err)
	}
	for s, want := range map[string]string{
		"":                 "",
		"会议":               "会议",
		"会议纪要"[:4]:         "会\uFFFD",
		"\xe4\xf6\xfc.mp3": "\uFFFD.mp3",
	} {
		v := gVariantNewString(cs(s))
		if v == 0 {
			t.Errorf("%q made no string", s)
			continue
		}
		if got := goStr(gVariantGetString(v, nil)); got != want {
			t.Errorf("%q became %q, want %q", s, got, want)
		}
		gVariantUnref(v)
	}
}
