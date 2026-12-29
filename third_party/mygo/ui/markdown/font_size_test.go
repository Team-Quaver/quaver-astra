package markdown

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// everyBlock has a block of each kind, whose sizes are all the theme's.
const everyBlock = `# A heading

A paragraph with **strong** text, ` + "`code`" + ` and a note.[^1]

- one
- [ ] a task

1. first

> a quote

> [!TIP]
> an alert

| a | b |
|---|---|
| 1 | 2 |

` + "```go\nfunc f() {}\n```" + `

---

[^1]: The note.
`

func sized(size float32) *ui.Theme {
	th := *ui.LightTheme()
	th.FontSize = size
	return &th
}

// TestViewFollowsFontSize checks that a view follows the font, the text
// size and the radius of the theme it shows in, as the texts around it do:
// it then shows what a view made in that theme shows. That view is made in
// the same window, which has drawn its glyphs: another window draws them
// for itself, which DirectWrite now and then does with other pixels.
func TestViewFollowsFontSize(t *testing.T) {
	type look struct {
		window, themed *ui.Theme
		prefs          ui.Preferences
	}
	font, round := *sized(13), *sized(13)
	font.Font, round.Radius = "monospace", 20
	follows := func(o *Options, stream bool, from, to look) bool {
		l := from
		window, themed, shown := ui.NewSignal(l.window), ui.NewSignal(l.themed), ui.NewSignal(false)
		tt := ui.NewTester(func() {
			c := ui.Current()
			ui.Effect(func() { c.SetTheme(window.Get()) })
			view := func() {
				if stream {
					Stream(ui.NewSignal(everyBlock), ui.NewSignal(false), o)
				} else {
					View(everyBlock, o)
				}
			}
			ui.Show(shown, func() {
				if l.themed != nil {
					ui.Themed(themed).Children(view)
				} else {
					view()
				}
			})
		}, 500, 1600)
		defer tt.Close()
		for _, l := range []look{from, to} {
			window.Set(l.window)
			themed.Set(l.themed)
			tt.SetPreferences(l.prefs)
			shown.Set(true)
			tt.Frame()
			tt.Image()
		}
		followed := tt.Image().Pix
		shown.Set(false)
		tt.Frame()
		if bytes.Equal(tt.Image().Pix, followed) {
			t.Fatal("the view did not go")
		}
		shown.Set(true)
		tt.Frame()
		if u := tt.Untracked(); len(u) != 0 {
			t.Errorf("untracked reads: %v", u)
		}
		if w := tt.OwnedWrites(); len(w) != 0 {
			t.Errorf("owned writes: %v", w)
		}
		return bytes.Equal(tt.Image().Pix, followed)
	}
	atOnce := &Options{Reveal: &Reveal{Unit: AtOnce, Fade: -1}}
	for _, c := range []struct {
		name     string
		o        *Options
		stream   bool
		from, to look
	}{
		{"the app's theme", nil, false, look{window: sized(13)}, look{window: sized(26)}},
		{"its font", nil, false, look{window: sized(13)}, look{window: &font}},
		{"its radius", nil, false, look{window: sized(13)}, look{window: &round}},
		{"the desktop's text size", nil, false, look{}, look{prefs: ui.Preferences{TextScale: 2}}},
		{"a stream", atOnce, true, look{window: sized(13)}, look{window: sized(26)}},
		{"a Themed's theme", nil, false, look{window: sized(13), themed: sized(13)}, look{window: sized(13), themed: sized(26)}},
		{"the window's theme around a Themed", nil, false, look{window: sized(13), themed: sized(20)}, look{window: sized(26), themed: sized(20)}},
		{"a font size of its own", &Options{Theme: &Theme{FontSize: 16}}, false, look{window: sized(13)}, look{window: sized(26)}},
	} {
		if !follows(c.o, c.stream, c.from, c.to) {
			t.Errorf("%s: the view does not look as one made in the theme", c.name)
		}
	}
}

// TestViewKeepsStateAsFontSizeChanges checks what a view keeps as it makes
// its blocks at another text size: the front matter stays open, and text
// being revealed goes on from where it was. A theme of the same sizes, as
// a dark one, makes nothing.
func TestViewKeepsStateAsFontSizeChanges(t *testing.T) {
	theme := ui.NewSignal(sized(13))
	follow := func() {
		c := ui.Current()
		ui.Effect(func() { c.SetTheme(theme.Get()) })
	}

	tt := ui.NewTester(func() {
		follow()
		View(fmDoc, fmOptions())
	}, 400, 800)
	defer tt.Close()
	toggleFrontmatter(t, tt)
	tt.Advance(time.Second)
	theme.Set(sized(26))
	tt.Frame()
	if !fmShows(tt, "title: Secret") {
		t.Errorf("the text size closed the front matter: %q", tt.Texts())
	}
	before := tt.Stats()
	dark := *ui.DarkTheme()
	dark.FontSize = 26
	theme.Set(&dark)
	tt.Frame()
	if d := tt.Stats(); d.Made != before.Made {
		t.Errorf("a dark theme of the same sizes made %d nodes", d.Made-before.Made)
	}

	var md *ViewElement
	st := ui.NewTester(func() {
		follow()
		md = Stream(ui.NewSignal(strings.Repeat("word ", 200)), ui.NewSignal(false), nil)
	}, 600, 800)
	defer st.Close()
	for range 10 {
		st.Advance(16 * time.Millisecond)
	}
	was := shows(st)
	if was == "" || md.Revealed().Peek() {
		t.Fatalf("not revealing: %q", was)
	}
	theme.Set(sized(13))
	st.Frame()
	if got := shows(st); !strings.HasPrefix(got, was) || md.Revealed().Peek() {
		t.Errorf("the text size left %d bytes of the %d shown, revealed %v", len(got), len(was), md.Revealed().Peek())
	}

	ft := ui.NewTester(func() {
		follow()
		View("A note.[^1]\n\n[^1]: The note.\n", nil)
	}, 400, 400)
	defer ft.Close()
	if err := ft.Click("[1]"); err != nil {
		t.Fatal(err)
	}
	if _, ok := ft.AccessByRole(ui.RoleLink, footnoteBackLabel); !ok {
		t.Fatal("opening the note did not show its return link")
	}
	theme.Set(sized(26))
	ft.Frame()
	if _, ok := ft.AccessByRole(ui.RoleLink, footnoteBackLabel); ok {
		t.Errorf("the text size kept the stale footnote return link")
	}
	if w := ft.OwnedWrites(); len(w) != 0 {
		t.Errorf("owned writes: %v", w)
	}
}
