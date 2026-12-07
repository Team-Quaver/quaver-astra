package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// An element made as another comes into view, asking whether it is in
// view itself, is told.
func TestInViewMadeAsAnotherComesIn(t *testing.T) {
	var second Reader[bool]
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			first := Box().Style(style.Width(50), style.Height(20)).InView(InViewOptions{})
			Show(first.Get, func() {
				second = Box().Style(style.Width(50), style.Height(20)).InView(InViewOptions{})
			})
		})
	}, 200, 200)
	tt.Frame()
	tt.Frame()
	if second == nil || !second.Get() {
		t.Error("the element made as another came into view was never told it is in view")
	}
}

// A text made as another's is cut, asking whether its own is, is told.
func TestTruncatedMadeAsAnotherIsCut(t *testing.T) {
	var second Reader[bool]
	tt := NewTester(func() {
		Column().Style(style.Width(60), style.Height(style.Fill)).Children(func() {
			first := Text("a text much too long to fit").Style(style.MaxLines(1)).Truncated()
			Show(first.Get, func() {
				second = Text("another text much too long").Style(style.MaxLines(1)).Truncated()
			})
		})
	}, 200, 200)
	tt.Frame()
	tt.Frame()
	if second == nil || !second.Get() {
		t.Error("the text made as another was cut was never told it is cut")
	}
}
