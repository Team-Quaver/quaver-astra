package mygo

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

// OpenRoot uses an ordinary Windows handle that prevents deletion and rename.
// Root.OpenRoot shares deletion, so retain that anchored handle instead and
// release the temporary parent before returning. A drive's root has no
// parent, and can't be renamed anyway.
func fileWatchOpenRoot(path string) (*os.Root, error) {
	if filepath.Dir(path) == path {
		return os.OpenRoot(path)
	}
	parent, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	return parent.OpenRoot(filepath.Base(path))
}

// fileWatchInaccessible reports whether err says a file can't be looked
// at: without permission, or held by the system with a sharing mode that
// leaves out even reading its attributes, as pagefile.sys and
// hiberfil.sys.
func fileWatchInaccessible(err error) bool {
	const errorSharingViolation, errorLockViolation = syscall.Errno(32), syscall.Errno(33)
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, errorSharingViolation) || errors.Is(err, errorLockViolation)
}

// fileWatchEntryInfo returns what entry is, read from a directory opened in
// root, by its name in root. What reading a directory says of an entry
// lacks its identity, which os.SameFile would load by its path.
func fileWatchEntryInfo(root *os.Root, entry fs.DirEntry) (os.FileInfo, error) {
	return root.Lstat(entry.Name())
}

// fileWatchUnchangedEntry reports whether Windows already returned the
// identity and metadata of a known regular file in the directory listing.
// NTFS updates what a listing says of a file lazily: not while a handle
// still writes it, nor for the other names of a hard link. Those changes
// come with notices of their own (or none, for the other names), which
// stat the file; only a listing after polling or lost notices stats
// every file again.
func fileWatchUnchangedEntry(entry fs.DirEntry, old fileWatchEntry) bool {
	if old.id.index == 0 || !old.mode.IsRegular() || !entry.Type().IsRegular() {
		return false
	}
	info, err := entry.Info()
	if err != nil {
		return false
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok || data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return false
	}
	id, ok := fileWatchIdentity(info)
	return ok && id.volume != 0 && id == old.id &&
		info.Mode() == old.mode && info.Size() == old.size && info.ModTime().UnixNano() == old.mtime
}
