//go:build !js

package mygo

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestFileDragValidation(t *testing.T) {
	w, _, _ := contentWindow(t, func() { ui.Text("files") })
	write := func(context.Context, io.Writer) error { t.Error("writer ran during discovery"); return nil }
	reject := func(files []transfer.FilePromise, opts FileDragOptions) {
		t.Helper()
		opts.Done = func(DragResult) { t.Error("Done after immediate failure") }
		opts.OnRelease = func() { t.Error("OnRelease after immediate failure") }
		if err := StartFileDrag(t.Context(), w, files, opts); err == nil || errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("invalid offer %+v: %v", files, err)
		}
	}
	reject(nil, FileDragOptions{})
	reject([]transfer.FilePromise{{Name: "empty.txt"}}, FileDragOptions{})
	for _, name := range []string{"", ".", "..", "a/b", "a\\b", "a\x00b", "\xff"} {
		reject([]transfer.FilePromise{{Name: name, Write: write}}, FileDragOptions{})
	}
	files := []transfer.FilePromise{{Name: "记录.txt", Write: write}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := StartFileDrag(ctx, w, files, FileDragOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("already canceled: %v", err)
	}
	if err := StartFileDrag(t.Context(), w, files, FileDragOptions{}); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("StartFileDrag on an unsupported surface: %v", err)
	}
}

func captureFileDrag(t *testing.T) func() []platform.FilePromise {
	t.Helper()
	var offered []platform.FilePromise
	original := fileDragStarter
	t.Cleanup(func() { fileDragStarter = original })
	fileDragStarter = func(s platform.Surface) platform.FileDrag {
		return func(r platform.DragRequest, files []platform.FilePromise) {
			offered = files
			s.StartDataDrag(r)
		}
	}
	return func() []platform.FilePromise {
		return onMainValue(func() []platform.FilePromise { return offered })
	}
}

// OLE takes mouse capture. A release outside the window can leave the
// source with neither a button-up nor a blur.
func TestFileDragEndsPress(t *testing.T) {
	for _, end := range []string{"drop", "cancel in pointer handler"} {
		t.Run(end, func(t *testing.T) {
			var window *Window
			var moves, cancels int
			file := transfer.FilePromise{Name: "f", Write: func(context.Context, io.Writer) error { return nil }}
			w, _, s := contentWindow(t, func() {
				ui.Box().Style(style.Width(75), style.Height(75)).OnPointer(func(e ui.PointerEvent) {
					switch e.Kind {
					case ui.PointerMove:
						moves++
						if moves == 1 {
							if err := StartFileDrag(t.Context(), window, []transfer.FilePromise{file}, FileDragOptions{}); err != nil {
								t.Error(err)
							}
						}
					case ui.PointerCancel:
						cancels++
						if end != "drop" {
							window.CancelDataDrag()
						}
					}
				})
			})
			window = w
			offered := captureFileDrag(t)
			onMain(func() {
				s.Send(platform.SurfaceEvent{Kind: platform.PointerDown, X: 10, Y: 10, Clicks: 1})
				s.Send(platform.SurfaceEvent{Kind: platform.PointerMove, X: 30, Y: 10})
			})
			onMain(func() {
				if started := s.DataDrag() != nil; started != (end == "drop") {
					t.Errorf("native drag started = %t", started)
				}
				s.Send(platform.SurfaceEvent{Kind: platform.PointerLeave})
				s.FinishDataDrag(DragResult{Operation: transfer.Copy})
				s.Send(platform.SurfaceEvent{Kind: platform.PointerMove, X: 200, Y: 10})
				if moves != 1 || cancels != 1 {
					t.Errorf("moves=%d cancels=%d, want one move followed by one cancel", moves, cancels)
				}
			})
			for _, p := range offered() {
				p.Release()
			}
		})
	}
}

