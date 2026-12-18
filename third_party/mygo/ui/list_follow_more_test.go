package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// chatFollow is a list of n rows of 40 DIPs, the last last high,
// following its end with Smooth over a box below high, in a window of
// 300×400.
type chatFollow struct {
	n           *Signal[int]
	last, below *Signal[float32]
	l           *ListElement[int, int]
	tt          *Tester
	// made counts the rows made of each index.
	made map[int]int
}

func newChatFollow() *chatFollow {
	c := &chatFollow{n: NewSignal(30), last: NewSignal[float32](40), below: NewSignal[float32](0), made: map[int]int{}}
	items := NewMemoFunc(func() []int { return ints(c.n.Get()) }, nil)
	c.tt = NewTester(func() {
		Column().Style(style.Height(style.Fill)).Children(func() {
			c.l = List(items, self, func(i int, r ListRow) {
				c.made[i]++
				Box().Style(style.Dynamic(func() style.Attr {
					h := float32(40)
					if i == c.n.Get()-1 {
						h = c.last.Get()
					}
					return style.Height(h)
				})).Children(func() { Textf("Message %d", i) })
			}).Style(laFlat, style.Grow(1)).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
			Box().Style(style.Dynamic(func() style.Attr { return style.Height(c.below.Get()) }))
		})
	}, 300, 400)
	return c
}

// lastEnd returns where the last row ends, 0 if it is not made.
func (c *chatFollow) lastEnd() float32 {
	r, _ := rowBox(c.l, c.l.v.n-1)
	return r.Y + r.H
}

// The list gets shorter (a composer below grows): no rows were added, yet
// the end shows at once.
func TestListFollowEndAsTheListGetsShorter(t *testing.T) {
	c := newChatFollow()
	if e := c.lastEnd(); e != 400 {
		t.Fatalf("at first the last row ends at %v", e)
	}
	c.below.Set(100)
	c.tt.Frame()
	if e := c.lastEnd(); e != 300 {
		t.Errorf("list 100 shorter: the last row ends at %v, want 300 (it is hidden under the composer)", e)
	}
}

// The window gets shorter: the end shows at once.
func TestListFollowEndAsTheWindowGetsShorter(t *testing.T) {
	c := newChatFollow()
	c.tt.Resize(300, 340)
	if e := c.lastEnd(); e != 340 {
		t.Errorf("window 60 shorter: the last row ends at %v, want 340 (%v to go)", e, c.l.v.lagFrom)
	}
}

// The last row shrinks back while the list glides: the rows above it stay
// where they show, then go down to their place.
func TestListFollowGlideLastRowShrinks(t *testing.T) {
	c := newChatFollow()
	c.last.Set(300)
	c.tt.Frame()
	c.tt.Advance(50 * time.Millisecond)
	before, _ := rowBox(c.l, 28)
	c.last.Set(40)
	c.tt.Advance(time.Millisecond)
	if after, _ := rowBox(c.l, 28); after.Y > before.Y+1 {
		t.Errorf("the last row shrank back: the row above it jumped down from %v to %v (%v to go)", before.Y, after.Y, c.l.v.lagFrom)
	}
	c.tt.Advance(2 * time.Second)
	if e := c.lastEnd(); e != 400 {
		t.Errorf("after the glide, the last row ends at %v", e)
	}
	// From rest, by most of the view: the rows coming into view as the
	// list glides are made once.
	c.last.Set(300)
	c.tt.Frame()
	c.tt.Advance(2 * time.Second)
	clear(c.made)
	c.last.Set(40)
	for k := 0; k < 100 && (k == 0 || c.tt.FrameRequested()); k++ {
		c.tt.Frame()
	}
	for i, n := range c.made {
		if n > 1 {
			t.Errorf("gliding down, the list made row %d %d times", i, n)
		}
	}
	if e := c.lastEnd(); e != 400 {
		t.Errorf("after the glide down, the last row ends at %v", e)
	}
}

