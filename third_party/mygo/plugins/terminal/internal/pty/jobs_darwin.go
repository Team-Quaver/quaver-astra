//go:build !ios

package pty

import (
	"encoding/binary"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func members(session int) []member {
	table, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil
	}
	var all []member
	for i := range table {
		process := &table[i]
		pid := int(process.Proc.P_pid)
		if pid <= 0 || !inSession(pid, session) {
			continue
		}
		ignores := process.Proc.P_sigignore&(1<<(syscall.SIGHUP-1)) != 0
		all = append(all, member{pid: pid, group: int(process.Eproc.Pgid), holds: ignores && writesTo(pid, process.Eproc.Tdev)})
	}
	return all
}

// writesTo reports whether a process's standard output is a device, by
// proc_pidfdinfo (sys/proc_info.h).
func writesTo(pid int, device int32) bool {
	if device <= 0 {
		return false
	}
	const (
		callPidFDInfo = 3
		vnodeInfo     = 1   // PROC_PIDFDVNODEINFO
		infoSize      = 176 // struct vnode_fdinfo
		deviceAt      = 140 // pvi.vi_stat.vst_rdev
	)
	var info [infoSize]byte
	n, _, errno := syscall.Syscall6(unix.SYS_PROC_INFO, callPidFDInfo, uintptr(pid), vnodeInfo, 1, uintptr(unsafe.Pointer(&info[0])), infoSize)
	return errno == 0 && n == infoSize && int32(binary.NativeEndian.Uint32(info[deviceAt:])) == device
}
