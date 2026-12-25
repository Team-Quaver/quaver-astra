package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/internal/text"
)

// The shared text system lets go of its layouts and glyph atlases once the
// app's last window closed, on the main loop's next turn, unless a window
// opened meanwhile (#3375).
func TestLastWindowReleasesSharedText(t *testing.T) {
	var posted []func()
	conn := &surface.Conn{PostMain: func(fn func()) bool {
		posted = append(posted, fn)
		return true
	}}
	a, b := &windowHost{conn: conn}, &windowHost{conn: conn}
	windowOpened(a)
	windowOpened(b)
	sys := text.Shared()
	sys.Layout(text.Params{Text: "kept", Style: text.Style{Size: 13}})
	gen := sys.Generation()

	windowClosed(a)
	windowClosed(a) // closed once
	if len(posted) != 0 {
		t.Fatalf("released with a window open: %d posted", len(posted))
	}
	windowClosed(b)
	if len(posted) != 1 {
		t.Fatalf("%d posted as the last window closed, want 1", len(posted))
	}
	if sys.Generation() != gen {
		t.Fatal("released before the main loop's next turn")
	}

	// A window opened before the turn keeps them.
	c := &windowHost{conn: conn}
	windowOpened(c)
	posted[0]()
	if sys.Generation() != gen {
		t.Error("released with a window open again")
	}
	windowClosed(c)
	posted[1]()
	if sys.Generation() == gen {
		t.Error("not released once the last window closed")
	}
	if a := sys.MaskAtlas; a.Version() != 0 {
		t.Errorf("the mask atlas kept its glyphs: version %d", a.Version())
	}
}
