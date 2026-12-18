//go:build !js && !(linux && !android && (amd64 || arm64 || loong64))

package e2e

// x11Clipboard reads the clipboard as an X client apart from GTK, on X11
// only.
func x11Clipboard(string) (targets []string, value []byte, ok bool) { return nil, nil, false }
