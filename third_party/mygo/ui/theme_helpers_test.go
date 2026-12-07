package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Inverse and InverseText default to the theme turned over, Text and
// Background, and follow the theme where it sets them.
func TestThemeInverse(t *testing.T) {
	th := LightTheme()
	if th.Resolve(style.Palette.Inverse) != th.Resolve(th.Text) || th.Resolve(style.Palette.InverseText) != th.Resolve(th.Background) {
		t.Errorf("the default inverse is %v on %v", th.Resolve(style.Palette.InverseText), th.Resolve(style.Palette.Inverse))
	}
	th.Inverse, th.InverseText = style.Hex("#334155"), style.Hex("#f8fafc")
	if th.Resolve(style.Palette.Inverse) != style.Hex("#334155") || th.Resolve(style.Palette.InverseText) != style.Hex("#f8fafc") {
		t.Errorf("the inverse set is %v on %v", th.Resolve(style.Palette.InverseText), th.Resolve(style.Palette.Inverse))
	}
}

func TestThemeSpaceAndRem(t *testing.T) {
	th := &Theme{}
	if th.Space(2) != 8 || th.Rem(1) != defaultFontSize() {
		t.Errorf("a zero theme: Space(2) %v, Rem(1) %v", th.Space(2), th.Rem(1))
	}
	th.Spacing, th.FontSize = 3, 16
	if th.Space(2) != 6 || th.Rem(1.5) != 24 {
		t.Errorf("Space(2) %v, Rem(1.5) %v", th.Space(2), th.Rem(1.5))
	}
}
