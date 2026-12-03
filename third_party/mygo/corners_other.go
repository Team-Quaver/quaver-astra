//go:build !windows && !linux

package mygo

// contentCorners returns nil: the system rounds a window's corners, or
// keeps them square, on every platform but Windows 10 and Linux
// (corners_square.go).
func (w *Window) contentCorners() func() float64 { return nil }
