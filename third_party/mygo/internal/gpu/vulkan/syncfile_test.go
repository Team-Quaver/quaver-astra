//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"syscall"
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
)

// TestDMABUFFence checks that a DMA-BUF takes a frame's sync file as its
// fence, which exporting its fences then gives back, signaled once the
// frame is done.
func TestDMABUFFence(t *testing.T) {
	p := &presenter{t: t, formats: deviceFormats(t), keep: 2, fds: map[int]bool{}}
	r := dmabufRenderer(t, p)
	if !r.d.syncFile {
		t.Skip("the device makes no sync file")
	}
	o := r.out.(*dmabufOutput)
	if err := r.Render(gputest.NewChanging(7).Scene()); err != nil {
		t.Fatal(err)
	}
	if r.noSync {
		t.Fatal("sync files failed")
	}
	fd, err := dmabufFences(o.shown.fd)
	if err != nil {
		t.Fatalf("exporting the DMA-BUF's fences: %v", err)
	}
	defer syscall.Close(fd)
	// A sync file selects readable once signaled.
	for {
		var set syscall.FdSet
		set.Bits[fd/64] |= 1 << (uint(fd) % 64)
		n, err := syscall.Select(fd+1, &set, nil, nil, nil)
		if err == syscall.EINTR {
			continue
		}
		if err != nil || n != 1 {
			t.Fatalf("waiting for the sync file: %d, %v", n, err)
		}
		break
	}
}
