package ui

import (
	"image"
	"testing"
)

// An ImageSource is comparable: == tells pictures by identity, so a
// store or signal holds one as it is, a Select of it cuts off as long
// as the picture stays the same one, and Image takes the Select itself.
// No *Bitmap field (and no helper turning a nil one into a nil source)
// is needed.
func TestImageSourceComparesByIdentity(t *testing.T) {
	type shot struct {
		Note  string
		Thumb ImageSource
	}
	a := NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 4)))
	b := NewBitmap(image.NewRGBA(image.Rect(0, 0, 8, 8)))
	st := NewStore(shot{Thumb: a})
	shown := NewSignal[ImageSource](nil)
	selects, follows := 0, 0
	tt := NewTester(func() {
		thumb := st.Select(func(s *shot) ImageSource { return s.Thumb })
		Image(NewMemo(func() ImageSource { follows++; return thumb.Get() }))
		Image(shown)
		Text(st.Select(func(s *shot) string { selects++; return s.Note }))
	}, 200, 200)
	// A note's words: the thumb's Select cuts off, the Image runs nothing.
	st.Update(func(s *shot) { s.Note = "words" })
	tt.Frame()
	if follows != 1 || selects != 2 {
		t.Errorf("a note changed: the image followed %d times, want 1; %d selects", follows, selects)
	}
	// The same picture, set again, is the same.
	st.Update(func(s *shot) { s.Thumb = a })
	shown.Set(nil)
	tt.Frame()
	if follows != 1 {
		t.Errorf("the same picture again: the image followed %d times, want 1", follows)
	}
	st.Update(func(s *shot) { s.Thumb = b })
	shown.Set(b)
	tt.Frame()
	if follows != 2 {
		t.Errorf("another picture: the image followed %d times, want 2", follows)
	}
	// No picture is a nil ImageSource.
	st.Update(func(s *shot) { s.Thumb = nil })
	tt.Frame()
	if follows != 3 {
		t.Errorf("no picture: the image followed %d times, want 3", follows)
	}
}
