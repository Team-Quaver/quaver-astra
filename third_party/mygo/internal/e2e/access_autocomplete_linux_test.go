//go:build linux && !android && (amd64 || arm64 || loong64)

package e2e

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestAccessAutoComplete reads, as Orca does over AT-SPI, that the
// suggestions of combo boxes complete them (aria-autocomplete): the
// supports-autocompletion state, which GTK 4 gives for any completion (it
// has no autocomplete object attribute), and not on a text field without
// suggestions.
func TestAccessAutoComplete(t *testing.T) {
	var frames atomic.Int32
	city, word, note := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	view := func() {
		ui.Column().Style(style.Padding(20), style.Gap(10)).Draw(countFrames(&frames)).Children(func() {
			ui.Combobox(city, []string{"Paris", "Prague"}).Label("City")
			ui.TextInput(word).Label("Word").Access(func(n *platform.AccessNode) {
				n.Role, n.AutoComplete = platform.RoleComboBox, platform.AutoCompleteBoth
			})
			ui.TextInput(note).Label("Note")
		})
	}
	w := newWindow(t, mygo.WindowOptions{Title: "Autocomplete", Width: 400, Height: 300, Content: ui.View(view)})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	find := func(label string) (linux.TestAccessNode, bool) { return accessFind(w, label) }
	if _, ok := accessibility(w); !ok {
		t.Skip("accessibility automation not available on this platform")
	}
	for _, label := range []string{"City", "Word"} {
		eventually(t, label+"'s autocomplete", func() bool {
			n, ok := find(label)
			return ok && n.Role == "combo box" && n.Is("supports-autocompletion")
		})
	}
	n, ok := find("Note")
	if !ok || n.Role != roleTextField || n.Is("supports-autocompletion") {
		t.Errorf("Note: %+v, found %v", n, ok)
	}
}
