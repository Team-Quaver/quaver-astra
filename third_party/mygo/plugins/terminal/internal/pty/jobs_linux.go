//go:build !android

package pty

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

func members(session int) []member {
	folder, err := os.Open("/proc")
	if err != nil {
		return nil
	}
	defer folder.Close()
	names, _ := folder.Readdirnames(-1)
	var all []member
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil || !inSession(pid, session) {
			continue
		}
		data, err := os.ReadFile("/proc/" + name + "/stat")
		if err != nil {
			continue
		}
		// "pid (name) state parent group session tty ...", where the name may
		// hold anything.
		text := string(data)
		i := strings.LastIndexByte(text, ')')
		if i < 0 {
			continue
		}
		fields := strings.Fields(text[i+1:])
		if len(fields) < 5 {
			continue
		}
		group, _ := strconv.Atoi(fields[2])
		tty, _ := strconv.Atoi(fields[4])
		all = append(all, member{pid: pid, group: group, holds: ignoresHangup(name) && writesTo(name, tty)})
	}
	return all
}

func ignoresHangup(pid string) bool {
	data, _ := os.ReadFile("/proc/" + pid + "/status")
	_, after, _ := strings.Cut(string(data), "\nSigIgn:")
	line, _, _ := strings.Cut(after, "\n")
	mask, _ := strconv.ParseUint(strings.TrimSpace(line), 16, 64)
	return mask&(1<<(syscall.SIGHUP-1)) != 0
}

// writesTo reports whether a process's standard output is a terminal, given
// by the device number in its stat file.
func writesTo(pid string, tty int) bool {
	var info syscall.Stat_t
	return tty != 0 && syscall.Stat("/proc/"+pid+"/fd/1", &info) == nil && uint32(info.Rdev) == uint32(tty)
}
