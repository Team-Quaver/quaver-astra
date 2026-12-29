package text

import (
	"fmt"
	"slices"
	"sync/atomic"
)

// fontConfigGen counts the times ResetForTest read the platform's font
// configuration again: Systems made before it read the fonts again when
// they are reused (Reuse). onFontConfigReload is set by ResetForTest so
// apps that never reset fonts do not link reloading code.
var (
	fontConfigGen      atomic.Uint64
	onFontConfigReload atomic.Pointer[func(*System)]
)

// ResetForTest makes the process read the platform's fonts again, as a new
// process would: Shared starts over with no fonts, layouts or families, and
// on Linux fontconfig's configuration is loaded again from the environment
// (XDG_CONFIG_HOME, FONTCONFIG_FILE and the like). Tests that change those
// variables call it after the change and before they make a window or a
// Tester; a live window keeps the text system it has. The app's fonts
// (RegisterAppFont) are registered again. The old Shared system's engine
// closes once no window holds it.
//
// It is for tests only: it must not run while another goroutine uses text.
func ResetForTest() error {
	appFonts.register.Lock()
	defer appFonts.register.Unlock()

	reload := reloadSystemFontConfig
	onFontConfigReload.Store(&reload)

	if err := resetPlatformFonts(); err != nil {
		return err
	}
	sharedMu.Lock()
	old := sharedSystem.Swap(newSystem())
	sharedMu.Unlock()
	if old != nil {
		old.mu.Lock()
		old.closer = closeWhenUnreachable
		if old.eng != nil {
			closeWhenUnreachable(old)
		}
		old.mu.Unlock()
	}
	appFonts.mu.Lock()
	fonts := slices.Clone(appFonts.fonts)
	appFonts.mu.Unlock()
	for _, f := range fonts {
		if err := Shared().RegisterFont(f.data, f.family); err != nil {
			return fmt.Errorf("mygo: re-registering the app's fonts: %w", err)
		}
	}
	return nil
}

// reloadSystemFontConfig forgets what the platform's font configuration made
// before ResetForTest read it again: the engine's fonts and families, and
// the layouts, fonts, placements and ellipsis widths made from them.
// s.mu is held.
func reloadSystemFontConfig(s *System) {
	reloaded := reloadPlatformEngine(s.eng)
	if reloaded {
		s.appFonts = 0
		clear(s.registered)
	}
	s.gen++
	clear(s.fonts)
	s.clearLayouts()
	clear(s.marks)
	clear(s.places)
	s.lastPlaceKey = placeKey{}
	s.families, s.listed = nil, false
	s.familiesGen++
	s.fontGen = fontConfigGen.Load()
	if reloaded {
		s.takeAppFonts()
	}
}
