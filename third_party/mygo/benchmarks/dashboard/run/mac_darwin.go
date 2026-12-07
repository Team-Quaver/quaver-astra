package main

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The system's functions the runner calls, through purego as the rest of
// MyGo does.
var (
	machAbsoluteTime  func() uint64
	machTimebaseInfo  func(info *[2]uint32) int32
	procPidRusage     func(pid, flavor int32, buf unsafe.Pointer) int32
	timebase          [2]uint32
	cpuScale          float64
	cgWindowListCopy  func(option, relativeTo uint32) uintptr
	cfArrayGetCount   func(array uintptr) int
	cfArrayGetValue   func(array uintptr, i int) uintptr
	cfDictGetValue    func(dict, key uintptr) uintptr
	cfNumberGetValue  func(number uintptr, kind int, value unsafe.Pointer) bool
	cfRelease         func(obj uintptr)
	cgRectFromDict    func(dict uintptr, rect *cgRect) bool
	kCGWindowOwnerPID uintptr
	kCGWindowNumber   uintptr
	kCGWindowBounds   uintptr
	kCGWindowLayer    uintptr
	kCGWindowOnScreen uintptr
)

type cgPoint struct{ X, Y float64 }
type cgRect struct{ X, Y, W, H float64 }

func sym(lib uintptr, name string) uintptr {
	p, err := purego.Dlsym(lib, name)
	if err != nil {
		panic(err)
	}
	return p
}

// global reads a CF global (a pointer to the object).
func global(lib uintptr, name string) uintptr {
	p := sym(lib, name)
	return **(**uintptr)(unsafe.Pointer(&p))
}

func open(path string) uintptr {
	lib, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	return lib
}

func init() {
	sys := open("/usr/lib/libSystem.B.dylib")
	purego.RegisterLibFunc(&machAbsoluteTime, sys, "mach_absolute_time")
	purego.RegisterLibFunc(&machTimebaseInfo, sys, "mach_timebase_info")
	purego.RegisterLibFunc(&procPidRusage, sys, "proc_pid_rusage")
	machTimebaseInfo(&timebase)

	cf := open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
	purego.RegisterLibFunc(&cfArrayGetCount, cf, "CFArrayGetCount")
	purego.RegisterLibFunc(&cfArrayGetValue, cf, "CFArrayGetValueAtIndex")
	purego.RegisterLibFunc(&cfDictGetValue, cf, "CFDictionaryGetValue")
	purego.RegisterLibFunc(&cfNumberGetValue, cf, "CFNumberGetValue")
	purego.RegisterLibFunc(&cfRelease, cf, "CFRelease")

	cg := open("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics")
	purego.RegisterLibFunc(&cgWindowListCopy, cg, "CGWindowListCopyWindowInfo")
	purego.RegisterLibFunc(&cgRectFromDict, cg, "CGRectMakeWithDictionaryRepresentation")
	kCGWindowOwnerPID = global(cg, "kCGWindowOwnerPID")
	kCGWindowNumber = global(cg, "kCGWindowNumber")
	kCGWindowBounds = global(cg, "kCGWindowBounds")
	kCGWindowLayer = global(cg, "kCGWindowLayer")
	kCGWindowOnScreen = global(cg, "kCGWindowIsOnscreen")
	// A source of its own: the keys held on the real keyboard do not mix
	// into the runner's events.

}

// now is mach_absolute_time in nanoseconds, the clock of the probe's
// records.
func now() uint64 { return machAbsoluteTime() * uint64(timebase[0]) / uint64(timebase[1]) }

// window is an app's window, as the window server tells.
type window struct {
	id       int
	bounds   cgRect // global, top left origin, points
	onScreen bool
}

// windowOf returns the main window of pid: its normal-level window.
func windowOf(pid int) (window, bool) {
	const optionAll, cfNumberSInt64Type = 0, 4
	list := cgWindowListCopy(optionAll, 0)
	if list == 0 {
		return window{}, false
	}
	defer cfRelease(list)
	num := func(d, key uintptr) int64 {
		var v int64
		if n := cfDictGetValue(d, key); n != 0 {
			cfNumberGetValue(n, cfNumberSInt64Type, unsafe.Pointer(&v))
		}
		return v
	}
	var best window
	found := false
	for i := range cfArrayGetCount(list) {
		d := cfArrayGetValue(list, i)
		if num(d, kCGWindowOwnerPID) != int64(pid) || num(d, kCGWindowLayer) != 0 {
			continue
		}
		var r cgRect
		if b := cfDictGetValue(d, kCGWindowBounds); b == 0 || !cgRectFromDict(b, &r) {
			continue
		}
		w := window{id: int(num(d, kCGWindowNumber)), bounds: r, onScreen: num(d, kCGWindowOnScreen) != 0}
		// The biggest: some frameworks make small helper windows.
		if !found || w.bounds.W*w.bounds.H > best.bounds.W*best.bounds.H {
			best, found = w, true
		}
	}
	return best, found
}