func TestFileDragLifecycle(t *testing.T) {
	w, _, surface := contentWindow(t, func() { ui.Text("files") })
	offered := captureFileDrag(t)
	files := []transfer.FilePromise{{Name: "original", Write: func(context.Context, io.Writer) error {
		t.Error("writer ran without a drop")
		return nil
	}}}
	var results []DragResult
	opts := FileDragOptions{Done: func(r DragResult) { results = append(results, r) }}
	onMain(func() {
		if err := StartFileDrag(t.Context(), w, files, opts); err != nil {
			t.Error(err)
			return
		}
		w.CancelDataDrag() // before the queued start
	})
	onMain(func() {
		if files := offered(); files != nil || len(results) != 1 || !results[0].Escaped {
			t.Errorf("canceled drag started or completed incorrectly: %v, %+v", files, results)
		}
	})
	if err := StartFileDrag(t.Context(), w, files, opts); err != nil {
		t.Fatal(err)
	}
	files[0].Name = "changed"
	if err := w.StartDataDrag(transfer.TextData("busy"), DragOptions{}); !errors.Is(err, errDragBusy) {
		t.Fatalf("overlapping data drag: %v", err)
	}
	onMain(func() {
		r := surface.DataDrag()
		files := offered()
		if r == nil || r.Operations != transfer.Copy || len(files) != 1 || files[0].Name != "original" {
			t.Errorf("request %+v, files %+v", r, files)
			return
		}
		w.Destroy()
		r.Done(DragResult{Operation: transfer.Copy}) // late native completion
		if len(results) != 2 || !results[1].Escaped || activeDataDrag != nil {
			t.Errorf("source closed: %+v", results)
		}
	})
}

func TestFileDragContext(t *testing.T) {
	w, _, _ := contentWindow(t, func() { ui.Text("files") })
	offered := captureFileDrag(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan DragResult, 1)
	file := transfer.FilePromise{Name: "test", Write: func(context.Context, io.Writer) error {
		t.Error("a canceled drag requested a file")
		return nil
	}}
	opts := FileDragOptions{Done: func(r DragResult) { done <- r }}
	if err := StartFileDrag(ctx, w, []transfer.FilePromise{file}, opts); err != nil {
		t.Fatal(err)
	}
	if len(offered()) == 0 {
		t.Fatal("the native drag never started")
	}
	cancel()
	if r := wait.For(t, "the native drag to stop", done); !r.Canceled || !r.Escaped {
		t.Fatalf("context canceled: %+v", r)
	}
}

func TestFileDragRetryAfterCancel(t *testing.T) {
	w, _, surface := contentWindow(t, func() { ui.Text("files") })
	offered := captureFileDrag(t)
	released := make(chan int, 2)
	start := func(id int) platform.FilePromise {
		t.Helper()
		file := transfer.FilePromise{Name: "report.csv", Write: func(_ context.Context, dst io.Writer) error {
			if id == 1 {
				t.Error("writer ran for the canceled drag")
			}
			_, err := io.WriteString(dst, "second drag")
			return err
		}}
		opts := FileDragOptions{OnRelease: func() { released <- id }}
		if err := StartFileDrag(t.Context(), w, []transfer.FilePromise{file}, opts); err != nil {
			t.Fatal(err)
		}
		return offered()[0]
	}

	first := start(1)
	onMain(func() { surface.FinishDataDrag(DragResult{Canceled: true, Escaped: true}) })
	// The system can still hold the canceled offer when the user retries.
	second := start(2)
	path := filepath.Join(t.TempDir(), second.Name)
	if err := first.WriteTo(path); !errors.Is(err, context.Canceled) {
		t.Fatalf("late request for canceled drag: %v", err)
	}
	first.Release()
	if id := wait.For(t, "canceled drag release", released); id != 1 {
		t.Fatalf("released batch %d, want 1", id)
	}
	onMain(func() { surface.FinishDataDrag(DragResult{Operation: transfer.Copy}) })
	if err := second.WriteTo(path); err != nil {
		t.Fatal(err)
	}
	second.Release()
	if id := wait.For(t, "second drag release", released); id != 2 {
		t.Fatalf("released batch %d, want 2", id)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "second drag" {
		t.Fatalf("second drag wrote %q, %v", b, err)
	}
}

func TestFileDragLateRequest(t *testing.T) {
	w, _, surface := contentWindow(t, func() { ui.Text("files") })
	offered := captureFileDrag(t)
	file := transfer.FilePromise{Name: "late", Write: func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "complete")
		return err
	}}
	if err := StartFileDrag(t.Context(), w, []transfer.FilePromise{file}, FileDragOptions{}); err != nil {
		t.Fatal(err)
	}
	onMain(func() { surface.FinishDataDrag(DragResult{Operation: transfer.Copy}) })
	w.CancelDataDrag()
	p := offered()[0]
	defer p.Release()
	path := filepath.Join(t.TempDir(), p.Name)
	err := p.WriteTo(path)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "complete" {
		t.Fatalf("late request = %q, %v", b, err)
	}
}

