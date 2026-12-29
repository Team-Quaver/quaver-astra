package markdown

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// TestClickFocusesTheText: as before 1.0, a click on a Markdown view's
// text gives the focus to that text, which assistive technology reads,
// and a heading is read as a heading of its level.
func TestClickFocusesTheText(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(10)).Children(func() {
			ui.Button("Before")
			View("## Title\n\nSome words in a paragraph.\n\n- one\n- two\n", nil)
		})
	}, 500, 400)
	for _, s := range []string{"Title", "Some words in a paragraph.", "one"} {
		tt.Click("Before")
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q: %q", s, tt.Texts())
		}
		tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
		focused := ""
		for _, a := range tt.AccessAll() {
			if a.Focused {
				focused = a.Name
			}
		}
		if focused != s {
			t.Errorf("a click on %q focuses %q", s, focused)
		}
	}
	a, ok := tt.AccessByRole(ui.RoleHeading, "Title")
	if !ok || a.Level != 2 {
		t.Errorf("the heading: %v, level %d", ok, a.Level)
	}
}

// TestFocusedLinkKeepsTheKeyboard: a focused link in a Markdown view or
// stream keeps keyboard focus when its paragraph changes around it, and
// Enter still opens that link rather than nothing or a newly added one.
func TestFocusedLinkKeepsTheKeyboard(t *testing.T) {
	const src = "See the page and [the site](https://go.dev/b)."
	for _, tc := range []struct {
		name, before, after, link, wantURL string
		stream                             bool
	}{
		{"view, words appended", src, src + " More words.", "the site", "https://go.dev/b", false},
		{"view, solo link with words appended", "[the site](https://go.dev/b)", "[the site](https://go.dev/b) more", "the site", "https://go.dev/b", false},
		{"view, a link appended", src, src + " And [more](https://go.dev/c).", "the site", "https://go.dev/b", false},
		{"view, an earlier link appears", src, "See [the page](https://go.dev/a) and [the site](https://go.dev/b).", "the site", "https://go.dev/b", false},
		{"view, an earlier link to the same url", src, "See [the page](https://go.dev/b) and [the site](https://go.dev/b).", "the site", "https://go.dev/b", false},
		{"view, words inserted before and after", src, "See all of the page and [the site](https://go.dev/b). More.", "the site", "https://go.dev/b", false},
		{"stream, words appended", src, src + " More words.", "the site", "https://go.dev/b", true},
		{"stream, a link appended", src, src + " And [more](https://go.dev/c).", "the site", "https://go.dev/b", true},
		{"stream, an earlier link appears", src, "See [the page](https://go.dev/a) and [the site](https://go.dev/b).", "the site", "https://go.dev/b", true},
		{"stream, an earlier link to the same url", src, "See [the page](https://go.dev/b) and [the site](https://go.dev/b).", "the site", "https://go.dev/b", true},
		{"view, heading", "# " + src, "# See [the page](https://go.dev/a) and [the site](https://go.dev/b).", "the site", "https://go.dev/b", false},
		{"view, styled link", "See the page and [**the site**](https://go.dev/b).", "See [the page](https://go.dev/a) and [**the site**](https://go.dev/b).", "the site", "https://go.dev/b", false},
		{"view, list item", "- " + src, "- See [the page](https://go.dev/a) and [the site](https://go.dev/b).", "the site", "https://go.dev/b", false},
		{"view, table cell", "| a |\n|---|\n| " + src + " |\n", "| a |\n|---|\n| See [the page](https://go.dev/a) and [the site](https://go.dev/b). |\n", "the site", "https://go.dev/b", false},
		{"stream, table cell", "| a |\n|---|\n| " + src + " |\n", "| a |\n|---|\n| " + src + " And [more](https://go.dev/c). |\n", "the site", "https://go.dev/b", true},
		{"view, footnote ref", "See the page and a note[^n].\n\n[^n]: Noted.\n", "See [the page](https://go.dev/a) and a note[^n].\n\n[^n]: Noted.\n", "[1]", "", false},
		{"stream, footnote ref", "See the page and a note[^n].\n\n[^n]: Noted.\n", "See the page and a note[^n]. And [more](https://go.dev/c).\n\n[^n]: Noted.\n", "[1]", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := ui.NewSignal(tc.before)
			var opened []string
			o := &Options{
				OnLink: func(url string) bool {
					opened = append(opened, url)
					return true
				},
			}
			if tc.stream {
				o.Reveal = &Reveal{Unit: AtOnce, Fade: -1}
			}
			tt := ui.NewTester(func() {
				if tc.stream {
					Stream(text, false, o)
				} else {
					View(text, o)
				}
			}, 600, 800)
			for range 5 {
				if tt.Focused(tc.link) {
					break
				}
				tt.Key(0, ui.KeyTab)
			}
			if !tt.Focused(tc.link) {
				t.Fatalf("Tab does not reach %q", tc.link)
			}
			text.Set(tc.after)
			tt.Frame()
			if !tt.Focused(tc.link) {
				t.Fatalf("the focused link %q lost the keyboard", tc.link)
			}
			if tc.wantURL != "" {
				tt.Key(0, ui.KeyEnter)
				if !slices.Equal(opened, []string{tc.wantURL}) {
					t.Errorf("Enter opened %q, want [%q]", opened, tc.wantURL)
				}
			}
			if u := tt.Untracked(); len(u) != 0 {
				t.Errorf("untracked reads: %v", u)
			}
		})
	}
}

