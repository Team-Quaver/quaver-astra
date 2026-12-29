//go:build darwin && !ios

package darwin

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/transfer"
)

// Only the subprocess helpers need AppKit/CFRunLoop on the process main thread.
func init() {
	if os.Getenv("MYGO_TEST_FILE_DROP_DIR") != "" || os.Getenv(observerMainHelperEnv) == "1" {
		runtime.LockOSThread()
	}
}

func TestMain(m *testing.M) {
	if os.Getenv(observerMainHelperEnv) == "1" {
		if err := runObserverMainThreadHelper(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	dir := os.Getenv("MYGO_TEST_FILE_DROP_DIR")
	if dir == "" {
		os.Exit(m.Run())
	}
	load()
	var err error
	withPool(func() { err = runPromiseSession(dir) })
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestMacFilePromiseReceiver(t *testing.T) {
	if os.Getenv("MYGO_E2E") != "1" {
		t.Skip("needs a desktop for the AppKit drag session")
	}
	dir := t.TempDir()
	cmd := exec.CommandContext(wait.Context(t), os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "MYGO_TEST_FILE_DROP_DIR="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("AppKit drag: %v\n%s", err, out)
	}
	for name, want := range macDropFiles("multiple") {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
}

// AppKit starts fulfilling the promises when the destination accepts
// the drop. Post mouse events only to the test application's own queue.
func runPromiseSession(dir string) error {
	app := &Backend{app: send(class("NSApplication"), "sharedApplication")}
	send(app.app, "setActivationPolicy:", nsApplicationActivationPolicyAccessory)
	send(app.app, "finishLaunching")
	registerDataDragClasses()
	files := macDropFiles("multiple")
	batch := platform.NewFileStaging(context.Background())
	defer batch.Stop()
	queue := alloc("NSOperationQueue")
	defer release(queue)
	done := make(chan error, len(files))
	reader := newBlock(func(_ objc.Block, url, err id) {
		done <- nsError(err)
		app.Wake()
	})
	defer reader.Release()
	var accepted, ended bool
	var result error
	copyOp := func(id, objc.SEL, id) uint { return 1 }
	cls := classDef("MyGoPromiseTestView", "NSView", []string{"NSDraggingSource", "NSDraggingDestination"}, []objc.MethodDef{
		method("draggingSession:sourceOperationMaskForDraggingContext:", func(_ id, _ objc.SEL, _ id, ctx int) uint {
			if ctx == 1 {
				return 1
			} // copy inside this application
			return 0
		}),
		method("draggingSession:endedAtPoint:operation:", func(_ id, _ objc.SEL, _ id, _ NSPoint, op uint) {
			ended = true
			if op != 1 {
				result = fmt.Errorf("drag ended with operation %d", op)
			}
		}),
		method("draggingEntered:", copyOp),
		method("draggingUpdated:", copyOp),
		method("prepareForDragOperation:", func(id, objc.SEL, id) bool { return true }),
		method("performDragOperation:", func(_ id, _ objc.SEL, info id) bool {
			pb := send(info, "draggingPasteboard")
			classes := nsArray(class("NSFilePromiseReceiver"))
			receivers := arrayItems(send(pb, "readObjectsForClasses:options:", uintptr(classes), 0))
			if len(receivers) != len(files) {
				result = fmt.Errorf("got %d receivers for %d promises", len(receivers), len(files))
				return false
			}
			dest := fileURL(dir)
			opts := send(class("NSDictionary"), "dictionary")
			for _, r := range receivers {
				send(r, "receivePromisedFilesAtDestination:options:operationQueue:reader:", uintptr(dest), uintptr(opts), uintptr(queue), uintptr(reader))
			}
			accepted = true
			return true
		}),
	})
	frame := NSRect{Origin: NSPoint{100, 100}, Size: NSSize{400, 200}}
	win := msgInitWindow(send(class("NSWindow"), "alloc"), sel("initWithContentRect:styleMask:backing:defer:"), frame, 0, nsBackingStoreBuffered, false)
	defer release(win)
	view := autorelease(msgInitRect(send(cls, "alloc"), sel("initWithFrame:"), NSRect{Size: frame.Size}))
	send(win, "setContentView:", uintptr(view))
	send(view, "registerForDraggedTypes:", uintptr(send(class("NSFilePromiseReceiver"), "readableDraggedTypes")))
	send(win, "orderFrontRegardless")
	defer send(win, "orderOut:", 0)
	number := sendInt(win, "windowNumber")
	mouse := func(typ uint, x float64) id {
		return msgMouseEvent(class("NSEvent"), sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"), typ, NSPoint{x, 100}, 0, 0, number, 0, 1, 1, 1)
	}
	var items []id
	for name, content := range files {
		p := batch.Promise(transfer.FilePromise{Name: name, Write: func(_ context.Context, w io.Writer) error {
			_, err := io.WriteString(w, content)
			return err
		}})
		item := autorelease(send(send(class("NSDraggingItem"), "alloc"), "initWithPasteboardWriter:", uintptr(newMacFilePromise(p))))
		img := send(class("NSImage"), "imageNamed:", uintptr(nsString("NSMultipleDocuments")))
		msgDraggingFrame(item, sel("setDraggingFrame:contents:"), NSRect{Origin: NSPoint{40, 100}, Size: NSSize{32, 32}}, img)
		items = append(items, item)
	}
	session := send(view, "beginDraggingSessionWithItems:event:source:", uintptr(nsArray(items...)), uintptr(mouse(1, 40)), uintptr(view))
	if session == 0 {
		return fmt.Errorf("could not start drag")
	}
	send(session, "setAnimatesToStartingPositionsOnCancelOrFail:", 0)
	for _, x := range []float64{70, 130, 220, 300} {
		send(app.app, "postEvent:atStart:", uintptr(mouse(6, x)), 0)
	}
	send(app.app, "postEvent:atStart:", uintptr(mouse(2, 300)), 0)
	for !ended && result == nil {
		app.Step()
	}
	if result != nil {
		return result
	}
	if !accepted {
		return fmt.Errorf("drop was not accepted")
	}
	for range files {
		for len(done) == 0 {
			app.Step()
		}
		if err := <-done; err != nil {
			return err
		}
	}
	return nil
}
