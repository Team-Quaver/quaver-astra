//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego"
)

// trimHeap gives the C heap's free memory back to the system. A driver
// compiling the pipelines frees what it used, hundreds of megabytes with
// no cache, but glibc keeps it in the process: a window that stays open
// would hold it for as long as it runs. Without glibc's malloc_trim it does
// nothing.
func trimHeap() {
	trimOnce.Do(func() {
		lib, err := purego.Dlopen("libc.so.6", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			return
		}
		trimFn, _ = purego.Dlsym(lib, "malloc_trim")
	})
	if trimFn != 0 {
		purego.SyscallN(trimFn, 0)
	}
}

// trimHeapIdle trims the C heap at most once per interval across all windows
// going idle, avoiding repeated arena walks on the main thread.
func trimHeapIdle() {
	const minInterval = int64(5 * time.Second)
	now := time.Now().UnixNano()
	last := lastIdleTrim.Load()
	if now-last < minInterval || !lastIdleTrim.CompareAndSwap(last, now) {
		return
	}
	trimHeap()
}

var (
	trimOnce     sync.Once
	trimFn       uintptr
	lastIdleTrim atomic.Int64
)
