// Chat-glow is an assistant's window, lit as Apple Intelligence lights its
// own: while the assistant works, the window's edges glow in flowing
// colors, the field to write in glows in its ring, and "Thinking…"
// shimmers; the assistant's orb, a glass sphere of drifting light,
// quickens as it thinks.
//
//	go run ./examples/chat-glow
//
// Each is a pattern of its own for an app, drawn by shaders written in Go
// (package ui/shader): the edges' glow over the whole window, the
// window's outline stroked inside its edge with a conic gradient of the
// glow's colors, a crisp line and blurred ones over it, as SwiftUI's
// recreations of the glow stack theirs, in a box the pointer goes
// through; a glowing focus ring drawn around a field; text filled with a
// shader (shader.Text); and an avatar drawn by one. A frame loop
// (ui.OnFrame) moves them on while the assistant works and the glow fades.
// The replies are canned; Escape stops one.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:         "Chat Glow",
			Width:         860,
			Height:        700,
			TitleBarStyle: mygo.TitleBarHiddenInset,
			Content:       ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