// The last row is removed while the list glides (a typing indicator
// goes): with the row it measured from gone, the list shows its rows in
// place, not below by what was left of the glide.
func TestListFollowGlideLastRowRemoved(t *testing.T) {
	c := newChatFollow()
	reactive.Batch(func() { c.n.Set(31); c.last.Set(200) })
	c.tt.Frame()
	c.tt.Advance(50 * time.Millisecond)
	reactive.Batch(func() { c.n.Set(30); c.last.Set(40) })
	c.tt.Advance(time.Millisecond)
	if e := c.lastEnd(); e != 400 {
		t.Errorf("the last row went: the row above it ends at %v, want 400 (%v to go)", e, c.l.v.lagFrom)
	}
}

// A row that is not the last grows while the list follows its end, as a
// reply streams in above a row that stays (a typing indicator): a row in
// view moves the end down as it grows, so the end glides there; a row
// above the view moves nothing in view, so the end shows at once.
func TestListFollowGlideRowAboveLastGrows(t *testing.T) {
	for _, tc := range []struct {
		name   string
		row    int
		glides bool
	}{{"in view", 9, true}, {"above the view", 0, false}} {
		t.Run(tc.name, func(t *testing.T) {
			grow := NewSignal[float32](40)
			var l *ListElement[int, int]
			tt := NewTester(func() {
				Column().Style(style.Height(style.Fill)).Children(func() {
					l = List(ints(11), self, func(i int, r ListRow) {
						Box().Style(style.Dynamic(func() style.Attr {
							h := float32(40)
							if i == tc.row {
								h = grow.Get()
							}
							return style.Height(h)
						})).Children(func() { Textf("Message %d", i) })
					}).Style(laFlat, style.Grow(1)).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
				})
			}, 300, 400)
			tt.Frame()
			grow.Set(120)
			var ends []float32
			for range 150 {
				tt.Advance(16 * time.Millisecond)
				end, _, _ := lastRowEnd(l)
				ends = append(ends, end)
			}
			if !tc.glides {
				if ends[0] != 400 {
					t.Errorf("the row grew above the view: the last row ends at %v at once, want 400", ends[0])
				}
				return
			}
			moving, largest := 0, float32(0)
			for i := 1; i < len(ends); i++ {
				if d := ends[i-1] - ends[i]; d > 0.5 {
					moving++
					largest = max(largest, d)
				}
			}
			if moving < 5 || largest > 20 {
				t.Errorf("the row grew in view: the last row ends at %v on the frame it grew, moving in %d frames, largest step %.0f; want more than 5 frames, steps of 20 or less", ends[0], moving, largest)
			}
			if ends[len(ends)-1] != 400 {
				t.Errorf("after the glide, the last row ends at %v, want 400", ends[len(ends)-1])
			}
		})
	}
}

// Rows keep coming to a list following its end: each layout measures the
// rows at the end and those that came, not every row since it started.
func TestListFollowGlideMeasuresTheEndAlone(t *testing.T) {
	c := newChatFollow()
	for range 100 {
		c.n.Set(c.n.Peek() + 1)
		c.tt.Frame()
		c.tt.Advance(time.Second)
	}
	// 10 rows fill the view; one came in the last layout.
	if got := c.l.v.n - c.l.v.endsFrom; got > 11 {
		t.Errorf("after 100 rows came one by one, a layout measures %d rows at the end, want 11 at most", got)
	}
}

// A list that drops its oldest row as one comes, as a log of so many
// lines does, glides to its end: where its rows fit the view too, whose
// first row, the one it measured from, is the one that goes.
func TestListFollowGlideFirstRowDropped(t *testing.T) {
	for _, rows := range []int{5, 10, 12} {
		first := NewSignal(0)
		items := NewMemoFunc(func() []int { return ints(first.Get() + rows)[first.Get():] }, nil)
		var l *ListElement[int, int]
		tt := NewTester(func() {
			Column().Style(style.Height(style.Fill)).Children(func() {
				l = List(items, self, func(i int, r ListRow) {
					Box().Style(style.Height(40)).Children(func() { Textf("Line %d", i) })
				}).Style(laFlat, style.Grow(1), style.Justify(style.End)).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
			})
		}, 300, 400)
		tt.Frame()
		first.Set(1)
		tt.Frame()
		if end, _, _ := lastRowEnd(l); end != 440 {
			t.Errorf("%d rows: on the frame one came as the first went, the last row ends at %v, want 440, about to glide", rows, end)
		}
		tt.Advance(2 * time.Second)
		if end, _, _ := lastRowEnd(l); end != 400 {
			t.Errorf("%d rows: after the glide, the last row ends at %v, want 400", rows, end)
		}
	}
}

