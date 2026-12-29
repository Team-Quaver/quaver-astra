//go:build !linux || android || !(amd64 || arm64 || loong64)

package e2e

// flatpakApp runs the Flatpak web view application-ID helper on Linux only.
func flatpakApp() {}
