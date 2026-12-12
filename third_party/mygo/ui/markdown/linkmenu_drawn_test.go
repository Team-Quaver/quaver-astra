package markdown

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestLinkMenuDrawn checks that Options.LinkMenu's menu, drawn in the
// window (PopoverMenus), stays open and chooses, for a link and for one
// in bold text (#3156).
func TestLinkMenuDrawn(t *testing.T) {
	var copied []string
	tt := ui.NewTester(func() {
		ui.Current().SetMenuPresentation(ui.PopoverMenus)
		View("Visit [Example](https://example.com) or **see [bold](https://b.example)**.", &Options{
			LinkMenu: func(m *ui.Menu, url string) {
				m.Item("Copy Link").OnClick(func() { copied = append(copied, url) })
			},
		})
	}, 600, 200)
	tt.Advance(time.Second)
	r, ok := tt.Find("Visit Example or see bold.")
	if !ok {
		t.Fatalf("no links in %q", tt.Texts())
	}
	for _, link := range []struct{ name, prefix string }{{"Example", "Visit Ex"}, {"bold", "Visit Example or see b"}} {
		tt.RightClickAt(ui.Point{X: r.X + textX(link.prefix), Y: r.Y + r.H/2})
		tt.Frame()
		tt.Frame()
		if tt.SystemMenu() != nil || !tt.HasText("Copy Link") {
			t.Fatalf("%s: the menu is not drawn: %q", link.name, tt.Texts())
		}
		tt.Click("Copy Link")
	}
	if want := []string{"https://example.com", "https://b.example"}; !slices.Equal(copied, want) {
		t.Errorf("copied %q, want %q", copied, want)
	}
}