// The user scrolls toward the end, less than is left of a glide: the list
// still follows its end.
func TestListFollowGlideScrolledTowardTheEnd(t *testing.T) {
	c := newChatFollow()
	reactive.Batch(func() { c.n.Set(31); c.last.Set(200) })
	c.tt.Frame()
	c.tt.MoveTo(Point{100, 100})
	c.tt.Scroll(Point{100, 100}, 0, 20)
	if !c.l.v.following {
		t.Errorf("scrolling toward the end during the glide stopped following it (at the end %v)", c.l.v.atEnd)
	}
	c.tt.Advance(2 * time.Second)
	c.n.Set(32)
	c.tt.Frame()
	c.tt.Advance(2 * time.Second)
	if e := c.lastEnd(); e != 400 {
		t.Errorf("after a row came, the last row ends at %v, want 400", e)
	}
}

// A list following its end that cannot scroll, in containers sizing it
// otherwise than by growing, never glides.
func TestListFollowGlideStaticContainers(t *testing.T) {
	for _, kind := range []string{"row", "max height", "grid", "wrap"} {
		t.Run(kind, func(t *testing.T) {
			var l *ListElement[int, int]
			list := func() *ListElement[int, int] {
				l = List(ints(30), self, func(i int, r ListRow) {
					Box().Style(style.Height(40)).Children(func() { Textf("M %d", i) })
				}).Style(laFlat).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
				return l
			}
			tt := NewTester(func() {
				switch kind {
				case "row":
					Row().Style(style.Height(style.Fill)).Children(func() { list().Style(style.Grow(1)) })
				case "max height":
					Column().Children(func() { list().Style(style.MaxHeight(300)) })
				case "grid":
					Box().Style(style.Columns(style.Repeat(1, style.Fr(1))), style.Height(style.Fill)).Children(func() {
						list().Style(style.Height(300))
					})
				case "wrap":
					Row().Style(style.Wrap(true)).Children(func() {
						list().Style(style.Height(300), style.Width(200))
						Box().Style(style.Width(150), style.Height(50))
					})
				}
			}, 300, 400)
			for f := range 5 {
				tt.Frame()
				if l.v.lagFrom != 0 {
					t.Errorf("frame %d: a list that does not move glides, %v to go", f, l.v.lagFrom)
				}
			}
		})
	}
}

// A list following its end as replies stream into its last row, rows
// coming every so often, shows its end in every frame, its rows one after
// another, and rests once the replies stop.
func TestListFollowGlideStreams(t *testing.T) {
	for _, tc := range []struct {
		name    string
		n       int
		justify style.Alignment
		header  bool
	}{{"many", 30, style.Start, false}, {"few at the end", 2, style.End, false}, {"few at the start", 2, style.Start, false}, {"headers", 30, style.Start, true}} {
		t.Run(tc.name, func(t *testing.T) {
			n, last := NewSignal(tc.n), NewSignal[float32](20)
			items := NewMemoFunc(func() []int { return ints(n.Get()) }, nil)
			header := func(i int) bool { return i%7 == 0 }
			var l *ListElement[int, int]
			tt := NewTester(func() {
				l = List(items, self, func(i int, r ListRow) {
					Box().Style(style.Dynamic(func() style.Attr {
						h := float32(40)
						if tc.header && header(i) {
							h = 24
						}
						if i == n.Get()-1 {
							h = last.Get()
						}
						return style.Height(h)
					})).Children(func() { Textf("M %d", i) })
				}).Style(laFlat, style.Grow(1)).Style(style.Justify(tc.justify)).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
				if tc.header {
					l.Header(header)
				}
			}, 300, 400)
			for f := range 200 {
				if f%25 == 24 {
					reactive.Batch(func() { n.Set(n.Peek() + 1); last.Set(20) })
				} else if f < 150 {
					last.Set(last.Peek() + 7)
				}
				tt.Frame()
				if !l.v.atEnd || !l.v.following {
					t.Fatalf("frame %d: at the end %v, following %v", f, l.v.atEnd, l.v.following)
				}
				if tc.header {
					continue
				}
				first, end := l.Visible()
				prev, _ := rowBox(l, first)
				for i := first + 1; i < end; i++ {
					r, ok := rowBox(l, i)
					if d := r.Y - (prev.Y + prev.H); !ok || abs32(d) > 0.01 {
						t.Fatalf("frame %d: row %d at %v after %v", f, i, r, prev)
					}
					prev = r
				}
			}
			tt.Advance(3 * time.Second)
			if r, _ := rowBox(l, n.Peek()-1); r.Y+r.H != 400 && (tc.justify == style.End || tc.n > 8) {
				t.Errorf("rested: the last row ends at %v", r.Y+r.H)
			}
			if tt.FrameRequested() {
				t.Error("frames go on once at rest")
			}
		})
	}
}

