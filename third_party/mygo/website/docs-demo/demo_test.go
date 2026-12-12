package main

import (
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// directive is a page's preview: `<!-- preview button 120 -->`.
var directive = regexp.MustCompile(`<!-- preview (\S+) (\d+) -->`)

// TestPagesAndDemos checks that the previews of docs/ui name demos, each
// page's own, and that every demo is a page's.
func TestPagesAndDemos(t *testing.T) {
	pages, err := filepath.Glob("../../docs/ui/*.md")
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, page := range pages {
		b, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range directive.FindAllStringSubmatch(string(b), -1) {
			name := m[1]
			if _, ok := demos[name]; !ok {
				t.Errorf("%s: no demo %q", page, name)
			}
			if want := strings.TrimSuffix(filepath.Base(page), ".md"); name != want {
				t.Errorf("%s previews %q, not its own demo %q", page, name, want)
			}
			used[name] = true
		}
		if strings.Contains(string(b), "<!-- preview") && !directive.Match(b) {
			t.Errorf("%s: a preview comment is not `<!-- preview name height -->`", page)
		}
	}
	for name := range demos {
		if !used[name] {
			t.Errorf("demo %q is no page's preview", name)
		}
	}
}

// TestDemosBuild makes every demo and draws a few frames, as a window of
// the size of the docs' frames does.
func TestDemosBuild(t *testing.T) {
	names := make([]string, 0, len(demos))
	for name := range demos {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			view := demos[name]
			tt := ui.NewTester(func() { preview(view) }, 680, 320)
			for range 3 {
				tt.Frame()
			}
			if u := tt.Untracked(); len(u) > 0 {
				t.Errorf("signals read once, outside any binding, at %v", u)
			}
			if w := tt.OwnedWrites(); len(w) > 0 {
				t.Errorf("signals written where writes are reported, at %v", w)
			}
		})
	}
}

