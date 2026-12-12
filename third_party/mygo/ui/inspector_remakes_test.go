//go:build !mygo_noinspector

package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// remakeIssues returns the Issues of in that are about remakes, of the
// kind that has part in it.
func remakeIssues(in *inspector, part string) []string {
	var out []string
	for _, s := range in.issues.Peek() {
		if strings.Contains(s, part) && strings.Contains(s, "inspector_remakes_test.go:") {
			out = append(out, s)
		}
	}
	return out
}

// Issues lists a boundary that makes more than the budget anew update
// after update, and one whose key changed but prints the same; a big
// page switched now and then is not listed.
func TestInspectorIssuesRemakes(t *testing.T) {
	ver := NewSignal(0)
	page := NewSignal(0)
	other := NewSignal(0)
	model := &paneLayout{panes: 3}
	tt, in := inspected(func() {
		lay := NewMemoFunc(func() *paneLayout {
			ver.Get()
			c := *model
			return &c
		}, func(a, b *paneLayout) bool { return a == b })
		DynamicOn(lay.Get, func(*paneLayout) {
			for i := range 150 {
				Text(fmt.Sprint("pane ", i))
			}
		})
		DynamicOn(page.Get, func(p int) {
			for i := range 150 {
				Text(fmt.Sprint("page ", p, " ", i))
			}
		})
		Text(func() string { return fmt.Sprint("other ", other.Get()) })
	})
	openInspector(tt, in)
	// The page switches now and then, one frame apart as frames are
	// drawn as something changes, but a second apart: not listed.
	for p := range remakeStreak + 1 {
		page.Set(p + 1)
		tt.Frame()
		other.Set(p + 1)
		tt.Advance(time.Second)
	}
	// Twice in a row, quickly, as a region's hour cycle set and set back:
	// not listed either.
	for p := range remakeStreak - 1 {
		page.Set(10 + p)
		tt.Frame()
	}
	if got := remakeIssues(in, "times in a row"); len(got) != 0 {
		t.Fatalf("a page switched now and then is listed: %q", got)
	}
	if got := remakeIssues(in, "prints the same"); len(got) != 0 {
		t.Fatalf("listed before the key changed: %q", got)
	}
	// The layout settles three times, nothing changed: a new copy each
	// time, three in a row.
	for range max(3, remakeStreak) {
		ver.Set(ver.Peek() + 1)
		tt.Frame()
	}
	budget := remakeIssues(in, "times in a row")
	if len(budget) != 1 || !strings.Contains(budget[0], "150 the last time") {
		t.Fatalf("the remakes update after update: %q", in.issues.Peek())
	}
	same := remakeIssues(in, "prints the same")
	if len(same) != 1 {
		t.Fatalf("the key printing the same: %q", in.issues.Peek())
	}
	tt.Click("Issues")
	if !tt.HasText(same[0]) || !tt.HasText(budget[0]) {
		t.Errorf("the Issues tab: %q", shownTexts(tt))
	}
}

// The inspector's own boundaries, in its panel, are not the view's.
func TestInspectorRemakesNotItsOwn(t *testing.T) {
	tt, in := inspected(func() { Text("view") })
	n := len(tt.Remakes())
	openInspector(tt, in)
	tt.Click("Issues")
	tt.Click("Elements")
	tt.Frame()
	if got := tt.Remakes()[n:]; len(got) != 0 {
		t.Fatalf("the panel's remakes are counted: %+v", got)
	}
}
