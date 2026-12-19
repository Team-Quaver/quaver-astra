//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "testing"

// TestSystemDark has the settings portal's explicit preference win over
// GTK's: a KDE desktop reporting prefer light (color-scheme 2) while GTK
// still prefers dark, as at launch, reads light (#3323). GTK's own
// settings, then the theme's name, say it where the portal says none.
func TestSystemDark(t *testing.T) {
	for _, c := range []struct {
		portal         uint32
		ok             bool
		scheme, prefer int32
		dark, done     bool
	}{
		{2, true, colorSchemeDark, 0, false, true}, // prefer light over GTK's dark
		{2, true, 0, 1, false, true},               // and over prefer-dark
		{1, true, colorSchemeLight, 0, true, true}, // prefer dark over GTK's light
		{1, true, 0, 0, true, true},
		{0, true, colorSchemeDark, 0, true, true},   // no preference: GTK's
		{0, true, colorSchemeLight, 1, false, true}, // its light over prefer-dark
		{0, true, 0, 1, true, true},
		{0, true, 0, 0, false, false}, // nothing says: the theme's name
		{0, false, 0, 1, true, true},  // no portal: GTK's
		{0, false, 0, 0, false, false},
		{3, true, 0, 1, true, true}, // an unknown value is no preference
		{3, true, 0, 0, false, false},
	} {
		if dark, done := systemDark(c.portal, c.ok, c.scheme, c.prefer); dark != c.dark || done != c.done {
			t.Errorf("systemDark(%d, %t, %d, %d) = (%t, %t), want (%t, %t)",
				c.portal, c.ok, c.scheme, c.prefer, dark, done, c.dark, c.done)
		}
	}
}
