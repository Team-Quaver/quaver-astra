package ui

import (
	"io"
	"sync"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/rope"
)

// TextBuffer holds a text to edit in a persistent tree of chunks, which
// TextAreaBuffer and TextInputBuffer edit: an edit copies the chunks it
// touches and the path to them, not the whole text, as a string would, so
// that a text of many megabytes is typed in as fast as a short one, and a
// version of it (Snapshot) is kept, and read from any goroutine, for
// nothing. Offsets count runes, as Slice and Replace take them;
// UTF16Offset, RuneOffset and TextForRange convert those of the system's
// text services. The zero TextBuffer is empty.
//
// Its methods are safe from any goroutine. The views showing it follow
// edits made where signals are set: on the main thread, in handlers and
// effects, or posted there with Context.Post.
type TextBuffer struct {
	mu      sync.RWMutex
	root    *rope.Node
	version uint64
	// sig tells the views the version, once one shows the buffer.
	sig *reactive.Signal[uint64]
}

// TextSnapshot is a version of a TextBuffer's text, which later edits do
// not change: read it from any goroutine, as a save in the background.
type TextSnapshot struct {
	root    *rope.Node
	version uint64
}

// NewTextBuffer returns a buffer holding s, which owns its bytes: a small
// part of it left does not keep all of s.
func NewTextBuffer(s string) *TextBuffer { return &TextBuffer{root: rope.Build(s)} }

// signal returns the signal of the buffer's version, made as a view first
// shows it, on the main thread.
func (b *TextBuffer) signal() *reactive.Signal[uint64] {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sig == nil {
		b.sig = reactive.NewSignal(b.version)
	}
	return b.sig
}

// changed tells the views of the buffer its new version.
func (b *TextBuffer) changed(v uint64, sig *reactive.Signal[uint64]) {
	if sig != nil {
		sig.Set(v)
	}
}

// Snapshot returns the text as it is now.
func (b *TextBuffer) Snapshot() TextSnapshot {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return TextSnapshot{root: b.root, version: b.version}
}

// Len returns how many runes the text has.
func (b *TextBuffer) Len() int { return b.Snapshot().Len() }

// ByteLen returns how many bytes the text has.
func (b *TextBuffer) ByteLen() int { return b.Snapshot().ByteLen() }

// UTF16Len returns how many UTF-16 units the text has.
func (b *TextBuffer) UTF16Len() int { return b.Snapshot().UTF16Len() }

// LineCount returns how many lines the text has: its newlines and one.
func (b *TextBuffer) LineCount() int { return b.Snapshot().LineCount() }

// Version counts the edits of the buffer.
func (b *TextBuffer) Version() uint64 { return b.Snapshot().version }

// Edits returns the buffer's version, as Version does, following it in a
// binding: a status line showing the text's length reads it, on the main
// thread.
//
//	ui.Text(func() string {
//		doc.Edits()
//		return fmt.Sprintf("%d lines", doc.LineCount())
//	})
func (b *TextBuffer) Edits() uint64 { return b.signal().Get() }

// String returns the text, for an export: views showing the buffer never
// copy it whole.
func (b *TextBuffer) String() string { return b.Snapshot().String() }

// Slice returns the runes from start to end.
func (b *TextBuffer) Slice(start, end int) string { return b.Snapshot().Slice(start, end) }

// UTF16Offset returns the UTF-16 units before rune index.
func (b *TextBuffer) UTF16Offset(index int) int { return b.Snapshot().UTF16Offset(index) }

// RuneOffset returns the rune holding UTF-16 unit index, or after it.
func (b *TextBuffer) RuneOffset(index int) int { return b.Snapshot().RuneOffset(index) }

// TextForRange returns the text of a range of UTF-16 units, kept within
// the text and to whole runes, and the range it read.
func (b *TextBuffer) TextForRange(r TextInputRange) (string, TextInputRange) {
	return b.Snapshot().TextForRange(r)
}

// WriteTo writes the text to w, a chunk at a time.
func (b *TextBuffer) WriteTo(w io.Writer) (int64, error) { return b.Snapshot().WriteTo(w) }

// Set makes s the text. The views showing it take it as a text the app
// set: its history of edits goes.
func (b *TextBuffer) Set(s string) { b.Restore(TextSnapshot{root: rope.Build(s)}) }

// Restore makes the text that of a snapshot, at once, as a new version.
func (b *TextBuffer) Restore(s TextSnapshot) {
	b.mu.Lock()
	b.root = s.root
	b.version++
	v, sig := b.version, b.sig
	b.mu.Unlock()
	b.changed(v, sig)
}

