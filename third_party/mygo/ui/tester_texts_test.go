package ui

import (
	"bytes"
	"fmt"
	"runtime"
	"slices"
	"testing"
	"weak"

	"github.com/egoist/mygo/internal/i18nlink"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
)

// testerTextsMade returns how many text systems Testers made so far.
func testerTextsMade() int {
	testerTexts.mu.Lock()
	defer testerTexts.mu.Unlock()
	return testerTexts.made
}

// testerTextIdle reports whether s is idle, for the next Tester to take.
func testerTextIdle(s *text.System) bool {
	testerTexts.mu.Lock()
	defer testerTexts.mu.Unlock()
	return s != nil && slices.Contains(testerTexts.idle, s)
}

// keepIdleTesterTexts has the Testers keep n idle text systems for the
// rest of the test.
func keepIdleTesterTexts(t *testing.T, n int) {
	testerTexts.mu.Lock()
	max := maxIdleTesterTexts
	maxIdleTesterTexts = func() int { return n }
	testerTexts.mu.Unlock()
	t.Cleanup(func() {
		testerTexts.mu.Lock()
		maxIdleTesterTexts = max
		testerTexts.mu.Unlock()
	})
}

// textHeavyView shows about 250 texts, as a busy window does.
func textHeavyView() {
	Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(12)).Children(func() {
		Column().Style(style.Width(240), style.Gap(4)).Children(func() {
			for i := range 80 {
				Textf("Lesson %d: shapes and colors", i+1)
			}
		})
		Column().Style(style.Grow(1), style.Gap(6)).Children(func() {
			for i := range 90 {
				Textf("Paragraph %d of the lesson, which wraps across its pane as the window narrows.", i+1)
			}
		})
		Column().Style(style.Width(300), style.Gap(4)).Children(func() {
			for i := range 80 {
				Textf("Property %d = %.2f", i, float64(i)*1.25)
			}
		})
	})
}

// A Tester draws in a text system of its own, not the process's, and
// takes the one an earlier Tester left once that Tester is unreachable,
// rather than start one.
func TestTestersReuseTextSystems(t *testing.T) {
	// Testers of earlier tests may still end while this one runs: keep
	// every text system they leave, so that this Tester's stays.
	keepIdleTesterTexts(t, 1<<20)
	left := func() weak.Pointer[text.System] {
		tt := NewTester(textHeavyView, 600, 400)
		if tt.e.text == text.Shared() {
			t.Fatal("the Tester draws in the process's text system")
		}
		return weak.Make(tt.e.text)
	}()
	wait.Until(t, "the text system of an unreachable Tester to be idle", func() bool {
		runtime.GC()
		return testerTextIdle(left.Value())
	})
	made := testerTextsMade()
	tt := NewTester(textHeavyView, 600, 400)
	if n := testerTextsMade() - made; n != 0 {
		t.Fatalf("a Tester after an unreachable one made %d text systems of its own; want it to take the one left", n)
	}
	if !tt.HasText("Lesson 1: shapes and colors") {
		t.Fatal("the Tester in a text system another left doesn't show its text")
	}
}

// The text systems of Testers that became unreachable, over those the
// Testers keep, close and become unreachable as the next Tester starts: a
// test binary of a thousand Testers otherwise kept a thousand, each with
// a Pango font map and a thread of fontconfig's on Linux.
func TestTesterTextSystemUnreachable(t *testing.T) {
	keepIdleTesterTexts(t, 0)
	var systems []weak.Pointer[text.System]
	for i := range 8 {
		tt := NewTester(func() {
			Column().Children(func() {
				Textf("tester %d", i)
				TextInput(NewSignal("")).Placeholder("Name")
			})
		}, 300, 200)
		systems = append(systems, weak.Make(tt.e.text))
	}
	wait.Until(t, "the text systems of the Testers dropped idle", func() bool {
		runtime.GC()
		return !slices.ContainsFunc(systems, func(w weak.Pointer[text.System]) bool {
			s := w.Value()
			return s != nil && !testerTextIdle(s)
		})
	})
	next := NewTester(func() { Text("next") }, 300, 200)
	wait.Until(t, "the text systems of the Testers dropped unreachable", func() bool {
		runtime.GC()
		return !slices.ContainsFunc(systems, func(w weak.Pointer[text.System]) bool {
			s := w.Value()
			return s != nil && s != next.e.text
		})
	})
	runtime.KeepAlive(next)
}

