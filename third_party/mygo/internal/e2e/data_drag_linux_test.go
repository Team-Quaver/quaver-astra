//go:build linux && !android && (amd64 || arm64 || loong64) && !android

package e2e

import (
	"bytes"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/linux"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func gtkPressSource(t *testing.T, w *mygo.Window) {
	t.Helper()
	eventually(t, "the source window to show", w.IsVisible)
	var supported bool
	mygo.RunOnMain(func() {
		supported = linux.TestMoveSurfacePointer(w.NativeHandle(), 30, 30) && linux.TestPressButton(true)
	})
	if !supported {
		t.Skip("GTK drag tracking needs X11 and XTEST")
	}
	eventually(t, "the source pointer press", func() bool {
		ready := false
		mygo.RunOnMain(func() { ready = linux.TestDataDragReady(w.NativeHandle()) })
		return ready
	})
}
func gtkDragResult(t *testing.T, result <-chan transfer.Result) transfer.Result {
	t.Helper()
	select {
	case r := <-result:
		return r
	case <-time.After(wait.Guard):
		t.Fatal("GTK drag did not complete")
	}
	return transfer.Result{}
}

// TestNativeGTKDataDrag uses GTK's tracker and XTEST input, including the
// asynchronous selection path used for sources outside the MyGo registry.
func TestNativeGTKDataDrag(t *testing.T) {
	custom := transfer.Format("application/vnd.mygo.e2e+json")
	var frames, providers atomic.Int32
	var drops []transfer.Drop
	var over atomic.Bool
	// The operations the destination takes, which it is made again for.
	targetOperations := ui.NewSignal(transfer.Copy | transfer.Move)
	source := newWindow(t, mygo.WindowOptions{Title: "GTK source", X: 30, Y: 40, Width: 240, Height: 200, Content: ui.View(func() { ui.Box().Style(fill) })})
	target := newWindow(t, mygo.WindowOptions{Title: "GTK destination", X: 340, Y: 40, Width: 240, Height: 200, Content: ui.View(func() {
		ui.Dynamic(func() {
			opts := transfer.DropOptions{Formats: []transfer.Format{custom, transfer.Text, transfer.FileList, transfer.URIList}, Operations: targetOperations.Get()}
			ui.Box().Style(fill).Draw(countFrames(&frames)).
				OnDataDrop(opts, func(d transfer.Drop) { drops = append(drops, d) }).
				OnDataDragOver(func(_ transfer.Offer, hover bool) { over.Store(hover) })
		})
	})})
	t.Cleanup(func() {
		mygo.RunOnMain(func() { linux.TestPressButton(false); linux.TestCancelDataDrag(source.NativeHandle()) })
	})
	eventually(t, "a frame", func() bool { return frames.Load() > 0 })
	url, _ := transfer.URLData("https://example.com/a#b")
	path := filepath.Join(t.TempDir(), "file #%.txt")
	files, _ := transfer.FileData(path)
	customData := transfer.New(transfer.NewItem(transfer.Lazy(custom, func() ([]byte, error) { providers.Add(1); return []byte("{\"id\":7}"), nil })))
	cases := []struct {
		name string
		data transfer.Data
		want transfer.Operation
	}{
		{"text", transfer.TextData("hello 日本語"), transfer.Copy},
		{"url", url, transfer.Copy},
		{"files", files, transfer.Copy},
		{"custom move", customData, transfer.Move},
	}
	for n, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.want == transfer.Move {
				afterChange(t, "move-only destination frame", &frames, func() { targetOperations.Set(transfer.Move) })
			}
			gtkPressSource(t, source)
			result := make(chan transfer.Result, 2)
			var started bool
			mygo.RunOnMain(func() {
				started = linux.TestStartSerializedDrag(source.NativeHandle(), tc.data, transfer.Copy|transfer.Move, func(r transfer.Result) { result <- r })
			})
			if !started {
				t.Fatal("native source did not start")
			}
			mygo.RunOnMain(func() { linux.TestMoveSurfacePointer(target.NativeHandle(), 60, 60) })
			eventually(t, "the native destination hover", over.Load)
			if providers.Load() != 0 {
				t.Fatal("GTK fetched custom data during hover")
			}
			mygo.RunOnMain(func() { linux.TestPressButton(false) })
			r := gtkDragResult(t, result)
			if r.Operation != tc.want || r.Err != nil {
				t.Fatalf("native result %+v", r)
			}
			eventually(t, "the serialized drop", func() bool { count := 0; mygo.RunOnMain(func() { count = len(drops) }); return count == n+1 })
			var got transfer.Data
			mygo.RunOnMain(func() { got = drops[n].Data })
			switch tc.name {
			case "files":
				paths, err := got.Files()
				if err != nil || !slices.Equal(paths, []string{path}) {
					t.Fatalf("files %v: %v", paths, err)
				}
			case "custom move":
				b, err := got.Read(custom)
				if err != nil || !bytes.Equal(b, []byte("{\"id\":7}")) {
					t.Fatalf("custom %q: %v", b, err)
				}
			default:
				for _, f := range tc.data.Formats() {
					want, _ := tc.data.Read(f)
					b, err := got.Read(f)
					if err != nil || !bytes.Equal(b, want) {
						t.Errorf("%s %q: %v", f, b, err)
					}
				}
			}
			if tc.name == "custom move" && providers.Load() != 1 {
				t.Fatalf("provider called %d times", providers.Load())
			}
			select {
			case <-result:
				t.Fatal("source completed twice")
			default:
			}
		})
	}
}