// Replace puts s in place of the runes from start to end, kept within the
// text.
func (b *TextBuffer) Replace(start, end int, s string) {
	b.mu.Lock()
	b.root = rope.Replace(b.root, start, end, s)
	b.version++
	v, sig := b.version, b.sig
	b.mu.Unlock()
	b.changed(v, sig)
}

// ReplaceUTF16 puts s in place of a range of UTF-16 units, rounded to
// whole runes, and returns the range it replaced.
func (b *TextBuffer) ReplaceUTF16(r TextInputRange, s string) TextInputRange {
	b.mu.Lock()
	view := TextSnapshot{root: b.root}
	a, z := view.RuneOffset(min(r.Start, r.End)), view.RuneOffset(max(r.Start, r.End))
	actual := TextInputRange{Start: view.UTF16Offset(a), End: view.UTF16Offset(z)}
	b.root = rope.Replace(b.root, a, z, s)
	b.version++
	v, sig := b.version, b.sig
	b.mu.Unlock()
	b.changed(v, sig)
	return actual
}

// commit makes root the text, an editor's edit of version ver, and
// returns the new version; false, and the buffer's version, when the
// buffer changed since ver, which the editor then takes.
func (b *TextBuffer) commit(ver uint64, root *rope.Node) (uint64, bool) {
	b.mu.Lock()
	if b.version != ver {
		v := b.version
		b.mu.Unlock()
		return v, false
	}
	b.root = root
	b.version++
	v, sig := b.version, b.sig
	b.mu.Unlock()
	b.changed(v, sig)
	return v, true
}

// Len returns how many runes the text has.
func (s TextSnapshot) Len() int { return rope.Sum(s.root).Runes }

// ByteLen returns how many bytes the text has.
func (s TextSnapshot) ByteLen() int { return rope.Sum(s.root).Bytes }

// UTF16Len returns how many UTF-16 units the text has.
func (s TextSnapshot) UTF16Len() int { return rope.Sum(s.root).Units }

// LineCount returns how many lines the text has.
func (s TextSnapshot) LineCount() int { return rope.Sum(s.root).Lines + 1 }

// Version is the buffer's version the snapshot is of.
func (s TextSnapshot) Version() uint64 { return s.version }

// String returns the text.
func (s TextSnapshot) String() string { return s.Slice(0, s.Len()) }

// Slice returns the runes from start to end.
func (s TextSnapshot) Slice(start, end int) string {
	n := s.Len()
	a, z := max(0, min(start, end, n)), max(0, min(max(start, end), n))
	return rope.TextOf(s.root).Slice(rope.ByteOfRune(s.root, a), rope.ByteOfRune(s.root, z))
}

// UTF16Offset returns the UTF-16 units before rune index.
func (s TextSnapshot) UTF16Offset(index int) int {
	return rope.Prefix(s.root, rope.ByteOfRune(s.root, index)).Units
}

// RuneOffset returns the rune holding UTF-16 unit index, or after it.
func (s TextSnapshot) RuneOffset(index int) int {
	return rope.RuneOfUnit(s.root, max(0, min(index, s.UTF16Len())))
}

// TextForRange returns the text of a range of UTF-16 units, kept within
// the text and to whole runes, and the range it read.
func (s TextSnapshot) TextForRange(r TextInputRange) (string, TextInputRange) {
	a, z := s.RuneOffset(min(r.Start, r.End)), s.RuneOffset(max(r.Start, r.End))
	return validText(s.Slice(a, z)), TextInputRange{Start: s.UTF16Offset(a), End: s.UTF16Offset(z)}
}

// LineRange returns the runes line starts and ends at, before its
// newline. The empty line after a last newline counts; lines are kept
// within the text.
func (s TextSnapshot) LineRange(line int) (int, int) {
	line = max(0, min(line, s.LineCount()-1))
	a := rope.Prefix(s.root, rope.LineStart(s.root, line)).Runes
	z := s.Len()
	if line+1 < s.LineCount() {
		z = rope.Prefix(s.root, rope.LineStart(s.root, line+1)).Runes - 1
	}
	return a, z
}

// Line returns line i, without its newline.
func (s TextSnapshot) Line(i int) string { a, z := s.LineRange(i); return s.Slice(a, z) }

// LineAt returns the line holding rune index.
func (s TextSnapshot) LineAt(index int) int {
	return rope.Prefix(s.root, rope.ByteOfRune(s.root, index)).Lines
}

// WriteTo writes the text to w, a chunk at a time.
func (s TextSnapshot) WriteTo(w io.Writer) (int64, error) { return rope.WriteTo(s.root, w) }
