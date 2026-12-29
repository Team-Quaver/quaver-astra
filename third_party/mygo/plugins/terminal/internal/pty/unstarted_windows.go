package pty

import (
	"syscall"
	"time"
	"unsafe"
)

const systemProcessInformation = 5

var (
	procNtQuerySystemInformation = syscall.NewLazyDLL("ntdll.dll").NewProc("NtQuerySystemInformation") // a KnownDLL
	procGetProcessId             = kernel32.NewProc("GetProcessId")
)

// A shell whose console closes just as it starts a program leaves that program
// made but never let run: it has no way to end, and keeps the console's process
// with it. endUnstarted ends the ones that parents, which are gone by now, made.
func endUnstarted(parents map[uint32]bool) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return // what is read below has the places of a 64-bit system
	}
	buf := make([]uint64, 1<<16)
	ok := false
	for range 6 {
		var need uint32
		status, _, _ := procNtQuerySystemInformation.Call(systemProcessInformation, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*8), uintptr(unsafe.Pointer(&need)))
		if status == 0 {
			ok = true
			break
		}
		if uint32(status) != 0xC0000004 { // STATUS_INFO_LENGTH_MISMATCH
			return
		}
		buf = make([]uint64, int(need)/8+1<<14)
	}
	if !ok {
		return
	}
	const (
		processSize        = 256
		waiting, suspended = 5, 5
	)
	alive := map[uint32]bool{}
	for base := unsafe.Pointer(&buf[0]); ; {
		next, threads := *(*uint32)(base), *(*uint32)(unsafe.Add(base, 4))
		if threads > 0 {
			pid := *(*uintptr)(unsafe.Add(base, 80))
			alive[uint32(pid)] = true
		}
		if next == 0 {
			break
		}
		base = unsafe.Add(base, next)
	}
	for base := unsafe.Pointer(&buf[0]); ; {
		next, threads := *(*uint32)(base), *(*uint32)(unsafe.Add(base, 4))
		used := *(*int64)(unsafe.Add(base, 40)) + *(*int64)(unsafe.Add(base, 48))
		pid, parent := *(*uintptr)(unsafe.Add(base, 80)), *(*uintptr)(unsafe.Add(base, 88))
		if parents[uint32(parent)] && !alive[uint32(parent)] && threads == 1 && used == 0 {
			thread := unsafe.Add(base, processSize)
			state, reason := *(*uint32)(unsafe.Add(thread, 68)), *(*uint32)(unsafe.Add(thread, 72))
			if state == waiting && reason == suspended {
				endProcess(uint32(pid))
			}
		}
		if next == 0 {
			return
		}
		base = unsafe.Add(base, next)
	}
}

func endProcess(pid uint32) {
	process, err := syscall.OpenProcess(syscall.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return
	}
	_ = syscall.TerminateProcess(process, 1)
	syscall.CloseHandle(process)
}

// family is a program and all that it started, as far as those between still
// run.
func family(root uint32) map[uint32]bool {
	found := map[uint32]bool{root: true}
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return found
	}
	defer syscall.CloseHandle(snapshot)
	parents := map[uint32]uint32{}
	entry := syscall.ProcessEntry32{Size: uint32(unsafe.Sizeof(syscall.ProcessEntry32{}))}
	for err := syscall.Process32First(snapshot, &entry); err == nil; err = syscall.Process32Next(snapshot, &entry) {
		parents[entry.ProcessID] = entry.ParentProcessID
	}
	for more := true; more; {
		more = false
		for pid, parent := range parents {
			if pid != 0 && found[parent] && !found[pid] {
				found[pid], more = true, true
			}
		}
	}
	return found
}

// consoleProcess is the process behind a pseudo-console, 0 if it is not known.
// The handle points at three: the pipe of its signals, a reference, and this.
func consoleProcess(console syscall.Handle) syscall.Handle {
	if console < 0x10000 {
		return 0
	}
	behind := (**(**[3]syscall.Handle)(unsafe.Pointer(&console)))[2]
	if id, _, _ := procGetProcessId.Call(uintptr(behind)); id == 0 {
		return 0
	}
	var own syscall.Handle
	self, _ := syscall.GetCurrentProcess()
	if syscall.DuplicateHandle(self, behind, self, &own, syscall.SYNCHRONIZE|syscall.PROCESS_TERMINATE, false, 0) != nil {
		return 0
	}
	return own
}

// consoleWait is how long a console may go on once it was closed. Windows gives
// a program five seconds to end by itself.
const consoleWait = 7 * time.Second

// endConsole ends a closed console that a program goes on holding.
func endConsole(process syscall.Handle) {
	if process == 0 {
		return
	}
	defer syscall.CloseHandle(process)
	if event, _ := syscall.WaitForSingleObject(process, uint32(consoleWait.Milliseconds())); event == syscall.WAIT_TIMEOUT {
		_ = syscall.TerminateProcess(process, 1)
	}
}
