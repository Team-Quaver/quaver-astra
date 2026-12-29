//go:build !linux || android || (!amd64 && !arm64 && !loong64)

package text

// resetPlatformFonts has nothing to reset where the platform's font
// configuration is not a process-wide cache that outlives a System.
func resetPlatformFonts() error {
	fontConfigGen.Add(1)
	return nil
}

func reloadPlatformEngine(engine) bool { return false }
