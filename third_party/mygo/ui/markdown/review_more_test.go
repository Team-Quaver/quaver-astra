package markdown

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A paragraph referring to a link defined after it shows the link once
// the definition comes, as a view of the whole text does.
func TestReviewStaleParaAfterRefDefined(t *testing.T) {
	src := ui.NewSignal("[foo]\n")
	tt := ui.NewTester(func() { View(src, nil) }, 700, 3000)
	if !tt.HasText("[foo]") {
		t.Fatalf("shows %q", tt.Texts())
	}
	src.Set("[foo]\n\n[foo]: https://go.dev\n")
	tt.Frame()
	whole, _ := rvView(t, src.Peek(), nil)
	if got, want := strings.Join(tt.Texts(), "|"), strings.Join(whole.Texts(), "|"); got != want {
		t.Errorf("grown shows %q, whole shows %q", got, want)
	}
}

// Revealing by line, a stream with no line whole yet asks for no frames
// while nothing more comes.
func TestReviewByLineFramesForever(t *testing.T) {
	o := &Options{Reveal: &Reveal{Unit: ByLine}}
	tt := ui.NewTester(func() { Stream("Hello world, no newline yet", false, o) }, 600, 400)
	tt.Advance(400 * time.Millisecond)
	n := tt.Stats().Frames
	tt.Frame()
	if f := tt.Stats().Frames - n; f != 0 || tt.FrameRequested() {
		t.Errorf("a frame did work in %d frames and asked for another: %v: the view keeps asking for them with nothing to show", f, tt.FrameRequested())
	}
}

// Links without a scheme, as a program's name or a Windows share, open
// nothing.
func TestReviewSchemelessLinkOpens(t *testing.T) {
	tt, _ := rvView(t, "[a](calc) [b](\\\\\\\\evil\\\\share\\\\x.exe)", nil)
	clickText(t, tt, "a b", "a")
	clickText(t, tt, "a b", "b")
	if got := tt.OpenedURLs(); len(got) > 0 {
		t.Errorf("opened %q", got)
	}
}

// Headings take the theme's text color when the theme gives one.
func TestReviewHeadingColorFollowsText(t *testing.T) {
	def := DefaultTheme(ui.LightTheme())
	th := resolve(&Theme{Text: style.RGB(200, 0, 0)}, def)
	if th.Headings[0].Color != th.Text {
		t.Errorf("heading color %v, text %v", th.Headings[0].Color, th.Text)
	}
}
