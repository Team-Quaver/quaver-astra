package ui

import (
	"bytes"
	"math/rand/v2"
	"runtime"
	"strings"
	"sync"
	"testing"
	"unsafe"
	"weak"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/rope"

	"github.com/egoist/mygo/style"
)

func checkTextTree(t *testing.T, n *rope.Node) {
	t.Helper()
	if err := rope.Check(n); err != nil {
		t.Fatal(err)
	}
}

func TestTextBufferRandomEditsAndSnapshots(t *testing.T) {
	s := strings.Repeat("ab😀é\n日本語", 600)
	b := NewTextBuffer(s)
	original := b.Snapshot()
	rng := rand.New(rand.NewPCG(11, 71))
	alphabet := []rune("ab \n\r😀é日本語אבג")
	want := []rune(s)
	for step := range 2500 {
		a := rng.IntN(len(want) + 1)
		z := min(len(want), a+rng.IntN(12))
		var inserted []rune
		for range rng.IntN(10) {
			inserted = append(inserted, alphabet[rng.IntN(len(alphabet))])
		}
		b.Replace(a, z, string(inserted))
		want = append(want[:a:a], append(inserted, want[z:]...)...)
		view := b.Snapshot()
		if view.String() != string(want) || view.Len() != len(want) || view.UTF16Len() != UTF16Len(string(want)) || view.LineCount() != strings.Count(string(want), "\n")+1 {
			t.Fatalf("edit %d corrupted text or indexes", step)
		}
		checkTextTree(t, view.root)
		for range 3 {
			i := rng.IntN(len(want) + 1)
			units := UTF16Len(string(want[:i]))
			if view.UTF16Offset(i) != units || view.RuneOffset(units) != i {
				t.Fatalf("edit %d: native offset at %d", step, i)
			}
			line := strings.Count(string(want[:i]), "\n")
			if view.LineAt(i) != line {
				t.Fatal("line index", step, i, line, view.LineAt(i))
			}
			parts := strings.Split(string(want), "\n")
			if view.Line(line) != parts[line] {
				t.Fatal("line text", step, line)
			}
		}
	}
	if original.String() != s {
		t.Fatal("edits changed a snapshot")
	}
	b.Restore(original)
	if b.String() != s {
		t.Fatal("snapshot restore")
	}
}

func TestTextBufferNativeRangesMalformedAndZero(t *testing.T) {
	var empty TextBuffer
	if empty.Len() != 0 || empty.LineCount() != 1 || empty.Slice(-10, 100) != "" {
		t.Fatal("zero buffer")
	}
	empty.Replace(0, 0, "A😀\n\xfftail")
	actual := empty.ReplaceUTF16(TextInputRange{Start: 2, End: 3}, "é")
	if actual != (TextInputRange{Start: 1, End: 3}) || empty.String() != "Aé\n\xfftail" {
		t.Fatal("surrogate range", actual, empty.String())
	}
	doc, r := empty.TextForRange(TextInputRange{Start: 0, End: 100})
	if doc != "Aé\n�tail" || r.End != 8 {
		t.Fatal("malformed native query", doc, r)
	}
	var out bytes.Buffer
	written, err := empty.WriteTo(&out)
	if err != nil || written != int64(empty.ByteLen()) || out.String() != empty.String() {
		t.Fatal("streamed export", written, err)
	}
}

func bufferOwningInput() (*TextBuffer, weak.Pointer[byte]) {
	s := strings.Repeat("a", 1<<20)
	old := weak.Make(unsafe.StringData(s))
	return NewTextBuffer(s), old
}

func TestTextBufferOwnsBoundedChunks(t *testing.T) {
	b, old := bufferOwningInput()
	runtime.GC()
	if old.Value() != nil {
		t.Fatal("chunks pinned the original input allocation")
	}
	b.Replace(1, b.Len()-1, "")
	if b.String() != "aa" {
		t.Fatal(b.String())
	}
	checkTextTree(t, b.Snapshot().root)
	runtime.KeepAlive(b)
}

func TestTextBufferConcurrentSnapshots(t *testing.T) {
	b := NewTextBuffer(strings.Repeat("a", 10000))
	var workers sync.WaitGroup
	for worker := range 5 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for range 100 {
				if worker == 0 {
					b.Replace(0, 1, "b")
				} else {
					view := b.Snapshot()
					if view.Len() != 10000 || len(view.String()) != 10000 {
						t.Error("inconsistent concurrent snapshot")
					}
				}
			}
		}()
	}
	workers.Wait()
}

// bufferTester shows b in a TextInputBuffer, or a TextAreaBuffer, with
// the focus.
func bufferTester(t *testing.T, b *TextBuffer, multi bool) *Tester {
	t.Helper()
	tt := NewTester(func() {
		if multi {
			TextAreaBuffer(b).Label("field").Style(style.Width(380), style.Height(120))
		} else {
			TextInputBuffer(b).Label("field").Style(style.Width(380))
		}
	}, 400, 140)
	if err := tt.Focus("field"); err != nil {
		t.Fatal(err)
	}
	return tt
}

