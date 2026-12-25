package ui

import (
	"testing"
	"time"
)

// tt.Now is the clock the view reads: Context.Now in a handler, in a
// Watch a store write woke, and in what After runs, at every step.
func TestTesterNowIsTheViewsClock(t *testing.T) {
	st := NewSignal(0)
	var clicked, watched, after time.Time
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Watch(func() int { return st.Get() }, func(int, int) { watched = c.Now() })
		Button("Go").OnClick(func() {
			clicked = c.Now()
			c.After(time.Second, func() { after = c.Now() })
		})
	}, 200, 100)
	if !tt.Now().Equal(time.Unix(1_000_000, 0).Add(refresh)) {
		t.Errorf("tt.Now() %v after the first frame", tt.Now())
	}
	if !c.Now().Equal(tt.Now()) || !watched.Equal(time.Unix(1_000_000, 0)) {
		t.Errorf("first apply at %v, c.Now() %v, tt.Now() %v", watched, c.Now(), tt.Now())
	}
	start := tt.Now()
	if err := tt.Click("Go"); err != nil {
		t.Fatal(err)
	}
	if clicked.Before(start) || clicked.After(tt.Now()) {
		t.Errorf("clicked at %v, between %v and %v", clicked, start, tt.Now())
	}
	tt.Advance(2 * time.Second)
	if want := clicked.Add(time.Second); !after.Equal(want) {
		t.Errorf("After ran at %v, want %v", after, want)
	}
	st.Set(1)
	if !watched.Equal(tt.Now()) {
		t.Errorf("a store write woke the Watch at %v, tt.Now() %v", watched, tt.Now())
	}
	tt2 := NewTesterWith(func() {}, 10, 10, TesterOptions{Now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
	if got := tt2.Now(); !got.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(refresh)) {
		t.Errorf("TesterOptions.Now: tt.Now() %v", got)
	}
}