// The text systems of ended Testers over those the Testers keep stay idle
// until the next Tester starts, which closes them: let go, they would
// close once unreachable, on the runtime's cleanup goroutine, while
// another Tester may be counting a frame's allocations
// (testing.AllocsPerRun counts the process's), and closing an engine
// allocates.
func TestTesterTextsOverMaxWaitForTheNextTester(t *testing.T) {
	keepIdleTesterTexts(t, 0)
	systems := func() [2]*text.System {
		a, b := NewTester(textHeavyView, 300, 200), NewTester(textHeavyView, 300, 200)
		return [2]*text.System{a.e.text, b.e.text}
	}()
	wait.Until(t, "the text systems of unreachable Testers to be idle", func() bool {
		runtime.GC()
		return testerTextIdle(systems[0]) && testerTextIdle(systems[1])
	})
	NewTester(textHeavyView, 300, 200)
	if testerTextIdle(systems[0]) || testerTextIdle(systems[1]) {
		t.Fatal("a Tester started and left idle more text systems than the Testers keep")
	}
}

// A text system an ended Tester leaves starts as a new one for the next,
// which readies it (Reuse) as it takes it: with no language and empty
// atlases, whatever the Tester set and drew, and it draws a view as it
// did before.
func TestReusedTextSystemStartsAnew(t *testing.T) {
	keepIdleTesterTexts(t, 1<<20)
	before := NewTester(textHeavyView, 600, 400).Image().Pix
	left := func() weak.Pointer[text.System] {
		tt := NewTester(func() {
			Column().Children(func() {
				for i := range 200 {
					Text(fmt.Sprintf("%c%c 文字 %d", rune(0x4e00+i), rune(0x5e00+i), i)).Style(style.FontSize(float32(10 + i%30)))
				}
			})
		}, 1200, 4000)
		tt.SetScale(2)
		tt.SetLocale("ja")
		s := tt.e.text
		// Glyphs go to the mask atlas, or with ClearType (Windows) to
		// the color one.
		if s.MaskAtlas.W*s.MaskAtlas.H <= 256*256 && s.ColorAtlas.W*s.ColorAtlas.H <= 1 {
			t.Fatal("the fixture did not grow an atlas")
		}
		return weak.Make(s)
	}()
	wait.Until(t, "the text system of an unreachable Tester to be idle", func() bool {
		runtime.GC()
		return testerTextIdle(left.Value())
	})
	// The next Tester takes the last left.
	s := left.Value()
	testerTexts.mu.Lock()
	i := slices.Index(testerTexts.idle, s)
	testerTexts.idle = append(slices.Delete(testerTexts.idle, i, i+1), s)
	testerTexts.mu.Unlock()
	tt := NewTester(textHeavyView, 600, 400)
	if tt.e.text != s {
		t.Fatal("the Tester did not take the text system left")
	}
	if l := s.Language(); l != "" {
		t.Errorf("the text system left has language %q; want none", l)
	}
	if !bytes.Equal(before, tt.Image().Pix) {
		t.Error("a view draws otherwise in a text system an earlier Tester left")
	}
}

// What a Tester sets of its text system is not what the next starts
// with: a language set and not set back, as the process's text system
// kept for every Tester after.
func TestTesterLocaleStaysItsOwn(t *testing.T) {
	a := NewTester(func() { Text("文字") }, 200, 100)
	a.SetLocale("ja")
	b := NewTester(func() { Text("文字") }, 200, 100)
	if l := b.e.text.Language(); l != "" {
		t.Errorf("a new Tester shapes in %q, the language an earlier Tester set; want none", l)
	}
	if l := a.e.text.Language(); l != "ja" {
		t.Errorf("the Tester that set ja shapes in %q", l)
	}
}

// A Tester made with options starts as fresh as NewTester's: in no
// language, with the app's catalogs back in theirs.
func TestNewTesterWithLocaleStaysItsOwn(t *testing.T) {
	a := NewTester(func() { Text("文字") }, 200, 100)
	a.SetLocale("ja")
	b := NewTesterWith(func() { Text("文字") }, 200, 100, TesterOptions{Dark: true})
	if l := b.e.text.Language(); l != "" {
		t.Errorf("a new Tester shapes in %q, the language an earlier Tester set; want none", l)
	}
	if l := i18nlink.TesterLocale.Load(); l != nil {
		t.Errorf("the app's catalogs say %q, the language an earlier Tester set; want the app's", *l)
	}
}
