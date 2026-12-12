package ui

import "testing"

// Links others wrote open only to the web and mail.
func TestSafeToOpen(t *testing.T) {
	for url, want := range map[string]bool{
		"https://example.com/a?b": true, "HTTP://x": true, "mailto:a@b.c": true,
		"file:///etc/passwd": false, "javascript:alert(1)": false, "calc": false,
		`\\host\x.exe`: false, "https://x\\y": false, "https://x\ny": false, "": false,
	} {
		if got := SafeToOpen(url); got != want {
			t.Errorf("SafeToOpen(%q) = %v, want %v", url, got, want)
		}
	}
}
