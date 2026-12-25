package editor

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Font is the editor's font: a family, size and weight of a text system's
// face, with OpenType features.
type Font struct {
	Family   string
	Size     float32
	Weight   int
	Italic   bool
	Features string
}

// InputKind is what an InputEvent is.
type InputKind uint8

const (
	// InputKeyDown is a key pressed, Key with Mods.
	InputKeyDown InputKind = iota + 1
	// InputText is text typed at the carets.
	InputText
	// InputCommand is an editing command of the system's, Text naming it:
	// "copy", "cut", "paste", "selectAll", "undo", "redo", "delete".
	InputCommand
	// InputPointerDown, InputPointerMove and InputPointerUp are the
	// pointer pressing, moving and letting go, at X and Y in the editor.
	InputPointerDown
	InputPointerUp
	InputPointerMove
	// InputScroll is the wheel or trackpad scrolling by DX and DY.
	InputScroll
)

// InputEvent is an input event the editor gets, which State.OnInput sees
// first.
type InputEvent struct {
	Kind InputKind
	Key  ui.Key
	Code ui.KeyCode
	Mods ui.Modifiers
	// Repeat says a key held repeats.
	Repeat bool
	// Text is InputText's text, and InputCommand's name.
	Text string
	// X and Y are where the pointer is in the editor's box, DX and DY how
	// far InputScroll scrolls.
	X, Y, DX, DY float32
	// Button is the pointer's button, 0 the primary, 1 the secondary, and
	// -1 none, as an InputPointerMove of the pointer moving unpressed;
	// Clicks counts the clicks of a press.
	Button, Clicks int
	// Canceled marks an InputPointerUp that ends a press the system took.
	Canceled bool
	Time     time.Time
}

// ScrollbarStyle is how the editor's scroll bars look.
type ScrollbarStyle struct {
	// TrackWidth is the width of a bar's track and where it takes the
	// pointer; ThumbWidth that of its thumb, 6 when 0.
	TrackWidth, ThumbWidth float32
	// Radius rounds the thumb, half its width when 0 unless Square.
	Radius float32
	Square bool
	// Flush leaves no gap between the thumb and its track's ends.
	Flush bool
	// MinLength is the shortest the thumb gets, 24 when 0.
	MinLength float32
	// MaxLengthRatio caps the thumb's length to that fraction of the track's
	// inner length, in (0, 1]; 0 leaves it uncapped, and 1 overrides a
	// theme's cap to uncapped.
	MaxLengthRatio float32
	// Track fills the bar behind the thumb, none when zero; Thumb colors
	// the thumb, Hover while the pointer is over the bar and Active while
	// it is dragged.
	Track, Thumb, Hover, Active style.Color
}

// Resolve returns s with its zero fields filled in from t, as
// ui.ScrollbarStyle.Resolve does: from the theme's ScrollbarStyle, its
// ScrollbarWidth and its Scrollbar color first.
func (s ScrollbarStyle) Resolve(t *ui.Theme) ScrollbarStyle {
	return ScrollbarStyle(ui.ScrollbarStyle(s).Resolve(t))
}

// fallbackClip is the clipboard of editors in no window.
var fallbackClip string

// readClipboard returns the system clipboard's text.
func (ed *editor) readClipboard() string {
	if ed.c != nil {
		return ed.c.Clipboard().Text()
	}
	return fallbackClip
}

// writeClipboard puts s on the system clipboard.
func (ed *editor) writeClipboard(s string) {
	if ed.c != nil {
		ed.c.WriteClipboard(s)
		return
	}
	fallbackClip = s
}
