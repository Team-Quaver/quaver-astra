//go:build !linux

package main

// installGTKLogFilter 只处理 Linux GTK 4.24 的已知误报（AT-SPI accessible
// 误判、右键菜单滑块负尺寸 warning）；其他平台无事可做。
func installGTKLogFilter() {}
