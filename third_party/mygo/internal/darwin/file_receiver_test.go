//go:build darwin && !ios

package darwin

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/transfer"
)

func macDropFiles(mode string) map[string]string {
	files := map[string]string{"文件.txt": "first file\n"}
	if mode == "multiple" {
		files["second.bin"] = "\x00\xffsecond"
	}
	return files
}

// A private pasteboard lets AppKit discover the promises without a mouse
// gesture. Model the destination's file coordination around each request.
// The provider must reply while the destination still holds its claim.
func TestMacFilePromiseCoordinatedDrop(t *testing.T) {
	load()
	for _, mode := range []string{"single", "multiple", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			want := macDropFiles(mode)
			batch := platform.NewFileStaging(t.Context())
			defer batch.Stop()
			var writes atomic.Int32
			withPool(func() {
				pb := send(class("NSPasteboard"), "pasteboardWithUniqueName")
				defer send(pb, "releaseGlobally")
				var providers []id
				for name, content := range want {
					p := batch.Promise(transfer.FilePromise{Name: name, Write: func(_ context.Context, w io.Writer) error {
						writes.Add(1)
						_, err := io.WriteString(w, content)
						return err
					}})
					providers = append(providers, newMacFilePromise(p))
				}
				if !sendBool(pb, "writeObjects:", uintptr(nsArray(providers...))) {
					t.Fatal("could not write promises to the pasteboard")
				}
				classes := nsArray(class("NSFilePromiseReceiver"))
				receivers := arrayItems(send(pb, "readObjectsForClasses:options:", uintptr(classes), 0))
				if len(receivers) != len(want) || writes.Load() != 0 {
					t.Fatalf("%d receivers for %d promises, %d writes before drop", len(receivers), len(want), writes.Load())
				}
				if mode == "cancel" {
					batch.Cancel()
					want = nil
					return
				}
				for _, provider := range providers {
					delegate := send(provider, "delegate")
					typ := send(provider, "fileType")
					name := goString(send(delegate, "filePromiseProvider:fileNameForType:", uintptr(provider), uintptr(typ)))
					if _, ok := want[name]; !ok {
						t.Fatalf("unexpected promise name %q", name)
					}
					if err := coordinatedPromiseWrite(provider, delegate, filepath.Join(dir, name)); err != nil {
						t.Fatal(err)
					}
				}
			})
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != len(want) || int(writes.Load()) != len(want) {
				t.Fatalf("destination contains %v, %v after %d writes; want %d files", entries, err, writes.Load(), len(want))
			}
			for name, content := range want {
				got, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil || string(got) != content {
					t.Errorf("%s = %q, %v; want %q", name, got, err, content)
				}
			}
		})
	}
}

func coordinatedPromiseWrite(provider, delegate id, path string) error {
	coordinator := send(send(class("NSFileCoordinator"), "alloc"), "initWithFilePresenter:", 0)
	defer release(coordinator)
	replies := make(chan error, 1)
	completion := newBlock(func(_ objc.Block, err id) { replies <- nsError(err) })
	defer completion.Release()
	var reply error
	accessor := newBlock(func(_ objc.Block, url id) {
		send(delegate, "filePromiseProvider:writePromiseToURL:completionHandler:",
			uintptr(provider), uintptr(url), uintptr(completion))
		select {
		case reply = <-replies:
		case <-time.After(wait.Guard):
			reply = fmt.Errorf("provider did not reply under file coordination for %s", path)
		}
	})
	defer accessor.Release()
	var nativeErr id
	send(coordinator, "coordinateWritingItemAtURL:options:error:byAccessor:",
		uintptr(fileURL(path)), 0, uintptr(unsafe.Pointer(&nativeErr)), uintptr(accessor))
	if nativeErr != 0 {
		return nsError(nativeErr)
	}
	return reply
}
