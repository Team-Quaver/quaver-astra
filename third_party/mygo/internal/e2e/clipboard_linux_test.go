//go:build linux && !android && (amd64 || arm64 || loong64) && !android

package e2e

import (
	"bytes"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// x11Clipboard reads the clipboard as an X client apart from GTK does: its
// targets, and the bytes of target. GTK 4 reads only the targets that are
// MIME types, which KDE's hint of concealed content, read by Klipper, is
// not. ok is false off X11.
func x11Clipboard(target string) (targets []string, value []byte, ok bool) {
	return linux.TestX11Selection(target)
}

func TestUnifiedClipboardGTKForeignHTML(t *testing.T) {
	xclip, err := exec.LookPath("xclip")
	if err != nil {
		t.Skip("xclip is needed to exercise a non-MyGo selection owner")
	}
	preserveClipboard(t)
	const html = "<b>foreign HTML 日本語</b>"
	cmd := exec.Command(xclip, "-selection", "clipboard", "-target", "text/html")
	cmd.Stdin = strings.NewReader(html)
	// xclip forks a selection owner after publishing. Its child exits when
	// cleanup restores the clipboard and GTK takes ownership back.
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "foreign HTML selection", func() bool { return slices.Contains(mygo.Clipboard.Formats(), transfer.HTML) })
	b, err := mygo.Clipboard.ReadFormat(transfer.HTML)
	if err != nil || !bytes.Equal(b, []byte(html)) {
		t.Fatalf("foreign HTML bytes %q: %v", b, err)
	}
	if got := mygo.Clipboard.ReadHTML(); got != html {
		t.Fatalf("native HTML convenience %q", got)
	}
}

// TestClipboardReadEndsWithQuit reads an image from an X client that offers
// one and never sends it: Quit ends the wait, as it does a dialog's, so
// that Run can return.
func TestClipboardReadEndsWithQuit(t *testing.T) {
	preserveClipboard(t)
	stop, ok := linux.TestX11StuckOwner("image/png")
	if !ok {
		t.Skip("X11 only")
	}
	defer stop()
	eventually(t, "the stuck owner's image offered", func() bool { return slices.Contains(mygo.Clipboard.Formats(), transfer.PNG) })
	read := make(chan []byte, 1)
	go func() { read <- mygo.Clipboard.ReadImage() }()
	eventually(t, "the read waiting as Quit ends", func() bool {
		var n int
		mygo.RunOnMain(func() { n = linux.TestModals() })
		return n > 0
	})
	mygo.RunOnMain(linux.TestEndModals)
	if png := wait.For(t, "the read ended", read); png != nil {
		t.Errorf("read %d bytes from an owner that sends none", len(png))
	}
}

func TestPrimarySelectionX11(t *testing.T) {
	var frames atomic.Int32
	w := newWindow(t, mygo.WindowOptions{
		Width: 400, Height: 200,
		Content: ui.View(func() {
			ui.Column().Selectable().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(20)).Draw(countFrames(&frames)).Children(func() {
				ui.Text("MyGo PRIMARY").Style(style.Width(style.Fill), style.Height(30))
				ui.Text("Unicode 世🙂").Style(style.Width(style.Fill), style.Height(30))
			})
		}),
	})
	preserveClipboard(t)
	const clip = "ordinary clipboard"
	mygo.Clipboard.WriteText(clip)
	w.Focus()
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	if !click(w, 24, 28) || !pressKeys("Control_L", "a") {
		t.Skip("X11 input automation unavailable")
	}
	eventually(t, "the selected text offered through X11 PRIMARY", func() bool {
		text, ok := linux.TestX11Primary()
		return ok && string(text) == "MyGo PRIMARY\nUnicode 世🙂"
	})
	if got := mygo.Clipboard.ReadText(); got != clip {
		t.Fatalf("selection changed CLIPBOARD to %q", got)
	}
}

func TestPrimarySelectionMiddleClickPasteX11(t *testing.T) {
	xclip, err := exec.LookPath("xclip")
	if err != nil {
		t.Skip("xclip is needed to publish a non-MyGo PRIMARY selection")
	}
	var frames atomic.Int32
	val := ui.NewSignal("")
	w := newWindow(t, mygo.WindowOptions{
		Width: 400, Height: 160,
		Content: ui.View(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20)).Draw(countFrames(&frames)).Children(func() {
				ui.TextInput(val).Style(style.Width(320), style.Height(36))
			})
		}),
	})
	preserveClipboard(t)
	const clip = "ordinary clipboard"
	const primary = "from xclip 世🙂"
	mygo.Clipboard.WriteText(clip)
	cmd := exec.Command(xclip, "-selection", "primary")
	cmd.Stdin = strings.NewReader(primary)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	eventually(t, "foreign PRIMARY selection", func() bool {
		text, ok := linux.TestX11Primary()
		return ok && string(text) == primary
	})
	w.Focus()
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	var ok bool
	mygo.RunOnMain(func() { ok = linux.TestMiddleClickSurface(w.NativeHandle(), 60, 38) })
	if !ok {
		t.Skip("X11 input automation unavailable")
	}
	eventually(t, "middle click pasted PRIMARY into the input", func() bool {
		var got string
		mygo.RunOnMain(func() { got = val.Peek() })
		return got == primary
	})
	if got := mygo.Clipboard.ReadText(); got != clip {
		t.Fatalf("middle-click paste changed CLIPBOARD to %q", got)
	}
}
