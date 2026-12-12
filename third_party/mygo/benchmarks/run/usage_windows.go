//go:build windows

package main

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	user32                   = syscall.NewLazyDLL("user32.dll")
	procGetProcessMemoryInfo = kernel32.NewProc("K32GetProcessMemoryInfo")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	procEnumWindows          = user32.NewProc("EnumWindows")
	procGetWindowThreadPID   = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible      = user32.NewProc("IsWindowVisible")
	procGetWindowRect        = user32.NewProc("GetWindowRect")
	procGetSystemMetrics     = user32.NewProc("GetSystemMetrics")
)

type processMemoryCountersEx2 struct {
	cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
	PrivateUsage               uintptr
	PrivateWorkingSetSize      uintptr
	SharedCommitUsage          uint64
}

type memoryStatusEx struct {
	dwLength                uint32
	dwMemoryLoad            uint32
	ullTotalPhys            uint64
	ullAvailPhys            uint64
	ullTotalPageFile        uint64
	ullAvailPageFile        uint64
	ullTotalVirtual         uint64
	ullAvailVirtual         uint64
	ullAvailExtendedVirtual uint64
}

type winRect struct {
	left, top, right, bottom int32
}

const processQueryLimitedInformation = 0x1000

// usage is what a process has used up to now.
type usage struct {
	cpu             time.Duration
	footprint, peak uint64
}

func filetimeDuration(ft syscall.Filetime) time.Duration {
	ticks := uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
	return time.Duration(ticks) * 100
}

// usageOf reads CPU time (user + kernel) and memory (private working set and
// peak working set) of pid.
func usageOf(pid int) (usage, error) {
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return usage{}, err
	}
	defer syscall.CloseHandle(h)

	var creation, exit, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return usage{}, err
	}
	var c processMemoryCountersEx2
	c.cb = uint32(unsafe.Sizeof(c))
	if ok, _, err := procGetProcessMemoryInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.cb)); ok == 0 {
		return usage{}, fmt.Errorf("K32GetProcessMemoryInfo(%d): %w", pid, err)
	}
	return usage{
		cpu:       filetimeDuration(kernel) + filetimeDuration(user),
		footprint: uint64(c.PrivateWorkingSetSize),
		peak:      uint64(c.PeakWorkingSetSize),
	}, nil
}

var (
	enumMu     sync.Mutex
	enumTarget uint32
	enumFound  bool
	enumCB     = syscall.NewCallback(func(hwnd, _ uintptr) uintptr {
		var wpid uint32
		procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
		if wpid != enumTarget {
			return 1
		}
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		var r winRect
		if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok != 0 && r.right > r.left && r.bottom > r.top {
			enumFound = true
			return 0
		}
		return 1
	})
)

// windowOnScreen reports whether a visible top-level window of pid is on screen.
func windowOnScreen(pid int) bool {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumTarget = uint32(pid)
	enumFound = false
	procEnumWindows.Call(enumCB, 0)
	return enumFound
}

func machine() Machine {
	var ms memoryStatusEx
	ms.dwLength = uint32(unsafe.Sizeof(ms))
	procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms)))
	w, _, _ := procGetSystemMetrics.Call(0) // SM_CXSCREEN
	h, _, _ := procGetSystemMetrics.Call(1) // SM_CYSCREEN
	disp := ""
	if w > 0 && h > 0 {
		disp = fmt.Sprintf("%d x %d", w, h)
	}
	osName := output("", "powershell", "-NoProfile", "-Command",
		"(Get-CimInstance Win32_OperatingSystem | ForEach-Object { \"$($_.Caption) $($_.Version)\" })")
	if osName == "" {
		osName = "Windows"
	}
	cpu := output("", "powershell", "-NoProfile", "-Command",
		"(Get-CimInstance Win32_Processor | Select-Object -First 1 -ExpandProperty Name)")
	model := output("", "powershell", "-NoProfile", "-Command",
		"(Get-CimInstance Win32_ComputerSystem | Select-Object -First 1 -ExpandProperty Model)")
	return Machine{
		OS:      strings.TrimSpace(osName),
		Model:   strings.TrimSpace(model),
		CPU:     strings.TrimSpace(cpu),
		CPUs:    runtime.NumCPU(),
		Memory:  ms.ullTotalPhys,
		Display: disp,
	}
}
