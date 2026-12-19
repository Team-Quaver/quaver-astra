//go:build !darwin

package main

// systemTypeForExtension is unused off a Mac, where iOS apps don't build.
func systemTypeForExtension(string) string { return "" }
