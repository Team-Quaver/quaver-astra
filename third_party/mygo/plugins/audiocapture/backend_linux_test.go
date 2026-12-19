//go:build linux && !android && (amd64 || arm64 || loong64)

package audiocapture

import (
	"errors"
	"testing"
	"unsafe"
)

func TestLinuxPulseConstantsAndSourceInfoLayout(t *testing.T) {
	// Verify PulseAudio stream flags match pulse/def.h.
	if paStreamDontMove != 0x0200 {
		t.Fatalf("paStreamDontMove = %#x, want 0x0200", paStreamDontMove)
	}
	if paStreamAdjustLatency != 0x2000 {
		t.Fatalf("paStreamAdjustLatency = %#x, want 0x2000", paStreamAdjustLatency)
	}
	// Verify pa_source_info leading offsets on 64-bit Linux SysV ABI:
	// name(0..7), index(8..11), pad(12..15), description(16..23),
	// sample_spec(24..35), channel_map(36..167), owner_module(168..171),
	// volume(172..303), mute(304..307), monitor_of_sink(308..311).
	var info paSourceInfoPrefix
	if off := unsafe.Offsetof(info.monitorOfSink); off != 308 {
		t.Fatalf("paSourceInfoPrefix.monitorOfSink offset = %d, want 308", off)
	}

	// Verify authoritative monitor_of_sink check (including suffixed monitor names).
	if err := checkPulseSourceMonitor("alsa_output.pci.analog-stereo.monitor.2", 42, true, false); !errors.Is(err, errSourceKindMismatch) {
		t.Fatalf("monitor source for mic request = %v, want errSourceKindMismatch", err)
	}
	if err := checkPulseSourceMonitor("alsa_output.pci.analog-stereo.monitor.2", 42, true, true); err != nil {
		t.Fatalf("monitor source for system request = %v, want nil", err)
	}
	if err := checkPulseSourceMonitor("alsa_input.pci.analog-stereo", paInvalidIndex, true, false); err != nil {
		t.Fatalf("mic source for mic request = %v, want nil", err)
	}
	if err := checkPulseSourceMonitor("alsa_input.pci.analog-stereo", paInvalidIndex, true, true); !errors.Is(err, errSourceKindMismatch) {
		t.Fatalf("mic source for system request = %v, want errSourceKindMismatch", err)
	}
	if err := checkPulseSourceMonitor("alsa_input.pci.analog-stereo", paInvalidIndex, false, false); !errors.Is(err, errSourceKindMismatch) {
		t.Fatalf("missing source metadata = %v, want errSourceKindMismatch", err)
	}
}
