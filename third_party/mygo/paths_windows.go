//go:build windows && (amd64 || arm64)

package mygo

import win "github.com/egoist/mygo/internal/windows"

// knownFolder returns where the user's folder name is, as the shell knows
// it: moved or redirected (OneDrive's Known Folder Move) as it may be.
func knownFolder(name PathName) string { return win.KnownFolder(string(name)) }
