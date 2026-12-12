// Run on a dedicated Android test device with the check beside this file.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	count := 0
	mygo.App.OnOpenURL(func(url string) {
		count++
		log.Printf("url-check: opened %d %s", count, url)
	})
	mygo.App.OnDidBecomeActive(func() { log.Printf("url-check: active %d", count) })
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Content: ui.View(func() { ui.Text("Link receiver") })})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
