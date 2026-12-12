package markdown

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestNoUntrackedReads streams a document with every kind of block: the
// view reads no signal outside a binding.
func TestNoUntrackedReads(t *testing.T) {
	src := ui.NewSignal("")
	tt := ui.NewTester(func() { Stream(src, false, &Options{Reveal: &Reveal{Unit: AtOnce}}) }, 600, 2000)
	full := testdata(t, "extras.md")
	for i := 1; i <= len(full); i += 13 {
		src.Set(full[:i])
		tt.Frame()
	}
	src.Set(full)
	tt.Frame()
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads at %v", u)
	}
}
