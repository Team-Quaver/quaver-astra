package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The document opens making only the lines in view, and a key typed in it
// makes no more of them, whatever its length, while its count follows.
func TestTextBuffer(t *testing.T) {
	st := newState(100000)
	tt := ui.NewTester(view(st), 900, 650)
	if !tt.HasText("100001 lines · 5988895 bytes · version 0") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if made := tt.Stats().Made; made > 400 {
		t.Errorf("opening made %d nodes", made)
	}
	before := tt.Stats()
	tt.Type("x")
	after := tt.Stats()
	if !strings.HasPrefix(st.Buffer.Line(0), "x") || !tt.HasText("100001 lines · 5988896 bytes · version 1") {
		t.Errorf("typed: line 0 %q, texts %q", st.Buffer.Line(0), tt.Texts())
	}
	if made := after.Made - before.Made; made > 4 {
		t.Errorf("a key typed made %d nodes", made)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