// TestShots draws demos into PNG files, as their pages' frames show them:
// DEMO_SHOT names them, comma separated, or "all", and DEMO_DIR the
// directory; DEMO_DARK=1 draws them dark.
//
//	DEMO_SHOT=button,link DEMO_DIR=/tmp/shots go test -run TestShots ./website/docs-demo
func TestShots(t *testing.T) {
	list, dir := os.Getenv("DEMO_SHOT"), os.Getenv("DEMO_DIR")
	if list == "" || dir == "" {
		t.Skip("DEMO_SHOT and DEMO_DIR name the demos and where their pictures go")
	}
	heights := map[string]int{}
	pages, _ := filepath.Glob("../../docs/ui/*.md")
	for _, page := range pages {
		b, _ := os.ReadFile(page)
		for _, m := range directive.FindAllStringSubmatch(string(b), -1) {
			heights[m[1]], _ = strconv.Atoi(m[2])
		}
	}
	names := strings.Split(list, ",")
	if list == "all" {
		names = names[:0]
		for name := range demos {
			names = append(names, name)
		}
	}
	for _, name := range names {
		view, ok := demos[name]
		if !ok {
			t.Errorf("no demo %q", name)
			continue
		}
		h := heights[name]
		if h == 0 {
			h = 240
		}
		tt := ui.NewTester(func() { preview(view) }, 720, float32(h))
		tt.SetScale(2)
		tt.SetDark(os.Getenv("DEMO_DARK") == "1")
		for range 3 {
			tt.Frame()
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

// demoTester makes a demo in a Tester, as its page's frame shows it.
func demoTester(name string) *ui.Tester {
	view := demos[name]
	return ui.NewTester(func() { preview(view) }, 680, 320)
}

// The demos do what their statuses say.
func TestDemosWork(t *testing.T) {
	tt := demoTester("button")
	tt.Click("Save")
	tt.Click("Save")
	if !tt.HasText("Saved 2 times") {
		t.Errorf("button: %q", tt.Texts())
	}
	tt.Click("Cancel")
	if !tt.HasText("Canceled: Save again to edit") {
		t.Errorf("button: %q", tt.Texts())
	}

	tt = demoTester("select")
	if !tt.HasText("Pro: $12 a month") {
		t.Errorf("select: %q", tt.Texts())
	}
	tt.Click("Labels")
	tt.Click("Feature")
	tt.Click("Bug")
	if !tt.HasText("Showing issues labeled Docs or Feature") || !tt.HasText("Docs, Feature") {
		t.Errorf("select, labels: %q", tt.Texts())
	}

	tt = demoTester("rating")
	tt.Focus("Rating")
	tt.Key(0, ui.KeyRight)
	if !tt.HasText("Rated 4 of 5") {
		t.Errorf("rating: %q", tt.Texts())
	}

	tt = demoTester("scrub-area")
	if r, ok := tt.Find("W"); !ok {
		t.Error("scrub-area: no W")
	} else {
		at := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
		tt.PressButton(at, 0, 1)
		tt.MoveTo(ui.Point{X: at.X + 20, Y: at.Y})
		if !tt.HasText("Scrubbing: 330 × 240") {
			t.Errorf("scrub-area, scrubbing: %q", tt.Texts())
		}
		tt.ReleaseButton(ui.Point{X: at.X + 20, Y: at.Y}, 0)
		if !tt.HasText("330 × 240. Drag") {
			t.Errorf("scrub-area: %q", tt.Texts())
		}
	}

	tt = demoTester("dialog")
	tt.Click("Rename…")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("Work")
	tt.Key(0, ui.KeyEnter)
	if !tt.HasText("The folder is “Work”") {
		t.Errorf("dialog: %q", tt.Texts())
	}

	// The card shows as the page opens; its button takes clicks.
	tt = demoTester("preview-card")
	tt.Frame()
	tt.Click("Follow")
	if !tt.HasText("Ada Lovelace") || !tt.HasText("Following @ada") {
		t.Errorf("preview-card: %q", tt.Texts())
	}

	tt = demoTester("list")
	tt.Click("Delete 1")
	if !tt.HasText("27 files, 0 chosen: Shift-click or Cmd-click to choose several") {
		t.Errorf("list: %q", tt.Texts())
	}

	tt = demoTester("history-buttons")
	tt.Click("Notes")
	tt.Advance(time.Second) // the page slides in
	tt.Click("Ideas")
	if !tt.HasText("The note “ideas”") {
		t.Errorf("history-buttons: %q", tt.Texts())
	}
	tt.Click("Back")
	if !tt.HasText("Groceries") {
		t.Errorf("history-buttons after Back: %q", tt.Texts())
	}

	// The notes are a store: a note's row stays as it changes.
	tt = demoTester("context-menu")
	if err := tt.RightClick("Groceries"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Move to", "Archive"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Archive") || !tt.HasText("Moved Groceries to Archive") {
		t.Errorf("context-menu after Move to: %q", tt.Texts())
	}
	tt.RightClick("Meeting notes")
	tt.ChooseMenuItem("Delete")
	tt.Frame()
	if tt.HasExactText("Meeting notes") || !tt.HasText("Groceries") {
		t.Errorf("context-menu after Delete: %q", tt.Texts())
	}

	tt = demoTester("markdown")
	tt.Click("Stream it")
	tt.Advance(time.Second)
	if tt.HasText("Text comes in at an even pace and fades in. Pick how much shows at a time above, and stream it again.") {
		t.Error("markdown: the whole reply showed a second in")
	}
	for range 600 {
		tt.Advance(50 * time.Millisecond)
	}
	if !tt.HasText("Text comes in at an even pace and fades in. Pick how much shows at a time above, and stream it again.") {
		t.Errorf("markdown: the reply did not end: %q", tt.Texts())
	}
	tt = demoTester("transitions")
	tt.Click("Tile 2")
	tt.Advance(time.Second)
	if !tt.HasText("Tile 2") || !tt.HasText("Back") {
		t.Errorf("transitions: %q", tt.Texts())
	}
	tt.Click("Back")
	tt.Advance(time.Second)
	if tt.HasText("Back") {
		t.Errorf("transitions after Back: %q", tt.Texts())
	}

	tt = demoTester("text-input-client")
	tt.Focus("Document")
	tt.Type("x")
	if !tt.HasText("4 lines, 46 characters, version 1") {
		t.Errorf("text-input-client: %q", tt.Texts())
	}

	tt = demoTester("video")
	tt.Click("Pause")
	if !tt.HasText("Play") {
		t.Errorf("video: %q", tt.Texts())
	}

	for _, name := range []string{"chart"} {
		tt = demoTester(name)
		for _, kind := range []string{"Line", "Stacked", "Donut", "Bars"} {
			tt.Click(kind)
			tt.Click("Shuffle")
			tt.Advance(time.Second)
		}
	}
}
