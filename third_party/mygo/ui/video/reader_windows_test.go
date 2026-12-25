//go:build windows && (amd64 || arm64)

package video

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A reader decoding in software makes no Direct3D device; one decoding
// in hardware makes its own, which no other reader shares.
func TestReaderDevices(t *testing.T) {
	sw := openReader(t, "frames.mp4", framesMP4, ReaderOptions{Software: true})
	if _, _, err := sw.Frame(0); err != nil {
		t.Fatal(err)
	}
	if d := sw.fr.(*mfReader).d3d; d != nil {
		t.Errorf("a software reader has a device: %+v", d)
	}
	a := openReader(t, "frames.mp4", framesMP4, ReaderOptions{})
	b := openReader(t, "frames.mp4", framesMP4, ReaderOptions{})
	for _, r := range []*Reader{a, b} {
		if _, _, err := r.Frame(0); err != nil {
			t.Fatal(err)
		}
	}
	da, db := a.fr.(*mfReader).d3d, b.fr.(*mfReader).d3d
	if da == nil || db == nil {
		t.Skip("Direct3D 11 makes no video device here")
	}
	if da.dev == db.dev {
		t.Error("two readers share a device")
	}
}

// lostDevice reads a failure that says the device was lost as such,
// letting go of the decoder, after which the next frame decodes again.
func TestReaderDeviceLost(t *testing.T) {
	r := openReader(t, "frames.mp4", framesMP4, ReaderOptions{})
	if _, _, err := r.Frame(0); err != nil {
		t.Fatal(err)
	}
	mf := r.fr.(*mfReader)
	if mf.d3d == nil {
		t.Skip("Direct3D 11 makes no video device here")
	}
	if err := mf.lostDevice(0x80004005); err != nil { // E_FAIL
		t.Errorf("E_FAIL read as a lost device: %v", err)
	}
	if err := mf.lostDevice(0x887a0005); !errors.Is(err, ErrDeviceLost) { // DXGI_ERROR_DEVICE_REMOVED
		t.Fatalf("DXGI_ERROR_DEVICE_REMOVED: %v, want ErrDeviceLost", err)
	}
	if mf.d3d != nil || mf.decoding {
		t.Error("the lost device and its decoder are kept")
	}
	img, _, err := r.Frame(time.Second + time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if got := frameOf(img); got != 30 {
		t.Errorf("after the loss: frame %d, want 30", got)
	}
	if mf.d3d == nil {
		t.Error("no new device after the loss")
	}
}

func TestDeviceLostHR(t *testing.T) {
	for hr, want := range map[uint32]bool{
		0x887a0005: true,  // DXGI_ERROR_DEVICE_REMOVED
		0x887a0006: true,  // DXGI_ERROR_DEVICE_HUNG
		0x887a0007: true,  // DXGI_ERROR_DEVICE_RESET
		0x88760870: true,  // D3DDDIERR_DEVICEREMOVED
		0x80004005: false, // E_FAIL
		0xc00d36b2: false, // MF_E_INVALIDREQUEST
		0:          false,
	} {
		if got := deviceLostHR(uintptr(hr)); got != want {
			t.Errorf("deviceLostHR(%#x) = %v, want %v", hr, got, want)
		}
	}
}

func TestReaderRejectsUnsupportedH264Profile(t *testing.T) {
	if mfReaderCurrentMediaTypeChanged != 0x20 {
		t.Fatalf("mfReaderCurrentMediaTypeChanged = %#x, want 0x20", mfReaderCurrentMediaTypeChanged)
	}
	path := filepath.Join(t.TempDir(), "xavc_422_10bit.mp4")
	if err := os.WriteFile(path, h26442210BitMP4, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, opts := range []ReaderOptions{{}, {Software: true}} {
		r, err := NewReader(path, opts)
		if err == nil {
			r.Close()
			t.Fatalf("NewReader(Software=%v) succeeded on H.264 High 4:2:2 10-bit, want errors.ErrUnsupported", opts.Software)
		}
		if !errors.Is(err, errors.ErrUnsupported) {
			t.Fatalf("NewReader(Software=%v) err = %v, want errors.ErrUnsupported", opts.Software, err)
		}
	}
	if p, err := Open(path); err == nil {
		p.Close()
		t.Fatal("Open succeeded on H.264 High 4:2:2 10-bit, want errors.ErrUnsupported")
	} else if !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("Open err = %v, want errors.ErrUnsupported", err)
	}
	if p, err := OpenData(h26442210BitMP4); err == nil {
		p.Close()
		t.Fatal("OpenData succeeded on H.264 High 4:2:2 10-bit, want errors.ErrUnsupported")
	} else if !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("OpenData err = %v, want errors.ErrUnsupported", err)
	}
}
