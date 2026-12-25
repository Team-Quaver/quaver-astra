//go:build windows && (amd64 || arm64)

package windows

import (
	"syscall"
	"unsafe"
)

var procSHGetKnownFolderPath = shell32.NewProc("SHGetKnownFolderPath")

// knownFolders are the KNOWNFOLDERIDs of the user's folders.
var knownFolders = map[string]syscall.GUID{
	"desktop":   {Data1: 0xB4BFCC3A, Data2: 0xDB2C, Data3: 0x424C, Data4: [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}},
	"documents": {Data1: 0xFDD39AD0, Data2: 0x238F, Data3: 0x46AF, Data4: [8]byte{0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7}},
	"downloads": {Data1: 0x374DE290, Data2: 0x123F, Data3: 0x4565, Data4: [8]byte{0x91, 0x64, 0x39, 0xC4, 0x92, 0x5E, 0x46, 0x7B}},
	"music":     {Data1: 0x4BD8D571, Data2: 0x6D19, Data3: 0x48D3, Data4: [8]byte{0xBE, 0x97, 0x42, 0x22, 0x20, 0x08, 0x0E, 0x43}},
	"pictures":  {Data1: 0x33E28130, Data2: 0x4E1E, Data3: 0x4676, Data4: [8]byte{0x83, 0x5A, 0x98, 0x39, 0x5C, 0x3B, 0xC3, 0xBB}},
	"videos":    {Data1: 0x18989B1D, Data2: 0x99B5, Data3: 0x455B, Data4: [8]byte{0x84, 0x1C, 0xAB, 0x7C, 0x74, 0xE4, 0xDD, 0xFC}},
}

// KnownFolder returns where the user's folder of kind is, as the shell
// knows it: "desktop", "documents", "downloads", "music", "pictures" or
// "videos", wherever the user moved it, or OneDrive's Known Folder Move
// redirected it. It is "" when the shell does not say.
func KnownFolder(kind string) string {
	id, ok := knownFolders[kind]
	if !ok || !has(procSHGetKnownFolderPath) {
		return ""
	}
	var p uintptr
	hr, _, _ := procSHGetKnownFolderPath.Call(uintptr(unsafe.Pointer(&id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	// The shell allocates the path even as it fails, which the caller frees.
	path := takeWstr(p)
	if int32(hr) < 0 {
		return ""
	}
	return path
}