// A list following its end with a FollowAnimation leaves the rows that do
// not change where they show on the frame its content changes, then
// glides them to their place: the rows fit it, or overflow it, or stop
// overflowing it, and the list is as tall as its content.
func TestListFollowGlideKeepsRowsThatStay(t *testing.T) {
	for _, tc := range []struct {
		name     string
		rows     int
		from, to float32 // the last row's height before and after
		add      bool    // a row of height to comes after the last
		justify  style.Alignment
		glide    float32 // how far the row that stays moves, once settled
		// hug, when set, makes the list as tall as its content, up to hug
		// when it is above 0, in a column under a title.
		hug float32
	}{
		{"fit start grow", 3, 40, 100, false, style.Start, 0, 0},
		{"fit start add", 3, 40, 40, true, style.Start, 0, 0},
		{"fit end grow", 3, 40, 100, false, style.End, -60, 0},
		{"fit center grow", 3, 40, 100, false, style.Center, -30, 0},
		{"start to overflow", 9, 40, 100, false, style.Start, -20, 0},
		{"overflow grow", 20, 40, 100, false, style.Start, -60, 0},
		{"overflow add", 20, 40, 40, true, style.Start, -40, 0},
		{"overflow to fit", 10, 300, 40, false, style.Start, 260, 0},
		{"overflow to fit, far", 5, 500, 40, false, style.Start, 260, 0},
		{"hug start grow", 3, 44, 66, false, style.Start, 0, -1},
		{"hug start add", 3, 44, 44, true, style.Start, 0, -1},
		{"hug end grow", 3, 44, 66, false, style.End, 0, -1},
		{"hug center grow", 3, 44, 66, false, style.Center, 0, -1},
		{"hug start shrink", 3, 88, 44, false, style.Start, 0, -1},
		{"hug end shrink", 3, 88, 44, false, style.End, 0, -1},
		{"hug to its max height", 3, 44, 110, false, style.Start, -34, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n, last := NewSignal(tc.rows), NewSignal(tc.from)
			items := NewMemoFunc(func() []int { return ints(n.Get()) }, nil)
			var l *ListElement[int, int]
			list := func() *ListElement[int, int] {
				l = List(items, self, func(i int, r ListRow) {
					Box().Style(style.Dynamic(func() style.Attr {
						h := float32(40)
						if tc.hug != 0 {
							h = 44
						}
						if i == n.Get()-1 {
							h = last.Get()
						}
						return style.Height(h)
					})).Children(func() { Textf("Message %d", i) })
				}).Style(laFlat).Style(style.Justify(tc.justify)).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
				return l
			}
			tt := NewTester(func() {
				if tc.hug == 0 {
					Column().Style(style.Height(style.Fill)).Children(func() { list().Style(style.Grow(1)) })
					return
				}
				Column().Style(style.Height(style.Fill), style.Padding(14), style.Gap(10)).Children(func() {
					Text("Chat")
					Box().Children(func() {
						s := style.Of(style.Gap(8), style.Padding(10))
						if tc.hug > 0 {
							s = style.Of(s, style.MaxHeight(tc.hug))
						}
						list().Style(s)
					})
				})
			}, 300, 400)
			stay := tc.rows - 2
			before, _ := rowBox(l, stay)
			reactive.Batch(func() {
				if tc.add {
					n.Set(n.Peek() + 1)
				}
				last.Set(tc.to)
			})
			tt.Frame()
			if r, _ := rowBox(l, stay); r.Y != before.Y {
				t.Errorf("on the frame the content changed, row %d moved from %v to %v (%v to go)", stay, before.Y, r.Y, l.v.lagFrom)
			}
			tt.Advance(50 * time.Millisecond)
			mid, _ := rowBox(l, stay)
			if moved := mid.Y - before.Y; tc.glide == 0 && moved != 0 || tc.glide != 0 && (moved*tc.glide <= 0 || abs32(moved) >= abs32(tc.glide)) {
				t.Errorf("into the glide, row %d is at %v: want it on its way from %v by %v", stay, mid.Y, before.Y, tc.glide)
			}
			tt.Advance(2 * time.Second)
			if r, _ := rowBox(l, stay); abs32(r.Y-(before.Y+tc.glide)) > 0.01 {
				t.Errorf("after the glide, row %d is at %v, want %v", stay, r.Y, before.Y+tc.glide)
			}
			if r, _ := rowBox(l, n.Peek()-1); tc.rows > 9 && r.Y+r.H != 400 {
				t.Errorf("after the glide, the last row ends at %v, want 400", r.Y+r.H)
			}
			if !l.v.following {
				t.Error("the list stopped following its end")
			}
		})
	}
}

