//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/ui"
)

// TestMessageBoxParentDestroyed checks that a message box of a window
// ends, dismissed, when the window is destroyed: GTK destroys the dialog
// with its parent without a response, which the box waited for in vain,
// and whose checkbox it read after.
func TestMessageBoxParentDestroyed(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts mygo.MessageOptions
	}{
		{"plain", mygo.MessageOptions{Message: "The window closes", Buttons: []string{"OK", "Cancel"}}},
		{"checkbox", mygo.MessageOptions{Message: "The window closes", Buttons: []string{"OK", "Cancel"},
			CheckboxLabel: "Don't ask again", CheckboxChecked: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var frames atomic.Int32
			w := newWindow(t, mygo.WindowOptions{Title: "Message box parent", Width: 400, Height: 200,
				Content: ui.View(func() { ui.Column().Draw(countFrames(&frames)).Children(func() { ui.Text("parent") }) })})
			eventually(t, "a frame", func() bool { return frames.Load() > 0 })
			modals := func() (n int) {
				mygo.RunOnMain(func() { n = linux.TestModals() })
				return n
			}
			before := modals()
			type result struct {
				res mygo.MessageResult
				err error
			}
			done := make(chan result, 1)
			opts := tc.opts
			opts.Parent = w
			go func() {
				res, err := mygo.Dialog.Message(opts)
				done <- result{res, err}
			}()
			eventually(t, "the message box", func() bool { return modals() > before })
			w.Destroy()
			var r result
			eventually(t, "the message box to end with its window", func() bool {
				select {
				case r = <-done:
					return true
				default:
					return false
				}
			})
			if r.err != nil || r.res.Button != 1 || r.res.CheckboxChecked != tc.opts.CheckboxChecked {
				t.Errorf("result %+v, %v; want button 1 (Cancel), checkbox %v", r.res, r.err, tc.opts.CheckboxChecked)
			}
		})
	}
}
