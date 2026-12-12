//go:build darwin && !ios

package audiocapture

import (
	"errors"
	"testing"
)

func TestDarwinDevicesAndNotFound(t *testing.T) {
	devs, err := Devices()
	if err != nil {
		t.Fatalf("Devices() failed on macOS: %v", err)
	}
	// On macOS 14.2+, System Audio loopback device should be listed.
	if darwinHasProcessTap {
		foundSys := false
		for _, d := range devs {
			if d.Kind == KindSystem && d.ID == darwinSystemDeviceID {
				foundSys = true
			}
		}
		if !foundSys {
			t.Fatalf("expected System Audio device on macOS 14.2+, got %+v", devs)
		}
	}
	for _, d := range devs {
		if d.ID == "" || d.Name == "" {
			t.Fatalf("device missing ID or Name: %+v", d)
		}
	}

	// Requesting a nonexistent device must return ErrDeviceNotFound cleanly.
	rec, err := Open(Options{DeviceID: "nonexistent-device-uid-12345"})
	if err != nil {
		t.Fatal(err)
	}
	defer rec.Close()
	if err := rec.Start(); !errors.Is(err, ErrDeviceNotFound) {
		t.Fatalf("Start with unknown device = %v, want ErrDeviceNotFound", err)
	}
}
