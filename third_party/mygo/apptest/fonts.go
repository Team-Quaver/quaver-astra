package apptest

import "github.com/egoist/mygo/internal/text"

// ResetTextFonts makes the process read the platform's fonts again, as a
// new process would: Shared starts over, and on Linux fontconfig's
// configuration is loaded again from the environment. Tests that set
// XDG_CONFIG_HOME, FONTCONFIG_FILE or another font setting call it after
// the change and before they make a window; a live window keeps the text
// system it has.
//
// It is for tests only. Call it when no other goroutine uses text.
func ResetTextFonts() error { return text.ResetForTest() }
