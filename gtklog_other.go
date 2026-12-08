//go:build !linux

package main

// installGTKLogFilter 只处理 Linux GTK 4.24 的 AT-SPI 误报；其他平台无事可做。
func installGTKLogFilter() {}
