package ui

import (
	"image"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
	"weak"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// TestRemovedContentReleasesResources: what a view no longer shows gives
// up what it held, as a bitmap and its pixels, while the window stays
// alive, at once or once its exit transition ends, and not before.
func TestRemovedContentReleasesResources(t *testing.T) {
	for _, exits := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "exit"}[exits], func(t *testing.T) {
			show := NewSignal(true)
			var bitmap weak.Pointer[Bitmap]
			var pixels weak.Pointer[scene.Image]
			tt := NewTester(func() {
				Column().Children(func() {
					Text("Keep the window alive")
					Show(show, func() {
						st := style.Attr{}
						if exits {
							st = style.Of(style.Exit(style.Opacity(0)), Animate(&Transition{Opacity: true, Animation: Animation{Duration: 100 * time.Millisecond, Ease: Linear}}))
						}
						b := NewBitmap(image.NewRGBA(image.Rect(0, 0, 64, 64)))
						bitmap, pixels = weak.Make(b), weak.Make(b.img)
						Box().Style(st).Children(func() {
							Image(b).Style(style.Width(64), style.Height(64))
						})
					})
				})
			}, 200, 150)
			show.Set(false)
			tt.Frame()
			if exits {
				runtime.GC()
				if bitmap.Value() == nil || pixels.Value() == nil {
					t.Fatal("the exit transition lost the image before it finished")
				}
				tt.Advance(150 * time.Millisecond)
				tt.Frame()
			}
			runtime.GC()
			if bitmap.Value() != nil || pixels.Value() != nil {
				t.Fatal("the removed view still retains its bitmap or pixels")
			}
			runtime.KeepAlive(tt)
		})
	}
}

// TestNodeStoreReusesSlots: the rows of a short-lived large view leave
// their slots in the node store for those made after them: a smaller
// view, and rows leaving and coming in after, make it no larger, also
// while an element leaving with an exit transition is kept. (The store
// keeps its slots, which generational handles name.)
func TestNodeStoreReusesSlots(t *testing.T) {
	for _, exits := range []bool{false, true} {
		t.Run(map[bool]string{false: "plain", true: "exit"}[exits], func(t *testing.T) {
			rows := NewSignal(1000)
			leaving := NewSignal(exits)
			tt := NewTester(func() {
				Show(leaving, func() {
					Box().Style(style.Height(1), style.Exit(style.Opacity(0)), Animate(&Transition{Opacity: true}))
				})
				For(func() []int { return ints(rows.Get()) }, self, func(i int) {
					Box().Style(style.Height(1))
				})
			}, 100, 100)
			large := len(tt.e.nodes)
			rows.Set(1)
			leaving.Set(false)
			tt.Frame()
			tt.Frame()
			for _, n := range []int{200, 1, 200, 50, 200} {
				rows.Set(n)
				tt.Frame()
				tt.Frame()
			}
			if n := len(tt.e.nodes); n > large {
				t.Fatalf("rows coming in again grew the store from %d to %d nodes", large, n)
			}
			if n := testing.AllocsPerRun(20, tt.Frame); n > 2 {
				t.Fatalf("the steady view allocates %.0f times per frame", n)
			}
		})
	}
}

// TestExitTransitionPoolReusesStorageDuringMotion: the frames of rows
// leaving with an exit transition allocate next to nothing: what moves
// is kept, not copied each frame.
func TestExitTransitionPoolReusesStorageDuringMotion(t *testing.T) {
	rows := NewSignal(120)
	tt := NewTester(func() {
		For(func() []int { return ints(rows.Get()) }, self, func(i int) {
			Box().Style(style.Height(1), style.Exit(style.Opacity(0)), Animate(&Transition{Opacity: true, Animation: Animation{Duration: time.Second, Ease: Linear}}))
		})
	}, 200, 150)
	tt.Frame()
	rows.Set(1)
	tt.Frame()
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("the rows leave with no transition")
	}
	if n := testing.AllocsPerRun(20, tt.Frame); n > 2 {
		t.Fatalf("a frame of 119 rows leaving allocated %.0f times", n)
	}
	for tt.Animating() {
		tt.Frame()
	}
	tt.Frame()
	if n := len(tt.e.retired) + len(tt.e.moving); n != 0 {
		t.Fatalf("%d nodes kept after the rows left", n)
	}
}