// A list as tall as its content, whose last row grows in every frame as a
// reply streams in, keeps the rows above it where they are.
func TestListFollowGlideHugStreams(t *testing.T) {
	last := NewSignal[float32](44)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill), style.Padding(14), style.Gap(10)).Children(func() {
			// As high on every system, whose fonts' lines differ: the rows
			// still fit after the last line streams in.
			Text("Chat").Style(style.Height(16))
			Box().Children(func() {
				l = List(ints(3), self, func(i int, r ListRow) {
					Box().Style(style.Dynamic(func() style.Attr {
						h := float32(44)
						if i == 2 {
							h = last.Get()
						}
						return style.Height(h)
					})).Children(func() { Textf("Message %d", i) })
				}).Style(laFlat).Style(style.Gap(8), style.Padding(10)).RowStyle(laFlat).FollowEnd().FollowAnimation(Smooth)
			})
		})
	}, 300, 400)
	before, _ := rowBox(l, 1)
	for k := range 8 {
		last.Set(last.Peek() + 22)
		tt.Frame()
		if r, _ := rowBox(l, 1); r.Y != before.Y {
			t.Fatalf("line %d: row 1 moved from %v to %v (%v to go)", k+1, before.Y, r.Y, l.v.lagFrom)
		}
	}
}

// A list as high as its rows, in a box as high as what it holds, takes
// their height once it measured them, in its first frame, and follows
// them as they grow and shrink.
func TestListAsHighAsItsRows(t *testing.T) {
	last := NewSignal[float32](44)
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill)).Children(func() {
			Box().Children(func() {
				l = List(ints(3), self, func(i int, r ListRow) {
					Box().Style(style.Dynamic(func() style.Attr {
						h := float32(44)
						if i == 2 {
							h = last.Get()
						}
						return style.Height(h)
					})).Children(func() { Textf("Message %d", i) })
				}).Style(laFlat).Style(style.Gap(8)).RowStyle(laFlat)
			})
		})
	}, 300, 400)
	for _, h := range []float32{44, 100, 60} {
		last.Set(h)
		tt.Frame()
		if got, want := l.Bounds().H, 44*2+h+16; got != want {
			t.Errorf("the last row %v high: the list is %v high, want %v", h, got, want)
		}
		if first, _ := l.Visible(); first != 0 {
			t.Errorf("the last row %v high: the list shows from row %d", h, first)
		}
	}
}
