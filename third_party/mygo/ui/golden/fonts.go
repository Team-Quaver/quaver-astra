package golden

import "github.com/egoist/mygo/internal/text"

// ResetTextFonts makes the process read the platform's fonts again, as a
// new process would: Shared starts over, and on Linux fontconfig's
// configuration is loaded again from the environment. Call it after
// changing XDG_CONFIG_HOME, FONTCONFIG_FILE or another font setting and
// before NewTester, so that the images compare with those of a process
// that started with the change.
//
// It is for tests only. Call it when no other goroutine uses text.
func ResetTextFonts() error { return text.ResetForTest() }
