package editor

import "testing"

// annotationHeight sums the heights of a line's annotations on a side.
func TestAnnotationHeight(t *testing.T) {
	d := &DiffState{Annotations: []DiffAnnotation{
		{Side: DiffNew, Line: 3, Height: 10},
		{Side: DiffNew, Line: 3, Height: 4},
		{Side: DiffOld, Line: 3, Height: 7},
		{Side: DiffNew, Line: 5, Height: 9},
	}}
	if h := d.annotationHeight(DiffNew, 3); h != 14 {
		t.Errorf("new side line 3: %v", h)
	}
	if h := d.annotationHeight(DiffOld, 3); h != 7 {
		t.Errorf("old side line 3: %v", h)
	}
	if h := d.annotationHeight(DiffNew, 4); h != 0 {
		t.Errorf("a line with none: %v", h)
	}
}

// searchBack finds the last match starting before an offset that ok
// takes, and goes round to the end when there is none.
func TestSearchBack(t *testing.T) {
	text := "cat dog cat bird cat"
	// The last match before 15 is the one at 8.
	if i := searchBack(text, "cat", 15, false, "", nil); i != 8 {
		t.Errorf("before 15: %d", i)
	}
	// A match starting at before is not before it.
	if i := searchBack(text, "cat", 8, false, "", nil); i != 0 {
		t.Errorf("before 8: %d", i)
	}
	// With none before, the search goes round to the last one.
	if i := searchBack(text, "cat", 0, false, "", nil); i != 17 {
		t.Errorf("before 0 wraps: %d", i)
	}
	if i := searchBack(text, "cat", -5, false, "", nil); i != 17 {
		t.Errorf("a negative before clamps and wraps: %d", i)
	}
	// ok skips the matches it refuses.
	skip := func(i int) bool { return i != 8 }
	if i := searchBack(text, "cat", 15, false, "", skip); i != 0 {
		t.Errorf("ok refused 8: %d", i)
	}
	// Whole words only.
	if i := searchBack("concat cat", "cat", 10, true, "", nil); i != 7 {
		t.Errorf("whole word: %d", i)
	}
	if i := searchBack(text, "zebra", 10, false, "", nil); i != -1 {
		t.Errorf("no match: %d", i)
	}
	if i := searchBack(text, "", 10, false, "", nil); i != -1 {
		t.Errorf("no query: %d", i)
	}
}

// subwordBreakBack splits camelCase words and the runs _ makes.
func TestSubwordBreakBack(t *testing.T) {
	for _, c := range []struct {
		c, next rune
		want    bool
	}{
		{'e', 'B', true},  // a lower letter, then an upper one
		{'B', 'e', false}, // inside a Camel run
		{'A', 'B', false}, // inside an upper run, as in HTTP
		{'_', 'a', true},  // after an underscore run
		{'a', '_', true},  // before one
		{'_', '_', false}, // inside one
		{'a', 'b', false}, // plain letters
	} {
		if got := subwordBreakBack(c.c, c.next); got != c.want {
			t.Errorf("subwordBreakBack(%q, %q) = %v, want %v", c.c, c.next, got, c.want)
		}
	}
}

// CommandNamed undoes Command.String.
func TestCommandNamed(t *testing.T) {
	for _, c := range []Command{MoveLeft, SelectAll, Copy, Paste, Undo} {
		got, ok := CommandNamed(c.String())
		if !ok || got != c {
			t.Errorf("CommandNamed(%q) = %v, %v", c.String(), got, ok)
		}
	}
	if _, ok := CommandNamed("not a command"); ok {
		t.Error("a made-up name named a command")
	}
}
