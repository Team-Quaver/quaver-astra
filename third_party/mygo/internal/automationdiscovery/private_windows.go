package automationdiscovery

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var advapi32 = syscall.NewLazyDLL("advapi32.dll") // a KnownDLL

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
