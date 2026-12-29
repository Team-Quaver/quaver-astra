//go:build !js && !(windows && (amd64 || arm64))

package e2e

// browserExitApp is TestBrowserExit's helper, on Windows only.
func browserExitApp() {}
