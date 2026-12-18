//go:build !android && !ios && !js

package mobile

import (
	"os"
	"os/exec"
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/appbackend"
	"github.com/egoist/mygo/internal/mobile/wire"
	"github.com/egoist/mygo/internal/wait"
)

// A dialog in a ready callback used to consume the launch share before
// the listener was installed. Each process can run App.Run only once.
func TestOpenShare(t *testing.T) {
	callback := os.Getenv("MYGO_TEST_SHARE_DIALOG")
	if callback == "" {
		for _, name := range []string{"OnReady", "WhenReady"} {
			t.Run(name, func(t *testing.T) {
				cmd := exec.CommandContext(wait.Context(t), os.Args[0], "-test.run=^TestOpenShare$")
				cmd.Env = append(os.Environ(), "MYGO_TEST_SHARE_DIALOG="+name)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
			})
		}
		return
	}

	h := newFakeHost(t)
	theHost = h
	h.answer = func(op uint64, r *wire.Reader) []byte {
		if op == wire.CallMessageBox {
			deliver(encodeEvent(func(w *wire.Writer) {
				w.Uvarint(wire.EventMessageBoxResult)
				w.Int(r.Int())
				w.Int(0)
			}), true)
		}
		return nil
	}
	share := func(text, url string) {
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventOpenShare)
			w.String(text)
			w.String(url)
		}), true)
	}
	share("title", "https://example.com")
	h.b = New()
	appbackend.Once.Do(func() { appbackend.Backend = h.b })
	dialog := func() {
		if _, err := mygo.Dialog.Message(mygo.MessageOptions{Message: "Welcome", Buttons: []string{"OK"}}); err != nil {
			t.Error(err)
		}
	}
	if callback == "OnReady" {
		mygo.App.OnReady(dialog)
	} else {
		mygo.App.WhenReady(dialog)
	}
	remove := mygo.App.OnOpenShare(func(mygo.IncomingShare) { t.Error("removed listener called") })
	remove()
	var got []mygo.IncomingShare
	mygo.App.OnOpenShare(func(s mygo.IncomingShare) {
		if !h.b.IsMainThread() {
			t.Error("share off the main thread")
		}
		got = append(got, s)
	})
	var once []string
	off := mygo.App.OnOpenShare(func(s mygo.IncomingShare) { once = append(once, s.Text) })
	mygo.App.OnOpenURL(func(url string) { t.Errorf("unexpected URL %q", url) })
	var files []string
	mygo.App.OnOpenFile(func(path string) {
		files = append(files, path)
		h.b.Quit()
	})
	mygo.App.WhenReady(func() {
		off()
		share("caption", "")
		share("caption", "")
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventOpenURLs)
			w.Strings([]string{"file:///cache/shared/a%20b.txt"})
		}), true)
	})
	if err := mygo.App.Run(); err != nil {
		t.Fatal(err)
	}
	want := []mygo.IncomingShare{{Text: "title", URL: "https://example.com"}, {Text: "caption"}, {Text: "caption"}}
	if !slices.Equal(got, want) || !slices.Equal(once, []string{"title"}) || !slices.Equal(files, []string{"/cache/shared/a b.txt"}) {
		t.Fatalf("shares %+v, before removal %q, files %q", got, once, files)
	}
}