// largeArea returns a Tester of a text area labeled "area" editing value.
func largeArea(value *Signal[string]) *Tester {
	return NewTester(func() {
		TextArea(value).Label("area").Style(style.Width(300), style.Height(200))
	}, 400, 300)
}

// TestEditorUndoReleasesOldDocument: a deletion's step of the history
// holds the text as a rope, which shares what the edit did not change,
// not a copy of the whole old text. Undo and redo still restore it
// exactly.
func TestEditorUndoReleasesOldDocument(t *testing.T) {
	value := NewSignal(strings.Repeat("a", 64<<10))
	old := weak.Make(unsafe.StringData(value.Peek()))
	tt := largeArea(value)
	ed := editOf(t, tt, "area")
	ed.caret, ed.anchor = 11, 10
	ed.edit(10, 11, "", editDeleting)
	runtime.GC()
	if old.Value() != nil {
		t.Fatal("a one-character deletion keeps the old text alive")
	}
	ed.takeBack(false)
	if value.Peek() != strings.Repeat("a", 64<<10) {
		t.Fatal("undo did not restore the text")
	}
	ed.takeBack(true)
	if len(value.Peek()) != (64<<10)-1 {
		t.Fatal("redo did not restore the deletion")
	}
	runtime.KeepAlive(tt)
}

// TestEditorDiscardedRedoReleasesDocument: an edit after an undo lets
// go of what could be redone.
func TestEditorDiscardedRedoReleasesDocument(t *testing.T) {
	value := NewSignal("small")
	tt := largeArea(value)
	ed := editOf(t, tt, "area")
	ed.caret, ed.anchor = 5, 5
	s := strings.Repeat("x", 64<<10)
	ed.edit(5, 5, s, editOther)
	old := weak.Make(ed.doc.Root())
	s = ""
	ed.takeBack(false)
	ed.edit(0, 0, "z", editTyping)
	runtime.GC()
	if old.Value() != nil {
		t.Fatal("a redo discarded keeps its text alive")
	}
	if len(ed.hist.redo) != 0 {
		t.Fatal("an edit did not discard redo")
	}
	runtime.KeepAlive(tt)
}

// TestEditorSmallDocumentReleasesIndexes: a large text replaced by a
// small one lets go of the index of its paragraphs and their heights.
func TestEditorSmallDocumentReleasesIndexes(t *testing.T) {
	value := NewSignal(strings.Repeat("a\n", 10000))
	tt := largeArea(value)
	ed := editOf(t, tt, "area")
	paragraphs := weak.Make(&ed.paras[0])
	var heights weak.Pointer[heights]
	if len(ed.hs.blocks) > 0 && ed.hs.blocks[0] != nil {
		heights = weak.Make(ed.hs.blocks[0])
	}
	value.Set("small\nfile")
	tt.Frame()
	runtime.GC()
	if paragraphs.Value() != nil || heights.Value() != nil {
		t.Fatalf("the small text keeps the old index of paragraphs (%v) or heights (%v)", paragraphs.Value() != nil, heights.Value() != nil)
	}
	runtime.KeepAlive(tt)
}

// TestEditorParagraphLayoutReleasesOldDocument: an edit keeps the layouts
// of the paragraphs it did not change, and they keep nothing of the old
// text alive.
func TestEditorParagraphLayoutReleasesOldDocument(t *testing.T) {
	value := NewSignal(strings.Repeat("short line\n", 10000))
	old := weak.Make(unsafe.StringData(value.Peek()))
	tt := largeArea(value)
	ed := editOf(t, tt, "area")
	if ed.paras[5].l == nil {
		t.Fatal("paragraph 5, in view, is not laid out")
	}
	ed.caret, ed.anchor = 2, 1
	ed.edit(1, 2, "", editDeleting)
	tt.Frame()
	runtime.GC()
	if old.Value() != nil {
		t.Fatal("an edit keeps the old text alive")
	}
	if ed.paras[5].l == nil {
		t.Fatal("the edit discarded the unchanged paragraph's layout")
	}
	runtime.KeepAlive(tt)
}
