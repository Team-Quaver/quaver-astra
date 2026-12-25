//go:build !js

package mygo

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestLinksNoHTTP checks that package mygo links no HTTP stack on any
// desktop, for apps that handle no custom scheme of their own: importing
// net/http costs an app about 1 MB, and its crypto/tls more. Package
// protocol holds the handlers of schemes, internal/updatehttp the
// updater's requests in builds with updates, and plugins what fetches.
func TestLinksNoHTTP(t *testing.T) {
	for _, goos := range []string{"darwin", "linux", "windows"} {
		for _, tags := range []string{"", "mygo_noinspector"} {
			cmd := exec.Command("go", "list", "-deps", "-tags", tags, ".", "./examples/hello", "./examples/counter-native")
			cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH=amd64", "CGO_ENABLED=0")
			cmd.Stderr = os.Stderr
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("go list for %s: %v", goos, err)
			}
			for p := range strings.FieldsSeq(string(out)) {
				if p == "net/http" || p == "crypto/tls" || p == "net/http/cookiejar" {
					t.Errorf("on %s (tags %q), package mygo or an example app links %s", goos, tags, p)
				}
			}
		}
	}
}
