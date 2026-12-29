package automationdiscovery

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const socketPathLimit = len(syscall.RawSockaddrUnix{}.Path) // 108 bytes including trailing NUL

var advapi32 = syscall.NewLazyDLL("advapi32.dll") // a KnownDLL

// socketPath shortens a Windows AF_UNIX socket address when base+".sock"
// would reach the 108-byte sockaddr_un field (which needs a trailing NUL).
// It keeps the record in place and prefers the existing discovery directory's
// 8.3 short path before falling back to a per-user private directory under
// TEMP, ProgramData, or USERPROFILE.
func socketPath(base string, create bool) (string, error) {
	path := base + ".sock"
	if len(path) < socketPathLimit {
		return path, nil
	}
	name := filepath.Base(path)
	if short := shortPath(filepath.Dir(base)); short != "" && filepath.IsAbs(short) {
		short = filepath.Clean(short)
		if len(filepath.Join(short, name)) < socketPathLimit {
			dir, err := privateDir(short, false)
			if err != nil {
				return "", err
			}
			return filepath.Join(dir, name), nil
		}
	}
	uid, err := currentUserSID()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(uid))
	sub := "ma-" + hex.EncodeToString(sum[:4])
	var firstErr error
	for _, cand := range windowsSocketDirs(sub, name) {
		dir, err := privateDir(cand, create)
		if err == nil {
			return filepath.Join(dir, name), nil
		}
		if create {
			// Fall through only when the parent denies creating a new
			// directory; never skip an existing directory that failed
			// the privacy check.
			if errors.Is(err, os.ErrPermission) {
				if _, lerr := os.Lstat(cand); errors.Is(lerr, os.ErrNotExist) {
					if firstErr == nil {
						firstErr = err
					}
					continue
				}
			}
			return "", err
		}
		if errors.Is(err, os.ErrNotExist) {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		return "", err
	}
	if firstErr != nil {
		return "", firstErr
	}
	return "", fmt.Errorf("automation socket path too long: %q", path)
}

func windowsSocketDirs(sub, name string) []string {
	var dirs []string
	seen := map[string]bool{}
	addRoot := func(root string) {
		if root == "" || !filepath.IsAbs(root) {
			return
		}
		root = filepath.Clean(root)
		try := func(r string) bool {
			cand := filepath.Join(r, sub)
			if len(filepath.Join(cand, name)) >= socketPathLimit {
				return false
			}
			key := strings.ToLower(cand)
			if seen[key] {
				return true
			}
			if fi, err := os.Stat(r); err != nil || !fi.IsDir() {
				return false
			}
			seen[key] = true
			dirs = append(dirs, cand)
			return true
		}
		if !try(root) {
			if short := shortPath(root); short != "" && !strings.EqualFold(short, root) {
				try(filepath.Clean(short))
			}
		}
	}
	addRoot(os.TempDir())
	if pd := os.Getenv("ProgramData"); pd != "" {
		addRoot(pd)
	} else {
		addRoot(os.Getenv("ALLUSERSPROFILE"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		addRoot(home)
	}
	return dirs
}

// shortPath returns the 8.3 short path of dir, or "" when it has none.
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

func currentUserSID() (string, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String()
}

// mkdirPrivate creates dir with a protected DACL granting full access only
// to the current user, LocalSystem, and Administrators, so extra inherited
// ACEs on LocalAppData do not leak into the discovery directory. It never
// changes an existing directory's ACL.
func mkdirPrivate(dir string) error {
	if _, err := os.Lstat(dir); err == nil {
		return nil
	}
	if parent := filepath.Dir(dir); parent != dir {
		if err := os.MkdirAll(parent, 0o700); err != nil {
			return err
		}
	}
	uid, err := currentUserSID()
	if err != nil {
		return err
	}
	// Protected DACL (D:P) blocks inherited ACEs from LocalAppData while
	// propagating the private grants (OICI) to records and sockets inside dir.
	sddl := "D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	if uid != "S-1-5-18" && uid != "S-1-5-32-544" {
		sddl = "D:P(A;OICI;FA;;;" + uid + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	}
	sddlPtr, err := syscall.UTF16PtrFromString(sddl)
	if err != nil {
		return err
	}
	const sddlRevision1 = 1
	var sd syscall.Handle
	ok, _, callErr := advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW").Call(
		uintptr(unsafe.Pointer(sddlPtr)), sddlRevision1, uintptr(unsafe.Pointer(&sd)), 0,
	)
	if ok == 0 {
		return fmt.Errorf("create private security descriptor: %w", callErr)
	}
	defer syscall.LocalFree(sd)

	path, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	sa := syscall.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(syscall.SecurityAttributes{})),
		SecurityDescriptor: uintptr(sd),
	}
	err = syscall.CreateDirectory(path, &sa)
	if err != nil && !errors.Is(err, syscall.ERROR_ALREADY_EXISTS) {
		return &os.PathError{Op: "mkdir", Path: dir, Err: err}
	}
	return nil
}

// Check the directory's ACL, including grants inherited by the records and
// sockets. Never change an existing directory's ACL.
func private(dir string, _ os.FileInfo) bool {
	path, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return false
	}
	uid, err := currentUserSID()
	if err != nil {
		return false
	}
	trusted := func(sid *syscall.SID) bool {
		id, err := sid.String()
		// LocalSystem and Administrators normally have access to the profile.
		return err == nil && (id == uid || id == "S-1-5-18" || id == "S-1-5-32-544")
	}

	var descriptor syscall.Handle
	var owner *syscall.SID
	var acl *struct{ revision, size, count, reserved uint16 }
	const fileObject, ownerInfo, daclInfo = 1, 1, 4
	rc, _, _ := advapi32.NewProc("GetNamedSecurityInfoW").Call(
		uintptr(unsafe.Pointer(path)), fileObject, ownerInfo|daclInfo,
		uintptr(unsafe.Pointer(&owner)), 0, uintptr(unsafe.Pointer(&acl)), 0, uintptr(unsafe.Pointer(&descriptor)))
	if rc != 0 {
		return false
	}
	defer syscall.LocalFree(descriptor)
	if owner == nil || !trusted(owner) || acl == nil {
		return false
	}
	getAce := advapi32.NewProc("GetAce")
	for i := range acl.count {
		// ACCESS_ALLOWED_ACE has a variable-length SID after its mask.
		var ace *struct {
			kind, flags byte
			size        uint16
			mask, sid   uint32
		}
		ok, _, _ := getAce.Call(uintptr(unsafe.Pointer(acl)), uintptr(i), uintptr(unsafe.Pointer(&ace)))
		if ok == 0 || ace == nil {
			return false
		}
		const allow, deny = 0, 1
		if ace.kind != deny && (ace.kind != allow || !trusted((*syscall.SID)(unsafe.Pointer(&ace.sid)))) {
			return false
		}
	}
	return true
}