// Scroll phases and keys of the probes.
const (
	phaseBegan       = 1
	phaseChanged     = 2
	phaseEnded       = 4
	momentumBegin    = 1
	momentumContinue = 2
	momentumEnd      = 3
	keyBackspace     = 51
	keyZ             = 6
	keyA             = 0
)

// poster sends input to the app: the probe in it posts each event to the
// app's own event queue, never to the window server, at points of the
// window's content from its top left. last is the id of the first event the
// last call posted, whose time the probe records.
type poster struct {
	a    *app
	next int
	last int
}

func (p *poster) send(format string, args ...any) {
	p.next++
	p.last = p.next
	fmt.Fprintf(p.a.ctl, format+"\n", append([]any{p.next}, args...)...)
}

func (p *poster) move(x, y float64) { p.send("move %d %g %g", x, y) }

// click presses and releases the left button at once, so that apps acting
// on the press and on the release start from the same input time.
func (p *poster) click(x, y float64) { p.send("click %d %g %g", x, y) }

func (p *poster) key(code uint16, char rune) { p.send("key %d %d %d", code, char) }

// scroll sends a precise (touchpad) scroll of dy points down the content in
// a phase of a gesture, or of its momentum, at the content point (x, y).
func (p *poster) scroll(x, y, dy float64, phase, momentum int64) {
	p.send("scroll %d %g %g %g %d %d", x, y, dy, phase, momentum)
}

// wheel sends lines notches of a mouse wheel, down the content.
func (p *poster) wheel(x, y float64, lines int32) { p.send("wheel %d %g %g %d", x, y, lines) }

// posted waits for the time the probe posted the last call's first event.
func (p *poster) posted() (uint64, bool) { return p.a.inputTime(p.last, 2*time.Second) }

// usage is what a process has used up to now.
type usage struct {
	cpu             time.Duration
	footprint, peak uint64
}

// usageOf reads rusage_info_v4 of pid (<sys/resource.h>), as
// benchmarks/run does.
func usageOf(pid int) (usage, error) {
	if cpuScale == 0 {
		calibrate()
	}
	user, system, footprint, peak, err := rusage(int32(pid))
	if err != nil {
		return usage{}, err
	}
	return usage{cpu: time.Duration(float64(user+system) * cpuScale), footprint: footprint, peak: peak}, nil
}

func rusage(pid int32) (user, system, footprint, peak uint64, err error) {
	var info [512]byte
	if procPidRusage(pid, 4, unsafe.Pointer(&info[0])) != 0 {
		return 0, 0, 0, 0, fmt.Errorf("proc_pid_rusage(%d) failed", pid)
	}
	return binary.LittleEndian.Uint64(info[16:]), binary.LittleEndian.Uint64(info[24:]),
		binary.LittleEndian.Uint64(info[72:]), binary.LittleEndian.Uint64(info[240:]), nil
}

// wakeups returns the process's interrupt and idle wakeups (rusage_info_v4).
func wakeups(pid int) (uint64, error) {
	var info [512]byte
	if procPidRusage(int32(pid), 4, unsafe.Pointer(&info[0])) != 0 {
		return 0, fmt.Errorf("proc_pid_rusage(%d) failed", pid)
	}
	return binary.LittleEndian.Uint64(info[32:]) + binary.LittleEndian.Uint64(info[40:]), nil
}

func calibrate() {
	own := func() (uint64, time.Duration) {
		user, system, _, _, err := rusage(int32(syscall.Getpid()))
		if err != nil {
			panic(err)
		}
		var ru syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
			panic(err)
		}
		return user + system, time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
	}
	t0, c0 := own()
	for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end); {
	}
	t1, c1 := own()
	cpuScale = float64(c1-c0) / float64(t1-t0)
}
