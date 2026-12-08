//go:build !linux

package main

// installCrashLog is a no-op outside Linux: crashlog_linux.go duplicates the
// process's stderr there (a Linux desktop has no crash reporter shared by
// every distribution). Other platforms keep their system's report.
func installCrashLog() string { return "" }
