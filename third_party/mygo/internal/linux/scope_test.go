//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"os"
	"testing"
)

func TestScopeName(t *testing.T) {
	for _, c := range []struct {
		id   string
		pid  int
		want string
	}{
		{"google-chrome", 179018, `app-mygo-google\x2dchrome-179018.scope`},
		{"org.mozilla.firefox", 42, "app-mygo-org.mozilla.firefox-42.scope"},
		{".hidden app", 7, `app-mygo-\x2ehidden\x20app-7.scope`},
		{"kate:x_y", 1, "app-mygo-kate:x_y-1.scope"},
	} {
		if got := scopeName(c.id, c.pid); got != c.want {
			t.Errorf("scopeName(%q, %d) = %q, want %q", c.id, c.pid, got, c.want)
		}
	}
}

func TestSameCgroup(t *testing.T) {
	if !sameCgroup(os.Getpid()) {
		t.Error("the process is not in its own cgroup")
	}
	if sameCgroup(1 << 30) {
		t.Error("a process that does not exist is in the app's cgroup")
	}
}
