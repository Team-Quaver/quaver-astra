package terminal

import (
	"io"
	"strings"
	"testing"
)

type stubConn struct{}

func (stubConn) Read([]byte) (int, error)    { return 0, io.EOF }
func (stubConn) Write(p []byte) (int, error) { return len(p), nil }
func (stubConn) Close() error                { return nil }

func TestValidatePlatformOptionsMobileConn(t *testing.T) {
	for _, goos := range []string{"android", "ios"} {
		err := validatePlatformOptions(goos, Options{})
		if err == nil || !strings.Contains(err.Error(), "Options.Conn") {
			t.Errorf("%s with nil Conn: expected Options.Conn error, got %v", goos, err)
		}
		if err := validatePlatformOptions(goos, Options{Conn: stubConn{}}); err != nil {
			t.Errorf("%s with non-nil Conn: unexpected error %v", goos, err)
		}
	}
	if err := validatePlatformOptions("darwin", Options{}); err != nil {
		t.Errorf("darwin with nil Conn: unexpected error %v", err)
	}
}