func TestBufferInputsEditComposeAndUndo(t *testing.T) {
	for _, multi := range []bool{false, true} {
		b := NewTextBuffer("A😀cafe")
		tt := bufferTester(t, b, multi)
		c := tt.TextInputState().Client
		if c == nil {
			t.Fatal("no input method client")
		}
		c.ReplaceText(&TextInputRange{Start: 6, End: 7}, "é")
		tt.Frame()
		if b.String() != "A😀café" {
			t.Fatal("indexed replacement", b.String())
		}
		c.SetMarkedText(&TextInputRange{Start: 6, End: 7}, "😀", TextInputRange{Start: 2, End: 2})
		tt.Frame()
		if b.String() != "A😀caf" {
			t.Fatal("preedit in committed buffer", b.String())
		}
		if s, _ := c.TextForRange(TextInputRange{Start: 0, End: 100}); s != "A😀caf😀" {
			t.Fatal("the client's document holds the composition", s)
		}
		var order platform.InputComposition
		order.End(c)
		order.Replace(c, nil, "e")
		tt.Frame()
		if b.String() != "A😀cafe" {
			t.Fatal("commit", b.String())
		}
		tt.Key(Cmd, KeyZ)
		if b.String() != "A😀café" {
			t.Fatal("composition undo", b.String())
		}
		tt.Key(Cmd, KeyZ)
		if b.String() != "A😀cafe" {
			t.Fatal("replacement undo", b.String())
		}
		tt.Key(Cmd|Shift, KeyZ)
		if b.String() != "A😀café" {
			t.Fatal("redo", b.String())
		}
	}
}

// TestBufferAreaNativeQueriesAndLineEditing edits a text of 30,000 lines
// through the input method's client, which reads and replaces far from
// the caret, without the editor copying the text.
func TestBufferAreaNativeQueriesAndLineEditing(t *testing.T) {
	b := NewTextBuffer(strings.Repeat("line😀\n", 30000) + "tail")
	tt := bufferTester(t, b, true)
	ed := editOf(t, tt, "field")
	if ed.text != "" || ed.doc.Root() != b.Snapshot().root {
		t.Fatal("the editor copied the buffer's text")
	}
	if laid := ed.laid; laid > 20 {
		t.Fatalf("laid out %d paragraphs of 30,001, want those in view", laid)
	}
	c := tt.TextInputState().Client
	end := b.UTF16Len()
	c.ReplaceText(&TextInputRange{Start: end - 4, End: end}, "last\nnext")
	tt.Frame()
	if b.Snapshot().Line(30000) != "last" || b.Snapshot().Line(30001) != "next" {
		t.Fatal("newline indexes")
	}
	c.ReplaceText(&TextInputRange{Start: 0, End: 4}, "first")
	tt.Frame()
	if b.Snapshot().Line(0) != "first😀" || b.Snapshot().Line(20000) != "line😀" {
		t.Fatal("later paragraph positions")
	}
	query, r := c.TextForRange(TextInputRange{Start: b.UTF16Len() - 4, End: b.UTF16Len()})
	if query != "next" || r.End != b.UTF16Len() {
		t.Fatal("late document query", query, r)
	}
	tt.Key(Cmd, KeyA)
	tt.Key(0, KeyBackspace)
	if b.Len() != 0 || b.LineCount() != 1 {
		t.Fatal("delete all")
	}
	tt.Key(Cmd, KeyZ)
	if b.Snapshot().Line(0) != "first😀" || b.LineCount() != 30002 {
		t.Fatal("large delete undo")
	}
}

func TestBufferInputBidiReplacementAndExternalChange(t *testing.T) {
	b := NewTextBuffer("abc אבג def")
	tt := bufferTester(t, b, true)
	ed := editOf(t, tt, "field")
	ed.SetTextSelection(TextInputRange{Start: 6, End: 6})
	tt.Frame()
	for range 3 {
		tt.Key(Shift, KeyRight)
	}
	tt.Key(Cmd, KeyC)
	if copied := tt.Clipboard(); copied != "אב " {
		t.Fatalf("copied %q", copied)
	}
	tt.Type("X")
	if b.String() != "abc Xגdef" {
		t.Fatal("bidi replacement", b.String())
	}
	b.Replace(0, b.Len(), "external😀")
	tt.Frame()
	if ed.n() != b.Len() || len(ed.hist.undo) != 0 {
		t.Fatal("an external edit did not reset the editor")
	}
	tt.Key(Ctrl, KeyEnd)
	tt.Type("!")
	if b.String() != "external😀!" {
		t.Fatal("edit after external change", b.String())
	}
}

// TestBufferInputExternalEditKeepsSnapshots keeps a snapshot, as a save
// does, and restores it while a view shows the buffer.
func TestBufferInputExternalEditKeepsSnapshots(t *testing.T) {
	b := NewTextBuffer("hello")
	tt := bufferTester(t, b, false)
	tt.Key(Ctrl, KeyEnd)
	tt.Type(" world")
	saved := b.Snapshot()
	tt.Type("!")
	if saved.String() != "hello world" || b.String() != "hello world!" {
		t.Fatal("snapshot", saved.String(), b.String())
	}
	b.Restore(saved)
	tt.Frame()
	if editOf(t, tt, "field").doc.String() != "hello world" {
		t.Fatal("the view did not follow a restore")
	}
}

// An input made again of a string in place of one of a buffer edits the
// string alone.
func TestBufferInputBindingSwapAndStringCompatibility(t *testing.T) {
	b := NewTextBuffer("buffer")
	s := NewSignal("string")
	indexed := NewSignal(true)
	tt := NewTester(func() {
		Show(indexed, func() {
			TextInputBuffer(b).AutoFocus()
		}, func() {
			TextInput(s).AutoFocus()
		})
	}, 300, 100)
	indexed.Set(false)
	tt.Frame()
	tt.Key(0, KeyEnd)
	tt.Type("!")
	if s.Peek() != "string!" || b.String() != "buffer" {
		t.Fatalf("typed into the string %q and the buffer %q", s.Peek(), b.String())
	}
}
