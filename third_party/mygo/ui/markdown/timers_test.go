package markdown

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A view leaves no timer set as it goes: neither its reveal's tick, while
// text streams in, nor a code block's Copy button's, which shows that it
// copied for a while.
func TestViewCancelsTimers(t *testing.T) {
	text := ui.NewSignal("")
	shown := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		ui.Show(shown, func() { Stream(text, false, &Options{}) })
	}, 600, 400)
	text.Set("```go\nx := 1\n```\n\n" + strings.Repeat("word ", 60))
	tt.Advance(16 * time.Millisecond)
	if err := tt.Click("Copy code"); err != nil {
		t.Fatal(err)
	}
	if tt.Timers() < 2 {
		t.Fatalf("%d timers set while streaming and copied", tt.Timers())
	}
	shown.Set(false)
	tt.Frame()
	if n := tt.Timers(); n != 0 {
		t.Errorf("the view left %d timers set", n)
	}
}
