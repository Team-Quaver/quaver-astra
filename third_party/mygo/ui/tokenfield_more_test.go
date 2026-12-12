package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestTokenFieldQueryDebounced: an app looks up what is typed in a token
// field once the typing pauses, with After, chooses what it found, and
// looks up the empty text adding a token leaves.
func TestTokenFieldQueryDebounced(t *testing.T) {
	const pause = 300 * time.Millisecond
	to, found := strings_(nil), strings_(nil)
	query := NewSignal("")
	var lookups []string
	tt := NewTester(func() {
		c := Current()
		TokenField(to, found).Label("To").Query(query).Style(style.Width(360))
		var cancel func()
		Watch(query.Get, func(q, _ string) {
			if cancel != nil {
				cancel()
			}
			cancel = c.After(pause, func() {
				lookups = append(lookups, q)
				found.Set(lookUp(q))
			})
		})
	}, 500, 400)
	lookups = nil
	if err := tt.Click("To"); err != nil {
		t.Fatal(err)
	}
	tt.Type("gr")
	tt.Advance(pause / 2)
	tt.Type("a")
	tt.Advance(pause / 2)
	if len(lookups) != 0 {
		t.Fatalf("looked up %q while typing", lookups)
	}
	tt.Advance(pause / 2)
	if !slices.Equal(lookups, []string{"gra"}) {
		t.Fatalf("after a pause, looked up %q", lookups)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if !slices.Equal(to.Peek(), []string{"Grace Hopper <grace@example.com>"}) {
		t.Fatalf("chose %q", to.Peek())
	}
	// Adding it cleared the text, which is looked up in turn.
	tt.Advance(pause)
	if !slices.Equal(lookups, []string{"gra", ""}) {
		t.Fatalf("after adding a token, looked up %q", lookups)
	}
}
