package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// TestInputMethodContext checks that input methods see the text around
// the caret and replace what they typed, as macOS's press and hold does,
// by absolute offsets even beyond the text around the caret GTK and
// IMM32 are given.
func TestInputMethodContext(t *testing.T) {
	name := NewSignal("caf")
	tt := NewTester(func() { TextInput(name).Label("Name") }, 640, 200)
	tt.Click("Name")
	tt.Key(0, KeyEnd)
	in := tt.TextInputState()
	ctx := platform.ClientTextContext(in.Client)
	if !in.Active || in.Client == nil || ctx.Text != "caf" || ctx.Start != 3 || ctx.End != 3 {
		t.Fatalf("text input state %+v", in)
	}
	// Typing e, then holding it: the input method composes over the e
	// it typed, then commits the accented letter in its place.
	tt.Type("e")
	if got := platform.ClientTextContext(tt.TextInputState().Client).Text; got != "cafe" {
		t.Fatalf("after typing: %q", got)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.TextComposition, Text: "e", Caret: 1, Replace: true, From: 3, To: 4})
	if name.Peek() != "caf" {
		t.Errorf("composing over the e: %q", name.Peek())
	}
	tt.send(platform.SurfaceEvent{Kind: platform.TextInput, Text: "é"})
	if name.Peek() != "café" {
		t.Errorf("committing: %q", name.Peek())
	}
	// Client replacements use absolute UTF-16 offsets in the document.
	long := strings.Repeat("x", 2000) + "ab"
	handle(func() { name.Set(long) })
	tt.Frame()
	tt.Key(0, KeyEnd)
	in = tt.TextInputState()
	ctx = platform.ClientTextContext(in.Client)
	if !strings.HasSuffix(ctx.Text, "xab") || in.Client.Selection().Caret() != len(long) {
		t.Fatalf("long text: %q…, caret %d", ctx.Text[:min(len(ctx.Text), 10)], in.Client.Selection().Caret())
	}
	tt.send(platform.SurfaceEvent{Kind: platform.TextInput, Text: "B", Replace: true, From: len(long) - 1, To: len(long)})
	if v := name.Peek(); !strings.HasSuffix(v, "xaB") {
		t.Errorf("replacing in a long text: …%q", v[len(v)-5:])
	}
}
