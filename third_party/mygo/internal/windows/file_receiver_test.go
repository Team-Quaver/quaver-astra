//go:build windows && (amd64 || arm64)

package windows

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/transfer"
)

// Give the Shell's folder drop target the same IDataObject Explorer sees.
// The Shell chooses which formats to request and copies the streams to disk.
func TestFilePromiseShellDrop(t *testing.T) {
	for _, mode := range []string{"single", "multiple", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			if hr, _, _ := procOleInitialize.Call(0); failed(hr) {
				t.Fatal(hresultError("OleInitialize", hr))
			}
			defer ole32.NewProc("OleUninitialize").Call()

			dir := t.TempDir()
			target := shellFolderDropTarget(t, dir)
			defer release(target)
			want := map[string]string{"文件.txt": "first file\n"}
			if mode == "multiple" {
				want["second.bin"] = "\x00\xffsecond"
			}
			batch := platform.NewFileStaging(wait.Context(t))
			defer batch.Stop()
			var writes atomic.Int32
			var files []platform.FilePromise
			for name, content := range want {
				files = append(files, batch.Promise(transfer.FilePromise{
					Name: name, Size: int64(len(content)), Write: func(_ context.Context, w io.Writer) error {
						writes.Add(1)
						_, err := io.WriteString(w, content)
						return err
					},
				}))
			}

			thread, _, _ := procGetCurrentThreadId.Call()
			post := user32.NewProc("PostThreadMessageW")
			source := &oleDragSource{vtbl: &dragSourceVtbl, refs: 1}
			data, err := newFileDragData(platform.DragRequest{}, source, files, func() { post.Call(thread, wmAppWake, 0, 0) })
			if err != nil {
				t.Fatal(err)
			}
			defer release(data)
			p := uintptr(unsafe.Pointer(source))
			dragSources[p] = source
			defer release(p)

			const mkLButton = 1
			effect := uint32(dropEffectCopy)
			if hr := comCall(target, 3, data, mkLButton, 0, uintptr(unsafe.Pointer(&effect))); failed(hr) {
				t.Fatal(hresultError("DragEnter", hr))
			}
			if effect&dropEffectCopy == 0 || writes.Load() != 0 {
				comCall(target, 5) // DragLeave
				t.Fatalf("DragEnter effect %#x, writes %d", effect, writes.Load())
			}
			if mode == "cancel" {
				hr := comCall(p, 3, 1, mkLButton) // QueryContinueDrag with Escape
				if leave := comCall(target, 5); failed(leave) {
					t.Fatal(hresultError("DragLeave", leave))
				}
				batch.Cancel()
				if hr != dragDropCancel {
					t.Fatalf("Escape returned %#x", hr)
				}
				want = nil
			} else {
				if hr := comCall(p, 3, 0, 0); hr != dragDropDrop { // button up
					comCall(target, 5)
					t.Fatalf("button release returned %#x", hr)
				}
				effect = dropEffectCopy
				if hr := comCall(target, 6, data, 0, 0, uintptr(unsafe.Pointer(&effect))); failed(hr) {
					t.Fatal(hresultError("Drop", hr))
				}
				if err := dragObjects[data].err; err != nil {
					t.Fatal(err)
				}
			}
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

func shellFolderDropTarget(t *testing.T, dir string) uintptr {
	t.Helper()
	var folder, target uintptr
	if hr, _, _ := procSHCreateItemFromParsingName.Call(uintptr(unsafe.Pointer(u16(dir))), 0,
		uintptr(unsafe.Pointer(&iidIShellItem)), uintptr(unsafe.Pointer(&folder))); failed(hr) {
		t.Fatal(hresultError("SHCreateItemFromParsingName", hr))
	}
	defer release(folder)
	bhidSFUIObject := guid("3981e225-f559-11d3-8e3a-00c04f6837d5")
	if hr := comCall(folder, 3, 0, uintptr(unsafe.Pointer(&bhidSFUIObject)),
		uintptr(unsafe.Pointer(&iidIDropTarget)), uintptr(unsafe.Pointer(&target))); failed(hr) {
		t.Fatal(hresultError("BindToHandler(IDropTarget)", hr))
	}
	return target
}
