//go:build windows

package mygo

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// singleInstanceSocket returns a short socket path in the user's own
// temporary folder, which other users cannot reach. Unix socket paths are
// limited to about 100 bytes: where that folder's path is too long, as
// under a long or non-ASCII user name, its 8.3 short path, then the
// user's local app data folder (its parent, as the system lays them out)
// and its short path, serve instead; with none short enough it fails, and
// the app runs without the lock. The file's name is that of older MyGos,
// from os.Getuid, which is -1 on Windows, so that versions find each
// other where they did: old is "".
func singleInstanceSocket(name string) (path, old string, err error) {
	file := "mygo--1-" + singleInstanceHash(name) + ".sock"
	var dirs []string
	add := func(dir string) {
		if dir == "" {
			return
		}
		dirs = append(dirs, dir)
		if short := shortPath(dir); short != "" && !strings.EqualFold(short, dir) {
			dirs = append(dirs, short)
		}
	}
	add(os.TempDir())
	if local, err := os.UserCacheDir(); err == nil { // %LocalAppData%
		add(local)
	}
	for _, dir := range dirs {
		if p := filepath.Join(dir, file); len(p) < 100 {
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				return p, "", nil
			}
		}
	}
	return "", "", fmt.Errorf("no folder of the user's has a path short enough for a socket: %s", os.TempDir())
}

// shortPath returns the 8.3 short path of dir, or "" where it has none.
func shortPath(dir string) string {
	p, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return ""
	}
	buf := make([]uint16, syscall.MAX_PATH)
	for {
		n, err := syscall.GetShortPathName(p, &buf[0], uint32(len(buf)))
		switch {
		case err != nil || n == 0:
			return ""
		case int(n) < len(buf):
			return syscall.UTF16ToString(buf[:n])
		}
		buf = make([]uint16, n) // n counts the terminating NUL here
	}
}

const (
	// sioAFUnixGetPeerPID is SIO_AF_UNIX_GETPEERPID of afunix.h:
	// _WSAIOR(IOC_VENDOR, 256).
	sioAFUnixGetPeerPID = 0x58000100
	// processQueryLimitedInformation is PROCESS_QUERY_LIMITED_INFORMATION.
	processQueryLimitedInformation = 0x1000
)

// peerUser returns os.Getuid() when the process at the other end of conn
// runs as this process's Windows user, and an error naming its user when
// it runs as another. Where Windows does not tell, as builds of Windows
// 10 without SIO_AF_UNIX_GETPEERPID, or of a process this one may not
// look into, as the user's own elevated one, it returns
// errors.ErrUnsupported: the folder of the socket keeps other users out.
func peerUser(conn net.Conn) (int, error) {
	sc, ok := conn.(syscall.Conn)
	if !ok {
		return -1, fmt.Errorf("%T is not a socket", conn)
	}
	raw, err := sc.SyscallConn()
	if err != nil {
		return -1, err
	}
	var pid, n uint32
	var ioctlErr error
	if err := raw.Control(func(fd uintptr) {
		ioctlErr = syscall.WSAIoctl(syscall.Handle(fd), sioAFUnixGetPeerPID, nil, 0,
			(*byte)(unsafe.Pointer(&pid)), uint32(unsafe.Sizeof(pid)), &n, nil, 0)
	}); err != nil {
		return -1, err
	}
	// afunix.sys writes the pid but may leave the count of bytes at 0.
	if ioctlErr != nil || pid == 0 {
		return -1, errors.ErrUnsupported
	}
	peer, err := processUser(pid)
	if err != nil {
		return -1, errors.ErrUnsupported
	}
	self, err := processUser(uint32(os.Getpid()))
	if err != nil {
		return -1, errors.ErrUnsupported
	}
	if peer != self {
		return -1, fmt.Errorf("its process runs as Windows user %s", peer)
	}
	return os.Getuid(), nil
}

// processUser returns the SID of the user the process pid runs as.
func processUser(pid uint32) (string, error) {
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, pid)
	if err != nil {
		return "", err
	}
	defer syscall.CloseHandle(h)
	var t syscall.Token
	if err := syscall.OpenProcessToken(h, syscall.TOKEN_QUERY, &t); err != nil {
		return "", err
	}
	defer t.Close()
	u, err := t.GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String()
}
