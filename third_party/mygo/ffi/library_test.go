package ffi

import "testing"

// From records the package's directory and returns the library;
// Name is its name.
func TestLibraryFromName(t *testing.T) {
	l := New("adder", nil)
	if l.Name() != "adder" {
		t.Fatalf("Name() = %q", l.Name())
	}
	if got := l.From("/pkg/dir"); got != l || l.dir != "/pkg/dir" {
		t.Fatalf("From = %v, dir %q", got == l, l.dir)
	}
}
