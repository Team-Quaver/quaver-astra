//go:build !mygo_noinspector

package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// paneLayout stands for an app's layout model, mutated in place and read
// through one coarse version signal.
type paneLayout struct{ panes int }

// remadeSince returns the Remakes of tt after the first n that replaced
// what showed.
func remadeSince(tt *Tester, n int) []Remake {
	var out []Remake
	for _, r := range tt.Remakes()[n:] {
		if r.Remade() {
			out = append(out, r)
		}
	}
	return out
}

// A memo returning a fresh pointer to the same contents on every version
// bump keys a DynamicOn that makes all it shows anew on each, though
// nothing changed: each is counted, where it was called, with what it
// made and retired, and some say the key prints the same. The memo
// returning the same pointer remakes nothing.
func TestRemakesFreshPointerKey(t *testing.T) {
	for _, tc := range []struct {
		name  string
		clone bool
	}{{"clone", true}, {"same pointer", false}} {
		t.Run(tc.name, func(t *testing.T) {
			ver := NewSignal[uint64](0)
			model := &paneLayout{panes: 3}
			tt := NewTester(func() {
				lay := NewMemoFunc(func() *paneLayout {
					ver.Get()
					if tc.clone {
						c := *model
						return &c
					}
					return model
				}, func(a, b *paneLayout) bool { return a == b })
				DynamicOn(lay.Get, func(l *paneLayout) {
					Column().Children(func() {
						for i := range 40 {
							Row().Style(style.Padding(2)).Children(func() { Text(fmt.Sprint("pane ", i)) })
						}
					})
				})
			}, 400, 900)
			defer tt.Close()
			mounts := tt.Remakes()
			if len(mounts) != 1 || mounts[0].Cause != RemakeMount || mounts[0].Made != 81 || !strings.Contains(mounts[0].At, "remakes_test.go:") {
				t.Fatalf("the first frame: %+v", mounts)
			}
			n := len(tt.Remakes())
			before := tt.Stats().Made
			const bumps = 10
			for range bumps {
				ver.Set(ver.Peek() + 1) // a settle that changed nothing this view shows
				tt.Frame()
			}
			made := tt.Stats().Made - before
			got := remadeSince(tt, n)
			if !tc.clone {
				if len(got) != 0 || made != 0 {
					t.Fatalf("the same pointer: remakes %+v, %d nodes made", got, made)
				}
				return
			}
			if len(got) != bumps {
				t.Fatalf("%d remakes of %d bumps: %+v", len(got), bumps, got)
			}
			same, sum := 0, 0
			for i, r := range got {
				if r.At != mounts[0].At || r.Runs != 1 || r.Made != 81 || r.Retired != 81 || r.Exiting != 0 || r.Inside != "" {
					t.Errorf("bump %d: %+v", i+1, r)
				}
				switch r.Cause {
				case RemakeSameKey:
					same++
				case RemakeKey:
				default:
					t.Errorf("bump %d: cause %v", i+1, r.Cause)
				}
				sum += r.Made
			}
			// Printed on the 1st to 6th, 8th, 9th and 10th change, and told
			// on the third of three in a row: the 3rd, 4th, 5th, 6th and
			// 10th.
			if same != 5 {
				t.Errorf("%d of %d remakes say the key prints the same, want 5", same, bumps)
			}
			if sum != made {
				t.Errorf("the remakes made %d nodes, the frames %d", sum, made)
			}
		})
	}
}

