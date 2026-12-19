// Run on a dedicated Android test device with the check beside this file.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	mygo.App.OnDidBecomeActive(func() { log.Print("back-check: active") })
	mygo.App.WhenReady(func() {
		open := ui.NewSignal(true)
		mygo.NewWindow(mygo.WindowOptions{Content: ui.View(func() {
			ui.Text("Behind the dialog")
			ui.Dialog(open, func(ui.Element) { ui.Text("Dismiss with Back") })
			ui.Effect(func() { log.Printf("back-check: dialog %t", open.Get()) })
		})})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
