package ui

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	sty "github.com/egoist/mygo/style"
)

// inTurn counts the parallel tests below using the graph: one at a time.
var inTurn atomic.Int32

// useGraphAlone takes t's turn, and fails it if another test that took
// one uses the graph until it ends.
func useGraphAlone(t *testing.T) {
	TakeTurn(t)
	if n := inTurn.Add(1); n != 1 {
		t.Errorf("%d tests have the graph at once", n)
	}
	// Cleanups run last to first: this one before the turn ends.
	t.Cleanup(func() { inTurn.Add(-1) })
}

// Tests that run in parallel and take turns use Testers, each in turn,
// drawing new glyphs every frame, laying out text of several styles,
// raising elements, stroking and shadowing text, snapping a scroll,
// morphing text, placing a maximize button and following fingers: under go test -race, nothing they share races, the
// graph, the package's functions linked as a feature is first used, or a
// text system's atlases.
func TestParallelTestsTakeTurns(t *testing.T) {
	for i := range 4 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			useGraphAlone(t)
			frame := NewSignal(0)
			var hits []int
			tt := NewTester(func() {
				Column().Children(func() {
					Box().Style(sty.Width(60), sty.Height(60)).Children(func() {
						for k := range 2 {
							// The first is raised above the second, built after it.
							ButtonBase().Label(fmt.Sprint("raised ", k)).
								Style(sty.Position(sty.Absolute), sty.Top(0), sty.Left(0), sty.Width(40), sty.Height(40), sty.ZIndex(int((1-k)*(i+1)))).
								OnClick(func() { hits = append(hits, k) })
						}
					})
					Text("maximize").MaximizeButton()
					Text("stroke and shadow").Style(TextStroke(1, sty.RGB(0, 0, 0)), TextShadow(0, 1, 1, sty.RGB(0, 0, 0)), sty.Opacity(0.5))
					Text(func() string { return fmt.Sprint("morph ", frame.Get()) }).ContentTransition(ContentTransition{Morph: true})
					ScrollView().Style(sty.Height(40)).ScrollSnap(sty.SnapMandatory).Children(func() {
						Text("card").Style(sty.SnapAlign(sty.Start))
					})
					RichText(func() {
						Textf("tester %d frame ", i)
						Text(func() string { return fmt.Sprint(frame.Get()) })
						Text(" bold").Style(sty.FontWeight(700))
						Text(" italic").Style(sty.Italic(true))
					})
					for j := range 30 {
						Text(func() string {
							// New glyphs every frame.
							return string(rune(0x4e00 + i*3000 + frame.Get()*30 + j))
						})
					}
				})
			}, 400, 900)
			for range 20 {
				frame.Set(frame.Peek() + 1)
				tt.Frame()
			}
			// Touch, linked as a Tester first follows fingers.
			tt.SetInsets(1, 1, 1, 1)
			tt.FingerDown(Point{300, 800})
			tt.FingerUp(Point{300, 800})
			tt.ClickAt(Point{20, 20})
			if !slices.Equal(hits, []int{0}) {
				t.Errorf("the click goes to %v, want the raised button 0", hits)
			}
			if tt.MaximizeButton().W == 0 {
				t.Error("the window wasn't told where its maximize button is")
			}
			if !tt.HasText(fmt.Sprintf("tester %d frame 20", i)) {
				t.Errorf("the rich text shows %q", tt.Texts())
			}
		})
	}
}

// A test that holds a turn takes it again, and its subtests take theirs
// while it holds it, one at a time, rather than wait for it to end.
func TestSubtestsTakeTurnsInTheirTest(t *testing.T) {
	TakeTurn(t)
	TakeTurn(t)
	tt := NewTester(func() { Text("parent") }, 100, 40)
	t.Run("serial", func(t *testing.T) {
		TakeTurn(t)
		NewTester(func() { Text("serial") }, 100, 40)
	})
	t.Run("parallel", func(t *testing.T) {
		for i := range 3 {
			t.Run(fmt.Sprint(i), func(t *testing.T) {
				t.Parallel()
				useGraphAlone(t)
				sub := NewTester(func() { Textf("subtest %d", i) }, 100, 40)
				sub.Frame()
				if !sub.HasText(fmt.Sprintf("subtest %d", i)) {
					t.Errorf("the subtest's Tester shows %q", sub.Texts())
				}
			})
		}
	})
	tt.Frame()
	if !tt.HasText("parent") {
		t.Errorf("the test's Tester shows %q", tt.Texts())
	}
}

// Testers of two tests making frames at once, as tests that run in
// parallel without taking turns do, panic saying what to do, rather than
// break the graph they share.
func TestTestersOfTwoTestsAtOnce(t *testing.T) {
	inside, resume := make(chan struct{}), make(chan struct{})
	first := make(chan *Tester)
	go func() {
		blocked := NewSignal(false)
		tt := NewTester(func() {
			Text(func() string {
				if blocked.Get() {
					// The frame of the other test's Tester starts now.
					inside <- struct{}{}
					<-resume
				}
				return "first"
			})
		}, 100, 40)
		// Set as the frame starts: what was posted runs in it.
		tt.h.post(func() { blocked.Set(true) })
		tt.Frame()
		first <- tt
	}()
	wait.For(t, "the first Tester's frame", inside)
	var got any
	func() {
		defer func() { got = recover() }()
		NewTester(func() { Text("second") }, 100, 40)
	}()
	close(resume)
	wait.For(t, "the first Tester", first)
	if s, ok := got.(string); !ok || !strings.Contains(s, "ui.TakeTurn(t)") {
		t.Fatalf("the second Tester panicked with %v; want it to say to take turns", got)
	}
	// One Tester at a time works again.
	if tt := NewTester(func() { Text("after") }, 100, 40); !tt.HasText("after") {
		t.Fatalf("a Tester after the panic shows %q", tt.Texts())
	}
}

// Finding which goroutine makes a Tester's frame allocates nothing: tests count a
// frame's allocations.
func TestGoroutineID(t *testing.T) {
	buf := make([]byte, 32)
	id := goroutineID(buf)
	if id == 0 {
		t.Fatal("no goroutine number")
	}
	other := make(chan uint64)
	go func() { other <- goroutineID(make([]byte, 32)) }()
	if o := wait.For(t, "the other goroutine's number", other); o == id || o == 0 {
		t.Fatalf("goroutines %d and %d", id, o)
	}
	if n := testing.AllocsPerRun(10, func() { testerBusy()() }); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}