// A settle that changes nothing a boundary's key reads remakes nothing,
// while one that does is counted: a test can budget them.
func TestRemakesNoOpSettle(t *testing.T) {
	ver, page := NewSignal(0), NewSignal("home")
	tt := NewTester(func() {
		// A key read through a memo of the version, as a settle bumps it:
		// it changes only when the page does.
		key := NewMemo(func() string { ver.Get(); return page.Get() })
		DynamicOn(key.Get, func(p string) {
			for i := range 5 {
				Text(fmt.Sprint(p, " ", i))
			}
		})
		Dynamic(func() {
			if page.Get() == "home" {
				Text("tracked home")
			} else {
				Text("tracked other")
			}
		})
	}, 300, 300)
	defer tt.Close()
	n := len(tt.Remakes())
	for range 5 {
		ver.Set(ver.Peek() + 1)
		tt.Frame()
	}
	if got := tt.Remakes()[n:]; len(got) != 0 {
		t.Fatalf("a no-op settle remade: %+v", got)
	}
	page.Set("settings")
	tt.Frame()
	got := remadeSince(tt, n)
	if len(got) != 2 {
		t.Fatalf("the page changing: %+v", got)
	}
	if got[0].Cause == RemakeRead {
		got[0], got[1] = got[1], got[0]
	}
	if got[0].Cause != RemakeKey || got[0].Made != 5 || got[0].Retired != 5 {
		t.Errorf("the DynamicOn: %+v", got[0])
	}
	if got[1].Cause != RemakeRead || got[1].Made != 1 || got[1].Retired != 1 {
		t.Errorf("the Dynamic: %+v", got[1])
	}
	if got[0].At == got[1].At {
		t.Errorf("both at %s", got[0].At)
	}
}

// A list under a boundary mounts its rows as the frame lays it out, after
// the run: they are the boundary's, as all else the frame made.
func TestRemakesListRowsAttributed(t *testing.T) {
	page := NewSignal(0)
	tt := NewTester(func() {
		DynamicOn(page.Get, func(p int) {
			Column().Style(style.Height(style.Fill)).Children(func() {
				Text(fmt.Sprint("page ", p))
				List(ints(1000), self, func(i int, r ListRow) {
					Textf("Row %d", i).Style(style.Height(30))
				}).Style(style.Grow(1))
			})
		})
	}, 300, 400)
	defer tt.Close()
	n := len(tt.Remakes())
	before := tt.Stats().Made
	page.Set(1)
	body := tt.Stats().Made - before
	tt.Frame()
	made := tt.Stats().Made - before
	if made <= body+10 {
		t.Fatalf("the frame made %d nodes, the run %d: no rows mounted as it laid out, which this test is about", made, body)
	}
	got := remadeSince(tt, n)
	if len(got) != 1 || got[0].Made != made || got[0].Retired != made {
		t.Fatalf("the remake: %+v; the frame made %d nodes, the run %d", got, made, body)
	}
}

// A boundary inside another, made by its run, is counted as a mount
// inside it, whose nodes the run around counts: summing the Made of
// those inside none counts each node once. Remade alone, it is counted
// alone.
func TestRemakesNested(t *testing.T) {
	outer, inner := NewSignal(0), NewSignal(0)
	tt := NewTester(func() {
		DynamicOn(outer.Get, func(o int) {
			Column().Children(func() {
				Text(fmt.Sprint("outer ", o))
				DynamicOn(inner.Get, func(i int) {
					for k := range 3 {
						Text(fmt.Sprint("inner ", o, i, k))
					}
				})
			})
		})
	}, 300, 300)
	defer tt.Close()
	first := tt.Remakes()
	if len(first) != 2 || first[0].Inside != "" || first[1].Inside != first[0].At || first[0].At == first[1].At {
		t.Fatalf("the first frame: %+v", first)
	}
	sites := [2]string{first[0].At, first[1].At}

	n := len(tt.Remakes())
	before := tt.Stats().Made
	outer.Set(1)
	tt.Frame()
	made := tt.Stats().Made - before
	got := tt.Remakes()[n:]
	if len(got) != 2 {
		t.Fatalf("the outer remade: %+v", got)
	}
	o, i := got[0], got[1]
	if o.At != sites[0] || o.Cause != RemakeKey || o.Inside != "" || o.Made != made {
		t.Errorf("the outer: %+v, the frame made %d", o, made)
	}
	if i.At != sites[1] || i.Cause != RemakeMount || i.Inside != sites[0] || i.Made != 3 {
		t.Errorf("the inner: %+v", i)
	}
	sum := 0
	for _, r := range got {
		if r.Inside == "" {
			sum += r.Made
		}
	}
	if sum != made {
		t.Errorf("the remakes inside none made %d nodes, the frame %d", sum, made)
	}

	n = len(tt.Remakes())
	inner.Set(1)
	tt.Frame()
	got = tt.Remakes()[n:]
	if len(got) != 1 || got[0].At != sites[1] || got[0].Cause != RemakeKey || got[0].Made != 3 || got[0].Retired != 3 || got[0].Inside != "" {
		t.Fatalf("the inner remade alone: %+v", got)
	}
}

