package e2e

import (
	"fmt"
	"io"
	"os"

	"github.com/egoist/mygo"
)

// showInactiveMaximized is the app of
// TestShowInactiveMaximizedKeepsForeground: it shows a maximized window
// without the focus, prints whether it is maximized, and quits once its
// input closes.
func showInactiveMaximized() {
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{Title: "maximized", Width: 400, Height: 300, Maximized: true, Hidden: true})
		w.ShowInactive()
		fmt.Println(w.IsMaximized())
		go func() {
			io.Copy(io.Discard, os.Stdin)
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