func TestFileDragRelease(t *testing.T) {
	w, _, surface := contentWindow(t, func() { ui.Text("files") })
	offered := captureFileDrag(t)
	files := []transfer.FilePromise{
		{Name: "skipped", Write: func(context.Context, io.Writer) error {
			t.Error("unrequested file written")
			return nil
		}},
		{Name: "late", Write: func(context.Context, io.Writer) error { return io.ErrUnexpectedEOF }},
	}
	var done, released int
	release := make(chan struct{}, 2)
	opts := FileDragOptions{
		OnRelease: func() {
			released++
			if !isMainThread() || done != 1 || released != 1 {
				t.Errorf("release on main=%t, done=%d, released=%d", isMainThread(), done, released)
			}
			release <- struct{}{}
		},
		Done: func(r DragResult) {
			done++
			if r.Operation != transfer.Copy || r.Err != nil {
				t.Errorf("gesture: %+v", r)
			}
		},
	}
	if err := StartFileDrag(t.Context(), w, files, opts); err != nil {
		t.Fatal(err)
	}
	p := offered()
	p[0].Release()
	p[0].Release()
	onMain(func() { surface.FinishDataDrag(DragResult{Operation: transfer.Copy}) })
	if err := p[1].WriteTo(filepath.Join(t.TempDir(), "f")); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("late request: %v", err)
	}
	onMain(func() {
		if released != 0 {
			t.Error("released while a provider was still live")
		}
	})
	p[1].Release()
	wait.For(t, "batch release", release)
	p[1].Release()
	if err := p[1].WriteTo(filepath.Join(t.TempDir(), "f")); !errors.Is(err, context.Canceled) {
		t.Fatalf("request after release: %v", err)
	}
	onMain(func() {
		if released != 1 || done != 1 {
			t.Errorf("released=%d, done=%d", released, done)
		}
	})
}

func TestFileDragIndependentBatches(t *testing.T) {
	w, _, surface := contentWindow(t, func() { ui.Text("files") })
	offered := captureFileDrag(t)
	released := make(chan int, 2)
	file := transfer.FilePromise{Name: "test", Write: func(context.Context, io.Writer) error { return nil }}
	start := func(id int) platform.FilePromise {
		t.Helper()
		if err := StartFileDrag(t.Context(), w, []transfer.FilePromise{file}, FileDragOptions{
			OnRelease: func() { released <- id },
		}); err != nil {
			t.Fatal(err)
		}
		return offered()[0]
	}
	drop := func() { surface.FinishDataDrag(DragResult{Operation: transfer.Copy}) }
	first := start(1)
	onMain(drop)
	second := start(2)
	// Windows can release the entire offer before DoDragDrop returns.
	second.Release()
	onMain(func() {
		if len(released) != 0 {
			t.Error("batch released before Done")
		}
		drop()
	})
	if id := wait.For(t, "second batch", released); id != 2 {
		t.Fatalf("released batch %d", id)
	}
	if err := first.WriteTo(filepath.Join(t.TempDir(), "f")); err != nil {
		t.Fatal(err)
	}
	first.Release()
	if id := wait.For(t, "first batch", released); id != 1 {
		t.Fatalf("released batch %d", id)
	}
}

