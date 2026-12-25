//go:build windows && (amd64 || arm64)

package windows

import (
	"context"
	"encoding/binary"
	"io"
	"os"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/transfer"
)

func TestFilePromiseDescriptors(t *testing.T) {
	const size = int64(1<<35 + 3)
	b, err := filePromiseDescriptors([]platform.FilePromise{
		{Name: "文.txt", Size: size}, {Name: "unknown.txt"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 4+2*592 || binary.LittleEndian.Uint32(b) != 2 {
		t.Fatalf("invalid descriptor group: %d bytes", len(b))
	}
	first, second := b[4:], b[4+592:]
	if flags := binary.LittleEndian.Uint32(first); flags != 0x80000044 {
		t.Errorf("first descriptor flags = %#x", flags)
	}
	if flags := binary.LittleEndian.Uint32(second); flags != 0x80000004 {
		t.Errorf("second descriptor flags = %#x", flags)
	}
	high, low := binary.LittleEndian.Uint32(first[64:]), binary.LittleEndian.Uint32(first[68:])
	if got := int64(high)<<32 | int64(low); got != size {
		t.Errorf("size = %d, want %d", got, size)
	}
	if name := binary.LittleEndian.Uint16(first[72:]); name != '文' {
		t.Errorf("filename starts with %q", rune(name))
	}
	for _, name := range []string{"../escape", "a:b", "NUL.txt", "cOn.log.txt", "LPT1 .dat", "trailing. ", "invalid\x01"} {
		if _, err := filePromiseDescriptors([]platform.FilePromise{{Name: name}}); err == nil {
			t.Errorf("accepted Windows filename %q", name)
		}
	}
	for _, name := range []string{".env", "null.txt", "company.log"} {
		if _, err := filePromiseDescriptors([]platform.FilePromise{{Name: name}}); err != nil {
			t.Errorf("rejected Windows filename %q: %v", name, err)
		}
	}
}

func TestFilePromiseRendersOnlyAfterRelease(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	thread, _, _ := procGetCurrentThreadId.Call()
	// Establish this thread's message queue so the worker can wake it.
	var m msg
	procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmNoRemove)
	post := user32.NewProc("PostThreadMessageW")
	source := &oleDragSource{}
	var writes atomic.Int32
	var staged string
	staging := platform.NewFileStaging(wait.Context(t))
	file := staging.Promise(transfer.FilePromise{
		Name: "test.txt", Write: func(_ context.Context, w io.Writer) error {
			writes.Add(1)
			staged = w.(*os.File).Name()
			_, err := io.WriteString(w, "payload")
			return err
		},
	})
	data, err := newFileDragData(platform.DragRequest{}, source, []platform.FilePromise{file}, func() { post.Call(thread, wmAppWake, 0, 0) })
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		release(data)
		if staged != "" {
			if _, err := os.Stat(staged); !os.IsNotExist(err) {
				t.Errorf("staged file after release: %v", err)
			}
		}
	}()

	query := func(f *formatEtc, medium *stgMedium) uintptr {
		return comCall(data, dataGetData, uintptr(unsafe.Pointer(f)), uintptr(unsafe.Pointer(medium)))
	}
	f := nativeFormat(uint16(registerClipboardFormat("FileGroupDescriptorW")))
	var enum uintptr
	if hr := comCall(data, dataEnumFormatEtc, 1, uintptr(unsafe.Pointer(&enum))); hr != sOK {
		t.Fatal(hresultError("EnumFormatEtc", hr))
	}
	defer release(enum)
	var offered []formatEtc
	for {
		var f formatEtc
		if comCall(enum, 3, 1, uintptr(unsafe.Pointer(&f)), 0) != sOK {
			break
		}
		offered = append(offered, f)
	}
	if !slices.ContainsFunc(offered, func(o formatEtc) bool { return o.Format == f.Format && o.Tymed&tymedHGlobal != 0 }) {
		t.Fatalf("no file descriptors in %+v", offered)
	}
	var medium stgMedium
	if hr := query(&f, &medium); hr != sOK {
		t.Fatal(hresultError("GetData(FileGroupDescriptorW)", hr))
	}
	procReleaseStgMedium.Call(uintptr(unsafe.Pointer(&medium)))

	f = formatEtc{Format: uint16(registerClipboardFormat("FileContents")), Aspect: dvaspectContent, Index: -1, Tymed: tymedStream}
	if !slices.Contains(offered, f) {
		t.Fatalf("no stream format %+v in %+v", f, offered)
	}
	for _, index := range []int32{-2, -1, 0, 1, 100} {
		f.Index = index
		hr := comCall(data, dataQueryGetData, uintptr(unsafe.Pointer(&f)))
		if (hr == sOK) != (index == -1 || index == 0) {
			t.Errorf("QueryGetData(FileContents, %d) = %#x", index, hr)
		}
	}
	f.Index = 0
	if hr := query(&f, &medium); hr != dvFormatEtc || writes.Load() != 0 {
		t.Fatalf("hover rendered contents: HRESULT %#x, writes %d", hr, writes.Load())
	}
	source.dropped = true
	for _, index := range []int32{-1, 1} {
		f.Index = index
		if hr := query(&f, &medium); hr != dvFormatEtc || writes.Load() != 0 {
			t.Fatalf("GetData(FileContents, %d) = %#x, writes %d", index, hr, writes.Load())
		}
	}
	f.Index = 0
	for i := range 2 {
		if hr := query(&f, &medium); hr != sOK {
			t.Fatal(hresultError("GetData(FileContents)", hr))
		}
		if i == 1 {
			// Drop the source's reference while the destination still owns a stream.
			release(data)
			data = 0
			if _, err := os.Stat(staged); err != nil {
				t.Errorf("backing file while the stream is live: %v", err)
			}
		}
		got, err := readDragStream(medium.Handle)
		procReleaseStgMedium.Call(uintptr(unsafe.Pointer(&medium)))
		if err != nil || string(got) != "payload" {
			t.Fatalf("contents = %q, %v", got, err)
		}
	}
	if writes.Load() != 1 {
		t.Fatalf("rendered %d times", writes.Load())
	}
}

// The outer GetData must pump the posted callback. Its nested GetData
// shares the pending write and gets its own stream.
func TestFilePromiseReentrantGetData(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := registerClasses(); err != nil {
		t.Fatal(err)
	}
	b := New()
	b.appHwnd = createWindow(0, appClass, "", wsOverlapped, 0, 0, 0, 0, 0)
	if b.appHwnd == 0 {
		t.Fatal("cannot create message window")
	}
	defer procDestroyWindow.Call(b.appHwnd)
	old := theBackend
	theBackend = b
	defer func() { theBackend = old }()
	batch := platform.NewFileStaging(wait.Context(t))
	defer batch.Stop()
	var writes atomic.Int32
	gate := make(chan struct{})
	file := batch.Promise(transfer.FilePromise{Name: "reentrant.txt", Write: func(ctx context.Context, w io.Writer) error {
		writes.Add(1)
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
		_, err := io.WriteString(w, "payload")
		return err
	}})
	data, err := newFileDragData(platform.DragRequest{}, &oleDragSource{dropped: true}, []platform.FilePromise{file}, b.Wake)
	if err != nil {
		t.Fatal(err)
	}
	defer release(data)
	f := formatEtc{Format: uint16(registerClipboardFormat("FileContents")), Aspect: dvaspectContent, Index: 0, Tymed: tymedStream}
	get := func(m *stgMedium) uintptr {
		return comCall(data, dataGetData, uintptr(unsafe.Pointer(&f)), uintptr(unsafe.Pointer(m)))
	}
	var inner, outer stgMedium
	b.post(func() {
		b.post(func() { close(gate) })
		if hr := get(&inner); hr != sOK {
			t.Error(hresultError("nested GetData", hr))
		}
	})
	if hr := get(&outer); hr != sOK {
		t.Fatal(hresultError("outer GetData", hr))
	}
	defer procReleaseStgMedium.Call(uintptr(unsafe.Pointer(&outer)))
	if inner.Handle == 0 {
		t.Fatal("nested GetData did not return a stream")
	}
	defer procReleaseStgMedium.Call(uintptr(unsafe.Pointer(&inner)))
	if writes.Load() != 1 || inner.Handle == outer.Handle {
		t.Fatalf("writes=%d, streams=%x/%x", writes.Load(), inner.Handle, outer.Handle)
	}
	for _, stream := range []uintptr{inner.Handle, outer.Handle} {
		if got, err := readDragStream(stream); err != nil || string(got) != "payload" {
			t.Errorf("contents=%q, %v", got, err)
		}
	}
}
