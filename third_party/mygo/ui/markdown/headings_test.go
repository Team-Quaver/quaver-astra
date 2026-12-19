package markdown

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestViewHeadingsFollowEdits(t *testing.T) {
	const source = "# **Install**\n\nBody.\n\n> ## Install\n\n## [Install](guide.md)\n\n配置 `Go`\n---------\n\n```md\n# In a fence\n```\n"
	src := ui.NewSignal(source)
	var md *ViewElement
	var got []Heading
	reads := 0
	tt := ui.NewTester(func() {
		md = View(src, nil)
		ui.Effect(func() {
			reads++
			got = md.Headings()
		})
	}, 480, 360)
	want := []Heading{{1, "Install", "install"}, {2, "Install", "install-2"}, {2, "配置 Go", "配置-go"}}
	if !slices.Equal(got, want) {
		t.Fatalf("headings = %v, want %v", got, want)
	}
	copyOfHeadings := md.Headings()
	copyOfHeadings[0].Anchor = "overwritten"
	if !slices.Equal(md.Headings(), want) {
		t.Fatal("a caller modified the view's heading list")
	}
	before := reads
	src.Set(strings.Replace(source, "Body.", "A different paragraph.", 1))
	tt.Frame()
	if reads != before {
		t.Fatalf("body-only edit ran the heading binding %d more times", reads-before)
	}
	src.Set(strings.Replace(source, "> ## Install\n\n", "", 1))
	tt.Frame()
	want[1].Anchor = "install-1"
	if !slices.Equal(got, want) || reads != before+1 {
		t.Fatalf("after removing the nested heading, got %v after %d more reads, want %v after one", got, reads-before, want)
	}
	src.Set("A document with no headings.")
	tt.Frame()
	if len(got) != 0 {
		t.Fatalf("headings after replacing the document = %v, want none", got)
	}
	if w, u, s := tt.OwnedWrites(), tt.Untracked(), tt.StaticEffects(); len(w) > 0 || len(u) > 0 || len(s) > 0 {
		t.Fatalf("reactive warnings: owned=%v untracked=%v static=%v", w, u, s)
	}
}

func TestViewHeadingsNavigateFromContents(t *testing.T) {
	spacer := strings.Repeat("A spacer paragraph.\n\n", 30)
	source := "# Install\n\n" + spacer + "> ## Install\n\n" + spacer + "## Install\n\nSecond section body.\n\n" + spacer
	var md *ViewElement
	var found bool
	tt := ui.NewTester(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.ScrollView().Style(style.Width(360), style.Height(style.Fill)).Children(func() {
				md = View(source, nil)
			})
			ui.Column().Style(style.Width(140)).Children(func() {
				ui.For(md.Headings, func(h Heading) string { return h.Anchor }, func(h Heading) {
					ui.Button("Jump " + h.Anchor).OnClick(func() { found = md.ScrollToAnchor(h.Anchor) })
				})
			})
		})
	}, 520, 160)
	if err := tt.Click("Jump install-2"); err != nil {
		r, ok := tt.Find("Jump install-2")
		t.Fatalf("%v, button at %+v (found %v)", err, r, ok)
	}
	tt.Advance(time.Second)
	if r, ok := tt.Find("Second section body."); !found || !ok || r.Y < 0 || r.Y+r.H > 160 {
		t.Fatalf("contents click found anchor %v and placed the target at %+v (found %v)", found, r, ok)
	}
}

func TestStreamHeadingsFollowRevealedSource(t *testing.T) {
	source := ui.NewSignal("# First\n\n## Second")
	done := ui.NewSignal(false)
	var got []Heading
	tt := ui.NewTester(func() {
		md := Stream(source, done, &Options{Reveal: &Reveal{Unit: ByLine, Fade: -1}})
		ui.Effect(func() { got = md.Headings() })
	}, 420, 300)
	tt.Advance(time.Second)
	want := []Heading{{1, "First", "first"}}
	if !slices.Equal(got, want) {
		t.Fatalf("headings before a complete second line = %v, want %v", got, want)
	}
	source.Set(source.Peek() + "\n\n### Last")
	tt.Advance(time.Second)
	want = append(want, Heading{2, "Second", "second"})
	if !slices.Equal(got, want) {
		t.Fatalf("headings after the second line = %v, want %v", got, want)
	}
	done.Set(true)
	tt.Advance(time.Second)
	want = append(want, Heading{3, "Last", "last"})
	if !slices.Equal(got, want) {
		t.Fatalf("finished headings = %v, want %v", got, want)
	}
}

func TestStreamHeadingsFinishSetext(t *testing.T) {
	source := ui.NewSignal("Section\n-")
	done := ui.NewSignal(false)
	var got []Heading
	tt := ui.NewTester(func() {
		md := Stream(source, done, &Options{Reveal: &Reveal{Unit: AtOnce, Fade: -1}})
		ui.Effect(func() { got = md.Headings() })
	}, 420, 300)
	tt.Advance(time.Second)
	if len(got) != 0 {
		t.Fatalf("headings while streaming held-back underline = %v, want none", got)
	}
	done.Set(true)
	tt.Advance(time.Second)
	want := []Heading{{2, "Section", "section"}}
	if !slices.Equal(got, want) {
		t.Fatalf("headings after stream finishes = %v, want %v", got, want)
	}
}