// gtkFileDragSource waits for the source to receive regular pointer
// motion before pressing. The preceding native drag can still own the
// X11 grab when its result arrives.
func gtkFileDragSource(t *testing.T) (*mygo.Window, func()) {
	t.Helper()
	var pointerOver atomic.Bool
	w := newWindow(t, mygo.WindowOptions{Title: "GTK file source", X: 30, Y: 40, Width: 240, Height: 200, Content: ui.View(func() {
		ui.Box().Style(fill).OnHover(pointerOver.Store)
	})})
	return w, func() {
		eventually(t, "the source window to show", w.IsVisible)
		gtkMoveUntil(t, w, 30, 30, "pointer motion reaching the source", pointerOver.Load)
		gtkPressSource(t, w)
	}
}

// gtkMoveUntil keeps moving while GTK initializes or releases its input
// grab. XTEST must change the coordinate to generate a fresh motion event.
func gtkMoveUntil(t *testing.T, w *mygo.Window, x, y float64, what string, observed func() bool) {
	t.Helper()
	attempt := 0
	eventually(t, what, func() bool {
		if observed() {
			return true
		}
		var supported bool
		mygo.RunOnMain(func() {
			supported = linux.TestMoveSurfacePointer(w.NativeHandle(), x, y+float64(attempt%2))
		})
		if !supported {
			t.Skip("GTK drag tracking needs X11 and XTEST")
		}
		attempt++
		return false
	})
}

func TestNativeGTKFileDragHoverWithoutDropTarget(t *testing.T) {
	var over atomic.Bool
	var frames atomic.Int32
	source, press := gtkFileDragSource(t)
	target := newWindow(t, mygo.WindowOptions{Title: "GTK file hover", X: 340, Y: 40, Width: 240, Height: 200, Content: ui.View(func() {
		ui.Box().Style(fill).Draw(countFrames(&frames)).OnFileDragHover(over.Store)
	})})
	t.Cleanup(func() {
		mygo.RunOnMain(func() { linux.TestCancelDataDrag(source.NativeHandle()); linux.TestPressButton(false) })
	})
	eventually(t, "the passive destination to show", func() bool { return frames.Load() > 0 && target.IsVisible() })
	press()
	var reads atomic.Int32
	data := transfer.New(transfer.NewItem(transfer.Lazy(transfer.URIList, func() ([]byte, error) {
		reads.Add(1)
		return []byte("file:///tmp/example.txt\r\n"), nil
	})))
	result := make(chan transfer.Result, 1)
	var started bool
	mygo.RunOnMain(func() {
		started = linux.TestStartSerializedDrag(source.NativeHandle(), data, transfer.Copy, func(r transfer.Result) { result <- r })
	})
	if !started {
		t.Fatal("GTK source did not start")
	}
	gtkMoveUntil(t, target, 60, 60, "the passive destination hover", over.Load)
	gtkMoveUntil(t, source, 60, 60, "the passive destination losing hover", func() bool { return !over.Load() })
	gtkMoveUntil(t, target, 60, 60, "the passive destination regaining hover", over.Load)
	mygo.RunOnMain(func() { linux.TestPressButton(false) })
	if r := gtkDragResult(t, result); r.Operation != transfer.None || !r.Canceled || r.Err != nil {
		t.Errorf("release over the passive destination returned %+v", r)
	}
	eventually(t, "the passive destination clearing hover on release", func() bool { return !over.Load() })
	if n := reads.Load(); n != 0 {
		t.Errorf("file provider was called %d times without a drop target", n)
	}
}

