package editor

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// largeText is a document of n lines of code, about 30 bytes each.
func largeText(n int) string {
	var s strings.Builder
	for i := range n {
		fmt.Fprintf(&s, "func f%d() int { return %d }\n", i, i)
	}
	return s.String()
}

// Typing into a large document, each character a step of undo.
func BenchmarkBufferEditLarge(b *testing.B) {
	buf := NewBuffer(largeText(100_000))
	at := buf.Len() / 2
	for b.Loop() {
		buf.Edit(Edit{Start: at, End: at, Text: "x"})
		at++
	}
}

// Undoing and redoing a step of a large document with a long history.
func BenchmarkBufferUndoLarge(b *testing.B) {
	buf := NewBuffer(largeText(100_000))
	for i := range 1000 {
		at := buf.Offset(Pos{Line: i * 100, Col: 5})
		buf.Edit(Edit{Start: at, End: at + 2, Text: "abc"})
	}
	for b.Loop() {
		buf.Undo()
		buf.Redo()
	}
}

// Modified of a large document, undone back to its saved text and with
// a text of another length.
func BenchmarkBufferModifiedLarge(b *testing.B) {
	for _, undone := range []bool{true, false} {
		b.Run(fmt.Sprintf("undone=%v", undone), func(b *testing.B) {
			buf := NewBuffer(largeText(100_000))
			buf.Edit(Edit{Start: 10, End: 10, Text: "x"})
			if undone {
				buf.Undo()
			}
			for b.Loop() {
				buf.Modified()
			}
		})
	}
}

// BenchmarkBufferWriteCRLF saves a Windows-style log with 200,000 lines
// already in the editor, to a discard writer and to a regular file.
func BenchmarkBufferWriteCRLF(b *testing.B) {
	const line = "2026-12-08 11:00:00 INFO build application service=editor workspace=desktop status=ready\r\n"
	src := strings.Repeat(line, 200_000) + "中文🙂 no final newline"
	snapshot := NewBuffer(src).Snapshot()
	for _, target := range []string{"discard", "file"} {
		b.Run(target, func(b *testing.B) {
			w := io.Discard
			var f *os.File
			if target == "file" {
				var err error
				f, err = os.Create(filepath.Join(b.TempDir(), "out.log"))
				if err != nil {
					b.Fatal(err)
				}
				defer f.Close()
				w = f
			}
			b.SetBytes(int64(len(src)))
			b.ReportAllocs()
			for b.Loop() {
				if f != nil {
					if _, err := f.Seek(0, io.SeekStart); err != nil {
						b.Fatal(err)
					}
				}
				if n, err := snapshot.WriteTo(w); err != nil || n != int64(len(src)) {
					b.Fatalf("wrote %d bytes: %v", n, err)
				}
			}
		})
	}
}