func TestFileDragReleaseAfterCanceledWriter(t *testing.T) {
	w, _, surface := contentWindow(t, func() { ui.Text("files") })
	offered := captureFileDrag(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	started := make(chan struct{})
	resume := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(resume) })
	defer unblock()
	released := make(chan struct{}, 1)
	file := transfer.FilePromise{Name: "slow", Write: func(context.Context, io.Writer) error {
		close(started)
		<-resume
		return nil
	}}
	if err := StartFileDrag(ctx, w, []transfer.FilePromise{file}, FileDragOptions{
		OnRelease: func() { released <- struct{}{} },
	}); err != nil {
		t.Fatal(err)
	}
	onMain(func() { surface.FinishDataDrag(DragResult{Operation: transfer.Copy}) })
	p := offered()[0]
	dir := t.TempDir()
	result := make(chan error, 1)
	go func() { err := p.WriteTo(filepath.Join(dir, "f")); result <- err }()
	wait.For(t, "writer start", started)
	cancel()
	if err := wait.For(t, "staging cancellation", result); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	onMain(func() {
		if len(released) != 0 {
			t.Error("released while Write was running")
		}
	})
	unblock()
	wait.For(t, "writer release", released)
	p.Release()
}

func TestFileDragReleaseAfterConcurrentWriters(t *testing.T) {
	w, _, surface := contentWindow(t, func() { ui.Text("files") })
	offered := captureFileDrag(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	resume := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(resume) })
	defer unblock()
	started := make(chan struct{}, 2)
	events := make(chan string, 4)
	file := func(name string) transfer.FilePromise {
		return transfer.FilePromise{Name: name, Write: func(ctx context.Context, dst io.Writer) error {
			if _, err := io.WriteString(dst, "partial"); err != nil {
				t.Error(err)
			}
			started <- struct{}{}
			<-ctx.Done()
			if name == "slow" {
				<-resume // A blocked read can outlive cancellation.
			}
			events <- name
			return ctx.Err()
		}}
	}
	files := []transfer.FilePromise{file("fast"), file("slow")}
	opts := FileDragOptions{OnRelease: func() { events <- "release" }}
	if err := StartFileDrag(ctx, w, files, opts); err != nil {
		t.Fatal(err)
	}
	onMain(func() { surface.FinishDataDrag(DragResult{Operation: transfer.Copy}) })
	dir := t.TempDir()
	results := make(chan error, 2)
	for _, p := range offered() {
		go func() {
			err := p.WriteTo(filepath.Join(dir, p.Name))
			p.Release()
			results <- err
		}()
	}
	for range files {
		wait.For(t, "both writers to start", started)
	}
	cancel()
	for range files {
		if err := wait.For(t, "staging cancellation", results); !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled write: %v", err)
		}
	}
	if got := wait.For(t, "first writer to return", events); got != "fast" {
		t.Fatalf("while the slow writer was blocked: got %q, want fast", got)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("canceled writes left %v, %v", entries, err)
	}
	// Let any release already queued on the main thread run before the slow writer returns.
	onMain(unblock)
	for _, want := range []string{"slow", "release"} {
		if got := wait.For(t, want, events); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	onMain(func() {
		if len(events) != 0 {
			t.Error("batch released more than once")
		}
	})
}

func TestFileDragReleaseBeforeStart(t *testing.T) {
	w, _, _ := contentWindow(t, func() { ui.Text("files") })
	captureFileDrag(t)
	file := transfer.FilePromise{Name: "unused", Write: func(context.Context, io.Writer) error { return nil }}
	var done bool
	released := make(chan bool, 1)
	opts := FileDragOptions{
		Done:      func(r DragResult) { done = r.Canceled },
		OnRelease: func() { released <- done },
	}
	onMain(func() {
		if err := StartFileDrag(t.Context(), w, []transfer.FilePromise{file}, opts); err != nil {
			t.Error(err)
			return
		}
		w.CancelDataDrag()
	})
	if !wait.For(t, "release after cancellation", released) {
		t.Error("release before Done")
	}
}

