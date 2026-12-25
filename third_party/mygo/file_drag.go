package mygo

import (
	"context"
	"errors"
	"fmt"
	"image"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/transfer"
)

// FileDragOptions configures a drag of files generated on demand.
type FileDragOptions struct {
	// Preview and Hotspot are as in [DragOptions].
	Preview image.Image
	Hotspot image.Point
	// Done runs once on the main thread when the gesture ends.
	Done func(DragResult)
	// OnRelease runs once on the main thread after Done, when no more
	// writes can start and every Write has returned. The destination
	// may have requested only some files. It is safe to free resources
	// shared by the writers here. A Write still blocked at shutdown
	// can prevent delivery before the application exits.
	OnRelease func()
}

// StartFileDrag offers regular files to Finder or Explorer from the current
// pointer gesture in a native UI window. It supports copying to other apps.
// On other platforms the error matches [errors.ErrUnsupported].
//
// Like [Window.StartDataDrag], it is safe from any goroutine. An immediate
// error starts no drag and skips both callbacks. Done reports the end of the
// gesture on the main thread. The destination can request files afterwards.
// Cancel ctx to stop this drag and its downloads, even after Done. A
// canceled or failed drag and application shutdown also cancel the writes.
func StartFileDrag(ctx context.Context, w *Window, files []transfer.FilePromise, options FileDragOptions) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("mygo: a file drag needs at least one file")
	}
	for _, file := range files {
		name := file.Name
		if name == "" || name == "." || name == ".." || !utf8.ValidString(name) || strings.ContainsAny(name, "/\\\x00") {
			return fmt.Errorf("mygo: invalid promised filename %q", name)
		}
		if file.Write == nil {
			return fmt.Errorf("mygo: promised file %q needs a writer", name)
		}
	}
	pix, width, height := dragImage(options.Preview)
	return onMainValue(func() error {
		if err := w.checkDataDrag(); err != nil {
			return err
		}
		start := fileDragStarter(w.conn.Surface)
		if start == nil {
			return platform.ErrUnsupported
		}
		batch := platform.NewFileStaging(ctx)
		off := App.OnQuit(batch.Stop)
		offer := make([]platform.FilePromise, len(files))
		for i, file := range files {
			offer[i] = batch.Promise(file)
		}
		src := &dataSource{w: w, operations: transfer.Copy}
		stop := context.AfterFunc(ctx, func() {
			postMain(func() {
				if activeDataDrag == src {
					w.cancelDataDrag()
				}
			})
		})
		src.done = func(r transfer.Result) {
			stop()
			if r.Operation == transfer.None {
				batch.Cancel()
			}
			if options.Done != nil {
				options.Done(r)
			}
			onRelease := options.OnRelease
			batch.Finish(func() {
				if onRelease != nil {
					postMain(onRelease)
				}
				off()
			})
		}
		req := platform.DragRequest{
			Operations: transfer.Copy, X: -1, Y: -1,
			Preview: pix, Width: width, Height: height,
			HotX: options.Hotspot.X, HotY: options.Hotspot.Y, Done: src.finish,
		}
		activeDataDrag = src
		postMain(func() {
			if !src.ready() {
				return
			}
			// The native drag takes the button release. End the UI press
			// first, while the source still owns the gesture.
			if ctx.Err() == nil {
				(&windowHandler{w}).SurfaceEvent(platform.SurfaceEvent{Kind: platform.PointerCancel})
			}
			// The pointer handler can cancel the drag or close the window.
			if !src.ready() {
				return
			}
			if ctx.Err() != nil {
				w.cancelDataDrag()
				return
			}
			start(req, offer)
		})
		return nil
	})
}
