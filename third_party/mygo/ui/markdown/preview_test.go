package markdown

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// rest puts the pointer on the link named name and waits past the
// tooltips' delay.
func rest(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	n, ok := accessNamed(tt, platform.RoleLink, name)
	if !ok {
		t.Fatalf("no link %q", name)
	}
	b := n.Bounds
	tt.MoveTo(ui.Point{X: float32(b.X + b.W/2), Y: float32(b.Y + b.H/2)})
	tt.Advance(time.Second)
}

// A link's tip says its title, or where it goes when its text does not
// say it already; one written as its address has none. Assistive
// technology reads the tip as the link's description.
func TestLinkTips(t *testing.T) {
	src := "See [docs](https://go.dev \"The Go site\"), [spec](https://go.dev/ref/spec) and https://example.com."
	tt := ui.NewTester(func() { View(src, nil) }, 600, 400)
	rest(t, tt, "docs")
	if !tt.HasText("The Go site") {
		t.Errorf("a link with a title shows %q", tt.Texts())
	}
	rest(t, tt, "spec")
	if !tt.HasText("https://go.dev/ref/spec") || tt.HasText("The Go site") {
		t.Errorf("a link without a title shows %q", tt.Texts())
	}
	rest(t, tt, "https://example.com")
	if tt.HasText("https://go.dev/ref/spec") || slices.ContainsFunc(tt.Texts(), func(s string) bool { return s == "https://example.com" }) {
		t.Errorf("an address shows %q", tt.Texts())
	}
	if n, _ := accessNamed(tt, platform.RoleLink, "docs"); n.Description != "The Go site" {
		t.Errorf("the link is described as %q", n.Description)
	}
}

// Preview fills the tips of the links it knows, mentions' included, and
// leaves the others to their titles and addresses.
func TestViewPreview(t *testing.T) {
	var asked []string
	o := &Options{
		Resolve: func(in parser.Inline) (string, bool) {
			if strings.EqualFold(in.Text, "@octocat") {
				return "/users/octocat", true
			}
			return "", false
		},
		OnLink: func(string) bool { return true },
		Preview: func(dest string) func(tip ui.Element) {
			asked = append(asked, dest)
			if !strings.HasPrefix(dest, "/users/") {
				return nil
			}
			return func(tip ui.Element) {
				tip.Style(style.Padding(8))
				ui.Text("The Octocat")
			}
		},
	}
	tt := ui.NewTester(func() { View("Hi @octocat, see [docs](https://go.dev).", o) }, 600, 400)
	rest(t, tt, "@octocat")
	if !tt.HasText("The Octocat") {
		t.Errorf("no card while the pointer rests: %q", tt.Texts())
	}
	rest(t, tt, "docs")
	if tt.HasText("The Octocat") || !tt.HasText("https://go.dev") {
		t.Errorf("a link Preview does not know shows %q", tt.Texts())
	}
	if !slices.Contains(asked, "https://go.dev") || !slices.Contains(asked, "/users/octocat") {
		t.Errorf("Preview not asked of every link: %q", asked)
	}
}
