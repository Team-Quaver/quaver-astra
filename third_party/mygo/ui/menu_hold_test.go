package ui

import (
	"context"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/wait"
)

// A menu built from an async value that has not landed holds, as a binding
// reading it would: clicking shows no menu rather than failing, and the
// menu shows once the value is there.
func TestMenuButtonBuildHoldsOnAsync(t *testing.T) {
	release := make(chan struct{})
	tt := NewTester(func() {
		items := NewAsync(func() int { return 0 }, func(ctx context.Context, _ int) ([]string, error) {
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			return []string{"Copy"}, nil
		})
		MenuButton("Edit", func(m *Menu) {
			for _, it := range items.Get() {
				m.Item(it)
			}
		})
	}, 300, 300)
	tt.Click("Edit")
	if tt.Menu() != nil {
		t.Fatalf("menu %q before its items landed", tt.Menu())
	}
	close(release)
	wait.Until(t, "the items posted", tt.h.pending)
	tt.Frame()
	tt.Click("Edit")
	if !slices.Equal(tt.Menu(), []string{"Copy"}) {
		t.Fatalf("menu %q after its items landed", tt.Menu())
	}
}
