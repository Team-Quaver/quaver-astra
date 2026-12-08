//go:build linux && !android && (amd64 || arm64)

package vulkan

import (
	"sync"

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

var (
	trimOnce sync.Once
	trimFn   uintptr
)
