package terminal

import "syscall"

// ignoreHangup takes this process off its console, whose end then passes it by.
func ignoreHangup() { syscall.NewLazyDLL("kernel32.dll").NewProc("FreeConsole").Call() }
