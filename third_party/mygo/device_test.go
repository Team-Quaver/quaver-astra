//go:build !js

package mygo

import (
	"errors"
	"slices"
	"testing"
)

// TestDeviceOnDesktop checks what the things a device held in the hand has
// do where there is none: the haptics, the system bars, the orientations
// and a navigation bar's buttons are ignored, the share sheet is refused,
// and the battery is not known.
func TestDeviceOnDesktop(t *testing.T) {
	// Every kind of haptic, asked for and dropped.
	Haptics.Selection()
	Haptics.Light()
	Haptics.Medium()
	Haptics.Heavy()
	Haptics.Success()
	Haptics.Warning()
	Haptics.Error()

	// The system's bars take a style, hide, and come back.
	SystemBars.SetStyle(BarStyleDark)
	SystemBars.SetHidden(true)
	SystemBars.SetHidden(false)

	// The screen may turn as it likes, whatever the app says.
	SetOrientations(OrientationLandscape)

	// On a desktop the share sheet is a window's: none is focused here.
	if FocusedWindow() == nil {
		if err := Share(ShareOptions{Text: "a link"}); !errors.Is(err, ErrNoWindow) {
			t.Errorf("Share = %v, want %v", err, ErrNoWindow)
		}
	}

	// A computer does not know its battery.
	if b := Power.Battery(); b.Level != -1 || b.Charging || b.LowPower {
		t.Errorf("Battery = %+v, want level -1", b)
	}

	// A window without a navigation bar takes no buttons.
	w, _ := testWindow(t, WindowOptions{})
	SetBarItems(w, BarItem{Title: "Probe"})
}

// Shared text stays intact. Only a separate web link or a whole URL fills
// URL, and an empty share or a removed listener delivers nothing.
func TestOnOpenShare(t *testing.T) {
	var got []IncomingShare
	off := App.OnOpenShare(func(s IncomingShare) { got = append(got, s) })
	defer off()
	onMain(func() {
		openShare("", "")
		openShare("  ", "content://provider/file")
		openShare("  https://example.com/a%20b  ", "")
		openShare("https://example.com/a and more", "")
		openShare("title", "http://example.org")
		openShare("", "https://example.org")
		openShare("https://", "")
		off()
		openShare("another", "")
	})
	want := []IncomingShare{
		{Text: "  https://example.com/a%20b  ", URL: "https://example.com/a%20b"},
		{Text: "https://example.com/a and more"},
		{Text: "title", URL: "http://example.org"},
		{URL: "https://example.org"},
		{Text: "https://"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("shares = %+v, want %+v", got, want)
	}
}
