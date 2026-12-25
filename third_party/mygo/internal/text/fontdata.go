//go:build darwin || (windows && (amd64 || arm64))

package text

import (
	"runtime"
	"sync"
)

// pinnedFonts keeps the data of the fonts engines register pinned for the
// process, as the app's fonts last (RegisterAppFont keeps their data),
// for the engines to read it in place rather than in a copy of their own
// outside Go's heap, which took a font's size again: DirectWrite's
// in-memory loaders (fontData) and Core Text's CFData (cfFontData). What
// the engines make of the data may outlive their System, in the system's
// caches, so the data is never unpinned.
var pinnedFonts struct {
	mu     sync.Mutex
	pinner runtime.Pinner
	pinned map[*byte]bool
}

// pinFontData pins data, which is not empty, for the process. Data
// outside Go's heap, as a package's font, needs none, and Pin leaves it.
func pinFontData(data []byte) {
	pinnedFonts.mu.Lock()
	defer pinnedFonts.mu.Unlock()
	p := &data[0]
	if pinnedFonts.pinned[p] {
		return
	}
	if pinnedFonts.pinned == nil {
		pinnedFonts.pinned = map[*byte]bool{}
	}
	pinnedFonts.pinner.Pin(p)
	pinnedFonts.pinned[p] = true
}
