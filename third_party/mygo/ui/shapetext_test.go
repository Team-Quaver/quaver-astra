package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// ShapeText lays a text out as a Text of the same style does, its letter
// spacing and font features with it: an app measuring a word to place it
// found it narrower than it painted.
func TestShapeTextAsTextLaysOut(t *testing.T) {
	st := style.Of(style.FontSize(20), style.LetterSpacing(6), style.FontFeatures("tnum"))
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Column().Style(style.Align(style.Start)).Children(func() {
			Text("1111 wide").Label("text").Style(st)
		})
	}, 600, 100)
	r, _ := tt.Find("text")
	if w := c.ShapeText("1111 wide", st, 0).Width; w < r.W-1 || w > r.W+1 {
		t.Errorf("Context.ShapeText %v wide, the text %v", w, r.W)
	}
	plain := ShapeText("1111 wide", style.FontSize(20), 0).Width
	if w := ShapeText("1111 wide", st, 0).Width; w < plain+6*8 {
		t.Errorf("ShapeText %v wide letter-spaced, %v not", w, plain)
	}
}
