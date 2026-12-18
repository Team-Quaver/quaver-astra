//go:build darwin && !ios

package darwin

import "testing"

// A path NSString cannot represent must fail before asking Finder.
func TestRevealInvalidString(t *testing.T) {
	load()
	calls := 0
	FileManager{}.RevealItem("/tmp/\xff", func(err error) {
		calls++
		if err == nil {
			t.Error("accepted an invalid UTF-8 path")
		}
	})
	if calls != 1 {
		t.Errorf("got %d replies, want one", calls)
	}
}
