//go:build windows && (amd64 || arm64)

package windows

import (
	"errors"
	"syscall"
	"testing"
)

// Removing a value of a key that is missing does nothing, as of a login
// item never set; a key the user may not change is an error, which
// removing a login item reported as done.
func TestRegDeleteValueErrors(t *testing.T) {
	if err := regDeleteValue(hkeyCurrentUser, `Software\MyGoTest-NoSuchKey\Deeper`, "x"); err != nil {
		t.Errorf("a missing key: %v", err)
	}
	if err := regDeleteValue(hkeyCurrentUser, `Software`, "MyGoTest-NoSuchValue"); err != nil {
		t.Errorf("a missing value: %v", err)
	}
	// Only SYSTEM may open the SAM, administrators too are refused.
	err := regDeleteValue(hkeyLocalMachine, `SAM\SAM`, "x")
	if !errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		t.Errorf("a key the user may not change: %v, want access denied", err)
	}
}
