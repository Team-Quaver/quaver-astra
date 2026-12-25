//go:build darwin && !ios

package darwin

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/transfer"
)

func TestFulfillMacFilePromise(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "文件.txt")
	failed := errors.New("download failed")
	staging := platform.NewFileStaging(t.Context())
	file := transfer.FilePromise{Name: "文件.txt", Write: func(_ context.Context, w io.Writer) error {
		_, _ = io.WriteString(w, "part")
		return failed
	}}
	write := func() error { return fulfillMacFilePromise(path, staging.Promise(file)) }
	if err := write(); !errors.Is(err, failed) {
		t.Fatalf("write error = %v, want %v", err, failed)
	}
	if items, err := os.ReadDir(dir); err != nil || len(items) != 0 {
		t.Fatalf("failed write left files: %v, %v", items, err)
	}
	file.Write = func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, "complete")
		return err
	}
	if err := write(); err != nil {
		t.Fatal(err)
	}
	if err := write(); !errors.Is(err, os.ErrExist) {
		t.Fatalf("write over existing file = %v, want ErrExist", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "complete" {
		t.Fatalf("published file = %q, %v", data, err)
	}
}

func TestMacFilePromiseMetadataAndWrite(t *testing.T) {
	load()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var writes atomic.Int32
	staging := platform.NewFileStaging(t.Context())
	file := transfer.FilePromise{Name: "文件.txt", Write: func(_ context.Context, w io.Writer) error {
		writes.Add(1)
		_, err := io.WriteString(w, "payload")
		return err
	}}
	path := filepath.Join(t.TempDir(), file.Name)
	replies := make(chan error, 1)
	var provider id
	// Finder keeps the provider beyond the drag session's autorelease pool.
	withPool(func() { provider = retain(newMacFilePromise(staging.Promise(file))) })
	released := make(chan struct{})
	staging.Finish(func() { close(released) })
	withPool(func() {
		defer release(provider)
		if provider == 0 {
			t.Fatal("could not create NSFilePromiseProvider")
		}
		delegate := send(provider, "delegate")
		if delegate == 0 {
			t.Fatal("the provider lost its delegate after the drag")
		}
		typ := send(provider, "fileType")
		if got := goString(send(delegate, "filePromiseProvider:fileNameForType:", uintptr(provider), uintptr(typ))); got != file.Name {
			t.Fatalf("promise name %q, want %q", got, file.Name)
		}
		if writes.Load() != 0 {
			t.Fatal("reading promise metadata ran its writer")
		}
		completion := newBlock(func(_ objc.Block, err id) {
			replies <- nsError(err)
		})
		defer completion.Release()
		send(delegate, "filePromiseProvider:writePromiseToURL:completionHandler:",
			uintptr(provider), uintptr(fileURL(path)), uintptr(completion))
	})
	if err := wait.For(t, "the file promise completion", replies); err != nil {
		t.Fatal(err)
	}
	wait.For(t, "provider deallocation after the reply", released)
	if data, err := os.ReadFile(path); err != nil || string(data) != "payload" || writes.Load() != 1 {
		t.Fatalf("published file = %q, %v, %d writes", data, err, writes.Load())
	}
}