func TestNativeGTKFileDragHoverRevealsDropTarget(t *testing.T) {
	var shown, over atomic.Bool
	var frames, deliveries, openedAt atomic.Int32
	dropped := make(chan []string, 1)
	source, press := gtkFileDragSource(t)
	target := newWindow(t, mygo.WindowOptions{Title: "GTK file drawer", X: 340, Y: 40, Width: 240, Height: 200, Content: ui.View(func() {
		open := ui.NewSignal(false)
		ui.Column().
			Style(style.Height(160), style.Dynamic(func() style.Attr {
				if open.Get() {
					return style.Width(160)
				}
				return style.Width(12)
			})).
			Draw(countFrames(&frames)).
			OnFileDragHover(func(in bool) {
				if in {
					openedAt.Store(frames.Load())
				}
				open.Set(in)
				shown.Store(in)
				if !in {
					over.Store(false)
				}
			}).
			Children(func() {
				ui.Show(open, func() {
					ui.Box().Style(fill).
						OnFileDragOver(over.Store).
						OnFileDrop(func(files []string) {
							if len(files) > 0 && deliveries.Add(1) == 1 {
								dropped <- files
							}
						})
				})
			})
	})})
	t.Cleanup(func() {
		mygo.RunOnMain(func() { linux.TestCancelDataDrag(source.NativeHandle()); linux.TestPressButton(false) })
	})
	eventually(t, "the drawer window to show", func() bool { return frames.Load() > 0 && target.IsVisible() })
	press()
	path := filepath.Join(t.TempDir(), "example.txt")
	data, err := transfer.FileData(path)
	if err != nil {
		t.Fatal(err)
	}
	result := make(chan transfer.Result, 1)
	var started bool
	mygo.RunOnMain(func() {
		started = linux.TestStartSerializedDrag(source.NativeHandle(), data, transfer.Copy, func(r transfer.Result) { result <- r })
	})
	if !started {
		t.Fatal("GTK source did not start")
	}
	// Wait for the target revealed by the first motion before aiming at
	// the interior of the expanded drawer.
	gtkMoveUntil(t, target, 6, 60, "the drawer to open", shown.Load)
	// Events hit what the last frame laid out: aim inside the drawer once
	// a frame drew it open, as a pointer moving from its edge would.
	eventually(t, "the open drawer to draw", func() bool { return frames.Load() > openedAt.Load() })
	gtkMoveUntil(t, target, 80, 60, "the drawer's accepting zone", over.Load)
	mygo.RunOnMain(func() { linux.TestPressButton(false) })
	if r := gtkDragResult(t, result); r.Operation != transfer.Copy || r.Canceled || r.Err != nil {
		t.Fatalf("releasing over the drawer returned %+v", r)
	}
	select {
	case files := <-dropped:
		if !slices.Equal(files, []string{path}) {
			t.Errorf("drawer received %q, want %q", files, path)
		}
	case <-time.After(wait.Guard):
		t.Fatal("GTK accepted the file but the drawer did not receive it")
	}
	eventually(t, "the drawer to close after delivery", func() bool { return !shown.Load() })
	if n := deliveries.Load(); n != 1 {
		t.Errorf("the drawer received %d drops, want 1", n)
	}
}

func TestNativeGTKDragCancellationCleanup(t *testing.T) {
	for _, destroy := range []bool{false, true} {
		t.Run(map[bool]string{false: "cancel", true: "source destruction"}[destroy], func(t *testing.T) {
			source := newWindow(t, mygo.WindowOptions{Title: "GTK cancel", X: 30, Y: 40, Width: 240, Height: 200, Content: ui.View(func() { ui.Box().Style(fill) })})
			gtkPressSource(t, source)
			result := make(chan transfer.Result, 2)
			mygo.RunOnMain(func() {
				linux.TestStartSerializedDrag(source.NativeHandle(), transfer.TextData("cancel"), transfer.Copy, func(r transfer.Result) { result <- r })
			})
			if destroy {
				source.Destroy()
			} else {
				mygo.RunOnMain(func() { linux.TestCancelDataDrag(source.NativeHandle()) })
			}
			mygo.RunOnMain(func() { linux.TestPressButton(false) })
			r := gtkDragResult(t, result)
			if !r.Canceled || !r.Escaped || r.Operation != transfer.None {
				t.Fatalf("result %+v", r)
			}
			eventually(t, "released GTK drag resources", func() bool {
				count := 1
				mygo.RunOnMain(func() { count = linux.TestDataDragResources() })
				return count == 0
			})
			select {
			case <-result:
				t.Fatal("source completed twice")
			default:
			}
		})
	}
}