func TestFileDragCancelDuringWrite(t *testing.T) {
	for _, how := range []string{"drag", "after drop"} {
		t.Run(how, func(t *testing.T) {
			w, _, surface := contentWindow(t, func() { ui.Text("files") })
			offered := captureFileDrag(t)
			started := make(chan context.Context, 1)
			file := transfer.FilePromise{Name: "slow", Write: func(ctx context.Context, w io.Writer) error {
				if _, err := io.WriteString(w, "part"); err != nil {
					return err
				}
				started <- ctx
				<-ctx.Done()
				return ctx.Err()
			}}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if err := StartFileDrag(ctx, w, []transfer.FilePromise{file}, FileDragOptions{}); err != nil {
				t.Fatal(err)
			}
			if how == "after drop" {
				onMain(func() { surface.FinishDataDrag(DragResult{Operation: transfer.Copy}) })
			}
			dir := t.TempDir()
			p := offered()[0]
			done := make(chan error, 1)
			go func() {
				err := p.WriteTo(filepath.Join(dir, "f"))
				done <- err
			}()
			writer := wait.For(t, "the first bytes", started)
			if how == "drag" {
				w.CancelDataDrag()
			} else {
				off := App.OnWillQuit(func(e *QuitEvent) { e.PreventDefault() })
				prevented := !onMainValue(fb.QuitRequested)
				off()
				if !prevented || writer.Err() != nil {
					t.Fatal("a prevented quit stopped the write")
				}
				cancel()
			}
			if err := wait.For(t, "canceled write", done); !errors.Is(err, context.Canceled) || writer.Err() != context.Canceled {
				t.Fatalf("staging error %v, writer context %v", err, writer.Err())
			}
			if err := p.WriteTo(filepath.Join(dir, "f")); !errors.Is(err, context.Canceled) {
				t.Fatalf("late request after cancellation: %v", err)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
				t.Errorf("canceled write left %v, %v", entries, err)
			}
		})
	}
}

func TestFileDragQuit(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.CommandContext(wait.Context(t), os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "MYGO_TEST_FILE_DRAG_QUIT="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("quit left %v, %v", entries, err)
	}
}

// Run the test app in a subprocess. Its provider stays blocked until
// App.Run returns, like a read that doesn't respond to cancellation.
func quitDuringFileDrag(dir string) {
	fileDragStarter = func(platform.Surface) platform.FileDrag {
		return func(r platform.DragRequest, files []platform.FilePromise) {
			r.Done(DragResult{Operation: transfer.Copy})
			go func() {
				if err := files[0].WriteTo(filepath.Join(dir, "f")); !errors.Is(err, context.Canceled) {
					panic("expected a canceled write")
				}
			}()
		}
	}
	started := make(chan context.Context, 1)
	resume := make(chan struct{})
	defer close(resume)
	App.WhenReady(func() {
		w := NewWindow(WindowOptions{Content: ui.View(func() { ui.Text("files") })})
		file := transfer.FilePromise{Name: "slow", Write: func(ctx context.Context, w io.Writer) error {
			if _, err := io.WriteString(w, "part"); err != nil {
				panic(err)
			}
			started <- ctx
			App.Quit()
			<-resume
			return nil
		}}
		if err := StartFileDrag(context.Background(), w, []transfer.FilePromise{file}, FileDragOptions{}); err != nil {
			panic(err)
		}
	})
	if err := App.Run(); err != nil {
		panic(err)
	}
	if ctx := <-started; ctx.Err() != context.Canceled {
		panic("quit left the writer running")
	}
}
