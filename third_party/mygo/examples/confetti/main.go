// Confetti throws confetti in native UI, as canvas-confetti does on a web
// page: bursts of squares, circles, stars, hearts and emoji that fly out,
// slow down, fall, tumble and fade.
//
//	go run ./examples/confetti
//
// Pick one of canvas-confetti's demos, or click the stage to throw a burst
// of your own from the pointer. One drawing paints every piece in the
// air, each through a transform of its own (Painter.Transform), which adds
// up canvas-confetti's motions: a burst whose speed decays, along an
// easing of its own, a steady fall that fades it, and a spin in a plane
// turned away from the viewer, which makes it tumble. A frame loop
// (ui.OnFrame) paints the drawing anew while confetti flies, so hundreds
// of pieces fly without building or laying out anything.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const windowW, windowH = 980, 700

func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Confetti",
			Width:   windowW,
			Height:  windowH,
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