func TestFocusedLinkRemovedDoesNotJump(t *testing.T) {
	for _, stream := range []bool{false, true} {
		name := "view"
		if stream {
			name = "stream"
		}
		t.Run(name, func(t *testing.T) {
			text := ui.NewSignal("See [the page](https://go.dev/a) and plain.")
			var opened []string
			o := &Options{
				OnLink: func(url string) bool {
					opened = append(opened, url)
					return true
				},
			}
			if stream {
				o.Reveal = &Reveal{Unit: AtOnce, Fade: -1}
			}
			tt := ui.NewTester(func() {
				if stream {
					Stream(text, false, o)
				} else {
					View(text, o)
				}
			}, 600, 800)
			tt.Key(0, ui.KeyTab)
			if !tt.Focused("the page") {
				t.Fatal("Tab did not reach the page")
			}
			text.Set("See the page and [the site](https://go.dev/b).")
			tt.Frame()
			if tt.Focused("the site") {
				t.Error("focus jumped onto an unrelated replacement link")
			}
			tt.Key(0, ui.KeyEnter)
			if len(opened) != 0 {
				t.Errorf("Enter opened %q after the focused link was removed", opened)
			}
		})
	}
}

func TestFocusedDuplicateLinkAndFootnoteIdentity(t *testing.T) {
	// Duplicate identical links: focus on the second stays on the second
	// when an earlier link appears (Shift+Tab reaches the first, Tab leaves).
	text := ui.NewSignal("See [the site](https://go.dev/b) and [the site](https://go.dev/b).")
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			View(text, nil)
			ui.Button("After")
		})
	}, 600, 800)
	tt.Key(0, ui.KeyTab) // first "the site"
	tt.Key(0, ui.KeyTab) // second "the site"
	if !tt.Focused("the site") {
		t.Fatal("Tab did not reach second link")
	}
	text.Set("See [the page](https://go.dev/a), [the site](https://go.dev/b) and [the site](https://go.dev/b).")
	tt.Frame()
	if !tt.Focused("the site") {
		t.Fatal("second duplicate link lost focus")
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("After") {
		t.Error("focus moved from the second duplicate link to an earlier one")
	}

	// Duplicate footnote reference inserted before the focused one: focus
	// stays on the second [1] (Tab leaves to After).
	fn := ui.NewSignal("See the page and a note[^n].\n\n[^n]: Noted.\n")
	tt = ui.NewTester(func() {
		ui.Column().Children(func() {
			View(fn, nil)
			ui.Button("After")
		})
	}, 600, 800)
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("[1]") {
		t.Fatal("Tab did not reach [1]")
	}
	fn.Set("See the page[^n] and a note[^n].\n\n[^n]: Noted.\n")
	tt.Frame()
	if !tt.Focused("[1]") {
		t.Fatal("footnote ref lost focus")
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("After") {
		t.Error("focus moved from the original footnote ref to the newly inserted earlier one")
	}
}

func TestFocusedLinkWithIconAndFadeAndResolvers(t *testing.T) {
	// LinkIcon: focus stays on the link when the paragraph grows.
	t.Run("link icon", func(t *testing.T) {
		text := ui.NewSignal("See [docs](https://go.dev/b).")
		var opened []string
		o := linkIcons(nil)
		o.OnLink = func(url string) bool {
			opened = append(opened, url)
			return true
		}
		tt := ui.NewTester(func() { View(text, o) }, 600, 800)
		focusedLink := func(name string) bool {
			for _, a := range tt.AccessAll() {
				if a.Focused && a.Role == ui.RoleLink && a.Name == name {
					return true
				}
			}
			return false
		}
		tt.Key(0, ui.KeyTab)
		if !focusedLink("docs") {
			t.Fatal("Tab did not reach docs")
		}
		text.Set("See [other](https://go.dev/a) and [docs](https://go.dev/b).")
		tt.Frame()
		if !focusedLink("docs") {
			t.Fatal("focused link with icon lost focus")
		}
		tt.Key(0, ui.KeyEnter)
		if !slices.Equal(opened, []string{"https://go.dev/b"}) {
			t.Errorf("Enter opened %q", opened)
		}
	})

	// Stream with fade: focus stays on a link as words after it fade in
	// and another link arrives.
	t.Run("stream with fade", func(t *testing.T) {
		text := ui.NewSignal("See [the site](https://go.dev/b).")
		done := ui.NewSignal(false)
		o := &Options{Reveal: &Reveal{Unit: AtOnce, Fade: 200 * time.Millisecond}}
		tt := ui.NewTester(func() { Stream(text, done, o) }, 600, 800)
		tt.Advance(300 * time.Millisecond)
		tt.Key(0, ui.KeyTab)
		if !tt.Focused("the site") {
			t.Fatal("Tab did not reach the site")
		}
		text.Set("See [the site](https://go.dev/b). And [more](https://go.dev/c).")
		tt.Frame()
		tt.Advance(100 * time.Millisecond)
		if !tt.Focused("the site") {
			t.Fatal("focused link lost keyboard mid-fade")
		}
		done.Set(true)
		tt.Advance(300 * time.Millisecond)
		if !tt.Focused("the site") {
			t.Fatal("focused link lost keyboard after fade finished")
		}
	})

	// Options.Resolve: an earlier mention becoming a link keeps focus on
	// the existing link.
	t.Run("resolve", func(t *testing.T) {
		resolveMentions := ui.NewSignal(false)
		o := &Options{
			Resolve: func(in parser.Inline) (string, bool) {
				if in.Kind == parser.Mention && resolveMentions.Get() {
					return "https://example.com/" + strings.TrimPrefix(in.Text, "@"), true
				}
				return "", false
			},
		}
		tt := ui.NewTester(func() {
			View("Ask @ada about [the site](https://go.dev/b).", o)
		}, 600, 800)
		tt.Key(0, ui.KeyTab)
		if !tt.Focused("the site") {
			t.Fatal("Tab did not reach the site")
		}
		resolveMentions.Set(true)
		tt.Frame()
		if !tt.Focused("the site") {
			t.Fatal("focused link lost keyboard when an earlier mention resolved")
		}
	})

	// Options.CodeLink: code links have multi-attribute styles (font, size,
	// background, radius, padding, color) and keep focus when the paragraph changes.
	t.Run("code link", func(t *testing.T) {
		text := ui.NewSignal("See the page and `app.go`.")
		var opened []string
		o := &Options{
			CodeLink: func(code string) (string, bool) {
				return "file://" + code, true
			},
			OnLink: func(url string) bool {
				opened = append(opened, url)
				return true
			},
		}
		tt := ui.NewTester(func() { View(text, o) }, 600, 800)
		tt.Key(0, ui.KeyTab)
		if !tt.Focused("app.go") {
			t.Fatal("Tab did not reach code link")
		}
		text.Set("See `other.go` and `app.go`.")
		tt.Frame()
		if !tt.Focused("app.go") {
			t.Fatal("focused code link lost keyboard")
		}
		tt.Key(0, ui.KeyEnter)
		if !slices.Equal(opened, []string{"file://app.go"}) {
			t.Errorf("Enter opened %q", opened)
		}
	})
}