// What showed playing its Exit is counted apart from what went at once;
// and a boundary run twice before a frame counts what its first run made
// and the second retired, which goes at once, never shown.
func TestRemakesExitsAndRunsInAFrame(t *testing.T) {
	page := NewSignal(0)
	tt := NewTester(func() {
		DynamicOn(page.Get, func(p int) {
			Box().Style(style.Height(20), Animate(linear), style.Exit(style.Opacity(0))).Children(func() {
				Text(fmt.Sprint("page ", p))
			})
			Text("plain")
		})
	}, 300, 300)
	defer tt.Close()
	n := len(tt.Remakes())
	page.Set(1)
	tt.Frame()
	got := remadeSince(tt, n)
	if len(got) != 1 || got[0].Exiting != 2 || got[0].Retired != 1 || got[0].Made != 3 {
		t.Fatalf("a remake with an Exit: %+v", got)
	}
	for tt.Animating() {
		tt.Frame()
	}
	n = len(tt.Remakes())
	page.Set(2)
	page.Set(3)
	tt.Frame()
	got = remadeSince(tt, n)
	if len(got) != 1 || got[0].Runs != 2 || got[0].Made != 6 || got[0].Exiting != 2 || got[0].Retired != 4 {
		t.Fatalf("two runs in a frame: %+v", got)
	}
}

// A DynamicOn keyed by a bare pointer to one of several things that look
// alike (a pane's node beside another, both empty) follows their
// identity on purpose: moving to another once, or back and forth among
// them, is a remake for a new key (RemakeKey), never RemakeSameKey, as
// with the pointer wrapped in a struct, which prints its address.
func TestRemakesLookalikePointerKeys(t *testing.T) {
	nodes := []*paneLayout{{panes: 1}, {panes: 1}, {panes: 1}}
	for _, tc := range []struct {
		name  string
		steps []int // the nodes the key goes to, after the first
	}{
		{"once", []int{1}},
		{"back and forth", []int{1, 0, 1, 0, 1, 0, 1, 0, 1, 0}},
		{"round", []int{1, 2, 0, 1, 2, 0, 1, 2, 0}},
	} {
		for _, wrapped := range []bool{false, true} {
			name := tc.name
			if wrapped {
				name += " wrapped"
			}
			t.Run(name, func(t *testing.T) {
				at := NewSignal(0)
				tt := NewTester(func() {
					if wrapped {
						type place struct{ node *paneLayout }
						DynamicOn(func() place { return place{nodes[at.Get()]} }, func(place) { Text("header") })
					} else {
						DynamicOn(func() *paneLayout { return nodes[at.Get()] }, func(*paneLayout) { Text("header") })
					}
				}, 200, 100)
				defer tt.Close()
				n := len(tt.Remakes())
				for _, i := range tc.steps {
					at.Set(i)
					tt.Frame()
				}
				got := remadeSince(tt, n)
				if len(got) != len(tc.steps) {
					t.Fatalf("%d remakes of %d moves: %+v", len(got), len(tc.steps), got)
				}
				for i, r := range got {
					if r.Cause != RemakeKey {
						t.Errorf("move %d: cause %v, want %v", i+1, r.Cause, RemakeKey)
					}
				}
			})
		}
	}
}

// valueErr is an error that is not a pointer.
type valueErr struct{ s string }

func (e valueErr) Error() string { return e.s }

// A key of an interface type goes from nil, or a value, to a pointer and
// back: the inspector tells it as any other change (it once panicked
// reading nil as a pointer).
func TestRemakesInterfaceKeyKinds(t *testing.T) {
	problem := NewSignal[error](nil)
	tt := NewTester(func() {
		DynamicOn(problem.Get, func(err error) {
			if err != nil {
				Text(err.Error())
			}
		})
	}, 240, 80)
	defer tt.Close()
	for _, err := range []error{fmt.Errorf("offline"), nil, valueErr{"value"}, fmt.Errorf("pointer"), valueErr{"again"}} {
		problem.Set(err)
		tt.Frame()
		if err != nil && !tt.HasText(err.Error()) {
			t.Fatalf("%v: shows %q", err, tt.Texts())
		}
	}
}
