//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

// A hidden title bar with a custom TitleBarHeight scales GTK's window
// control buttons proportionally with the bar, instead of leaving their
// glyphs and hover targets at the theme's default size (#4402).
func TestTitleBarHeightScalesWindowControls(t *testing.T) {
	open := func(height int) *mygo.Window {
		return newWindow(t, mygo.WindowOptions{
			Width:          420,
			Height:         200,
			TitleBarStyle:  mygo.TitleBarHidden,
			TitleBarHeight: height,
			Content:        ui.View(func() { ui.Text("titlebar") }),
		})
	}
	// measure returns the laid-out width and height of the first title
	// button's image child (face) and of the button itself (box).
	measure := func(w *mygo.Window) (face, box [2]int, ok bool) {
		var faces, boxes [][2]int
		if !wait.Poll(func() bool {
			mygo.RunOnMain(func() {
				faces = linux.TestTitleButtonSizes(w.NativeHandle())
				boxes = linux.TestTitleButtonBoxes(w.NativeHandle())
			})
			return len(boxes) > 0 && boxes[0][0] > 0 && boxes[0][1] > 0
		}) {
			return [2]int{}, [2]int{}, false
		}
		if len(faces) > 0 {
			face = faces[0]
		}
		return face, boxes[0], true
	}

	def := open(0)
	defFace, defBox, ok := measure(def)
	if !ok {
		t.Skip("this desktop's button layout names no window buttons")
	}

	tall := open(80)
	tallFace, tallBox, ok := measure(tall)
	if !ok {
		t.Fatal("tall hidden-title-bar window has no window buttons")
	}
	if tallFace[0] <= defFace[0] && tallBox[0] <= defBox[0] {
		t.Errorf("TitleBarHeight 80 button face=%v box=%v did not grow beyond default face=%v box=%v",
			tallFace, tallBox, defFace, defBox)
	}

	short := open(28)
	shortFace, shortBox, ok := measure(short)
	if !ok {
		t.Fatal("short hidden-title-bar window has no window buttons")
	}
	if shortFace[0] >= defFace[0] && shortBox[0] >= defBox[0] {
		t.Errorf("TitleBarHeight 28 button face=%v box=%v did not shrink below default face=%v box=%v",
			shortFace, shortBox, defFace, defBox)
	}
	if shortFace[1] > 28 {
		t.Errorf("TitleBarHeight 28 button face height = %d, overflows 28 DIP bar", shortFace[1])
	}
}
